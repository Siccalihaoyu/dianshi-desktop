package main

import (
	"fmt"
	"os"
	"testing"
)

// TestMusicBoardLive hits the vendor once to prove the curated chart shelf
// resolves end to end. Gated so the normal test run stays offline.
func TestMusicBoardLive(t *testing.T) {
	if os.Getenv("QIUQIU_MUSIC_LIVE") == "" {
		t.Skip("set QIUQIU_MUSIC_LIVE=1 to hit the vendor")
	}
	rec, charts, err := musicBoard()
	if err != nil {
		t.Fatalf("musicBoard: %v", err)
	}
	fmt.Printf("推荐歌单 %d\n", len(rec))
	for _, g := range musicChartGroups {
		rows := musicChartsInGroup(charts, g.Key)
		fmt.Printf("%s %d\n", g.Label, len(rows))
		for _, pl := range rows {
			fmt.Printf("   %s %s %s %.0f\n", pl.ID, pl.Name, pl.Update, float64(pl.PlayCount))
		}
	}
	if len(charts) < 20 {
		t.Fatalf("expected a full chart shelf, got %d", len(charts))
	}
}
