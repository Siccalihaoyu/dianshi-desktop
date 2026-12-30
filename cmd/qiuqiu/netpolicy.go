package main

import (
	"os"
	"strings"

	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

// applyDirectNetworkPolicy makes every request the app itself sends — source
// configs, M3U channel lists, posters, EPG and the media streams behind the
// local playback proxy — dial the host directly instead of detouring through
// the system proxy (WinINET/WinHTTP/PAC) or HTTP(S)_PROXY variables. That is
// what "看电视不走代理" means: streams keep their full speed even while a
// proxy client is running for the browser.
//
// Setting DIANSHI_USE_PROXY=1 restores the system-proxy behaviour.
func applyDirectNetworkPolicy() {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DIANSHI_USE_PROXY"))) {
	case "1", "true", "yes", "on":
		httpx.SetBypassProxy(false)
		return
	}
	httpx.SetBypassProxy(true)
	// Go's own http.DefaultTransport and libmpv both read these variables, so
	// clearing them keeps any client we did not build ourselves direct too.
	for _, name := range []string{
		"HTTP_PROXY", "http_proxy",
		"HTTPS_PROXY", "https_proxy",
		"ALL_PROXY", "all_proxy",
	} {
		_ = os.Unsetenv(name)
	}
}
