//go:build windows

package main

import (
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

// Windows keeps its HTTP proxy in the registry, and Go's standard library only
// looks at HTTP_PROXY/HTTPS_PROXY environment variables. On a machine behind a
// local proxy client that means every outbound request times out while the
// browser and PowerShell work fine, which is exactly what broke the station
// logo download. Reading the registry ourselves keeps the app on the same
// network path as the rest of the desktop.

const hkeyCurrentUser = 0x80000001

var (
	advapi32DLL       = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW = advapi32DLL.NewProc("RegOpenKeyExW")
	procRegQueryValue = advapi32DLL.NewProc("RegQueryValueExW")
	procRegCloseKey   = advapi32DLL.NewProc("RegCloseKey")
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func regOpen(path string) (syscall.Handle, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	var h syscall.Handle
	r, _, _ := procRegOpenKeyExW.Call(
		uintptr(hkeyCurrentUser),
		uintptr(unsafe.Pointer(p)),
		0,
		0x20019, // KEY_READ
		uintptr(unsafe.Pointer(&h)),
	)
	if r != 0 {
		return 0, false
	}
	return h, true
}

func regReadDWORD(path, name string) uint32 {
	h, ok := regOpen(path)
	if !ok {
		return 0
	}
	defer procRegCloseKey.Call(uintptr(h))
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	var typ, size, value uint32
	size = 4
	r, _, _ := procRegQueryValue.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(np)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return 0
	}
	return value
}

func regReadString(path, name string) string {
	h, ok := regOpen(path)
	if !ok {
		return ""
	}
	defer procRegCloseKey.Call(uintptr(h))
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	size := uint32(len(buf) * 2)
	var typ uint32
	r, _, _ := procRegQueryValue.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(np)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return ""
	}
	if typ != 1 { // REG_SZ
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// systemProxyURL returns the configured proxy as a usable URL, or nil when the
// machine talks to the internet directly.
func systemProxyURL() *url.URL {
	if regReadDWORD(internetSettingsKey, "ProxyEnable") == 0 {
		return nil
	}
	raw := strings.TrimSpace(regReadString(internetSettingsKey, "ProxyServer"))
	if raw == "" {
		return nil
	}
	// "host:port" or "http=host:port;https=host:port"
	if strings.Contains(raw, "=") {
		chosen := ""
		for _, part := range strings.Split(raw, ";") {
			kv := strings.SplitN(part, "=", 2)
			if len(kv) != 2 {
				continue
			}
			scheme := strings.ToLower(strings.TrimSpace(kv[0]))
			if scheme == "https" {
				chosen = strings.TrimSpace(kv[1])
				break
			}
			if chosen == "" && (scheme == "http" || scheme == "socks") {
				chosen = strings.TrimSpace(kv[1])
			}
		}
		raw = chosen
	}
	if raw == "" {
		return nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}

func proxiedClient(timeout time.Duration) *http.Client {
	tr := &http.Transport{
		Proxy: func(*http.Request) (*url.URL, error) {
			if httpx.BypassProxy() {
				return nil, nil
			}
			return systemProxyURL(), nil
		},
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        32,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{Transport: tr, Timeout: timeout}
}
