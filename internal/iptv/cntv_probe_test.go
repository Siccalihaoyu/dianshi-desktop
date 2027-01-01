package iptv

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestCNTVReplayHitRate walks today's schedule for one channel and reports how
// many finished programmes actually resolve to a playable replay address.
func TestCNTVReplayHitRate(t *testing.T) {
	if os.Getenv("QIUQIU_CNTV_LIVE") == "" {
		t.Skip("set QIUQIU_CNTV_LIVE=1 to hit the CCTV web APIs")
	}
	code := os.Getenv("QIUQIU_CNTV_CODE")
	if code == "" {
		code = "cctv13"
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 15 * time.Second}
	progs, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		t.Fatalf("guide: %v", err)
	}
	ended := 0
	for _, p := range progs {
		if !p.End.After(p.Start) || p.End.After(now) {
			continue
		}
		ended++
		if ended < 1 || ended%3 != 0 {
			continue
		}
		url, title, err := ResolveCNTVReplay(ctx, client, code, day, p.Start)
		if err != nil {
			fmt.Printf("FAIL %s %s: %v\n", p.Start.Format("15:04"), p.Title, err)
			continue
		}
		fmt.Printf("OK   %s %s -> %s %s\n", p.Start.Format("15:04"), p.Title, title, url)
	}
	fmt.Printf("channel %s: %d finished programmes today\n", code, ended)
}
