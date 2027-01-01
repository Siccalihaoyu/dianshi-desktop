package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo/ui"
)

// A playlist that advertises replay gives the live page two things: a badge on
// each such channel card, and a 「可回看」 group that lists only those channels.
// A playlist without the metadata must show neither, so the page never offers a
// replay button that cannot play.
func liveCatchupApp(t *testing.T, playlist string) *app {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, playlist)
	}))
	t.Cleanup(srv.Close)
	a := &app{}
	a.live.url = "https://example.com/previous-list.m3u"
	t.Cleanup(a.close)
	a.loadConfig(srv.URL)
	return a
}

const catchupPlaylist = "#EXTM3U\n" +
	"#EXTINF:-1 group-title=\"央视频道\" catchup=\"append\" catchup-source=\"?start=${(b)|yyyyMMddHHmmss}&end=${(e)|yyyyMMddHHmmss}\" catchup-days=\"7\",CCTV-1 综合\nhttps://example.com/cctv1.m3u8\n" +
	"#EXTINF:-1 group-title=\"央视频道\" catchup=\"shift\",CCTV-2 财经\nhttps://example.com/cctv2.m3u8\n" +
	"#EXTINF:-1 group-title=\"卫视频道\",湖南卫视\nhttps://example.com/hunan.m3u8\n"

func TestLiveCatchupGroupAndBadge(t *testing.T) {
	a := liveCatchupApp(t, catchupPlaylist)
	tt := ui.NewTester(a.view, 1400, 900)

	if !tt.HasText("可回看") {
		t.Fatalf("no catchup group on a playlist with replay metadata: %v", tt.Texts())
	}
	if !tt.HasText("回看 7 天") {
		t.Fatalf("the 7-day channel carried no badge: %v", tt.Texts())
	}
	if got := a.live.catchupCount(time.Now()); got != 2 {
		t.Fatalf("catchupCount = %d, want 2", got)
	}

	if err := tt.Click("可回看"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("CCTV-1 综合") || !tt.HasText("CCTV-2 财经") {
		t.Fatalf("the catchup group hid a replayable channel: %v", tt.Texts())
	}
	if tt.HasText("湖南卫视") {
		t.Fatalf("the catchup group listed a channel without replay: %v", tt.Texts())
	}
}

func TestLiveWithoutCatchupShowsNoReplayEntry(t *testing.T) {
	a := liveCatchupApp(t, "#EXTM3U\n#EXTINF:-1 group-title=\"卫视频道\",湖南卫视\nhttps://example.com/hunan.m3u8\n")
	tt := ui.NewTester(a.view, 1400, 900)

	if tt.HasText("可回看") || tt.HasText("回看 7 天") {
		t.Fatalf("a playlist without replay metadata still offered replay: %v", tt.Texts())
	}
	if got := a.live.catchupCount(time.Now()); got != 0 {
		t.Fatalf("catchupCount = %d, want 0", got)
	}
}

// The group is virtual: it must not survive into the channel list when a source
// change leaves nothing to list there.
func TestLiveCatchupGroupResetsWhenSourceLosesReplay(t *testing.T) {
	a := liveCatchupApp(t, catchupPlaylist)
	tt := ui.NewTester(a.view, 1400, 900)
	if err := tt.Click("可回看"); err != nil {
		t.Fatal(err)
	}
	if a.live.group != liveGroupCatchup {
		t.Fatalf("group = %q, want the catchup group", a.live.group)
	}

	a.live.channels = []iptv.Channel{{Name: "湖南卫视", Group: "卫视频道",
		Streams: []iptv.Stream{{URL: "https://example.com/hunan.m3u8"}}}}
	tt.Frame()
	if a.live.group == liveGroupCatchup {
		t.Fatal("the catchup group stayed selected with no replayable channels")
	}
	if strings.Contains(strings.Join(tt.Texts(), "|"), "回看 7 天") {
		t.Fatal("a badge survived a source without replay metadata")
	}
}
