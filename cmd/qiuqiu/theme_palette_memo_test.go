package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Every card in a page asks for the palette, and building one runs the whole
// contrast guard. It must come out of the memo after the first call, or a page
// of a hundred cards spends a hundred milliseconds re-deriving colours that only
// change when the skin or a preference does.
func TestPaletteIsMemoised(t *testing.T) {
	paletteForPrefs(ui.Preferences{}) // fill the memo for the default skin
	before := paletteBuilds.Load()
	for i := 0; i < 100; i++ {
		paletteForPrefs(ui.Preferences{})
	}
	if got := paletteBuilds.Load() - before; got != 0 {
		t.Fatalf("paletteForPrefs built %d palettes over 100 calls, want 0", got)
	}
}

// The key has to carry everything a palette's colours depend on, so the two
// accessibility switches and the preview flag each have to produce their own.
func TestPaletteKeyCoversPreferences(t *testing.T) {
	base := paletteForPrefs(ui.Preferences{})
	high := paletteForPrefs(ui.Preferences{HighContrast: true})
	if base.border == high.border && base.textFaint == high.textFaint {
		t.Fatal("high contrast returned the default palette")
	}
	opaque := paletteForPrefs(ui.Preferences{ReduceTransparency: true})
	if opaque.surface == base.surface {
		t.Fatal("reduce transparency returned the default palette")
	}
	if again := paletteForPrefs(ui.Preferences{}); again.surface != base.surface {
		t.Fatal("the default palette changed after other preferences were built")
	}
}

// A skin's palette must still be per-skin, and its preview must not hand the
// wallpaper photograph to a 176px tile.
func TestPaletteMemoKeepsSkinsApart(t *testing.T) {
	if len(appSkins) < 2 {
		t.Skip("no skin catalogue")
	}
	a, b := paletteForSkin(&appSkins[1]), paletteForSkin(&appSkins[2])
	if a.skinID == b.skinID {
		t.Fatalf("two skins shared one palette: %q", a.skinID)
	}
	if a.wallArt != nil {
		t.Fatal("a tile preview decoded the full-size wallpaper")
	}
	seen := paletteForSkin(&appSkins[1])
	if seen.skinID != a.skinID || seen.surface != a.surface {
		t.Fatal("a skin's memoised palette changed between calls")
	}
}
