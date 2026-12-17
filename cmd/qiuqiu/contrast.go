package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Skins repaint the whole app from a handful of tokens, but the derived text
// colours were authored for the dark gold look only: on a light skin a pale
// "danger" pink, a 62%-alpha muted grey or a golden star turns into text that
// is almost the same colour as the panel behind it. The helpers here derive
// every text token again so that it always clears a readable contrast against
// the surfaces it can land on (WCAG 2.x contrast ratio).

const (
	contrastText  = 4.6 // body text and anything that carries meaning
	contrastLarge = 3.1 // faint captions, icons, big display numbers
	contrastMark  = 3.0 // accent marks and controls (WCAG non-text minimum)
)

func srgbLinear(v uint8) float64 {
	s := float64(v) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// relLuminance is the WCAG relative luminance of a colour's RGB channels.
func relLuminance(c ui.Color) float64 {
	return 0.2126*srgbLinear(c.R) + 0.7152*srgbLinear(c.G) + 0.0722*srgbLinear(c.B)
}

// contrastRatio is the WCAG contrast between two luminance values.
func contrastRatio(la, lb float64) float64 {
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// seenOver is what the eye actually sees when c is painted over an opaque bg.
func seenOver(c, bg ui.Color) ui.Color {
	out := c.Over(bg)
	out.A = 255
	return out
}

// contrastOn is the contrast of c drawn over an opaque bg.
func contrastOn(c, bg ui.Color) float64 {
	return contrastRatio(relLuminance(seenOver(c, bg)), relLuminance(bg))
}

// worstOn is the lowest contrast c reaches across every candidate background.
func worstOn(c ui.Color, bgs []ui.Color) float64 {
	w := math.MaxFloat64
	for _, bg := range bgs {
		if r := contrastOn(c, bg); r < w {
			w = r
		}
	}
	return w
}

// inkOverWorst is the lowest contrast ink keeps on fill when the translucent
// fill sits over any of the under backgrounds.
func inkOverWorst(ink, fill ui.Color, under []ui.Color) float64 {
	w := math.MaxFloat64
	for _, u := range under {
		if r := contrastOn(ink, fill.Over(u)); r < w {
			w = r
		}
	}
	return w
}

// mixRGB mixes the RGB channels of c toward o by t while keeping c's alpha.
func mixRGB(c, o ui.Color, t float32) ui.Color {
	m := func(a, b uint8) uint8 { return uint8(float32(a)*(1-t) + float32(b)*t + 0.5) }
	return ui.Color{R: m(c.R, o.R), G: m(c.G, o.G), B: m(c.B, o.B), A: c.A}
}

// readable nudges c toward white or black (whichever raises contrast more)
// just far enough that it clears want on every background. If no nudge can
// reach want it returns the closest attempt instead of an unreadable colour.
func readable(c ui.Color, bgs []ui.Color, want float64) ui.Color {
	if worstOn(c, bgs) >= want {
		return c
	}
	best, bestR := c, worstOn(c, bgs)
	for i := 1; i <= 20; i++ {
		t := float32(i) / 20
		for _, target := range []ui.Color{ui.RGB(255, 255, 255), ui.RGB(0, 0, 0)} {
			cand := mixRGB(c, target, t)
			if r := worstOn(cand, bgs); r >= want {
				return cand
			} else if r > bestR {
				best, bestR = cand, r
			}
		}
	}
	return best
}

// accentPair returns a fill and the ink that sits on it. It keeps the skin's
// designed colours whenever they are readable; otherwise it first nudges the
// fill up to 40% toward black or white, then falls back to swapping the ink
// for pure black or white, and only as a last resort keeps pushing the fill.
// The fill must also stay visible (contrastMark) against every bg.
func accentPair(fill, ink ui.Color, under, bgs []ui.Color) (ui.Color, ui.Color) {
	black, white := ui.RGB(0, 0, 0), ui.RGB(255, 255, 255)
	fits := func(f, k ui.Color) bool {
		return inkOverWorst(k, f, under) >= contrastText && worstOn(f, bgs) >= contrastMark
	}
	// Candidates in order of distance from the authored fill.
	cands := []ui.Color{fill}
	for i := 1; i <= 8; i++ {
		cands = append(cands, mixRGB(fill, black, float32(i)/20), mixRGB(fill, white, float32(i)/20))
	}
	for _, c := range cands {
		if fits(c, ink) {
			return c, ink
		}
	}
	for _, c := range cands {
		for _, k := range []ui.Color{black, white} {
			if fits(c, k) {
				return c, k
			}
		}
	}
	// Nothing clears both floors: prefer readable ink, then visibility.
	bestF, bestK, bestScore := fill, ink, -1.0
	for _, c := range cands {
		for _, k := range []ui.Color{ink, black, white} {
			score := math.Min(inkOverWorst(k, c, under)/contrastText, worstOn(c, bgs)/contrastMark)
			if score > bestScore {
				bestF, bestK, bestScore = c, k, score
			}
		}
	}
	return bestF, bestK
}

// guardSkinContrast runs at the end of applySkin: it normalises the wallpaper
// so headings drawn straight on the backdrop stay readable, then re-derives
// the text, accent and status tokens so none of them sinks into its panel.
func guardSkinContrast(p *appPalette, light bool) {
	// 1. Wallpaper stops must stay on the far side of the text colour: a dark
	//    skin keeps its wallpaper dark, a light skin keeps it light.
	if len(p.backdrop.Stops) > 0 {
		away := ui.RGB(0, 0, 0)
		if light {
			away = ui.RGB(255, 255, 255)
		}
		for i := range p.backdrop.Stops {
			st := p.backdrop.Stops[i].Color
			if contrastOn(p.text, st) >= contrastText {
				continue
			}
			for t := float32(0.05); t <= 1.0; t += 0.05 {
				cand := mixRGB(st, away, t)
				if contrastOn(p.text, cand) >= contrastText {
					st = cand
					break
				}
				st = cand
			}
			p.backdrop.Stops[i].Color = st
		}
	}

	// 2. Every surface a text token can land on: the wallpaper (all stops),
	//    each translucent panel composited over it, and the opaque panes.
	bgs := make([]ui.Color, 0, 8+4*len(p.backdrop.Stops))
	bgs = append(bgs, p.paneBg, p.cardPlaceholder)
	for _, st := range p.backdrop.Stops {
		c := st.Color
		bgs = append(bgs, c, p.surface.Over(c), p.surfaceCardHover.Over(c),
			p.sidebarBg.Over(c), p.surfaceInner.Over(c))
	}
	bgs = append(bgs, p.surface.Over(p.paneBg), p.surfaceCardHover.Over(p.paneBg))
	// Panels accent marks sit on (not the transient hover fills).
	marks := []ui.Color{p.paneBg, p.surface.Over(p.paneBg)}
	for _, st := range p.backdrop.Stops {
		marks = append(marks, st.Color, p.surface.Over(st.Color))
	}
	// Cards only (a star badge sits on a card, never straight on the wallpaper).
	cards := []ui.Color{p.paneBg, p.surface.Over(p.paneBg)}
	for _, st := range p.backdrop.Stops {
		cards = append(cards, p.surface.Over(st.Color))
	}

	// 3. Accent and the ink that sits on it.
	p.accent, p.accentText = accentPair(p.accent, p.accentText, []ui.Color{ui.RGB(0, 0, 0)}, marks)
	p.accentHover = readable(p.accent.Mix(p.text, 0.18), marks, contrastMark)
	p.accentSoft = p.accent.Alpha(0.16)
	p.accentBorder = p.accent.Alpha(0.48)
	p.accentPillBg = p.accent.Alpha(0.13)
	p.accentPillBorder = p.accent.Alpha(0.26)
	p.accentBar = p.accent
	p.accentLightText = readable(p.accent.Mix(p.text, 0.55), bgs, contrastText)
	p.borderControl = p.border.Mix(p.accent, 0.35)
	p.chipSelectedBg = p.accent.Alpha(0.16)
	p.chipSelectedText = readable(p.accent.Mix(p.text, 0.55), append(bgs, p.chipSelectedBg.Over(p.paneBg)), contrastText)

	// 4. Body, caption, star and status text.
	p.text = readable(p.text, bgs, contrastText)
	p.textMuted = readable(p.textMuted, bgs, contrastText)
	p.textFaint = readable(p.textFaint, bgs, contrastLarge)
	p.gold = readable(p.gold, cards, contrastText)
	p.warning = readable(p.warning, bgs, contrastText)
	p.successText = readable(p.successText, bgs, contrastText)
	p.success = readable(p.success, bgs, contrastLarge)
	p.dangerLightText = readable(p.dangerLightText, bgs, contrastText)
	p.danger, p.dangerText = accentPair(p.danger, p.dangerText, bgs, marks)
}

// stagePalette is the always-dark palette for screens that paint their own dark
// backdrop whatever skin is active (the music lyric stage, the player HUD, the
// danmaku sheet). A light skin's near-black text would vanish on those, so all
// tokens come from the dark base theme instead.
func stagePalette() appPalette {
	old := activeSkin
	activeSkin = nil
	defer func() { activeSkin = old }()
	return paletteForPrefs(ui.Preferences{})
}
