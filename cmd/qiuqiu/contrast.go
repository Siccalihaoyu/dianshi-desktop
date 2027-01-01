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
	contrastText  = 5.0 // body text and anything that carries meaning
	contrastBody  = 4.8 // secondary text: readable, still one step below the body
	contrastLarge = 3.6 // faint captions, icons, big display numbers
	contrastMark  = 3.0 // accent marks and controls (WCAG non-text minimum)
)

// srgbTable is srgbLinear for every one of the 256 channel values a ui.Color
// can hold. The guard measures thousands of colours per palette and every one
// of them went through math.Pow, which is the single hottest thing qiuqiu did
// per frame; the sRGB curve only has 256 inputs.
var srgbTable = func() (t [256]float64) {
	for v := 0; v < 256; v++ {
		s := float64(v) / 255
		if s <= 0.04045 {
			t[v] = s / 12.92
			continue
		}
		t[v] = math.Pow((s+0.055)/1.055, 2.4)
	}
	return t
}()

func srgbLinear(v uint8) float64 {
	return srgbTable[v]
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
	return readableVia(c, nil, bgs, want)
}

// readableVia is readable, but it first tries to reach the floor by moving the
// colour toward `via` — normally the palette's body text colour, which always
// sits on the far side of the background. Keeping the nudge on that axis means
// a skin's tinted grey brightens into its own blue-grey rather than turning
// neutral white, so contrast improves without the skin losing its character.
func readableVia(c ui.Color, via *ui.Color, bgs []ui.Color, want float64) ui.Color {
	if worstOn(c, bgs) >= want {
		return c
	}
	best, bestR := c, worstOn(c, bgs)
	targets := make([]ui.Color, 0, 3)
	if via != nil {
		targets = append(targets, *via)
	}
	targets = append(targets, ui.RGB(255, 255, 255), ui.RGB(0, 0, 0))
	for i := 1; i <= 24; i++ {
		t := float32(i) / 24
		for _, target := range targets {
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

// distinctFrom keeps a secondary token visually below the body colour. A guard
// that only chases contrast will happily push muted grey up to the body white,
// which is how "readable" turns into a screen of one flat colour. The token is
// walked toward the background side as far as the contrast floor allows, so the
// hierarchy comes back without ever dropping under the floor.
func distinctFrom(tok, body ui.Color, bgs []ui.Color, want float64) ui.Color {
	const separation = 1.3
	bg := bgs[0]
	sep := func(c ui.Color) float64 {
		return contrastRatio(relLuminance(seenOver(c, bg)), relLuminance(seenOver(body, bg)))
	}
	if sep(tok) >= separation {
		return tok
	}
	dir := ui.RGB(0, 0, 0)
	if relLuminance(seenOver(body, bg)) < 0.35 {
		dir = ui.RGB(255, 255, 255)
	}
	best := tok
	for i := 1; i <= 30; i++ {
		cand := mixRGB(tok, dir, float32(i)/30)
		if worstOn(cand, bgs) < want {
			break
		}
		best = cand
		if sep(cand) >= separation {
			return cand
		}
	}
	return best
}

// shield renders a panel fill deep (or light) enough that ink clears want on it
// over every wallpaper stop; with no stops it is measured on its own, which is
// the case for the opaque pane. Only the channel distance grows, so the fill
// keeps its hue and its translucency.
func shield(tok, ink ui.Color, stops []ui.Color, want float64, away ui.Color) ui.Color {
	return shieldUpTo(tok, ink, stops, want, away, 1)
}

// shieldUpTo is shield with a ceiling on how far the fill may travel toward the
// away colour, so a panel can be deepened without ever turning into a hole.
func shieldUpTo(tok, ink ui.Color, stops []ui.Color, want float64, away ui.Color, maxT float32) ui.Color {
	bgs := stops
	if len(bgs) == 0 {
		bgs = []ui.Color{tok}
	}
	fits := func(c ui.Color) bool {
		for _, bg := range bgs {
			if contrastOn(ink, c.Over(bg)) < want {
				return false
			}
		}
		return true
	}
	if fits(tok) {
		return tok
	}
	steps := 25
	for i := 1; i <= steps; i++ {
		t := float32(i) / float32(steps) * maxT
		cand := mixRGB(tok, away, t)
		if fits(cand) {
			return cand
		}
	}
	return mixRGB(tok, away, maxT)
}

// surfaceSet is every opaque colour a text token can physically land on for the
// palette as it is actually painted: the wallpaper stops, each glass panel and
// translucent control composited over every stop and over the solid pane, and
// the solid panes themselves. Guarding against a narrower list is exactly how a
// token ends up readable in the test but washed out on screen.
func surfaceSet(p *appPalette) []ui.Color {
	out := make([]ui.Color, 0, 16+12*len(p.backdrop.Stops))
	out = append(out, p.paneBg, p.cardPlaceholder, p.paneMat.Tint.Over(p.paneBg),
		p.surface.Over(p.paneBg), p.surfaceCardHover.Over(p.paneBg),
		p.surfaceMat.Tint.Over(p.paneBg), p.dialogMat.Tint.Over(p.paneBg),
		p.controlBg.Over(p.paneBg), p.surfaceSubtle.Over(p.paneBg))
	for _, st := range p.backdrop.Stops {
		c := st.Color
		out = append(out, c,
			p.surface.Over(c), p.surfaceCardHover.Over(c), p.surfaceInner.Over(c),
			p.sidebarBg.Over(c), p.controlBg.Over(c), p.surfaceSubtle.Over(c),
			p.surfaceMat.Tint.Over(c), p.surfaceHoverMat.Tint.Over(c),
			p.searchMat.Tint.Over(c), p.paneMat.Tint.Over(c))
	}
	return out
}

// withPillFills extends a surface set with the translucent accent / gold pill
// fills laid over each of those surfaces, because pill text sits on top of them.
func withPillFills(p *appPalette, bgs []ui.Color) []ui.Color {
	out := make([]ui.Color, 0, len(bgs)*3)
	for _, bg := range bgs {
		out = append(out, p.accentPillBg.Over(bg), p.chipSelectedBg.Over(bg), p.goldSoft.Over(bg))
	}
	return out
}

// guardSkinContrast runs at the end of applySkin: it normalises the wallpaper
// so headings drawn straight on the backdrop stay readable, then re-derives
// the text, accent and status tokens so none of them sinks into its surface.
func guardSkinContrast(p *appPalette, light bool) {
	// 1. Wallpaper stops must stay on the far side of the text colours: a dark
	//    skin keeps its wallpaper dark, a light skin keeps it light. Body text and
	//    the secondary grey are both checked here, because a saturated gradient
	//    that is bright enough to swallow the greys is exactly how "font and
	//    background look the same" happens on the vivid skins.
	if len(p.backdrop.Stops) > 0 {
		away := ui.RGB(0, 0, 0)
		if light {
			away = ui.RGB(255, 255, 255)
		}
		inks := []struct {
			c    ui.Color
			want float64
		}{{p.text, contrastText}, {p.textMuted, contrastBody}}
		for i := range p.backdrop.Stops {
			st := p.backdrop.Stops[i].Color
			for _, ink := range inks {
				if contrastOn(ink.c, st) >= ink.want {
					continue
				}
				for t := float32(0.05); t <= 1.0; t += 0.05 {
					cand := mixRGB(st, away, t)
					st = cand
					if contrastOn(ink.c, cand) >= ink.want {
						break
					}
				}
			}
			p.backdrop.Stops[i].Color = st
		}
	}

	// 2. Panels, not text, take the hit where the wallpaper is bright or busy.
	//    A vivid skin (ocean, grassland) puts a saturated gradient behind glass
	//    chrome, and white text over glass over a bright stop is exactly the
	//    "font and background are the same colour" case. Deepening the chrome
	//    keeps the type crisp and lets each skin keep its authored greys.
	away := ui.Color{R: 0, G: 0, B: 0, A: 255}
	if light {
		away = ui.Color{R: 255, G: 255, B: 255, A: 255}
	}
	stops := make([]ui.Color, 0, len(p.backdrop.Stops))
	for _, st := range p.backdrop.Stops {
		stops = append(stops, st.Color)
	}
	wantText := contrastText
	p.paneBg = shield(p.paneBg, p.text, nil, wantText, away)
	p.cardPlaceholder = shield(p.cardPlaceholder, p.text, stops, wantText, away)
	p.surface = shield(p.surface, p.text, stops, wantText, away)
	p.surfaceCardHover = shield(p.surfaceCardHover, p.text, stops, wantText, away)
	p.surfaceSubtle = shield(p.surfaceSubtle, p.text, stops, wantText, away)
	p.surfaceInner = shield(p.surfaceInner, p.text, stops, wantText, away)
	p.surfaceHover = shield(p.surfaceHover, p.text, stops, wantText, away)
	p.surfaceSelected = shield(p.surfaceSelected, p.text, stops, wantText, away)
	p.sidebarBg = shield(p.sidebarBg, p.text, stops, wantText, away)
	p.controlBg = shield(p.controlBg, p.text, stops, wantText, away)
	p.controlHover = shield(p.controlHover, p.text, stops, wantText, away)
	p.surfaceMat.Tint = shield(p.surfaceMat.Tint, p.text, stops, wantText, away)
	p.surfaceHoverMat.Tint = shield(p.surfaceHoverMat.Tint, p.text, stops, wantText, away)
	p.searchMat.Tint = shield(p.searchMat.Tint, p.text, stops, wantText, away)
	p.paneMat.Tint = shield(p.paneMat.Tint, p.text, stops, wantText, away)

	// The authored secondary grey has to survive too. A glass panel that is much
	// lighter than the wallpaper (Steam's steel cards on a near-black page) eats
	// the greys even when the body white is fine, so those panels are deepened
	// as well, capped so the card never collapses into a black hole.
	p.surface = shieldUpTo(p.surface, p.textMuted, stops, contrastBody, away, 0.6)
	p.surfaceCardHover = shieldUpTo(p.surfaceCardHover, p.textMuted, stops, contrastBody, away, 0.6)
	p.sidebarBg = shieldUpTo(p.sidebarBg, p.textMuted, stops, contrastBody, away, 0.6)
	p.cardPlaceholder = shieldUpTo(p.cardPlaceholder, p.textMuted, stops, contrastBody, away, 0.6)
	p.surfaceMat.Tint = shieldUpTo(p.surfaceMat.Tint, p.textMuted, stops, contrastBody, away, 0.6)
	p.surfaceHoverMat.Tint = shieldUpTo(p.surfaceHoverMat.Tint, p.textMuted, stops, contrastBody, away, 0.6)
	p.searchMat.Tint = shieldUpTo(p.searchMat.Tint, p.textMuted, stops, contrastBody, away, 0.6)

	// 3. Every surface a text token can land on, then the pills it can land on.
	bgs := surfaceSet(p)
	// Panels accent marks sit on (not the transient hover fills).
	marks := []ui.Color{p.paneBg, p.surface.Over(p.paneBg), p.surfaceMat.Tint.Over(p.paneBg)}
	for _, st := range p.backdrop.Stops {
		marks = append(marks, st.Color, p.surface.Over(st.Color), p.surfaceMat.Tint.Over(st.Color))
	}
	// Cards only (a star badge sits on a card, never straight on the wallpaper).
	cards := append([]ui.Color(nil), marks...)

	// 3. Accent and the ink that sits on it.
	p.accent, p.accentText = accentPair(p.accent, p.accentText, []ui.Color{ui.RGB(0, 0, 0)}, marks)
	p.accentHover = readable(p.accent.Mix(p.text, 0.18), marks, contrastMark)
	p.accentSoft = p.accent.Alpha(0.16)
	p.accentBorder = p.accent.Alpha(0.48)
	p.accentPillBg = p.accent.Alpha(0.13)
	p.accentPillBorder = p.accent.Alpha(0.26)
	p.accentBar = p.accent
	p.borderControl = p.border.Mix(p.accent, 0.35)
	p.chipSelectedBg = p.accent.Alpha(0.16)
	p.goldSoft = p.gold.Alpha(0.14)

	pills := withPillFills(p, bgs)
	p.accentLightText = readableVia(p.accent.Mix(p.text, 0.55), &p.text, pills, contrastText)
	p.chipSelectedText = readableVia(p.accent.Mix(p.text, 0.55), &p.text, pills, contrastText)

	// 4. Body, caption, star and status text. Body and caption tokens sit on the
	//    painted surfaces themselves, never on an accent pill, so they are held
	//    to the surfaces only: guarding them against pill fills too would drag
	//    every grey up to white and flatten the type hierarchy.
	p.text = readable(p.text, bgs, contrastText)
	p.textMuted = readableVia(p.textMuted, &p.text, bgs, contrastBody)
	p.textFaint = readableVia(p.textFaint, &p.text, bgs, contrastLarge)
	p.gold = readableVia(p.gold, &p.text, append(append([]ui.Color(nil), cards...), p.goldSoft.Over(cards[0])), contrastText)
	p.warning = readableVia(p.warning, &p.text, bgs, contrastBody)
	p.successText = readableVia(p.successText, &p.text, bgs, contrastBody)
	p.success = readableVia(p.success, &p.text, bgs, contrastLarge)
	p.dangerLightText = readableVia(p.dangerLightText, &p.text, bgs, contrastBody)
	p.danger, p.dangerText = accentPair(p.danger, p.dangerText, bgs, marks)

	// 5. Text must stay text: never let the guard drag a secondary token all
	//    the way up to the body colour, or the hierarchy collapses into white.
	p.textMuted = distinctFrom(p.textMuted, p.text, bgs, contrastBody)
	p.textFaint = distinctFrom(p.textFaint, p.text, bgs, contrastLarge)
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
