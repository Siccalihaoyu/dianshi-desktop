package main

import (
	"fmt"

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

// appearanceGroup is one type row in 外观中心: a heading, a count and the skins
// that belong to it. Types are read off the skin tokens themselves, so adding a
// skin never needs a second registry to keep in sync.
type appearanceGroup struct {
	Title string
	Note  string
	Items []*skinSpec
}

func appearanceGroups() []appearanceGroup {
	photo := appearanceGroup{Title: "图片壁纸", Note: "真实照片作底，玻璃面板浮在其上"}
	dark := appearanceGroup{Title: "深色", Note: "影院底色，长时间看不累"}
	light := appearanceGroup{Title: "浅色日光", Note: "白天或亮环境下更清透"}
	for i := range appSkins {
		s := &appSkins[i]
		switch {
		case s.Art != "":
			photo.Items = append(photo.Items, s)
		case s.Light:
			light.Items = append(light.Items, s)
		default:
			dark.Items = append(dark.Items, s)
		}
	}
	return []appearanceGroup{photo, dark, light}
}

// appearanceView is the 外观中心: every skin from the pack, grouped by type, one
// tap to wear it. The previews are painted from the skin's own tokens — and its
// own wallpaper when it has one — so what you see is what the app becomes.
func (a *app) appearanceView(c *ui.Context) {
	p := paletteFor(c)
	winW, _ := c.Size()
	sideW, _ := a.sidebarLayout(winW)
	contentWidth := max(0, winW-20-sideW-10-16)
	// The wall fills whatever width the window gives it: columns come from the
	// real content width, and the tiles stretch to share it evenly instead of
	// leaving half the page empty on a wide screen.
	const tileGap, tileMin = 14, 176
	cols := int((contentWidth + tileGap) / (tileMin + tileGap))
	if cols < 2 {
		cols = 2
	}
	if cols > 9 {
		cols = 9
	}
	tileW := (contentWidth - float32(tileGap)*float32(cols-1)) / float32(cols)
	if tileW < tileMin {
		tileW = tileMin
	}
	groups := appearanceGroups()
	ui.Column(c.Key("appearance-page")).Fill().Gap(16).Children(func() {
		ui.Scroll(c.Key("appearance-scroll")).Fill().Gap(22).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			for _, g := range groups {
				if len(g.Items) == 0 {
					continue
				}
				g := g
				ui.Column(c.Key("skin-group-"+g.Title)).FillWidth().Gap(10).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.End).Children(func() {
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(3, 16).Radius(2).Background(p.accent).PassThrough()
								ui.Text(c, g.Title).FontSize(15).Bold().TextColor(p.text).SingleLine()
								ui.Text(c, fmt.Sprintf("%d", len(g.Items))).FontSize(11).Bold().
									TextColor(p.accentText).Padding(1, 7).Radius(999).
									Background(p.accent).SingleLine()
							})
							ui.Text(c, g.Note).FontSize(11.5).TextColor(p.textFaint).SingleLine()
						})
					})
					for start := 0; start < len(g.Items); start += cols {
						end := start + cols
						if end > len(g.Items) {
							end = len(g.Items)
						}
						ui.Row(c).FillWidth().Gap(tileGap).AlignItems(ui.Start).Children(func() {
							for i := start; i < end; i++ {
								a.appearanceTile(c, p, g.Items[i], tileW)
							}
						})
					}
				})
			}
		})
	})
}

// previewPalette tells applySkin that a palette is being built for a 176px tile,
// not for the window: the tile paints its own 384×216 cut, so decoding the
// full-size photograph here would be tens of megabytes per card.
var previewPalette bool

// paletteForSkin builds the palette one skin produces, contrast guard included,
// so a preview shows exactly the colours the app will use when that skin is worn.
func paletteForSkin(s *skinSpec) appPalette {
	old := activeSkin
	activeSkin = s
	previewPalette = true
	defer func() {
		previewPalette = false
		activeSkin = old
	}()
	return paletteForPrefs(ui.Preferences{})
}

// appearanceTile is one skin card: a live preview strip, the name, and the mood.
func (a *app) appearanceTile(c *ui.Context, p appPalette, s *skinSpec, tileW float32) {
	selected := a.skin == s.ID
	sp := paletteForSkin(s)
	tile := ui.Column(c.Key("skin-tile-" + s.ID)).Width(tileW).Shrink(0).Gap(9).Padding(9).Radius(14).
		Cursor(ui.CursorPointer).Label("应用外观 " + s.Name).Tooltip(s.Tag)
	// The strip keeps the 16:9 shape of a wallpaper at any tile width.
	previewH := tileW * 9 / 16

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
		preview := ui.Box(c).FillWidth().Height(previewH).Radius(10).Clip().
			LinearGradient(sp.backdrop).PassThrough()
		preview.Children(func() {
			if thumb := wallArtThumb(s.Art); thumb != nil {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Children(func() {
					ui.Image(c, thumb).Fill().Fit(ui.Cover).Cache().PassThrough()
					ui.Box(c).Fill().Background(s.Veil).PassThrough()
				})
			}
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
		ui.Text(c, s.Name).FontSize(12.5).Bold().TextColor(p.text).SingleLine().Width(tileW - 18)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, s.Tag).FontSize(11).TextColor(p.textFaint).SingleLine().Grow(1)
		})
	})
	if tile.Clicked() {
		a.setSkin(s.ID)
	}
}
