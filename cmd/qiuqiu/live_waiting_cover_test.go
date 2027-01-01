package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo/ui"
)

// A station whose feed gives no picture — dead line, or an ad slate between
// programmes — must show the waiting art on its card instead of a logo tile,
// and the mark has to survive a restart so the wall never flickers back.
func TestLiveWaitingCoverForPicturelessChannel(t *testing.T) {
	a := liveCatchupApp(t, "#EXTM3U\n"+
		"#EXTINF:-1 group-title=\"卫视频道\",湖南卫视\nhttps://example.com/hunan.m3u8\n"+
		"#EXTINF:-1 group-title=\"卫视频道\",浙江卫视\nhttps://example.com/zhejiang.m3u8\n")
	a.thumbs.dir = t.TempDir()

	blank := a.live.channels[0]
	if a.channelThumbBlank(blank) {
		t.Fatal("a channel nobody measured started out blank")
	}
	a.markChannelBlank(blank)

	tt := ui.NewTester(a.view, 1400, 900)
	if !tt.HasText("等待信号") {
		t.Fatalf("pictureless channel kept its logo tile: %v", tt.Texts())
	}

	// The second channel is untouched and must keep its own tile.
	a.live.channels = a.live.channels[1:]
	tt = ui.NewTester(a.view, 1400, 900)
	if tt.HasText("等待信号") {
		t.Fatalf("the waiting art leaked onto a channel with no blank mark: %v", tt.Texts())
	}
}

func TestLiveBlankMarkPersistsAndClears(t *testing.T) {
	dir := t.TempDir()
	key := thumbDigest("https://example.com/dead.m3u8")

	a := &app{}
	a.thumbs.dir = dir
	a.markThumbBlank(key)

	raw, err := os.ReadFile(filepath.Join(dir, channelThumbBlanks))
	if err != nil {
		t.Fatalf("blank index not written: %v", err)
	}
	saved := map[string]bool{}
	if err := json.Unmarshal(raw, &saved); err != nil || !saved[key] {
		t.Fatalf("blank index = %s (err %v), want %s", raw, err, key)
	}

	// A restart reads the mark back from disk.
	fresh := &app{}
	fresh.thumbs.dir = dir
	fresh.thumbs.mu.Lock()
	fresh.ensureThumbIndexLocked()
	restored := fresh.thumbs.blank[key]
	fresh.thumbs.mu.Unlock()
	if !restored {
		t.Fatal("the blank mark did not survive a restart")
	}

	// A real frame arriving later lifts the mark.
	fresh.clearThumbBlank(key)
	fresh.thumbs.mu.Lock()
	stillBlank := fresh.thumbs.blank[key]
	fresh.thumbs.mu.Unlock()
	if stillBlank {
		t.Fatal("a captured frame did not clear the blank mark")
	}
}

// The blank flag belongs to the feed, not to the card: a channel that already
// has a still frame must never be swapped for the waiting art.
func TestLiveBlankIgnoresCapturedChannel(t *testing.T) {
	dir := t.TempDir()
	ch := iptv.Channel{Name: "CCTV-1 综合", Streams: []iptv.Stream{{URL: "https://example.com/cctv1.m3u8"}}}
	key := thumbDigest("https://example.com/cctv1.m3u8")

	a := &app{}
	a.thumbs.dir = dir
	a.markThumbBlank(key)

	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	a.thumbs.done[key] = true
	a.thumbs.mu.Unlock()

	if a.channelThumbBlank(ch) {
		t.Fatal("a channel with a captured frame reported itself blank")
	}
}
