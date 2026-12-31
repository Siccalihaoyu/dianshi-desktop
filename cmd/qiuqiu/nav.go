package main

import (
	_ "embed"
	"runtime"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// routeKind names a page. The first five are the sidebar's tabs; the others
// are pushed above a tab and left with the back button.
type routeKind int

const (
	routeHome routeKind = iota
	routeLive
	routeRadio
	routeMusic
	routeHistory
	routeFavorites
	routeSources
	routeSearch
	routeDetail
	routeSite
	routeMedia
	routeSMB
	routePrivateSeries
	routeWebDAV
	routeOpenList
	routeAppearance
)

var tabs = []struct {
	kind  routeKind
	label string
}{
	{routeHome, "首页"},
	{routeLive, "直播"},
	{routeRadio, "电台"},
	{routeMusic, "音乐"},
	{routeHistory, "历史"},
	{routeFavorites, "收藏"},
	{routeSources, "片源管理"},
}

const (
	sidebarWidth        = 204
	sidebarCompactWidth = 172
	sidebarRailWidth    = 64
	sidebarCompactAt    = 820
	sidebarRailAt       = 600
)

var librarySearchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="10" cy="10" r="6" fill="none" stroke="currentColor" stroke-width="2"/><path d="M15 15L21 21" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>`))

// full mark: retro set + world + signal, for the splash and share cards
//
//go:embed assets/sidebar-logo.svg
var sidebarLogoSVG []byte

var sidebarLogo = ui.MustParseSVG(sidebarLogoSVG)

// optical size for 22–24px: same idea, cut down to three shapes so it stays crisp
//
//go:embed assets/sidebar-logo-mini.svg
var sidebarLogoMiniSVG []byte

var sidebarLogoMini = ui.MustParseSVG(sidebarLogoMiniSVG)

// the same mark as logo-mark.png, traced to paths: the sidebar draws this so
// 20–30px keeps the exact shape instead of downscaling a bitmap into mush
//
//go:embed assets/logo-mark.svg
var logoMarkSVGBytes []byte

var logoMarkVector = ui.MustParseSVG(logoMarkSVGBytes)



// the shipped mark: the vector above stays as a fallback if the PNG fails to decode
//
//go:embed assets/logo-mark.png
var logoMarkPNG []byte

var logoMarkSrc, logoMarkErr = ui.DecodeImage(logoMarkPNG)

func brandSource() ui.ImageSource {
	if logoMarkErr == nil && logoMarkSrc != nil {
		return logoMarkSrc
	}
	return sidebarLogo
}

func glassButton(c *ui.Context, label string) ui.Element {
	p := paletteFor(c)
	btn := ui.Button(c, label).Radius(999).Padding(8, 16)
	bg := p.controlBg
	border := p.borderControl
	if btn.Hovered() {
		bg = p.controlHover
		border = ui.RGBA(255, 255, 255, 0.22)
	}
	btn.Background(btn.AnimateColor("glass-bg", bg, animColor)).
		Border(1, btn.AnimateColor("glass-bd", border, animColor)).
		TextColor(p.text)
	return applyPressPose(btn)
}

func ghostButton(c *ui.Context, label string) ui.Element {
	p := paletteFor(c)
	btn := ui.Button(c, label).Radius(999).Padding(8, 15)
	bg := p.surfaceSubtle
	border := p.border
	fg := p.textMuted
	if btn.Hovered() {
		bg = p.surfaceHover
		border = p.borderControl
		fg = p.text
	}
	btn.TextColor(animateButtonChrome(btn, "ghost", bg, border, fg))
	return applyPressPose(btn)
}

func primaryButton(c *ui.Context, label string) ui.Element {
	p := paletteFor(c)
	btn := ui.Button(c, label).Radius(999).Padding(9, 20).Bold().TextColor(p.accentText)
	glow := p.accent.Alpha(0.30)
	if btn.Hovered() {
		glow = p.accent.Alpha(0.44)
	}
	btn.LinearGradient(primaryGradient(p)).
		Shadow(0, 8, 22, 0, btn.AnimateColor("primary-glow", glow, animColor))
	return applyPressPose(btn)
}

// route is the page on show; root is the tab it was reached from.
func (a *app) route() routeKind {
	if len(a.nav) == 0 {
		return routeHome
	}
	return a.nav[len(a.nav)-1]
}

func (a *app) root() routeKind {
	if len(a.nav) == 0 {
		return routeHome
	}
	return a.nav[0]
}

func (a *app) inStack(kind routeKind) bool {
	for _, k := range a.nav {
		if k == kind {
			return true
		}
	}
	return false
}

func (a *app) push(kind routeKind) {
	if len(a.nav) == 0 {
		a.nav = []routeKind{routeHome}
	}
	if a.route() != kind {
		if a.route() == routeSources {
			a.cancelJob(jobSourceProfile)
		}
		a.nav = append(a.nav, kind)
		a.navDir = 1
		a.clearArmed()
	}
}

func (a *app) canGoBack() bool {
	return len(a.nav) > 1 || a.route() == routeMedia && len(a.media.stack) > 1 || a.route() == routeSMB && len(a.smb.stack) > 1
}

// goBack moves up one media-library folder, or leaves the current page.
func (a *app) goBack() {
	if a.route() == routeMedia && a.mediaBackTo(len(a.media.stack)-2) {
		return
	}
	if a.route() == routeSMB && a.smbBack() {
		return
	}
	if a.route() == routeWebDAV && a.webDAVBack() {
		return
	}
	if a.route() == routeOpenList && a.openListBack() {
		return
	}
	a.pop()
}

// pop leaves the page on show, stopping the work only that page needed.
func (a *app) pop() {
	if len(a.nav) <= 1 {
		return
	}
	left := a.route()
	a.nav = a.nav[:len(a.nav)-1]
	a.navDir = -1
	a.clearArmed()
	switch left {
	case routeDetail:
		a.clearTitle()
		if !a.inStack(routeSearch) {
			a.stopScan(&a.library.search)
		}
	case routeSearch:
		a.stopScan(&a.library.search)
		a.library.stoppedResults = nil
		a.browser.query = ""
		a.stopPrivateSearch()
		a.cancelJob(jobPlay)
		a.privateSearch = privateSearchUI{}
	case routeSite:
		a.cancelJob(jobSite)
		a.closeSite()
	case routeMedia:
		a.closeMediaBrowse()
	case routeSMB:
		a.closeSMBBrowse()
	case routeWebDAV:
		a.closeWebDAVBrowse()
	case routeOpenList:
		a.closeOpenList()
	case routePrivateSeries:
		a.cancelJob(jobPrivateSeries)
		a.cancelJob(jobPlay)
		a.privateSearch.series = privateSearchResult{}
		a.privateSearch.episodes = nil
		a.privateSearch.seriesErr = ""
	}
	a.clearStatus()
}

func (a *app) switchTab(kind routeKind) {
	if a.route() == routeSources && kind != routeSources {
		a.cancelJob(jobSourceProfile)
	}
	a.cancelJob(jobTitle)
	a.cancelJob(jobPlay)
	for len(a.nav) > 1 {
		a.pop()
	}
	if a.root() == routeMedia && kind != routeMedia {
		a.closeMediaBrowse()
	}
	if a.root() == routeSMB && kind != routeSMB {
		a.closeSMBBrowse()
	}
	a.nav = []routeKind{kind}
	a.navDir = 0
	a.clearArmed()
	a.clearStatus()
	switch kind {
	case routeHome:
		a.loadDiscoveryTab(false)
	case routeLive:
		a.showLive()
	case routeRadio:
		a.showRadio()
	case routeSources:
		if a.library.root == nil && (a.live.url != "" || len(a.live.sources) > 0) {
			a.sourcesTab = 1
		}
	}
}

// toolbarTitle is the heading shown beside the back button in the top
// toolbar. Root sidebar pages (top-level tabs and private media library
// roots, where no back button is shown) omit it because the sidebar
// selection and page layout already identify the section, keeping the
// macOS traffic-light area uncluttered when the sidebar is collapsed.
func (a *app) toolbarTitle() string {
	if !a.canGoBack() {
		return ""
	}
	return a.pageTitle()
}

func (a *app) pageTitle() string {
	switch a.route() {
	case routeSearch:
		return "搜索结果"
	case routePrivateSeries:
		return a.privateSearch.series.title()
	case routeDetail:
		return ""
	case routeSite:
		return a.browser.site.Label()
	case routeMedia:
		if len(a.media.stack) > 0 {
			return a.media.stack[0].Title
		}
		return "媒体库"
	case routeSMB:
		if len(a.smb.stack) > 0 {
			return a.smb.stack[len(a.smb.stack)-1].Title
		}
		return "SMB"
	case routeWebDAV:
		return "WebDAV"
	case routeOpenList:
		return a.openList.server.displayName()
	case routeAppearance:
		return "外观"
	}
	for _, tab := range tabs {
		if tab.kind == a.route() {
			return tab.label
		}
	}
	return ""
}

// dragStripHeight is the height of the title bar band, or 0 in full
// screen, where the window has no title bar and cannot be dragged.
func dragStripHeight(c *ui.Context) float32 {
	bar := c.TitleBar()
	if bar == (ui.TitleBar{}) {
		return 0
	}
	return max(bar.Height, 32)
}

func activeSidebarWidth(windowWidth float32) (width float32, rail bool) {
	switch {
	case windowWidth > 0 && windowWidth < sidebarRailAt:
		return sidebarRailWidth, true
	case windowWidth > 0 && windowWidth < sidebarCompactAt:
		return sidebarCompactWidth, false
	default:
		return sidebarWidth, false
	}
}

// sidebarLayout is the sidebar's effective width: a manual collapse wins
// at any window size, and narrow windows still force the icon rail.
func (a *app) sidebarLayout(windowWidth float32) (width float32, rail bool) {
	if a.sidebarCollapsed {
		return sidebarRailWidth, true
	}
	return activeSidebarWidth(windowWidth)
}

// toggleSidebar flips the manual collapse preference. Toggling while a
// narrow window forces the rail clears the preference instead, so widening
// the window expands the sidebar again.
func (a *app) toggleSidebar(windowWidth float32) {
	_, rail := a.sidebarLayout(windowWidth)
	a.sidebarCollapsed = !rail
	a.savePreferences()
}

func sidebarShortcutHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘\\"
	}
	return "Ctrl+\\"
}

// sidebarCollapseButton sits on the right end of the expanded brand row.
// Keep it 20pt tall like the logo so the brand row keeps its exact height.
func (a *app) sidebarCollapseButton(c *ui.Context) ui.Element {
	p := paletteFor(c)
	label := "收起侧边栏"
	btn := ui.ButtonBase(c.Key("sidebar-toggle")).Size(24, 20).Radius(6).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(label).Tooltip(label + " (" + sidebarShortcutHint() + ")")
	bg, border, fg := ui.Transparent, ui.Transparent, p.textMuted
	if btn.Hovered() {
		bg, border, fg = p.surfaceHover, p.border, p.text
	}
	fg = animateButtonChrome(btn, "side-toggle", bg, border, fg)
	applyPressPose(btn)
	btn.Children(func() {
		ui.Icon(c.Key("sidebar-toggle-ico"), navIconSidebarCollapse).Size(15, 15).TextColor(fg).PassThrough()
	})
	return btn
}

// sidebarRailBrandButton centers the qiuqiu logo at the top of the
// collapsed icon rail and swaps to an expand icon on hover so the brand
// row stays uncluttered.
func (a *app) sidebarRailBrandButton(c *ui.Context, shortWin bool) ui.Element {
	p := paletteFor(c)
	label := "展开侧边栏"
	h := float32(36)
	if shortWin {
		h = 30
	}
	btn := ui.ButtonBase(c.Key("sidebar-toggle")).FillWidth().Height(h).Radius(12).Center().
		Cursor(ui.CursorPointer).Label(label).Tooltip(label + " (" + sidebarShortcutHint() + ")")
	bg, fg := ui.Transparent, p.textMuted
	if btn.Hovered() {
		bg, fg = p.surfaceHover, p.text
	}
	btn.Background(btn.AnimateColor("rail-brand-bg", bg, animColor))
	fg = btn.AnimateColor("rail-brand-fg", fg, animColor)
	applyPressPose(btn)
	btn.Children(func() {
		if btn.Hovered() {
			ui.Icon(c.Key("sidebar-toggle-ico"), navIconSidebarExpand).Size(19, 19).TextColor(fg).PassThrough()
		} else {
			ui.Icon(c, logoMarkVector).Size(26, 26).TextColor(fg).PassThrough()
		}
	})
	return btn
}

// sidebarMediaMonogram extracts a single uppercase/CJK glyph for a
// private media library badge in the collapsed icon rail.
func sidebarMediaMonogram(name string) string {
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsSpace(r) {
			continue
		}
		return string(unicode.ToUpper(r))
	}
	return "M"
}

func railMediaButton(c *ui.Context, key, name, tooltip string, selected bool, height float32) ui.Element {
	p := paletteFor(c)
	if tooltip == "" {
		tooltip = name
	}
	btn := ui.ButtonBase(c.Key(key)).FillWidth().Height(height).Radius(12).
		Center().Cursor(ui.CursorPointer).Label(name).Tooltip(tooltip).
		Role(ui.RoleTab).AccessSelected(selected)
	bg, border, fg := ui.Transparent, ui.Transparent, p.textMuted
	badgeBg, badgeBorder, badgeFg := p.surfaceSubtle, p.border, p.textMuted
	if selected {
		bg, border, fg = p.surfaceSelected, p.border, p.text
		badgeBg, badgeBorder, badgeFg = p.accentSoft, p.accentBorder, p.accentLightText
	} else if btn.Hovered() {
		bg, fg = p.surfaceHover, p.text
		badgeBg, badgeBorder, badgeFg = p.controlHover, p.borderControl, p.text
	}
	_ = animateButtonChrome(btn, "rail-media", bg, border, fg)
	animBadgeBg := btn.AnimateColor("rail-media-bbg", badgeBg, animColor)
	animBadgeBd := btn.AnimateColor("rail-media-bbd", badgeBorder, animColor)
	animBadgeFg := btn.AnimateColor("rail-media-bfg", badgeFg, animColor)
	applyPressPose(btn).Children(func() {
		if selected {
			ui.Box(c).Absolute().Left(0).Top(8).Bottom(8).Width(3).Radius(2).Background(p.accent).PassThrough()
		}
		ui.Box(c).Size(26, 26).Radius(8).Center().
			Background(animBadgeBg).Border(1, animBadgeBd).PassThrough().Children(func() {
			ui.Text(c, sidebarMediaMonogram(name)).FontSize(12).Bold().SingleLine().
				TextColor(animBadgeFg).PassThrough()
		})
	})
	return btn
}

// shell is every page but the player: the adaptive backdrop, floating sidebar,
// persistent page host (so routeDetail push/pop and toolbar-back never lose
// continuity), and unified toolbar.
func (a *app) shell(c *ui.Context) {
	ui.Themed(c.Key("app-shell"), appDarkTheme(c)).Fill().Background(ui.Transparent).Children(func() {
		p := paletteFor(c)
		tb := a.toolbarLayout(c)
		bd := ui.Box(c).Fill().LinearGradient(p.backdrop).TextColor(p.text)
		// Wall art paints as the backdrop's own background: absolute children
		// always paint above flow siblings, which would hide the whole UI.
		if p.wallArt != nil {
			art, veil, shade := p.wallArt, p.wallVeil, p.wallShade
			bd.Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Image(art, r, ui.Cover)
				pt.Fill(r, veil, 0)
				pt.FillGradient(r, shade, 0)
			})
		}
		bd.Children(func() {
			ui.Row(c).Fill().Padding(10).Gap(10).Children(func() {
				a.sidebar(c)
				ui.Column(c.Key("shell-main")).Grow(1).FillHeight().MinWidth(0).Clip().Children(func() {
					rt := routeTransition(a.navDir)
					pageHost := ui.Box(c.Key("page-host")).FillWidth().Grow(1).MinHeight(0).Clip()
					if rt.Exit != nil {
						pageHost.ChildExit(*rt.Exit)
					}
					pageHost.Children(func() {
						route := a.route()
						page := ui.Box(c.Key(route)).Fill().Transition(rt)
						if route != routeDetail {
							padBottom := float32(8)
							if a.musicBarVisible() {
								padBottom = 80
							}
							page.Padding(4+tb.height+14, 8, 8, padBottom)
						}
						page.Children(func() {
							switch route {
							case routeDetail:
								a.detailView(c)
							case routeLive:
								a.liveView(c)
							case routeRadio:
								a.radioView(c)
							case routeMusic:
								a.musicView(c)
							case routeHistory:
								a.historyView(c)
							case routeFavorites:
								a.favoritesView(c)
							case routeSources:
								a.sourcesView(c)
							case routeSearch:
								a.searchView(c)
							case routeSite:
								a.siteView(c)
							case routeMedia:
								a.mediaLibraryView(c)
							case routeSMB:
								a.smbLibraryView(c)
							case routeWebDAV:
								a.webDAVView(c)
							case routeOpenList:
								a.openListView(c)
							case routePrivateSeries:
								a.privateSeriesView(c)
							case routeAppearance:
								a.appearanceView(c)
							default:
								a.homeView(c)
							}
						})
					})
					ui.Box(c.Key("toolbar-host")).Absolute().Top(4).Left(8).Right(8).Children(func() {
						a.toolbar(c, tb)
					})
					// A song keeps its strip on the window's bottom edge while the
					// browser is showing. Only another stream (a film, live TV, the
					// radio) takes the player away, and then the strip fades out.
					if r := a.route(); r == routeLive || r == routeRadio || r == routeDetail {
						a.dismissMusicForOtherMedia()
					}
					// The strip sits in the flow under the page, so it never covers
					// content and always lands on the window's bottom edge.
					if a.musicBarVisible() {
						ui.Box(c.Key("music-bar-slot")).FillWidth().Height(62).Shrink(0).Children(func() {
							a.musicMiniBar(c)
						})
						if a.musicQueueOpen() {
							a.musicQueuePanel(c, p, "")
						}
					}
				})
			})
			a.statusView(c)
			a.importDialog(c)
			a.liveDialog(c)
			a.linkDialog(c)
			a.panAuthPromptDialog(c)
			a.mediaServerDialog(c)
			a.localPosterDialog(c)
			a.localPosterSettingsDialog(c)
			a.shareDialog(c)
		})
	})
}

func (a *app) sidebar(c *ui.Context) {
	p := paletteFor(c)
	winW, winH := c.Size()
	sideW, rail := a.sidebarLayout(winW)
	shortWin := winH > 0 && winH < 480
	top := max(float32(52), c.TitleBar().Bottom+14)
	if p.reduceTransparency {
		top = max(float32(51), c.TitleBar().Bottom+13)
	}
	padX, gap := float32(10), float32(4)
	if rail {
		padX = 8
	}
	if shortWin {
		gap = 2
	}
	side := ui.Column(c.Key("sidebar")).FillHeight().Radius(26).Clip().Padding(top, padX, 10, padX).Gap(gap)
	// The width springs between expanded and rail on manual toggle, but
	// follows the pointer without lag while the window itself resizes.
	lastWinW := ui.Local(side, "sidebar-win-w", func() float32 { return winW })
	if *lastWinW != winW {
		*lastWinW = winW
		side.Jump("sidebar-width", sideW)
	}
	side.Width(side.AnimateTo("sidebar-width", sideW, animSurface))
	if p.reduceTransparency {
		side.Background(p.sidebarBg).Border(1, p.sidebarBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.06))
	} else if p.highContrast {
		side.Border(1, p.sidebarBorder)
	} else {
		side.Background(p.sidebarBg).Border(1, p.sidebarBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.07))
	}
	if dragStripHeight(c) > 0 {
		side.DragWindow().Label("拖动窗口（侧边栏）")
	}
	side.Children(func() {
		titleBottom := float32(12)
		if shortWin {
			titleBottom = 6
		}
		if rail {
			ui.Box(c.Key("sidebar-brand")).FillWidth().Padding(0, 0, titleBottom-4, 0).Children(func() {
				if a.sidebarRailBrandButton(c, shortWin).Clicked() {
					a.toggleSidebar(winW)
				}
			})
		} else {
			brand := ui.Row(c.Key("sidebar-brand")).FillWidth().AlignItems(ui.Center).
				Padding(0, 8, titleBottom+4, 8).Gap(11)
			brand.Children(func() {
				tile := ui.Box(c.Key("sidebar-brand-tile")).Size(38, 38).Radius(13).Center().Shrink(0).
					LinearGradient(primaryGradient(p)).
					Shadow(0, 8, 20, 0, p.accent.Alpha(0.34)).
					InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.24))
				tile.Children(func() {
					ui.Icon(c, logoMarkVector).Size(31, 31).TextColor(ui.RGBA(255, 255, 255, 0.97)).PassThrough()
				})
				ui.Column(c).Gap(3).PassThrough().Children(func() {
					ui.Text(c, "电视").FontSize(18).Bold().LetterSpacing(0.6).SingleLine()
					ui.Text(c, "LIVE · RADIO · MUSIC").FontSize(8).Bold().LetterSpacing(1.1).
						TextColor(p.textFaint).SingleLine()
				})
				ui.Spacer(c)
				if a.sidebarCollapseButton(c).Clicked() {
					a.toggleSidebar(winW)
				}
			})
		}

		current := a.root()
		if a.route() == routeMedia {
			current = routeMedia
		}
		if a.route() == routeSMB {
			current = routeSMB
		}
		rowH := float32(44)
		if rail {
			rowH = 44
		}
		if shortWin {
			rowH = 36
		}
		drawTabs := func() {
			hasNewFollow := a.hasAnyFollowingNew()
			for _, tab := range tabs {
				if tab.kind == routeSources {
					continue
				}
				badge := tab.kind == routeFavorites && hasNewFollow
				selected := current == tab.kind
				if rail {
					if railNavButton(c, tab.kind, tab.label, selected, badge, rowH).Clicked() {
						a.switchTab(tab.kind)
					}
				} else if navTabRow(c, tab.kind, tab.label, selected, badge).Height(rowH).Clicked() {
					a.switchTab(tab.kind)
				}
			}
		}
		if !a.hasPrivateLibrary() {
			drawTabs()
			ui.Spacer(c)
		} else {
			ui.Scroll(c.Key("sidebar-navigation")).Grow(1).FillWidth().MinHeight(0).Gap(gap).
				ScrollbarStyle(appScrollbar).Children(func() {
				drawTabs()
				a.sidebarMediaServers(c, rail, rowH)
			})
		}

		if rail {
			btnH := float32(38)
			if shortWin {
				btnH = 32
			}
			if railNavButton(c, routeSources, "片源管理", current == routeSources, false, btnH).Clicked() {
				a.switchTab(routeSources)
			}
			if railNavButton(c, routeAppearance, "外观", current == routeAppearance, false, btnH).Clicked() {
				a.switchTab(routeAppearance)
			}
			if railIconButton(c, navIconFile, "打开文件", "打开本地视频 ("+openFileShortcutHint()+")", btnH).Clicked() {
				a.openLocalFileDialog()
			}
			if railIconButton(c, navIconLink, "打开链接", "粘贴视频直链或网盘分享链接", btnH).Clicked() {
				a.openLinkDialog()
			}
			if railIconButton(c, navIconRefresh, "刷新缓存", "清掉缓存，重新拉取片源配置与直播频道", btnH).Clicked() {
				a.refreshCache()
			}
			return
		}
		ui.Box(c.Key("sidebar-footer-rule")).FillWidth().Padding(8, 11, 8, 11).PassThrough().Children(func() {
			ui.Box(c).FillWidth().Height(1).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0},
				{Color: ui.RGBA(255, 255, 255, 0.10), At: 0.45},
				{Color: ui.RGBA(255, 255, 255, 0.02), At: 1},
			}}).PassThrough()
		})
		sourcesBtn := sidebarUtilityTabRow(c, routeSources, "片源管理", current == routeSources)
		skinBtn := sidebarUtilityTabRow(c, routeAppearance, "外观", current == routeAppearance)
		if shortWin && a.hasPrivateLibrary() {
			if sourcesBtn.Height(32).Clicked() {
				a.switchTab(routeSources)
			}
			buttonW := (sideW - 2*padX - 2*gap) / 2
			ui.Row(c).FillWidth().Gap(gap).Children(func() {
				if railIconButton(c, navIconFile, "打开文件", "打开本地视频 ("+openFileShortcutHint()+")", 32).Width(buttonW).Clicked() {
					a.openLocalFileDialog()
				}
				if railIconButton(c, navIconLink, "打开链接", "粘贴视频直链或网盘分享链接", 32).Width(buttonW).Clicked() {
					a.openLinkDialog()
				}
			})
			return
		}
		openFileBtn := sidebarActionButton(c, navIconFile, "打开文件", "打开本地视频 ("+openFileShortcutHint()+")")
		openLinkBtn := sidebarActionButton(c, navIconLink, "打开链接", "粘贴视频直链或网盘分享链接")
		refreshBtn := sidebarActionButton(c, navIconRefresh, "刷新缓存", "清掉缓存，重新拉取片源配置与直播频道")
		if shortWin {
			sourcesBtn.Height(32)
			openFileBtn.Height(32)
			openLinkBtn.Height(32)
			refreshBtn.Height(32)
		}
		if sourcesBtn.Clicked() {
			a.switchTab(routeSources)
		}
		if skinBtn.Clicked() {
			a.switchTab(routeAppearance)
		}
		if openFileBtn.Clicked() {
			a.openLocalFileDialog()
		}
		if openLinkBtn.Clicked() {
			a.openLinkDialog()
		}
		if refreshBtn.Clicked() {
			a.refreshCache()
		}
	})
}

func (a *app) sidebarMediaServers(c *ui.Context, rail bool, rowH float32) {
	p := paletteFor(c)
	if rail {
		ui.Row(c.Key("sidebar-media-divider")).FillWidth().Padding(4, 0, 4, 0).Center().PassThrough().Children(func() {
			ui.Box(c).Size(24, 1).Radius(1).Background(p.divider).PassThrough()
		})
		for _, srv := range a.media.servers {
			name := srv.displayName()
			selected := a.route() == routeMedia && a.media.activeID == srv.ID
			if railMediaButton(c, "sidebar-media-"+srv.ID, name, name, selected, rowH).Clicked() {
				a.switchTab(routeMedia)
				a.openMediaServer(srv.ID)
			}
		}
		servers := a.smbServers()
		for _, srv := range servers {
			name := smbLabel(servers, srv)
			selected := a.route() == routeSMB && a.smb.activeID == srv.ID
			if railMediaButton(c, "sidebar-smb-"+srv.ID, name, srv.Address+" / "+srv.Share, selected, rowH).Clicked() {
				a.switchTab(routeSMB)
				a.openSMB(srv.ID)
			}
		}
		return
	}
	const inset, font float32 = 12, 13.5
	ui.Text(c, "私人媒体库").Padding(5, inset, 2, inset).FontSize(11.5).
		TextColor(p.textMuted).SingleLine()
	for _, srv := range a.media.servers {
		name := srv.displayName()
		selected := a.route() == routeMedia && a.media.activeID == srv.ID
		btn := ui.ButtonBase(c.Key("sidebar-media-"+srv.ID)).FillWidth().Height(rowH).Padding(0, inset).Gap(10).
			Radius(9).Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label(name).Tooltip(name).Role(ui.RoleTab).AccessSelected(selected)
		bg, border, fg := ui.Transparent, ui.Transparent, p.textMuted
		if selected {
			bg, border, fg = p.surfaceSelected, p.border, p.text
		} else if btn.Hovered() {
			bg, fg = p.surfaceHover, p.text
		}
		fg = animateButtonChrome(btn, "row", bg, border, fg)
		applyPressPose(btn).Children(func() {
			if selected {
				ui.Box(c).Absolute().Left(0).Top(9).Bottom(9).Width(3).Radius(2).Background(p.accent).PassThrough()
			}
			ui.Icon(c, navIconSources).Size(16, 16).TextColor(fg).Shrink(0).PassThrough()
			text := ui.Text(c, name).FontSize(font).SingleLine().TextColor(fg).Grow(1).MinWidth(0).PassThrough()
			if selected {
				text.Bold()
			}
		})
		if btn.Clicked() {
			a.switchTab(routeMedia)
			a.openMediaServer(srv.ID)
		}
	}
	servers := a.smbServers()
	for _, srv := range servers {
		name := smbLabel(servers, srv)
		selected := a.route() == routeSMB && a.smb.activeID == srv.ID
		btn := ui.ButtonBase(c.Key("sidebar-smb-"+srv.ID)).FillWidth().Height(rowH).Padding(0, inset).Gap(10).
			Radius(9).Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label(name).Tooltip(srv.Address + " / " + srv.Share).Role(ui.RoleTab).AccessSelected(selected)
		bg, border, fg := ui.Transparent, ui.Transparent, p.textMuted
		if selected {
			bg, border, fg = p.surfaceSelected, p.border, p.text
		} else if btn.Hovered() {
			bg, fg = p.surfaceHover, p.text
		}
		fg = animateButtonChrome(btn, "row", bg, border, fg)
		applyPressPose(btn).Children(func() {
			if selected {
				ui.Box(c).Absolute().Left(0).Top(9).Bottom(9).Width(3).Radius(2).Background(p.accent).PassThrough()
			}
			ui.Icon(c, navIconSources).Size(16, 16).TextColor(fg).Shrink(0).PassThrough()
			text := ui.Text(c, name).FontSize(font).SingleLine().TextColor(fg).Grow(1).MinWidth(0).PassThrough()
			if selected {
				text.Bold()
			}
		})
		if btn.Clicked() {
			a.switchTab(routeSMB)
			a.openSMB(srv.ID)
		}
	}
}

func (a *app) hasPrivateLibrary() bool {
	return len(a.media.servers) > 0 || len(a.smbServers()) > 0
}

func sidebarUtilityTabRow(c *ui.Context, kind routeKind, label string, selected bool) ui.Element {
	p := paletteFor(c)
	row := ui.Row(c.Key(label)).FillWidth().Height(38).Padding(0, 12).Gap(11).Radius(12).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
	targetBg := ui.Transparent
	targetBorder := ui.Transparent
	targetFg := p.textMuted
	if selected {
		targetBg = p.accentPillBg
		targetBorder = p.accentPillBorder
		targetFg = p.text
	} else if row.Hovered() {
		targetBg = p.surfaceHover
		targetFg = p.text
	}
	fg := animateButtonChrome(row, "side-util", targetBg, targetBorder, targetFg)
	applyPressPose(row)
	if selected {
		row.Background(p.accentPillBg).Border(1, p.accentBorder)
	}
	row.Children(func() {
		ui.Icon(c, tabIcon(kind)).Size(17, 17).TextColor(fg).PassThrough()
		text := ui.Text(c, label).FontSize(13).SingleLine().TextColor(fg).Grow(1)
		if selected {
			text.Bold()
		}
	})
	return row
}

func sidebarActionButton(c *ui.Context, icon *ui.SVG, label, tooltip string) ui.Element {
	p := paletteFor(c)
	btn := ui.ButtonBase(c.Key("side-act-"+label)).FillWidth().Height(38).Padding(0, 12).Gap(11).Radius(12).
		Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(tooltip)
	bg := ui.Transparent
	fg := p.textMuted
	if btn.Hovered() {
		bg = p.surfaceHover
		fg = p.text
	}
	btn.Background(btn.AnimateColor("side-act-bg", bg, animColor))
	animFg := btn.AnimateColor("side-act-fg", fg, animColor)
	applyPressPose(btn)
	btn.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(animFg).PassThrough()
		ui.Text(c, label).FontSize(13).TextColor(animFg).SingleLine().PassThrough()
	})
	return btn
}

func navTabRow(c *ui.Context, kind routeKind, label string, selected, hasBadge bool) ui.Element {
	p := paletteFor(c)
	row := ui.Row(c.Key(label)).FillWidth().Height(44).Padding(0, 12).Gap(12).Radius(14).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
	if hasBadge {
		row.Tooltip("追剧有新集更新")
	}
	targetBg := ui.Transparent
	targetBorder := ui.Transparent
	targetFg := p.textMuted
	iconFg := p.textFaint
	if selected {
		targetBg = p.accentPillBg
		targetBorder = p.accentPillBorder
		targetFg = p.text
		iconFg = p.accentLightText
	} else if row.Hovered() {
		targetBg = p.surfaceHover
		targetFg = p.text
		iconFg = p.textMuted
	}
	fg := animateButtonChrome(row, "row", targetBg, targetBorder, targetFg)
	animIcon := row.AnimateColor("row-icon", iconFg, animColor)
	applyPressPose(row)
	if selected {
		// The active tab is a filled violet capsule with an aurora edge, the way
		// a modern rail highlights the page you are on instead of drawing a bar.
		row.LinearGradient(ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{
			{Color: p.accent.Alpha(0.30), At: 0},
			{Color: p.accent.Alpha(0.16), At: 0.55},
			{Color: p.gold.Alpha(0.10), At: 1},
		}}).Border(1, p.accentBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.10)).
			Shadow(0, 6, 18, 0, p.accent.Alpha(0.22))
	}
	row.Children(func() {
		ui.Icon(c, tabIcon(kind)).Size(18, 18).TextColor(animIcon).PassThrough()
		text := ui.Text(c, label).FontSize(13.5).SingleLine().TextColor(fg).Grow(1)
		if selected {
			text.Bold()
		}
		if hasBadge {
			ui.Box(c.Key("nav-follow-badge")).Size(7, 7).Radius(4).Background(p.accent).
				Label("追剧有新集").Transition(transMicroBadge).PassThrough()
		}
	})
	return row
}

func railNavButton(c *ui.Context, kind routeKind, label string, selected, hasBadge bool, height float32) ui.Element {
	p := paletteFor(c)
	tip := label
	if hasBadge {
		tip = label + "（有新集）"
	}
	row := ui.Row(c.Key("rail-" + label)).FillWidth().Height(height).Radius(16).
		Center().Cursor(ui.CursorPointer).Label(label).Tooltip(tip)
	targetBg := ui.Transparent
	targetBorder := ui.Transparent
	targetFg := p.textMuted
	if selected {
		targetBg = p.accentPillBg
		targetBorder = p.accentPillBorder
		targetFg = p.text
	} else if row.Hovered() {
		targetBg = p.surfaceHover
		targetFg = p.text
	}
	fg := animateButtonChrome(row, "rail", targetBg, targetBorder, targetFg)
	applyPressPose(row)
	if selected {
		row.LinearGradient(ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{
			{Color: p.accent.Alpha(0.32), At: 0},
			{Color: p.gold.Alpha(0.12), At: 1},
		}}).Border(1, p.accentBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.10))
	}
	row.Children(func() {
		ui.Icon(c, tabIcon(kind)).Size(19, 19).TextColor(fg).PassThrough()
		if hasBadge {
			ui.Box(c.Key("rail-follow-badge")).Size(7, 7).Radius(4).Absolute().Right(12).Top(9).
				Background(p.accent).Label("追剧有新集").Transition(transMicroBadge).PassThrough()
		}
	})
	return row
}

func railIconButton(c *ui.Context, icon *ui.SVG, label, tooltip string, height float32) ui.Element {
	p := paletteFor(c)
	if tooltip == "" {
		tooltip = label
	}
	btn := ui.ButtonBase(c.Key("rail-action-" + label)).FillWidth().Height(height).Radius(9).
		Center().Cursor(ui.CursorPointer).Label(label).Tooltip(tooltip).TextColor(p.textMuted)
	bg := ui.Transparent
	fg := p.textMuted
	if btn.Hovered() {
		bg = p.surfaceHover
		fg = p.text
	}
	btn.Background(btn.AnimateColor("rail-btn-bg", bg, animColor))
	animFg := btn.AnimateColor("rail-btn-fg", fg, animColor)
	applyPressPose(btn)
	btn.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(animFg).PassThrough()
	})
	return btn
}

type toolbarMetrics struct {
	height      float32
	navWidth    float32
	searchTop   float32
	searchLeft  float32
	searchWidth float32
}

func (a *app) showsLibrarySearch() bool {
	return a.route() != routePrivateSeries && (a.library.root != nil || a.hasPrivateLibrary())
}

func (a *app) toolbarLayout(c *ui.Context) toolbarMetrics {
	width, _ := c.Size()
	sideW, _ := a.sidebarLayout(width)
	// Match shell's outer padding, sidebar, gap and content padding.
	contentWidth := max(0, width-20-sideW-10-16)
	// Equal space on either side keeps search centered as back appears.
	searchWidth := min(float32(560), contentWidth-2*192)
	compact := searchWidth < 280
	m := toolbarMetrics{
		height:      44,
		navWidth:    contentWidth,
		searchTop:   2,
		searchLeft:  (contentWidth - searchWidth) / 2,
		searchWidth: searchWidth,
	}
	if a.showsLibrarySearch() {
		if compact {
			m.height, m.searchTop, m.searchLeft, m.searchWidth = 92, 52, 0, contentWidth
		} else {
			m.navWidth = m.searchLeft - 12
		}
	}
	return m
}

func (a *app) toolbar(c *ui.Context, m toolbarMetrics) {
	ui.Box(c).Key("toolbar").FillWidth().Height(m.height).Children(func() {
		bar := ui.Row(c).FillWidth().Height(44).AlignItems(ui.Center)
		if dragStripHeight(c) > 0 {
			bar.DragWindow().Label("拖动窗口")
		}
		bar.Children(func() {
			ui.Row(c).Width(m.navWidth).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
				if a.canGoBack() {
					p := paletteFor(c)
					backBtn := glassButton(c.Key("toolbar-back"), "").Size(34, 34).Radius(9).Padding(0).Center().
						Label("返回").Tooltip("返回上一页 (Esc)").Transition(transBackButton)
					backBtn.Children(func() {
						ui.Icon(c, iconBack).Size(17, 17).TextColor(p.text).PassThrough()
					})
					if backBtn.Clicked() {
						a.goBack()
					}
				}
				if title := a.toolbarTitle(); title != "" {
					ui.Text(c, title).FontSize(20).Bold().SingleLine().Grow(1).MinWidth(0).
						ContentTransition(ctReplace)
				}
			})
		})
		if a.showsLibrarySearch() {
			// Keep the same parent at both sizes so editing and the popup
			// survive resizing. Input sits above the draggable toolbar.
			a.librarySearch(c).Absolute().Top(m.searchTop).Left(m.searchLeft).Width(m.searchWidth)
		}
	})
}

// searchShortcutHint is the search shortcut as the system shows it,
// mirroring ui.Cmd: Command on macOS, Control elsewhere.
func searchShortcutHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘K"
	}
	return "Ctrl+K"
}

func openFileShortcutHint() string {
	if runtime.GOOS == "darwin" {
		return "⌘O"
	}
	return "Ctrl+O"
}

func (a *app) librarySearch(c *ui.Context) ui.Element {
	p := paletteFor(c)
	return ui.Box(c).Key("library-search").Height(40).Children(func() {
		field := ui.Autocomplete(c, &a.browser.query, a.searchSuggestions()).Label("片名").Placeholder("搜索整个片库").
			Fill().Padding(0, 112, 0, 40).FontSize(14).Radius(999).
			FocusBind(&a.searchFocused, true).Bind(&a.searchFocus)
		borderTarget := p.borderControl
		iconTarget := p.textMuted
		if a.searchFocused {
			borderTarget = p.accentBorder
			iconTarget = p.text
		} else if field.Hovered() {
			borderTarget = ui.RGBA(255, 255, 255, 0.24)
		}
		field.Border(1, field.AnimateColor("search-bd", borderTarget, animColor))
		if p.reduceTransparency {
			field.Background(p.surface)
		} else {
			field.Material(p.searchMat).Shadow(0, 10, 26, 0, ui.RGBA(0, 0, 0, 0.30)).
				InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.06))
		}
		if field.Changed() {
			a.focusSearchGrid = false
		}
		search := glassButton(c.Key("library-search-submit"), "搜索").Label("提交全库搜索").
			Absolute().Right(6).Top(6).Size(58, 28).Radius(999).Padding(0).Disabled(strings.TrimSpace(a.browser.query) == "")
		if field.Submitted() || search.Clicked() {
			a.searchLibrary()
		}
		ui.Icon(c, librarySearchIcon).Size(16, 16).Absolute().Left(15).Top(12).
			TextColor(field.AnimateColor("search-ico", iconTarget, animColor)).PassThrough()
		if a.browser.query != "" {
			clearBtn := ui.Button(c.Key("clear-search"), "×").Label("清空搜索").Tooltip("清空搜索").
				Absolute().Right(70).Top(9).Size(22, 22).Radius(999).Padding(0).FontSize(14).
				Transition(transMicroBadge)
			cBg, cFg := p.surfaceSubtle, p.textMuted
			if clearBtn.Hovered() {
				cBg, cFg = p.surfaceHover, p.text
			}
			clearBtn.Background(clearBtn.AnimateColor("clr-bg", cBg, animColor)).
				TextColor(clearBtn.AnimateColor("clr-fg", cFg, animColor))
			applyPressPose(clearBtn)
			if clearBtn.Clicked() {
				a.browser.query = ""
				a.focusSearchGrid = false
				a.searchFocused = true
			}
		} else if !a.searchFocused {
			ui.Text(c.Key("search-shortcut-hint"), searchShortcutHint()).FontSize(11).TextColor(p.textFaint).
				Absolute().Right(70).Top(12).Transition(transMicroBadge).PassThrough()
		}
	})
}

func (a *app) statusView(c *ui.Context) {
	busy := a.busy()
	a.syncToastState(c, busy)
	if a.status == "" && !busy {
		return
	}
	// The music bar already says what is playing; the toast would land on top of
	// its right-hand controls and offer a second "关闭" for the same thing.
	if a.musicNowPlaying() && strings.HasPrefix(a.status, "正在播放") {
		return
	}
	p := paletteFor(c)
	toast := ui.Row(c.Key("status-toast")).Absolute().Right(16).Bottom(16).MaxWidth(640).Padding(10, 16).Gap(11).
		Radius(20).AlignItems(ui.Center).Transition(transToast).
		Border(1, ui.RGBA(255, 255, 255, 0.10)).
		Shadow(0, 18, 40, -10, ui.RGBA(0, 0, 0, 0.50)).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.07))
	applyPane(toast, p, p.dialogMat)
	toast.Children(func() {
		// A live dot turns a plain sentence into a system message: accent while
		// something is in flight, mint when the action is done.
		dot := p.success
		if busy {
			dot = p.accent
		}
		ui.Box(c).Size(6, 6).Radius(3).Background(dot).
			Shadow(0, 0, 8, 0, dot.Alpha(0.6)).Shrink(0).PassThrough()
		if a.status != "" {
			ui.Text(c, a.status).FontSize(13).Selectable().Grow(1).ContentTransition(ctReplace)
		}
		if !busy && a.toast.undoFn != nil {
			undoLabel := a.toast.undoLabel
			if undoLabel == "" {
				undoLabel = "撤销"
			}
			if primaryButton(c, undoLabel).Padding(5, 12).Clicked() {
				fn := a.toast.undoFn
				a.clearStatus()
				fn()
			}
		}
		if busy {
			if glassButton(c, "取消").Label("取消加载").Padding(5, 12).Clicked() {
				a.cancelJobs()
			}
		} else if a.toast.ttl == 0 && a.status != "" {
			if glassButton(c, "关闭").Label("关闭提示").Padding(4, 10).Clicked() {
				a.clearStatus()
			}
		}
	})
}

func (a *app) openLinkDialog() {
	a.linkErr = ""
	a.linkOpen = true
}

// linkDialog plays one address the user pastes, without a library.
func (a *app) linkDialog(c *ui.Context) {
	p := paletteFor(c)
	_, winH := c.Size()
	keyedDialog(c, "dlg-link", &a.linkOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(p.dialogScrim).Transition(transDialogScrim)
		panel.Width(520).MaxWidth(520).MaxHeight(max(float32(260), winH-32)).Padding(24).Gap(12).Radius(26).TextColor(p.text)
		applyPane(panel, p, p.dialogMat)
		applyDialogPanelPose(c, panel)
		ui.Text(c, "打开链接").FontSize(dialogTitleFontSize).Bold()
		hint := "粘贴视频直链（mp4 / m3u8）或夸克、UC、阿里云盘、百度网盘分享链接"
		if mpvBackendSupported() || a.openMPV != nil {
			hint = "粘贴视频直链（mp4 / m3u8 / rtsp / rtmp）或夸克、UC、阿里云盘、百度网盘分享链接"
		}
		ui.Scroll(c).FillWidth().MaxHeight(max(float32(120), winH-176)).Gap(12).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			ui.Text(c, hint).TextColor(p.textMuted)
			if ui.TextInput(c, &a.rawURL).Label("地址").Placeholder("https://example.com/video.mp4 或网盘分享链接").FillWidth().AutoFocus().Submitted() {
				a.play()
			}
			ui.Collapsible(c.Key("link-advanced"), "高级选项（防盗链请求头，通常留空）", &a.linkAdvanced, func() {
				ui.Column(c).FillWidth().Padding(6, 0, 2, 0).Gap(10).Children(func() {
					ui.TextInput(c, &a.referer).Label("Referer").Placeholder("来源页地址（防盗链时填写）").FillWidth()
					ui.TextInput(c, &a.ua).Label("User-Agent").Placeholder("浏览器标识（通常留空）").FillWidth()
				})
			})
			if a.linkErr != "" {
				ui.Text(c.Key("link-err"), a.linkErr).FontSize(13).TextColor(p.warning).Transition(transInlineBanner)
			}
		})
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			if glassButton(c, "取消").Clicked() {
				a.linkOpen = false
				a.linkErr = ""
			}
			if primaryButton(c, "播放").Clicked() {
				a.play()
			}
		})
	})
}




