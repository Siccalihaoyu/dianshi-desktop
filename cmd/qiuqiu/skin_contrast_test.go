package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSkinContrastAudit checks every skin's palette against the WCAG contrast
// floor: body text 4.5, faint captions / icons / accent marks 3.0. Translucent
// tokens are composited over every wallpaper stop and over the panes they can
// land on, so a token must stay readable wherever it appears.
func TestSkinContrastAudit(t *testing.T) {
	type sample struct {
		name string
		fg   func(p appPalette) ui.Color
		bgs  func(p appPalette, stops []ui.Color) []ui.Color
		need float64
	}
	wall := func(p appPalette, stops []ui.Color) []ui.Color { return stops }
	card := func(p appPalette, stops []ui.Color) []ui.Color {
		out := make([]ui.Color, 0, len(stops)+1)
		for _, s := range stops {
			out = append(out, p.surface.Over(s))
		}
		return append(out, p.surface.Over(p.paneBg))
	}
	pane := func(p appPalette, stops []ui.Color) []ui.Color {
		return []ui.Color{p.paneBg, p.surface.Over(p.paneBg)}
	}
	fixed := func(c func(p appPalette) ui.Color) func(p appPalette, stops []ui.Color) []ui.Color {
		return func(p appPalette, _ []ui.Color) []ui.Color { return []ui.Color{c(p)} }
	}
	chip := func(p appPalette, _ []ui.Color) []ui.Color {
		return []ui.Color{p.chipSelectedBg.Over(p.surface.Over(p.paneBg))}
	}
	dangerFill := func(p appPalette, stops []ui.Color) []ui.Color {
		out := []ui.Color{p.danger.Over(p.paneBg), p.danger.Over(p.surface.Over(p.paneBg))}
		for _, s := range stops {
			out = append(out, p.danger.Over(p.surface.Over(s)))
		}
		return out
	}
	samples := []sample{
		{"text on wallpaper", func(p appPalette) ui.Color { return p.text }, wall, 4.5},
		{"text on pane", func(p appPalette) ui.Color { return p.text }, pane, 4.5},
		{"text on card", func(p appPalette) ui.Color { return p.text }, card, 4.5},
		{"muted on wallpaper", func(p appPalette) ui.Color { return p.textMuted }, wall, 4.5},
		{"muted on pane", func(p appPalette) ui.Color { return p.textMuted }, pane, 4.5},
		{"muted on card", func(p appPalette) ui.Color { return p.textMuted }, card, 4.5},
		{"faint on wallpaper", func(p appPalette) ui.Color { return p.textFaint }, wall, 3.0},
		{"faint on pane", func(p appPalette) ui.Color { return p.textFaint }, pane, 3.0},
		{"faint on card", func(p appPalette) ui.Color { return p.textFaint }, card, 3.0},
		{"accentText on accent", func(p appPalette) ui.Color { return p.accentText }, fixed(func(p appPalette) ui.Color { return p.accent }), 4.5},
		{"accentLightText on card", func(p appPalette) ui.Color { return p.accentLightText }, card, 4.5},
		{"chipSelectedText on chip", func(p appPalette) ui.Color { return p.chipSelectedText }, chip, 4.5},
		{"gold on card", func(p appPalette) ui.Color { return p.gold }, card, 4.5},
		{"dangerLightText on card", func(p appPalette) ui.Color { return p.dangerLightText }, card, 4.5},
		{"dangerText on danger", func(p appPalette) ui.Color { return p.dangerText }, dangerFill, 4.5},
		{"successText on card", func(p appPalette) ui.Color { return p.successText }, card, 4.5},
		{"successText on pane", func(p appPalette) ui.Color { return p.successText }, pane, 4.5},
		{"warning on card", func(p appPalette) ui.Color { return p.warning }, card, 4.5},
		{"warning on wallpaper", func(p appPalette) ui.Color { return p.warning }, wall, 4.5},
		{"accent on wallpaper", func(p appPalette) ui.Color { return p.accent }, wall, 3.0},
		{"accent on card", func(p appPalette) ui.Color { return p.accent }, card, 3.0},
	}
	bad := 0
	for _, s := range appSkins {
		old := activeSkin
		setActiveSkin(s.ID)
		p := paletteForPrefs(ui.Preferences{})
		activeSkin = old
		name := s.Name
		if name == "" {
			name = "暗金"
		}
		stops := make([]ui.Color, 0, len(p.backdrop.Stops))
		for _, st := range p.backdrop.Stops {
			stops = append(stops, st.Color)
		}
		for _, sm := range samples {
			for _, bg := range sm.bgs(p, stops) {
				if r := contrastOn(sm.fg(p), bg); r < sm.need {
					t.Errorf("[%s] %-26s ratio %.2f < %.1f", name, sm.name, r, sm.need)
					bad++
					break
				}
			}
		}
		fmt.Printf("[%s] audited\n", name)
	}
	if bad > 0 {
		t.Logf("total failing pairs: %d", bad)
	}
}

// TestSkinGuardReport logs the colours each skin ends up with after the guard,
// so a reviewer can see how far (if at all) a skin's authored palette moved.
func TestSkinGuardReport(t *testing.T) {
	hex := func(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x@%.2f", c.R, c.G, c.B, float32(c.A)/255) }
	for _, s := range appSkins {
		p := paletteForSkin(&s)
		name := s.Name
		if name == "" {
			name = "暗金"
		}
		t.Logf("%-14s accent %s->%s ink %s | text %s->%s muted %s->%s | gold %s->%s | wall0 %s->%s",
			name, hex(s.Accent), hex(p.accent), hex(p.accentText),
			hex(s.FG), hex(p.text), hex(s.Muted), hex(p.textMuted),
			hex(s.Accent2), hex(p.gold), hex(s.Wall.Stops[0].Color), hex(p.backdrop.Stops[0].Color))
	}
}
