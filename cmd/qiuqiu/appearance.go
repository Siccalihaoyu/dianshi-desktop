package main

import (
	"github.com/egoist/mygo/ui"
)

var navIconAppearance = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12 3.5a8.5 8.5 0 0 1 0 17c-1.6 0-2.4-.9-2.4-2 0-.7.3-1.2.7-1.7.4-.5.6-.9.6-1.4 0-.8-.7-1.4-1.6-1.4H7.8A4.3 4.3 0 0 1 3.5 9.7C3.5 6.2 7.3 3.5 12 3.5z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/><circle cx="8.2" cy="9.4" r="1.15" fill="currentColor"/><circle cx="12" cy="7.4" r="1.15" fill="currentColor"/><circle cx="15.8" cy="9.2" r="1.15" fill="currentColor"/></svg>`))

// setSkin applies one appearance from 外观中心, remembers it, and says so in the
// status line so a click never feels ambiguous.
func (a *app) setSkin(id string) {
	a.skin = id
	setActiveSkin(id)
	if s := skinByID(id); s != nil {
		a.status = "已应用外观：" + s.Name
	} else {
		a.status = "已回到 电视 · 极光"
	}
	_ = a.savePreferences()
}

func minF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// appearanceView is the 外观中心: every skin from the pack, one tap to wear it.
// The previews are painted from the skin's own tokens, so what you see is what
// the whole app becomes.
func (a *app) appearanceView(c *ui.Context) {
	p := paletteFor(c)
	stageW, _ := c.Size()
	cols := int((stageW - 60 - 40) / 190)
	if cols < 2 {
		cols = 2
	}
	if cols > 4 {
		cols = 4
	}
	ui.Column(c.Key("appearance-page")).Fill().Gap(16).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "APPEARANCE").FontSize(artMicro).Bold().LetterSpacing(2.6).
				TextColor(p.accentLightText).SingleLine()
			ui.Text(c, "外观").FontSize(artH1).Bold().LetterSpacing(-0.8).
				TextShadow(0, 8, 22, ui.RGBA(0, 0, 0, 0.30)).SingleLine()
			ui.Text(c, "外观中心的皮肤都在这里：布局与操作一行不动，只换配色、圆角与背景。").
				FontSize(artBody).TextColor(p.textMuted).SingleLine()
		})
		ui.Scroll(c.Key("appearance-scroll")).Fill().Gap(14).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			for start := 0; start < len(appSkins); start += cols {
				end := start + cols
				if end > len(appSkins) {
					end = len(appSkins)
				}
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Start).Children(func() {
					for i := start; i < end; i++ {
						a.appearanceTile(c, p, &appSkins[i])
					}
				})
			}
		})
	})
}

// paletteForSkin builds the palette one skin produces, contrast guard included,
// so a preview shows exactly the colours the app will use when that skin is worn.
func paletteForSkin(s *skinSpec) appPalette {
	old := activeSkin
	activeSkin = s
	defer func() { activeSkin = old }()
	return paletteForPrefs(ui.Preferences{})
}

// appearanceTile is one skin card: a live preview strip, the name, and the mood.
func (a *app) appearanceTile(c *ui.Context, p appPalette, s *skinSpec) {
	selected := a.skin == s.ID
	sp := paletteForSkin(s)
	tile := ui.Column(c.Key("skin-tile-" + s.ID)).Width(176).Shrink(0).Gap(9).Padding(9).Radius(14).
		Cursor(ui.CursorPointer).Label("应用外观 " + s.Name).Tooltip(s.Tag)

	bg := p.surface
	border := p.border
	if selected {
		bg = p.surfaceSelected
		border = p.accentBorder
	} else if tile.Hovered() {
		bg = p.surfaceHover
		border = p.borderControl
	}
	tile.Background(tile.AnimateColor("skin-tile-bg", bg, animColor)).
		Border(1, tile.AnimateColor("skin-tile-bd", border, animColor))
	applyPressPose(tile)

	tile.Children(func() {
		preview := ui.Box(c).FillWidth().Height(94).Radius(10).Clip().
			LinearGradient(sp.backdrop).PassThrough()
		preview.Children(func() {
			// Two accent dots and a sample card, so the palette reads at a glance.
			ui.Box(c).Absolute().Left(12).Top(12).Size(9, 9).Radius(9).Background(sp.accent).PassThrough()
			ui.Box(c).Absolute().Left(27).Top(12).Size(9, 9).Radius(9).Background(sp.gold).PassThrough()
			ui.Box(c).Absolute().Left(12).Bottom(12).Width(60).Height(28).
				Radius(minF(s.Radius*0.5, 9)).Background(sp.surface).Border(1, sp.border).PassThrough()
			ui.Box(c).Absolute().Left(82).Bottom(20).Width(46).Height(9).
				Radius(4).Background(sp.text.Alpha(0.55)).PassThrough()
			ui.Box(c).Absolute().Left(82).Bottom(33).Width(30).Height(7).
				Radius(4).Background(sp.textMuted.Alpha(0.55)).PassThrough()
			if selected {
				ui.Text(c, "使用中").FontSize(10).Bold().TextColor(p.accentLightText).
					Absolute().Top(8).Right(8).Padding(1, 7).Radius(999).Shrink(0).
					Background(p.accentSoft).Border(1, p.accentPillBorder).PassThrough()
			}
		})
		ui.Text(c, s.Name).FontSize(12.5).Bold().TextColor(p.text).SingleLine().Width(158)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.Tag).FontSize(11).TextColor(p.textFaint).SingleLine().Grow(1)
		})
	})
	if tile.Clicked() {
		a.setSkin(s.ID)
	}
}
