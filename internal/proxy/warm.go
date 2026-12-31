package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// warmHostLimit caps how many distinct hosts one warm-up pass contacts.
const warmHostLimit = 12

// warmTimeout bounds one warm-up request; it only needs the TCP+TLS handshake
// and enough of the response to let net/http return the connection to its idle
// pool, so it is cancelled well before any slow body would matter.
const warmTimeout = 6 * time.Second

// WarmHosts pre-opens upstream connections for the first URL of each distinct
// host in urls using the proxy's own pooled client. Live television switches
// channels within the same few hosts (iptv./hls./tvbox./live.catvod.com), and a
// fresh TLS handshake to those Cloudflare-fronted edges can take seconds on a
// home line; doing it when the channel list is shown makes the first click
// play immediately. Requests run in the background and failures are ignored.
func (p *Proxy) WarmHosts(urls []string) {
	if p == nil || p.client == nil {
		return
	}
	seen := map[string]bool{}
	picks := make([]string, 0, warmHostLimit)
	for _, raw := range urls {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		host := strings.ToLower(u.Host)
		if seen[host] {
			continue
		}
		seen[host] = true
		picks = append(picks, u.String())
		if len(picks) >= warmHostLimit {
			break
		}
	}
	for _, target := range picks {
		go p.warmOne(target)
	}
}

func (p *Proxy) warmOne(target string) {
	ctx, cancel := context.WithTimeout(context.Background(), warmTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return
	}
	applyMap(req, boundHeaders{})
	resp, err := p.client.Do(req)
	if err != nil {
		return
	}
	// Drain a small prefix so net/http keeps the connection alive for reuse,
	// then close: the player's own request will open the real media stream.
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	// A warmed playlist usually points at fragments on a separate CDN host
	// (e.g. hrtn.net for 央视频WEB). Warm that host too so the first fragment
	// does not pay for its own cold TLS handshake.
	if segHost := warmSegmentHost(string(body)); segHost != "" {
		go p.warmOne(segHost)
	}
}

// warmSegmentHost returns the origin of the first fragment in an HLS media
// playlist, or "" when body is not a playlist with an absolute fragment URL.
func warmSegmentHost(body string) string {
	if !strings.Contains(body, "#EXTM3U") {
		return ""
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return ""
		}
		return u.Scheme + "://" + u.Host + "/"
	}
	return ""
}
