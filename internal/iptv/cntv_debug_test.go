package iptv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

// TestCNTVDebugSlot explains one slot: guide match, column ids, and the video
// times the column actually lists.
func TestCNTVDebugSlot(t *testing.T) {
	if os.Getenv("QIUQIU_CNTV_LIVE") == "" {
		t.Skip("set QIUQIU_CNTV_LIVE=1 to hit the CCTV web APIs")
	}
	code := "cctv13"
	hhmm := os.Getenv("QIUQIU_CNTV_SLOT")
	if hhmm == "" {
		hhmm = "10:00"
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 15 * time.Second}
	guide, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		t.Fatalf("guide: %v", err)
	}
	var match *CNTVProgram
	for i := range guide {
		if guide[i].Start.Format("15:04") == hhmm {
			match = &guide[i]
			break
		}
	}
	if match == nil {
		t.Fatalf("no %s slot", hhmm)
	}
	fmt.Printf("slot %s %q column=%s back=%s\n", match.Start.Format("15:04"), match.Title, match.ColumnURL, match.ColumnVideos)
	for _, raw := range []string{match.ColumnURL, match.ColumnVideos} {
		if raw == "" {
			continue
		}
		id, err := cntvColumnID(ctx, client, raw)
		fmt.Printf("  columnID(%s) = %q err=%v\n", raw, id, err)
		if err != nil || id == "" {
			continue
		}
		u := fmt.Sprintf(cntvColumnURL, id, 60, 1)
		body, err := cntvGet(ctx, client, u)
		if err != nil {
			fmt.Printf("  list err=%v\n", err)
			continue
		}
		var parsed struct {
			Data struct {
				List []cntvVideo `json:"list"`
			} `json:"data"`
		}
		_ = json.Unmarshal(body, &parsed)
		fmt.Printf("  %d videos\n", len(parsed.Data.List))
		for i, v := range parsed.Data.List {
			if i >= 8 {
				break
			}
			fmt.Printf("    %s %s\n", v.Time, v.Title)
		}
	}
}
