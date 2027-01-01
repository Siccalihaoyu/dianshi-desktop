package main

import (
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// appPalette holds qiuqiu's cinema dark colors and materials, honoring desktop
// accessibility preferences (ReduceTransparency, HighContrast).
type appPalette struct {
	reduceTransparency bool
	highContrast       bool

	// skinID and radius carry the chosen appearance: empty skinID means the
	// app's own 暗金 look, and radius overrides every card corner when a skin
	// with its own corner language is applied.
	skinID string
	radius float32
	paneBg ui.Color

	backdrop         ui.LinearGradient
	// wallArt is the skin's photographic wallpaper, nil for gradient skins.
	// wallVeil is the scrim laid over the photo and wallShade the vertical
	// darkening toward the bottom, so a picture never eats the text.
	wallArt   ui.ImageSource
	wallVeil  ui.Color
	wallShade ui.LinearGradient
	sidebarBg        ui.Color
	sidebarBorder    ui.Color
	surface          ui.Color
	surfaceCardHover ui.Color
	surfaceInner     ui.Color
	controlBg        ui.Color
	controlHover     ui.Color
	surfaceSubtle    ui.Color
	surfaceHover     ui.Color
	surfaceSelected  ui.Color
	cardPlaceholder  ui.Color
	border           ui.Color
	borderControl    ui.Color
	divider          ui.Color

	text      ui.Color
	textMuted ui.Color
	textFaint ui.Color

	accent           ui.Color
	accentHover      ui.Color
	accentText       ui.Color
	accentSoft       ui.Color
	accentBorder     ui.Color
	accentPillBg     ui.Color
	accentPillBorder ui.Color
	accentBar        ui.Color
	accentLightText  ui.Color
	gold             ui.Color
	goldSoft         ui.Color
	goldBorder       ui.Color
	danger           ui.Color
	dangerSoft       ui.Color
	dangerBorder     ui.Color
	dangerText       ui.Color
	dangerLightText  ui.Color
	success          ui.Color
	successText      ui.Color
	warning          ui.Color
	chipSelectedBg   ui.Color
	chipSelectedText ui.Color
	dialogScrim      ui.Color

	surfaceMat      glass.Glass
	surfaceHoverMat glass.Glass
	searchMat       glass.Glass
	paneMat         glass.Glass
	controlMat      glass.Glass
	primaryMat      glass.Glass
	dialogMat       glass.Glass
}

var (
	// Aurora 2026: the house look is an electric iris accent on a violet-black
	// canvas, with a mint second light for the glow that used to be gold.
	brandAccentDark = ui.RGBA(124, 92, 255, 0.98)
	brandAccentAlt  = ui.RGB(84, 240, 205)

	darkBackdrop = ui.LinearGradient{Angle: 168, Stops: []ui.GradientStop{
		{Color: ui.Hex("#05060b"), At: 0},
		{Color: ui.Hex("#0a0913"), At: 0.34},
		{Color: ui.Hex("#100b1c"), At: 0.62},
		{Color: ui.Hex("#08070f"), At: 1},
	}}

	// auroraGlow is the accent-to-mint sweep used on primary surfaces: the
	// signature gradient of the reset, always at a low alpha so it reads as
	// light rather than paint.
	auroraGlow = ui.LinearGradient{Angle: 118, Stops: []ui.GradientStop{
		{Color: ui.RGBA(124, 92, 255, 0.92), At: 0},
		{Color: ui.RGBA(150, 104, 255, 0.90), At: 0.52},
		{Color: ui.RGBA(84, 240, 205, 0.92), At: 1},
	}}
)

var (
	// appScrollbar is qiuqiu's slim translucent scrollbar paired with scrollGutter
	// right padding so thumbs never cover cards, buttons, or right-aligned metadata.
	appScrollbar = ui.ScrollbarStyle{
		TrackWidth: 10,
		ThumbWidth: 5,
		Radius:     3,
		MinLength:  28,
		Thumb:      ui.RGBA(255, 255, 255, 0.22),
		Hover:      ui.RGBA(255, 255, 255, 0.42),
		Active:     ui.RGBA(255, 255, 255, 0.62),
	}
)

// scrollbarStyle tints the slim scrollbar with the palette's text colour, so a
// light skin gets a dark thumb instead of a white one that would vanish on a
// white panel. The dark default keeps the original white thumb.
func scrollbarStyle(p appPalette) ui.ScrollbarStyle {
	s := appScrollbar
	if p.skinID != "" || p.highContrast {
		s.Thumb = p.text.Alpha(0.24)
		s.Hover = p.text.Alpha(0.46)
		s.Active = p.text.Alpha(0.66)
	}
	return s
}

const scrollGutter float32 = 14

const (
	dialogTitleFontSize = 24
	listSummaryFontSize = 12.5
)

// appDarkTheme returns qiuqiu's base theme: dark cinema by default, light when a
// light skin (蓝天白云, 复古 XP) is in force, always following desktop
// accessibility preferences and taking the skin's accent as its own.
func appDarkTheme(c *ui.Context) *ui.Theme {
	th := ui.DarkTheme()
	accent := brandAccentDark
	if activeSkin != nil {
		if activeSkin.Light {
			th = ui.LightTheme()
			th.Inverse = ui.Hex("#f4f6fb")
			th.InverseText = ui.RGB(24, 28, 40)
		}
		accent = activeSkin.Accent
	}
	if th.Inverse.A == 0 {
		th.Inverse = ui.RGB(24, 28, 40)
		th.InverseText = ui.Hex("#f4f6fb")
	}
	if c != nil {
		th = th.WithPreferences(c.Preferences())
	}
	return th.WithAccent(accent)
}

func paletteFor(c *ui.Context) appPalette {
	return paletteForPrefs(c.Preferences())
}

// paletteKey is everything a palette's colours depend on: the skin worn, the two
// accessibility switches, and whether it is being built for a preview tile.
type paletteKey struct {
	skin          string
	reduce, highc bool
	preview       bool
}

// paletteMemo holds palettes already built for a key, so the contrast guard runs
// once per skin instead of once per card per frame.
var paletteMemo = struct {
	sync.Mutex
	entries map[paletteKey]appPalette
}{entries: map[paletteKey]appPalette{}}

// paletteForPrefs builds the palette for one set of accessibility preferences
// and the active skin. Kept separate from *ui.Context so tests can audit every
// skin's contrast without a live window.
//
// The result is memoised: paletteFor is called by every card, and building a
// palette runs guardSkinContrast, which measures each token against every
// wallpaper stop, glass tint and pill fill. That was ~1 ms a call, so a page of
// a hundred cards spent ~100 ms of build time per frame re-deriving colours that
// only change when the skin or a preference does.
func paletteForPrefs(prefs ui.Preferences) appPalette {
	key := paletteKey{reduce: prefs.ReduceTransparency, highc: prefs.HighContrast, preview: previewPalette}
	if activeSkin != nil {
		key.skin = activeSkin.ID
	}
	paletteMemo.Lock()
	if p, ok := paletteMemo.entries[key]; ok {
		paletteMemo.Unlock()
		return p
	}
	paletteMemo.Unlock()

	p := buildPalette(prefs)

	paletteMemo.Lock()
	paletteMemo.entries[key] = p
	paletteMemo.Unlock()
	return p
}

// paletteBuilds counts how many palettes were actually derived, so a test can
// prove paletteFor reuses the memo instead of rebuilding one per call.
var paletteBuilds atomic.Int64

// buildPalette is paletteForPrefs without the memo: it lays the tokens down and
// runs the contrast guard over the finished set.
func buildPalette(prefs ui.Preferences) appPalette {
	paletteBuilds.Add(1)
	p := appPalette{
		reduceTransparency: prefs.ReduceTransparency,
		highContrast:       prefs.HighContrast,
		backdrop:           darkBackdrop,
		sidebarBg:          ui.RGBA(11, 10, 18, 0.46),
		sidebarBorder:      ui.RGBA(255, 255, 255, 0.085),
		surface:            ui.RGBA(17, 16, 26, 0.56),
		surfaceCardHover:   ui.RGBA(27, 24, 40, 0.70),
		surfaceInner:       ui.RGBA(255, 255, 255, 0.055),
		controlBg:          ui.RGBA(255, 255, 255, 0.075),
		controlHover:       ui.RGBA(255, 255, 255, 0.14),
		surfaceSubtle:      ui.RGBA(255, 255, 255, 0.045),
		surfaceHover:       ui.RGBA(255, 255, 255, 0.09),
		surfaceSelected:    ui.RGBA(255, 255, 255, 0.12),
		cardPlaceholder:    ui.RGBA(15, 14, 24, 0.62),
		border:             ui.RGBA(255, 255, 255, 0.085),
		borderControl:      ui.RGBA(255, 255, 255, 0.14),
		divider:            ui.RGBA(255, 255, 255, 0.07),
		text:               ui.Hex("#f7f6fc"),
		textMuted:          ui.RGBA(211, 208, 228, 0.80),
		textFaint:          ui.RGBA(160, 158, 182, 0.62),
		accent:             brandAccentDark,
		accentHover:        ui.RGB(154, 128, 255),
		accentText:         ui.RGB(10, 7, 22),
		accentSoft:         ui.RGBA(124, 92, 255, 0.18),
		accentBorder:       ui.RGBA(124, 92, 255, 0.52),
		accentPillBg:       ui.RGBA(124, 92, 255, 0.14),
		accentPillBorder:   ui.RGBA(124, 92, 255, 0.30),
		accentBar:          ui.RGB(142, 116, 255),
		accentLightText:    ui.RGB(203, 188, 255),
		gold:               ui.RGB(252, 206, 98),
		goldSoft:           ui.RGBA(252, 206, 98, 0.14),
		goldBorder:         ui.RGBA(252, 206, 98, 0.42),
		danger:             ui.RGBA(232, 69, 69, 0.92),
		dangerSoft:         ui.RGBA(239, 68, 68, 0.15),
		dangerBorder:       ui.RGBA(248, 113, 113, 0.45),
		dangerText:         ui.RGB(255, 255, 255),
		dangerLightText:    ui.RGB(254, 202, 202),
		success:            ui.Hex("#3fb96a"),
		successText:        ui.RGB(114, 218, 148),
		warning:            ui.RGB(245, 180, 102),
		chipSelectedBg:     ui.RGBA(124, 92, 255, 0.18),
		chipSelectedText:   ui.RGB(206, 192, 255),
		dialogScrim:        ui.RGBA(3, 3, 7, 0.74),
		surfaceMat:         glass.Glass{Style: glass.Clear, Tint: ui.RGBA(16, 15, 25, 0.60)},
		surfaceHoverMat:    glass.Glass{Style: glass.Clear, Tint: ui.RGBA(28, 25, 41, 0.68)},
		searchMat:          glass.Glass{Style: glass.Clear, Tint: ui.RGBA(16, 15, 25, 0.66)},
		paneMat:            glass.Glass{Style: glass.Clear, Tint: ui.RGBA(15, 14, 24, 0.88)},
		controlMat:         glass.Glass{Style: glass.Clear, Interactive: true},
		primaryMat:         glass.Glass{Tint: ui.RGBA(124, 92, 255, 0.94), Interactive: true},
		dialogMat:          glass.Glass{Style: glass.Clear, Tint: ui.RGBA(14, 13, 23, 0.92)},
	}
	if prefs.ReduceTransparency {
		p.sidebarBg = ui.Hex("#0d0c15")
		p.sidebarBorder = ui.RGBA(255, 255, 255, 0.10)
		p.surface = ui.Hex("#131220")
		p.surfaceCardHover = ui.Hex("#1a1829")
		p.surfaceInner = ui.Hex("#1a1829")
		p.controlBg = ui.Hex("#211f31")
		p.controlHover = ui.Hex("#2b2840")
		p.surfaceSubtle = ui.Hex("#1a1829")
		p.surfaceHover = ui.Hex("#272437")
		p.surfaceSelected = ui.Hex("#302c45")
		p.cardPlaceholder = ui.Hex("#181622")
		p.dialogScrim = ui.RGBA(2, 2, 5, 0.84)
	}
	if prefs.HighContrast {
		p.sidebarBorder = ui.RGBA(255, 255, 255, 0.28)
		p.border = ui.RGBA(255, 255, 255, 0.28)
		p.borderControl = ui.RGBA(255, 255, 255, 0.34)
		p.divider = ui.RGBA(255, 255, 255, 0.20)
		p.textMuted = ui.RGBA(245, 245, 247, 0.90)
		p.textFaint = ui.RGBA(224, 228, 240, 0.76)
	}
	// A skin from 外观中心 repaints the same palette, so every view that already
	// reads it changes together and no layout has to know skins exist.
	applySkin(&p, activeSkin)
	return p
}

// primaryGradient is the fill of the main call to action: the app's aurora
// violet-to-mint sweep, or the active skin's own two accents so a skin never
// inherits the house gradient.
func primaryGradient(p appPalette) ui.LinearGradient {
	if p.skinID == "" {
		return auroraGlow
	}
	return ui.LinearGradient{Angle: 118, Stops: []ui.GradientStop{
		{Color: p.accent, At: 0},
		{Color: p.gold, At: 1},
	}}
}

// applySurface styles a major card container with the player's dark-tinted
// clear glass material, crisp hairline border, and soft elevation shadow.
func applySurface(el ui.Element, p appPalette, radius float32) ui.Element {
	if p.radius > 0 {
		radius = p.radius
	}
	if p.reduceTransparency || p.skinID != "" {
		return el.Radius(radius).Background(p.surface).Border(1, p.border).
			Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.30))
	}
	return el.Radius(radius).Material(p.surfaceMat).Border(1, p.border).
		Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.28))
}

// applyInteractiveSurface styles a hoverable card container (favorites, history,
// live channels) using the same dark-tinted glass without clobbering Material
// with a flat Background call, smoothly tinting border & background in Oklab.
func applyInteractiveSurface(el ui.Element, p appPalette, radius float32, hovered bool) ui.Element {
	if p.radius > 0 {
		radius = p.radius
	}
	borderTarget := p.border
	if hovered {
		borderTarget = p.borderControl
	}
	border := el.AnimateColor("surf-bd", borderTarget, animColor)
	if p.reduceTransparency || p.skinID != "" {
		bgTarget := p.surface
		if hovered {
			bgTarget = p.surfaceCardHover
		}
		return el.Radius(radius).Background(el.AnimateColor("surf-bg", bgTarget, animColor)).Border(1, border).
			Shadow(0, 8, 22, 0, ui.RGBA(0, 0, 0, 0.30))
	}
	mat := p.surfaceMat
	shadow := ui.RGBA(0, 0, 0, 0.28)
	if hovered {
		mat = p.surfaceHoverMat
		shadow = ui.RGBA(0, 0, 0, 0.36)
	}
	return el.Radius(radius).Material(mat).Border(1, border).Shadow(0, 8, 22, 0, shadow)
}

// applyInnerSurface styles a nested tile or sub-card inside a primary surface card.
func applyInnerSurface(el ui.Element, p appPalette, radius float32) ui.Element {
	if p.radius > 0 {
		radius = p.radius * 0.75
	}
	return el.Radius(radius).Background(p.surfaceInner).Border(1, p.border)
}

// applyPane styles an elevated floating pane (welcome card, dialogs, toasts)
// with the player panel's deeper dark-tinted glass, border, and shadow.
func applyPane(el ui.Element, p appPalette, mat glass.Glass) ui.Element {
	if p.skinID != "" {
		// A skin paints flat panes: its own wallpaper already carries the mood,
		// and glass tone drifts toward the window's dark backdrop in light skins.
		return el.Background(p.paneBg).Border(1, p.borderControl).
			Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.20))
	}
	if p.reduceTransparency {
		return el.Background(ui.Hex("#151824")).Border(1, p.borderControl).
			Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.48))
	}
	return el.Material(mat).Border(1, p.borderControl).Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.48))
}

// Navigation icons for compact icon-rail sidebar (<820px width).
var (
	navIconHome            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 10.5L12 4l8 6.5V19a1.5 1.5 0 0 1-1.5 1.5h-4.5v-5.5h-4v5.5H5.5A1.5 1.5 0 0 1 4 19z" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round"/></svg>`))
	navIconLive            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3" y="6" width="18" height="12" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M9.5 10l5 2-5 2z" fill="currentColor"/><path d="M8 21h8" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>`))
	navIconHistory         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M12 7.5v5l3.2 2" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	navIconRadio           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3" y="8" width="18" height="12" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.9"/><circle cx="8.5" cy="14" r="2.6" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M14 12.4h4M14 15.6h4" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M7 8L17.5 4" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>`))
	navIconMusic           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M9.5 17.5V6.2l9-1.7v11" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round"/><ellipse cx="7" cy="17.8" rx="2.6" ry="2.2" fill="none" stroke="currentColor" stroke-width="1.9"/><ellipse cx="16" cy="15.8" rx="2.6" ry="2.2" fill="none" stroke="currentColor" stroke-width="1.9"/></svg>`))
	navIconFavorites       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M6.5 4.5h11A1.5 1.5 0 0 1 19 6v14l-7-4.5L5 20V6a1.5 1.5 0 0 1 1.5-1.5z" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round"/></svg>`))
	navIconFavoritesFilled = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M6.5 4.5h11A1.5 1.5 0 0 1 19 6v14l-7-4.5L5 20V6a1.5 1.5 0 0 1 1.5-1.5z" fill="currentColor" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/></svg>`))
	navIconSources         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><ellipse cx="12" cy="6.5" rx="7.5" ry="3" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M4.5 6.5v5.5c0 1.65 3.36 3 7.5 3s7.5-1.35 7.5-3V6.5" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M4.5 12v5.5c0 1.65 3.36 3 7.5 3s7.5-1.35 7.5-3V12" fill="none" stroke="currentColor" stroke-width="1.9"/></svg>`))
	navIconFile            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3.5 7.5A1.5 1.5 0 0 1 5 6h4.2l1.8 2H19a1.5 1.5 0 0 1 1.5 1.5v8A1.5 1.5 0 0 1 19 19H5a1.5 1.5 0 0 1-1.5-1.5z" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round"/></svg>`))
	navIconLink            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M10 14a4 4 0 0 1 0-5.66l2.34-2.34a4 4 0 1 1 5.66 5.66l-1.5 1.5" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M14 10a4 4 0 0 1 0 5.66l-2.34 2.34a4 4 0 1 1-5.66-5.66l1.5-1.5" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>`))
	navIconRefresh         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M19.8 4.6v4.6h-4.6" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	navIconUpdate          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12 4v11m0 0l-4-4m4 4l4-4M5 19h14" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	navIconSidebarCollapse = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3.5" y="4.5" width="17" height="15" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M9.5 4.5v15" stroke="currentColor" stroke-width="1.8"/><path d="M15.5 9.5L13 12l2.5 2.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	navIconSidebarExpand   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3.5" y="4.5" width="17" height="15" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M9.5 4.5v15" stroke="currentColor" stroke-width="1.8"/><path d="M13 9.5L15.5 12 13 14.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
)

func tabIcon(kind routeKind) *ui.SVG {
	switch kind {
	case routeLive:
		return navIconLive
	case routeRadio:
		return navIconRadio
	case routeMusic:
		return navIconMusic
	case routeHistory:
		return navIconHistory
	case routeFavorites:
		return navIconFavorites
	case routeSources:
		return navIconSources
	case routeAppearance:
		return navIconAppearance
	default:
		return navIconHome
	}
}
