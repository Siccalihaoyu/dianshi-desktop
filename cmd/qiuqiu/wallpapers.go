package main

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// wallArtFS carries the photographic wallpapers shipped inside the binary, so a
// wallpaper skin works in the portable build with no extra files and no network.
//
//go:embed assets/wall-*.jpg
var wallArtFS embed.FS

// wallThumbFS carries the 384×216 cut of every wallpaper. 外观中心 paints every
// card's preview at once; decoding twelve full-size photographs to fill 176×94
// strips would cost tens of megabytes for nothing.
//
//go:embed assets/thumbs/wall-*.jpg
var wallThumbFS embed.FS

// loadBackdropFS carries the still that sits under the loading screen: a darker
// room with the set switched off, its screen still holding a little signal.
//
//go:embed assets/load-backdrop.jpg
var loadBackdropFS embed.FS

var (
	wallMu           sync.Mutex
	wallDecoded      = map[string]ui.ImageSource{}
	thumbDecoded     = map[string]ui.ImageSource{}
	backdropOnce     sync.Once
	backdropDecoded  ui.ImageSource
)

// loadWall decodes one picture on first request and remembers the miss, so a
// skin whose file never shipped costs one failed lookup, not a retry per frame.
// Only the picture actually in use is ever decoded at full size.
func loadWall(fsys embed.FS, dir, key string, cache map[string]ui.ImageSource) ui.ImageSource {
	if key == "" {
		return nil
	}
	wallMu.Lock()
	defer wallMu.Unlock()
	if img, ok := cache[key]; ok {
		return img
	}
	data, err := fsys.ReadFile(dir + key + ".jpg")
	if err != nil {
		cache[key] = nil
		return nil
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		img = nil
	}
	cache[key] = img
	return img
}

// wallArt returns the full-bleed photograph for one wallpaper skin.
func wallArt(key string) ui.ImageSource {
	return loadWall(wallArtFS, "assets/wall-", key, wallDecoded)
}

// wallArtThumb returns the small cut of the same photograph for tile previews.
func wallArtThumb(key string) ui.ImageSource {
	return loadWall(wallThumbFS, "assets/thumbs/wall-", key, thumbDecoded)
}

// loadBackdrop returns the loading screen's still, decoded once on first use.
func loadBackdrop() ui.ImageSource {
	backdropOnce.Do(func() {
		data, err := loadBackdropFS.ReadFile("assets/load-backdrop.jpg")
		if err != nil {
			return
		}
		img, err := ui.DecodeImage(data)
		if err != nil {
			return
		}
		backdropDecoded = img
	})
	return backdropDecoded
}
