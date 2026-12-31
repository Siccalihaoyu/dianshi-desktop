package main

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// wallArtFS carries the photographic wallpapers shipped inside the binary, so a
// wallpaper skin works in the portable build with no extra files and no network.
//
//go:embed assets/wall-neon.jpg assets/wall-velvet.jpg assets/wall-frost.jpg assets/wall-gold.jpg
var wallArtFS embed.FS

var (
	wallDecodeOnce sync.Once
	wallDecoded    = map[string]ui.ImageSource{}
)

// wallArt returns the decoded picture for one wallpaper skin, decoding the pack
// once on first use. A decode failure simply leaves the skin on its gradient.
func wallArt(key string) ui.ImageSource {
	if key == "" {
		return nil
	}
	wallDecodeOnce.Do(func() {
		for _, name := range []string{"neon", "velvet", "frost", "gold"} {
			data, err := wallArtFS.ReadFile("assets/wall-" + name + ".jpg")
			if err != nil {
				continue
			}
			img, err := ui.DecodeImage(data)
			if err != nil || img == nil {
				continue
			}
			wallDecoded[name] = img
		}
	})
	return wallDecoded[key]
}
