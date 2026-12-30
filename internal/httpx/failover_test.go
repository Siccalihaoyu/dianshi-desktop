package httpx

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func synthResponse(status int, ct, body string) *http.Response {
	h := http.Header{}
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	return &http.Response{
		StatusCode:    status,
		Header:        h,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestHostUsesProxyFirst(t *testing.T) {
	cases := map[string]bool{
		"hls.catvod.com":       true,
		"live.catvod.com":      true,
		"catvod.com":           true,
		"example.com":          false,
		"notcatvod.com":        false,
		"catvod.com.evil.test": false,
	}
	for host, want := range cases {
		if got := hostUsesProxyFirst(host); got != want {
			t.Errorf("hostUsesProxyFirst(%q)=%v want %v", host, got, want)
		}
	}
}

func TestFailoverOnCloudflareChallenge(t *testing.T) {
	primaryCalls, secondaryCalls := 0, 0
	ft := &failoverTransport{
		primary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			primaryCalls++
			return synthResponse(403, "text/html; charset=UTF-8", "<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>challenges.cloudflare.com</body></html>"), nil
		}),
		secondary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			secondaryCalls++
			return synthResponse(200, "application/vnd.apple.mpegurl", "#EXTM3U\n"), nil
		}),
		prefer: map[string]time.Time{},
	}
	client := &http.Client{Transport: ft}

	for i := 0; i < 2; i++ {
		resp, err := client.Get("https://media.example.com/live/cctv4.m3u8")
		if err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), "#EXTM3U") {
			t.Fatalf("request %d: status=%d body=%q", i+1, resp.StatusCode, body)
		}
	}
	if primaryCalls != 1 || secondaryCalls != 2 {
		t.Fatalf("expected primary once then secondary only, got primary=%d secondary=%d", primaryCalls, secondaryCalls)
	}
	if !ft.prefersSecondary("media.example.com") {
		t.Fatalf("host should be remembered as needing fallback")
	}
}

func TestFailoverOnNetworkErrorAndNonChallengePassthrough(t *testing.T) {
	secondaryCalls := 0
	ft := &failoverTransport{
		primary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: i/o timeout")
		}),
		secondary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			secondaryCalls++
			return synthResponse(200, "video/MP2T", "seg"), nil
		}),
		prefer: map[string]time.Time{},
	}
	req, _ := http.NewRequest(http.MethodGet, "https://hls.catvod.com/seg/", nil)
	resp, err := ft.RoundTrip(req)
	if err != nil {
		t.Fatalf("expected fallback success, got %v", err)
	}
	resp.Body.Close()
	if secondaryCalls != 1 {
		t.Fatalf("secondary calls = %d", secondaryCalls)
	}

	// A plain 403 HTML page that is not a bot challenge must be returned as-is
	// with its body intact.
	plain := &failoverTransport{
		primary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return synthResponse(403, "text/html", "<html><body>Forbidden</body></html>"), nil
		}),
		secondary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatalf("secondary must not be called for a plain 403")
			return nil, nil
		}),
		prefer: map[string]time.Time{},
	}
	req2, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	resp2, err := plain.RoundTrip(req2)
	if err != nil || resp2.StatusCode != 403 {
		t.Fatalf("plain 403: status=%v err=%v", resp2, err)
	}
	body, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if !strings.Contains(string(body), "Forbidden") {
		t.Fatalf("body was lost: %q", body)
	}

	// POST is never replayed.
	postCalls := 0
	postT := &failoverTransport{
		primary: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("boom") }),
		secondary: roundTripFunc(func(*http.Request) (*http.Response, error) {
			postCalls++
			return synthResponse(200, "", "ok"), nil
		}),
		prefer: map[string]time.Time{},
	}
	req3, _ := http.NewRequest(http.MethodPost, "https://example.com/", strings.NewReader("x"))
	if _, err := postT.RoundTrip(req3); err == nil {
		t.Fatalf("POST error should be returned")
	}
	if postCalls != 0 {
		t.Fatalf("POST must not fail over, calls=%d", postCalls)
	}
}
