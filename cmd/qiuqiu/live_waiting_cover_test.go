package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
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

// A slate — the "advertising space for rent" card, a logo bumper, a frozen
// feed — is the same picture a second later; real television is not. That is
// the whole difference between a cover worth showing and one that should be
// swapped for the waiting art.
func TestThumbLooksStaticSeparatesSlatesFromTelevision(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, fill func(x, y int) color.RGBA, offset int) string {
		img := image.NewRGBA(image.Rect(0, 0, 240, 135))
		for y := 0; y < 135; y++ {
			for x := 0; x < 240; x++ {
				img.Set(x, y, fill(x+offset, y))
			}
		}
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		return path
	}

	slate := func(x, y int) color.RGBA {
		if (x/24+y/18)%2 == 0 {
			return color.RGBA{18, 60, 210, 255}
		}
		return color.RGBA{236, 236, 236, 255}
	}
	// Colour bars with a moving band: the kind of change a live frame carries.
	bands := func(x, y int) color.RGBA {
		if x%40 < 8 {
			return color.RGBA{255, 255, 255, 255}
		}
		return color.RGBA{uint8(20 + (x*3)%200), uint8(30 + (y*2)%180), 90, 255}
	}

	slotA := write("slot-a.png", slate, 0)
	slotB := write("slot-b.png", slate, 0)
	if !thumbLooksStatic(slotA, slotB) {
		t.Fatal("an identical pair of ad-slate frames was taken for television")
	}

	liveA := write("live-a.png", bands, 0)
	liveB := write("live-b.png", bands, 13)
	if thumbLooksStatic(liveA, liveB) {
		t.Fatal("two different live frames were taken for a static slate")
	}
}
