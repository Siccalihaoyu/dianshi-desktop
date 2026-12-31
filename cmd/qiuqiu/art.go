package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// The art layer: one typographic ramp, one hairline grid, one way of saying
// "this is a section". Everything a viewer could read as "styled by hand
// per page" comes from here instead.
const (
	artDisplay = 52 // billboard head line
	artH1      = 30 // page titles
	artSection = 19 // section headings
	artBody    = 13.5
	artMeta    = 11.5
	artMicro   = 10
)

// hairline draws the faint top rule that separates editorial blocks without
// boxing them in. alpha is deliberately low: the grid should be felt, not seen.
func hairline(c *ui.Context, alpha float32) {
	ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, alpha)).PassThrough()
}

// sectionTitle is the house section head: a bold line at 19px, an optional
// tabular count pill, and nothing else. Callers append their own trailing
// actions after it.
func sectionTitle(c *ui.Context, title string, count int, unit string) {
	p := paletteFor(c)
	ui.Text(c, title).FontSize(artSection).Bold().LetterSpacing(-0.2).SingleLine().Shrink(0)
	if count > 0 {
		label := fmt.Sprintf("%d", count)
		if unit != "" {
			label = fmt.Sprintf("%d %s", count, unit)
		}
		ui.Text(c, label).FontSize(artMicro+0.5).Bold().FontFeatures("tnum").
			Padding(2, 8).Radius(999).Background(p.surfaceSubtle).
			Border(1, p.border).TextColor(p.textFaint).SingleLine().Shrink(0)
	}
}

// statPill is the small capitalised fact chip used under hero titles and in
// page headers: dark glass, hairline edge, tabular numerals.
func statPill(c *ui.Context, label string, accent bool) ui.Element {
	p := paletteFor(c)
	bg, bd, fg := ui.RGBA(255, 255, 255, 0.06), ui.RGBA(255, 255, 255, 0.12), p.textMuted
	if accent {
		bg, bd, fg = p.accentPillBg, p.accentPillBorder, p.accentLightText
	}
	pill := ui.Row(c).Padding(3, 9).Radius(999).Gap(5).AlignItems(ui.Center).
		Background(bg).Border(1, bd).Shrink(0)
	pill.Children(func() {
		ui.Text(c, label).FontSize(artMeta).Bold().LetterSpacing(0.2).TextColor(fg).SingleLine().PassThrough()
	})
	return pill
}

// emptyStateArt replaces the bare "title + hint" screen with a composed card:
// a soft aurora medallion, a headline, a quiet explanation and one way out.
func emptyStateArt(c *ui.Context, title, hint, action string, onAction func()) {
	p := paletteFor(c)
	ui.Column(c).FillWidth().Grow(1).Center().Gap(14).Padding(40, 24, 40, 24).Children(func() {
		medal := ui.Box(c).Size(76, 76).Radius(26).Center().
			LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
				{Color: p.accent.Alpha(0.26), At: 0},
				{Color: p.accent.Alpha(0.10), At: 0.55},
				{Color: p.gold.Alpha(0.14), At: 1},
			}}).
			Border(1, p.accentPillBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.10)).
			Shadow(0, 18, 40, 0, p.accent.Alpha(0.18))
		medal.Children(func() {
			ui.Image(c, librarySearchIcon).Size(28, 28).Fit(ui.Contain).Opacity(0.85).PassThrough()
		})
		ui.Column(c).Center().Gap(6).MaxWidth(380).Children(func() {
			ui.Text(c, title).FontSize(21).Bold().LetterSpacing(-0.2).Center().SingleLine()
			if hint != "" {
				ui.Text(c, hint).FontSize(artBody).TextColor(p.textMuted).Center().Wrap()
			}
		})
		if action != "" && onAction != nil && primaryButton(c, action).Clicked() {
			onAction()
		}
	})
}

// artProgress is the house progress rail: a quiet glass track, a violet-to-gold
// fill and a bright leading cap, so "how far in" reads at a glance instead of
// as a hairline.
func artProgress(c *ui.Context, key string, value float64) ui.Element {
	p := paletteFor(c)
	v := float32(max(0.0, min(value, 1.0)))
	el := ui.Box(c.Key(key)).FillWidth().Height(4).PassThrough()
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		radius := r.H / 2
		pt.Fill(r, ui.RGBA(255, 255, 255, 0.11), radius)
		if v <= 0 {
			return
		}
		w := max(r.H, r.W*v)
		fill := ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}
		pt.Shadow(fill, radius, 0, 0, 12, 0, p.accent.Alpha(0.40))
		pt.FillGradient(fill, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: p.accent, At: 0},
			{Color: p.accentLightText, At: 0.75},
			{Color: p.gold.Alpha(0.90), At: 1},
		}}, radius)
	})
	return el
}

// rankNumeral is the editorial index used by chart rows: two figures, tabular,
// the leader in accent, the rest in faint ink.
func rankNumeral(c *ui.Context, n int, lead bool) {
	p := paletteFor(c)
	fg := p.textFaint
	if lead {
		fg = p.accentLightText
	}
	ui.Text(c, fmt.Sprintf("%02d", n)).FontSize(16).Bold().LetterSpacing(0.6).
		FontFeatures("tnum").TextColor(fg).SingleLine().Shrink(0).PassThrough()
}
