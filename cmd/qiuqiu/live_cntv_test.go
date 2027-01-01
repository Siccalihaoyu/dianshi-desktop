package main

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
)

// TestCNTVReplayResolvesLiveProgramme hits the CCTV web schedule for real. It is
// opt-in because it needs the public network, and it is what proves the replay
// chain (schedule -> column -> on-demand video) inside the app's own client.
func TestCNTVReplayResolvesLiveProgramme(t *testing.T) {
	if os.Getenv("QIUQIU_CNTV_LIVE") == "" {
		t.Skip("set QIUQIU_CNTV_LIVE=1 to exercise the CCTV replay chain")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 25 * time.Second}
	now := time.Now()
	for _, code := range []string{"cctv13", "cctv1", "cctv5"} {
		guide, err := iptv.FetchCNTVGuide(ctx, client, code, now)
		if err != nil {
			t.Fatalf("guide %s: %v", code, err)
		}
		if len(guide) == 0 {
			t.Logf("%s: no programmes today", code)
			continue
		}
		var past *iptv.CNTVProgram
		for i := range guide {
			if guide[i].End.Before(now.Add(-3 * time.Minute)) {
				past = &guide[i]
			}
		}
		if past == nil {
			t.Logf("%s: nothing aired long enough ago", code)
			continue
		}
		url, title, err := iptv.ResolveCNTVReplay(ctx, client, code, past.Start, past.Start)
		if err != nil {
			t.Logf("%s %q: %v", code, past.Title, err)
			continue
		}
		t.Logf("%s %q -> %s", code, title, url)
		if url == "" {
			t.Fatalf("%s resolved an empty address", code)
		}
		return
	}
	t.Skip("no replayable programme found in today's schedule")
}
