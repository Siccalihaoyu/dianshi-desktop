package proxy

import (
	"net/http"
	"strings"
	"testing"
)

func TestApplyMapDefaultsUpstreamUserAgent(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://iptv.catvod.com/hrtn?id=x", nil)
	applyMap(req, boundHeaders{})
	if ua := req.Header.Get("User-Agent"); !strings.Contains(ua, "Chrome/") {
		t.Fatalf("expected browser UA default, got %q", ua)
	}

	custom, _ := http.NewRequest(http.MethodGet, "https://example.com/x", nil)
	applyMap(custom, boundHeaders{headers: map[string]string{"User-Agent": "CustomPlayer/1.0"}})
	if ua := custom.Header.Get("User-Agent"); ua != "CustomPlayer/1.0" {
		t.Fatalf("explicit User-Agent must win, got %q", ua)
	}
}
