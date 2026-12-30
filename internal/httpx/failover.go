package httpx

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const (
	// failoverHostTTL is how long a host that already needed the fallback keeps
	// using the system proxy first before direct dialing is tried again.
	failoverHostTTL = 30 * time.Minute
	// challengeSniffLimit caps how much of a 403/503 HTML body is inspected for
	// Cloudflare's bot challenge markers.
	challengeSniffLimit = 4096
	// Direct attempts behind a failover transport bound their dial and TLS
	// handshake so a blackholed route hands over to the proxy quickly instead
	// of stalling the player for ten seconds.
	failoverDirectDialTimeout         = 4 * time.Second
	failoverDirectTLSHandshakeTimeout = 4 * time.Second
)

// proxyFirstHostSuffixes are Cloudflare-fronted hosts that are unreliable when
// dialed directly from mainland China (TLS handshakes time out or trickle at a
// few KB/s). When a system proxy exists they go through it first; everything
// else still tries a direct connection first.
var proxyFirstHostSuffixes = []string{"catvod.com"}

// NewResilientTransport wraps the direct transport used when BypassProxy is on
// with an automatic fallback through the system proxy. Direct dialing to
// Cloudflare-fronted hosts (catvod live endpoints among them) is unreliable on
// many home networks: the TLS handshake stalls and the player gives up with
// "loading failed (-13)", or the edge answers with a bot challenge page instead
// of media. GET/HEAD requests therefore go through the system proxy first for
// catvod hosts, retry through it when the direct route fails anywhere else, and
// remember hosts that needed the fallback so live playlist refreshes stay fast.
func NewResilientTransport(primary *http.Transport) http.RoundTripper {
	if primary == nil || !BypassProxy() {
		return primary
	}
	secondary := tuneTransport(netproxy.Transport().Clone())
	if !transportUsesProxy(secondary) {
		return primary
	}
	direct := primary.Clone()
	direct.DialContext = (&net.Dialer{
		Timeout:   failoverDirectDialTimeout,
		KeepAlive: DefaultKeepAlive,
	}).DialContext
	direct.TLSHandshakeTimeout = failoverDirectTLSHandshakeTimeout
	return &failoverTransport{
		primary:   direct,
		secondary: secondary,
		prefer:    map[string]time.Time{},
	}
}

func transportUsesProxy(t *http.Transport) bool {
	if t == nil || t.Proxy == nil {
		return false
	}
	probe, err := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	if err != nil {
		return false
	}
	u, err := t.Proxy(probe)
	return err == nil && u != nil && u.Host != ""
}

type failoverTransport struct {
	primary   http.RoundTripper
	secondary http.RoundTripper

	mu     sync.Mutex
	prefer map[string]time.Time
}

func (f *failoverTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil || f.secondary == nil {
		return f.primary.RoundTrip(req)
	}
	// Only idempotent, body-less requests are safe to replay on another route.
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return f.primary.RoundTrip(req)
	}
	if req.Body != nil && req.Body != http.NoBody {
		return f.primary.RoundTrip(req)
	}
	if req.Context().Err() != nil {
		return f.primary.RoundTrip(req)
	}
	host := req.URL.Hostname()

	if f.prefersSecondary(host) {
		resp, err := f.secondary.RoundTrip(cloneForRetry(req))
		if err == nil && !isChallengeResponse(resp) {
			return resp, nil
		}
		if resp != nil {
			DrainAndClose(resp.Body)
		}
		f.forgetHost(host)
		resp, err2 := f.primary.RoundTrip(cloneForRetry(req))
		if err2 == nil {
			return resp, nil
		}
		if err != nil {
			return nil, err2
		}
		return nil, err
	}

	resp, err := f.primary.RoundTrip(req)
	if err == nil && !isChallengeResponse(resp) {
		return resp, nil
	}
	if resp != nil {
		DrainAndClose(resp.Body)
	}
	if req.Context().Err() != nil {
		if err != nil {
			return nil, err
		}
		return nil, req.Context().Err()
	}
	resp2, err2 := f.secondary.RoundTrip(cloneForRetry(req))
	if err2 == nil && !isChallengeResponse(resp2) {
		f.rememberHost(host)
		return resp2, nil
	}
	if resp2 != nil {
		DrainAndClose(resp2.Body)
	}
	if err != nil {
		return nil, err
	}
	if err2 != nil {
		return nil, err2
	}
	return nil, errors.New("httpx: upstream challenge on both direct and proxy routes")
}

func (f *failoverTransport) CloseIdleConnections() {
	if ci, ok := f.primary.(interface{ CloseIdleConnections() }); ok {
		ci.CloseIdleConnections()
	}
	if ci, ok := f.secondary.(interface{ CloseIdleConnections() }); ok {
		ci.CloseIdleConnections()
	}
}

func (f *failoverTransport) prefersSecondary(host string) bool {
	if hostUsesProxyFirst(host) {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	until, ok := f.prefer[host]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(f.prefer, host)
		return false
	}
	return true
}

func hostUsesProxyFirst(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	for _, suffix := range proxyFirstHostSuffixes {
		if h == suffix || strings.HasSuffix(h, "."+suffix) {
			return true
		}
	}
	return false
}

func (f *failoverTransport) rememberHost(host string) {
	f.mu.Lock()
	f.prefer[host] = time.Now().Add(failoverHostTTL)
	f.mu.Unlock()
}

func (f *failoverTransport) forgetHost(host string) {
	f.mu.Lock()
	delete(f.prefer, host)
	f.mu.Unlock()
}

func cloneForRetry(req *http.Request) *http.Request {
	r := req.Clone(req.Context())
	r.Body = http.NoBody
	return r
}

// isChallengeResponse reports whether resp is a Cloudflare-style bot challenge
// page (HTTP 403/503 HTML) rather than the media the player asked for. A short
// body prefix is inspected and re-attached when the response is not a
// challenge, so callers see the stream unchanged.
func isChallengeResponse(resp *http.Response) bool {
	if resp == nil || (resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusServiceUnavailable) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(resp.Header.Get("Cf-Mitigated")), "challenge") {
		return true
	}
	if resp.Body == nil {
		return false
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); !strings.Contains(ct, "text/html") {
		return false
	}
	prefix := make([]byte, challengeSniffLimit)
	n, _ := io.ReadFull(resp.Body, prefix)
	prefix = prefix[:n]
	resp.Body = &prefixedReadCloser{
		Reader: io.MultiReader(bytes.NewReader(prefix), resp.Body),
		Closer: resp.Body,
	}
	if n == 0 {
		return false
	}
	s := strings.ToLower(string(prefix))
	return strings.Contains(s, "just a moment") ||
		strings.Contains(s, "challenges.cloudflare.com") ||
		strings.Contains(s, "cf-chl")
}

type prefixedReadCloser struct {
	io.Reader
	io.Closer
}
