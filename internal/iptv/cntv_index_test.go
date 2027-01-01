package iptv

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestCNTVReplayIndexLive shows what the replay index really holds for a channel
// today, which is what the interface uses to decide whether a schedule row may
// offer a replay at all.
func TestCNTVReplayIndexLive(t *testing.T) {
	if os.Getenv("QIUQIU_CNTV_LIVE") == "" {
		t.Skip("set QIUQIU_CNTV_LIVE=1 to hit the CCTV web APIs")
	}
	code := os.Getenv("QIUQIU_CNTV_CODE")
	if code == "" {
		code = "cctv13"
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 20 * time.Second}

	guide, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		t.Fatalf("guide: %v", err)
	}
	started := time.Now()
	index, err := CNTVReplayIndex(ctx, client, code, day)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	elapsed := time.Since(started)
	ended := 0
	for _, p := range guide {
		if p.End.After(now) || !p.End.After(p.Start) {
			continue
		}
		ended++
		if u, ok := index[p.Start.Unix()]; ok {
			fmt.Printf("OK   %s %-18s %s\n", p.Start.Format("15:04"), p.Title, u)
		} else {
			fmt.Printf("MISS %s %-18s\n", p.Start.Format("15:04"), p.Title)
		}
	}
	fmt.Printf("channel %s: %d finished, %d replayable, index took %s\n", code, ended, len(index), elapsed.Round(100*time.Millisecond))

	started = time.Now()
	u, hit, err := CNTVReplayProbe(ctx, client, code, day)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	fmt.Printf("probe channel %s: hit=%v url=%s took %s\n", code, hit, u, time.Since(started).Round(100*time.Millisecond))
	if hit && len(index) == 0 {
		t.Fatal("probe reported a replay the index does not hold")
	}
}
