package main

import (
	"bytes"
	"image"
	"image/color"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The lyric screen borrows its colour from the record sleeve. One fetch per
// cover, decoded once, then reused for every frame and every later visit; the
// screen falls back to its neutral dark while the colour is still on its way.

var (
	musicTintMu    sync.Mutex
	musicTintCache = map[string]color.RGBA{}
	musicTintBusy  = map[string]bool{}
)

func (a *app) musicCoverTint(raw string) (color.RGBA, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return color.RGBA{}, false
	}
	musicTintMu.Lock()
	tint, ok := musicTintCache[raw]
	busy := musicTintBusy[raw]
	if !ok && !busy {
		musicTintBusy[raw] = true
		go loadMusicTint(raw)
	}
	musicTintMu.Unlock()
	return tint, ok
}

func loadMusicTint(raw string) {
	defer func() {
		musicTintMu.Lock()
		delete(musicTintBusy, raw)
		musicTintMu.Unlock()
	}()
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://music.163.com/")
	client := proxiedClient(6 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	body, err := readLimited(resp)
	if err != nil || len(body) == 0 {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return
	}
	tint := extractPosterDominantRGB(img)
	musicTintMu.Lock()
	musicTintCache[raw] = tint
	musicTintMu.Unlock()
}
