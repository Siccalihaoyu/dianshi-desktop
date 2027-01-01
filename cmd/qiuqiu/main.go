// Command qiuqiu browses user-provided sources and plays HTTP media.
package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"github.com/arixbit/qiuqiu-desktop/internal/catalog"
	"github.com/arixbit/qiuqiu-desktop/internal/danmaku"
	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/arixbit/qiuqiu-desktop/internal/pan"
	"github.com/arixbit/qiuqiu-desktop/internal/proxy"
	"github.com/arixbit/qiuqiu-desktop/internal/titlealias"
)

// app is the window state; only the UI thread changes it. open is nil in the
// real process and uses mygo-player (macOS & Windows amd64/arm64) with system
// video.OpenURL fallback; tests replace open or openMPV.
type app struct {
	window *mygo.Window
	// windowReady is set when WhenReady assigns the real window.
	// Tests assign a zero mygo.Window instead; MyGo window methods
	// wait on the event loop, which never runs headless, so code
	// that touches the native window must check this first.
	windowReady bool
	rawURL      string
	referer     string
	ua          string
	status      string
	player      mediaPlayer
	proxy       *proxy.Proxy
	open        func(string) (*ui.VideoPlayer, error)
	openMPV     func(string, mediaOpenOptions) (mediaPlayer, error)

	proxySession  string
	panUI         panUIState
	media         mediaServerUI
	smb           smbUI
	webdav        webDAVUI
	openList      openListUI
	privateSearch privateSearchUI
	panLogin      *panLoginSession
	startPanLogin func(pan.Provider, func())

	newDanmakuClient func(string) (*danmaku.Client, error)
	// openLocal plays a file from disk directly, without the proxy.
	// addRecent records a file in the system's recent documents.
	// notify posts a system notification; nowPlaying publishes to the
	// system Now Playing info. All are replaceable for headless
	// tests and wired to MyGo in main().
	openLocal        func(string) (*ui.VideoPlayer, error)
	pickLocalFile    func() ([]string, error)
	pickSubtitleFile func() ([]string, error)
	copyShareImage   func([]byte) error
	saveShareFile    func(defaultName string) (string, error)
	fileDialogOpen   bool
	addRecent        func(string) error
	notify           func(id, title, body string)
	nowPlaying       nowPlayingSink
	nowPlayingLast   nowPlayingSnapshot
	playbackPower    playbackPower
	// pending holds file/URL events that arrived before the window
	// existed; they run in order once it does.
	pending []func()
	// Only the latest navigation waits for a configuration still loading.
	pendingLibrary func()

	nav    []routeKind
	navDir int // 1 push, -1 pop, 0 tab switch
	// jobsMu guards jobs: a job's finish can run off the UI thread
	// (in tests dispatch is nil), while cancelJob runs on the UI
	// thread, so a slot's cancel function and generation are never
	// touched without it.
	jobsMu    sync.Mutex
	jobs      [jobSlots]job
	browser   browser
	title     *titlePage
	library   libraryBrowser
	discovery discoveryBrowser
	live      liveBrowser
	// cntvPrepared guards the one-off replay check that runs when the channel
	// wall first appears, so the replay badges are only shown for channels that
	// were confirmed to replay something.
	cntvPrepared      bool
	music             musicHub
	musicFavs         musicFavoritesStore
	favCategoryID     string
	favLiveRetryPhase string
	favLiveRetryAt    time.Time
	// startTab is the tab to reopen once the configuration lands (routeKind+1,
	// 0 = none), so DIANSHI_START_TAB survives an in-flight source refresh.
	startTab          int
	startTabAt        time.Time
	history           historyStore
	localPoster       localPosterState
	share             shareState
	localFileChecks   map[string]localFileCheck
	favorites         favoriteStore
	searchHistory     searchHistoryStore
	searchFocused     bool
	searchFocus       ui.Handle
	latency           latencyStore
	siteHealth        siteHealthStore
	titleAliases      *titlealias.Store
	showFailedSites   bool
	homeResumeIdx     int
	homeResumeDir     int
	homeHeroIdx       int
	thumbs            channelThumbState
	sourcesTab        int
	sourcesSiteFilter int
	speedTest         sourceSpeedTest
	sourceMemory      sourceMemoryStore
	sourceAttempt     sourcePlaybackAttempt
	seriesSkips       seriesSkipStore
	skipPlayback      seriesSkipPlayback
	focusSearchGrid   bool
	preferences       playerPreferences
	sidebarCollapsed  bool
	skin              string
	shelves           map[string]*ui.ScrollState
	danmaku           danmakuState
	preferencesPath   string
	prefsReadErr      error
	sourcePath        string
	sourceProfiles    savedSource
	playbackWait      playbackWait
	playbackStarted   bool
	routeWalk         routeWalk
	playFailure       *episodeFailure
	failureUI         playerFailureUIState
	linkOpen          bool
	linkAdvanced      bool
	linkErr           string
	closed            bool
	// quitting is set by OnBeforeQuit and cleared by OnQuitCanceled, so
	// the macOS close-to-hide intercept lets a real quit close the
	// window and run the cleanup in close.
	quitting        bool
	persist         bool
	dispatch        func(func())
	availableUpdate string

	toast     toastFeedback
	armed     armedConfirmState
	playerOSD playerOSDState
	skipUndo  skipUndoState

	playingLive       bool
	playingDirect     bool
	playingDirectMPV  bool
	playingDirectLive bool
	// playingFile is set for a local file opened from the file manager; playingName
	// is that file's name, shown in the header and Now Playing.
	playingFile         bool
	playingFilePath     string
	playingName         string
	playingMedia        bool
	playingMediaServer  string
	playingMediaUser    string
	playingMediaItem    string
	playingMediaName    string
	playingMediaEpisode string
	playingMediaPic     string
	playingMediaOrigin  string
	mediaPlayback       mediaPlaybackState
	playingSMB          bool
	playingSMBToken     string
	playingSMBServer    string
	playingSMBPath      string
	playingSMBFile      string
	playingSMBName      string
	playingSMBEpisode   string
	playingSMBOrigin    string
	playingSMBPic       string
	smbPlayback         smbPlaybackState

	playingOpenListServer string

	localPlaylist     []string
	localPlaylistIdx  int
	playingSource     string
	playingEpisode    string
	episodeOpening    *episodeOpening
	playingSourceIdx  int
	playingEpisodeIdx int
	playingStreams    []catalog.Stream
	playingStreamIdx  int
	resumeAt          time.Duration
	resumeIssued      bool
	lastPosition      time.Duration

	// speedBytes/speedAt/speedText are the last throughput sample
	// taken from the proxy: the bytes served then, when, and the
	// text the player shows for the rate since. speedLastLive*
	// briefly holds the last non-zero rate for the header indicator
	// so bursty segment fetches do not flicker on and off.
	speedBytes          int64
	speedAt             time.Time
	speedText           string
	speedLastLiveText   string
	speedLastLiveAt     time.Time
	panelSource         int
	panelChoice         *playerSourceChoice
	panelOpen           bool
	panelTouched        bool
	panelSkipOpen       bool
	panelWasShown       bool
	panelRevealEpisode  bool
	panelLastEpisodeKey string
	fullScreen          bool
	playerOverlay       playerOverlayState
	playerPopovers      playerPopoverState
	playerPointer       playerPointerState
	playerFocus         ui.Handle
	autoNext            bool
	autoNextPending     bool
	autoNextCanceled    bool
	muted               bool
	savedVolume         float64
	splash              launchSplashState
	episodeEnd          playbackEnd
	playerExtra         playerExtraState
	marquee             hoverMarqueeState
	seekPreview         seekPreviewState
}

func (a *app) view(c *ui.Context) {
	a.marquee.beginFrame()
	defer a.observeNowPlaying()
	defer a.syncPlaybackPower(time.Now())
	a.handleKeyboard(c)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	ui.Box(c.Key("app-stage")).Fill().Children(func() {
		if a.musicNowPlaying() {
			// A song is loaded, so the player is the default stage. An artist page
			// opened from the lyrics still needs to be visible on top of it,
			// otherwise the click looks broken.
			if a.musicArtistOpen() && !a.musicMinimized() {
				ui.Box(c.Key("music-artist-stage")).Fill().Transition(transTabPage).Children(func() {
					a.musicArtistStandalone(c)
				})
				return
			}
			if !a.musicMinimized() {
				ui.Box(c.Key("music-stage-host")).Fill().Transition(transCut).Children(func() {
					a.musicPlayerScreen(c)
				})
				return
			}
			// Minimised music keeps singing behind the browser: the shell owns the
			// window and the strip rides along its bottom edge.
			a.shellWithBar(c, transCut)
			return
		}
		if a.player != nil {
			ui.Box(c.Key("player-stage")).Fill().Transition(transPlayerStage).Children(func() {
				a.playerScreen(c)
			})
			return
		}
		a.shellWithBar(c, transTabPage)
	})
	a.launchSplash(c)
	// Design preview: with DIANSHI_PREVIEW_LOADING=1 the loading screen is
	// painted over whatever tab is open, so its look can be checked (and
	// screenshotted) without waiting on a real stream to buffer.
	if os.Getenv("DIANSHI_PREVIEW_LOADING") == "1" {
		a.playerBufferingCenter(c)
	}
	// Same idea for the radio stage: DIANSHI_PREVIEW_RADIO=1 puts the browser
	// on a stand-in station so the stage art can be reviewed without tuning in.
	if os.Getenv("DIANSHI_PREVIEW_RADIO") == "1" {
		a.playingLive = true
		a.live.channels = []iptv.Channel{{Name: "中国之声 FM106.1", Group: "01 国内电台"}}
		a.live.playingChannel = 0
		a.radioStageBackdrop(c, false)
	}
}

// shellWithBar paints the browser; the now-playing strip is drawn by the shell
// itself, inside the content column, so it lines up with the pages.
func (a *app) shellWithBar(c *ui.Context, tr ui.ElementTransition) {
	ui.Box(c.Key("shell-stage")).Fill().Transition(tr).Children(func() {
		a.shell(c)
	})
}

func (a *app) play() {
	a.linkErr = ""
	raw := cleanUserURL(a.rawURL)
	if ref, ok := pan.ParseShareURL(raw); ok {
		a.openPanShare(ref)
		return
	}
	if a.playDirectURL(raw, playbackHeaders(a.referer, a.ua)) {
		a.linkOpen = false
		a.linkErr = ""
	} else if a.linkOpen {
		a.linkErr = a.status
		a.clearStatus()
	}
}

func (a *app) closeCurrentPlayer() {
	a.closeShareDialog()
	a.episodeOpening = nil
	a.clearWebDAVPlayback()
	a.playingOpenListServer = ""
	a.resetSeekPreview()
	a.stopDanmaku()
	a.cancelJob(jobSubtitle)
	a.releaseRightKeyHold(a.player)
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
}

// adoptPlayer makes p the current player and resets the per-play state.
// Episode replacements close the old player here, once the new one opens.
func (a *app) adoptPlayer(p mediaPlayer) {
	a.closeCurrentPlayer()
	a.player = p
	a.resetPerVideoExtraState()
	a.applyPlayerPreferences(p)
	a.playbackWait = playbackWait{}
	a.playFailure = nil
	a.resetFailureUI()
	// A new episode starts with no flow yet, so the speed reads
	// neutral until the first sample a second later.
	a.speedAt = time.Time{}
	a.speedText = "—"
	a.speedLastLiveText = ""
	a.speedLastLiveAt = time.Time{}
	a.resumeAt, a.lastPosition = 0, 0
	a.resumeIssued = false
	a.panelOpen, a.panelTouched, a.panelSource = false, false, -1
	a.panelSkipOpen, a.panelWasShown, a.panelRevealEpisode, a.panelLastEpisodeKey = true, false, true, ""
	a.playerOverlay = playerOverlayState{}
	a.closePlayerPopovers()
	a.playerPointer = playerPointerState{}
	a.autoNextPending = false
	a.autoNextCanceled = false
	a.skipUndo = skipUndoState{}
	a.playerOSD = playerOSDState{}
	if a.muted {
		p.SetMuted(true)
	}
	a.episodeEnd = playbackEnd{}
	a.live.catchupProgram = nil
	a.playingDirectMPV = false
	a.playingDirectLive = false
	a.playingFile = false
	a.playingFilePath = ""
	a.playingName = ""
	a.clearPlayingMedia()
	a.clearPlayingSMB()
	a.localPlaylist = nil
	a.localPlaylistIdx = -1
	a.playingSource, a.playingEpisode = "", ""
	a.playingSourceIdx, a.playingEpisodeIdx = -1, -1
	a.playingStreams, a.playingStreamIdx = nil, 0
}

func (a *app) ensureProxy() (*proxy.Proxy, error) {
	if a.proxy != nil {
		return a.proxy, nil
	}
	p, err := proxy.Start(nil)
	if err != nil {
		return nil, err
	}
	a.proxy = p
	return p, nil
}

// openProxySession serves one playback stream on the shared loopback proxy
// using an isolated /s/<id>/... session so episode switches, line changes, and
// retries keep the existing upstream TCP/TLS connection pool warm while leaving
// the current player untouched until the replacement actually opens.
func (a *app) openProxySession(cfg proxy.SessionConfig, keepCurrent bool) bool {
	p, err := a.ensureProxy()
	if err != nil {
		a.status = "代理启动失败：" + err.Error()
		return false
	}
	oldSession := a.proxySession
	if !keepCurrent {
		a.closeCurrentPlayer()
		if oldSession != "" {
			p.RemoveSession(oldSession)
			a.proxySession = ""
			oldSession = ""
		}
	}
	sessID, localURL := p.RegisterSession(cfg)
	player, err := a.openMediaURL(localURL)
	if err != nil {
		p.RemoveSession(sessID)
		a.status = "无法打开：" + err.Error()
		a.syncNowPlaying()
		return false
	}
	a.adoptPlayer(player)
	if oldSession != "" && oldSession != sessID {
		p.RemoveSession(oldSession)
	}
	a.proxySession = sessID
	a.setSeekPreviewMedia(seekPreviewMedia{target: localURL})
	a.playingLive, a.playingDirect = false, false
	a.status = "正在播放"
	return true
}

// openPlaybackStream serves a stream through an isolated proxy session that
// preserves its filename extension and applies bounded range prefetch for
// non-HLS cloud-drive media.
func (a *app) openPlaybackStream(stream catalog.Stream, keepCurrent bool) bool {
	raw := strings.TrimSpace(stream.URL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		a.status = "请输入 http 或 https 播放地址"
		return false
	}
	return a.openProxySession(proxy.SessionConfig{
		URL:      raw,
		Headers:  stream.Headers,
		Filename: stream.Filename,
		Prefetch: !stream.IsHLS,
	}, keepCurrent)
}

func (a *app) openMediaURL(localURL string) (mediaPlayer, error) {
	if a.open != nil {
		vp, err := a.open(localURL)
		if err != nil {
			return nil, err
		}
		return wrapSystemPlayer(vp), nil
	}
	if a.openMPV != nil {
		return a.openMPV(localURL, mediaOpenOptions{})
	}
	return openMediaWithFallback(localURL, mediaOpenOptions{}, video.OpenURL)
}

func (a *app) openMediaFile(path string, subtitles []string) (mediaPlayer, error) {
	if a.openLocal != nil {
		vp, err := a.openLocal(path)
		if err != nil {
			return nil, err
		}
		return wrapSystemPlayer(vp), nil
	}
	opts := mediaOpenOptions{Subtitles: subtitles}
	if a.openMPV != nil {
		return a.openMPV(path, opts)
	}
	return openMediaWithFallback(path, opts, video.Open)
}

func mpvOpenOptionsForHeaders(headers map[string]string) mediaOpenOptions {
	var opts mediaOpenOptions
	if len(headers) == 0 {
		return opts
	}
	extra := make(map[string]string, len(headers))
	for k, v := range headers {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			continue
		}
		switch {
		case strings.EqualFold(k, "User-Agent"):
			opts.UserAgent = v
		case strings.EqualFold(k, "Referer"), strings.EqualFold(k, "Referrer"):
			opts.Referrer = v
		default:
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		opts.Headers = extra
	}
	return opts
}

// playDirectMPVURL opens non-HTTP streaming protocols (such as RTSP/RTMP)
// directly with mygo-player (libmpv) and passes per-stream headers natively.
func (a *app) playDirectMPVURL(raw string, headers map[string]string) bool {
	raw = strings.TrimSpace(raw)
	if a.proxy != nil && a.proxySession != "" {
		a.proxy.RemoveSession(a.proxySession)
		a.proxySession = ""
	}
	a.closeCurrentPlayer()
	opts := mpvOpenOptionsForHeaders(headers)
	var (
		player mediaPlayer
		err    error
	)
	if a.openMPV != nil {
		player, err = a.openMPV(raw, opts)
	} else {
		player, err = openNativePlayer(raw, opts)
	}
	if err != nil {
		a.status = "无法打开：" + err.Error()
		a.syncNowPlaying()
		return false
	}
	a.adoptPlayer(player)
	a.setSeekPreviewMedia(seekPreviewMedia{target: raw, opts: opts})
	a.playingLive, a.playingDirect, a.playingDirectMPV = false, false, true
	a.status = "正在播放"
	return true
}

// playURL opens HTTP media through the proxy. The caller publishes Now
// Playing after assigning the episode, channel or direct-play state.
func (a *app) playURL(raw string, headers map[string]string) bool {
	return a.openPlaybackURL(raw, headers, false)
}

// openPlaybackURL serves HTTP media on the shared loopback proxy so episode
// switches, line changes, and retries keep the upstream TCP/TLS connection pool
// warm. Replacement opens stage headers under an isolated /u?sid=... session so
// the current player stays unaffected until the new stream actually opens.
func (a *app) openPlaybackURL(raw string, headers map[string]string, keepCurrent bool) bool {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		a.status = "请输入 http 或 https 播放地址"
		return false
	}
	p, err := a.ensureProxy()
	if err != nil {
		a.status = "代理启动失败：" + err.Error()
		return false
	}
	oldSession := a.proxySession
	var sessID, localURL string
	if keepCurrent {
		sessID, localURL = p.RegisterWrapSession(raw, headers)
	} else {
		a.closeCurrentPlayer()
		if oldSession != "" {
			p.RemoveSession(oldSession)
			a.proxySession = ""
			oldSession = ""
		}
		p.SetHeadersFor(raw, headers)
		localURL = p.Wrap(raw)
	}
	player, err := a.openMediaURL(localURL)
	if err != nil {
		if sessID != "" {
			p.RemoveSession(sessID)
		}
		a.status = "无法打开：" + err.Error()
		a.syncNowPlaying()
		return false
	}
	a.adoptPlayer(player)
	if keepCurrent {
		p.SetHeadersFor(raw, headers)
	}
	if oldSession != "" && oldSession != sessID {
		p.RemoveSession(oldSession)
	}
	a.proxySession = sessID
	a.setSeekPreviewMedia(seekPreviewMedia{target: localURL})
	a.playingLive, a.playingDirect = false, false
	a.status = "正在播放"
	return true
}

func playbackHeaders(referer, ua string) map[string]string {
	h := map[string]string{}
	if v := strings.TrimSpace(referer); v != "" {
		h["Referer"] = v
	}
	if v := strings.TrimSpace(ua); v != "" {
		h["User-Agent"] = v
	}
	return h
}

// shouldHideOnClose reports whether closing the main window hides it
// instead of closing: macOS keeps the app running with no window, but a
// quit in progress must let the window close so the cleanup in close
// runs and the process can exit.
func shouldHideOnClose(goos string, quitting bool) bool {
	return goos == "darwin" && !quitting
}

// shouldShowOnActivate reports whether re-activating the app (a Dock
// icon click on macOS) brings the main window back: only when no window
// is visible, which is the state close-to-hide leaves behind.
func shouldShowOnActivate(goos string, hasVisibleWindows bool) bool {
	return goos == "darwin" && !hasVisibleWindows
}

// showMainWindow brings the main window forward: Restore un-minimizes
// it and Show shows and focuses it. A hidden window (macOS
// close-to-hide) comes back with its page and state intact. Without
// a real window (headless tests assign a zero Window) it is a no-op:
// Restore and Show wait on the MyGo event loop, which never runs
// there, so calling them would block forever.
func (a *app) showMainWindow() {
	if w := a.window; w != nil && a.windowReady {
		w.Restore()
		w.Show()
	}
}

// pauseForWindowHide pauses playback and saves progress when the main
// window hides instead of closing (macOS). The player and page state
// stay, so showing the window again resumes where playback left off;
// only the sound stops.
func (a *app) pauseForWindowHide() {
	if a.player != nil {
		if a.player.Playing() {
			a.player.Pause()
		}
		// Persist the current position once playback and any resume seek settle.
		if a.player.Ready() && a.player.Err() == nil && a.playFailure == nil &&
			a.resumeAt == 0 && !a.autoNextPending {
			a.recordHistory(a.player, time.Now())
		}
	}
	a.flushHistory()
	a.syncNowPlayingState()
}

func main() {
	// 看电视不走代理：片源、直播/电台流和海报都直连 CDN，不经过系统代理。
	applyDirectNetworkPolicy()
	// Portable first: with a data folder beside the exe, every path the app
	// touches (sources, preferences, cache, logs) resolves there, so the
	// folder can be zipped and handed to someone else as-is.
	usePortableDataDir()
	// One instance only, before touching any state: a file opened with
	// the app, or a qiuqiu:// link clicked, while qiuqiu runs must reach
	// the running instance instead of starting another one that would
	// read and write the same history. The second instance forwards its
	// command line to the first and exits here.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	// qiuqiu always uses a unified cinema dark appearance across all pages,
	// regardless of the OS light/dark setting.
	mygo.Theme.SetSource(mygo.ThemeDark)
	a := &app{autoNext: true, persist: true}
	a.initUpdates()
	a.notify = postNotification
	a.addRecent = mygo.App.AddRecentDocument
	a.nowPlaying = mygo.NowPlaying
	a.playbackPower.keepAwake = mygo.Power.KeepAwake
	// System entry points. All are registered before Run so a file or
	// link that launched the app is delivered too; the handlers queue
	// with deferUntilReady when the window does not exist yet.
	mygo.App.OnOpenFile(func(path string) {
		a.deferUntilReady(func() { a.openLocalFile(path) })
	})
	mygo.App.OnOpenURL(func(raw string) {
		a.deferUntilReady(func() { a.handleDeepLink(raw) })
	})
	mygo.App.OnNotificationClick(func(id string) {
		a.deferUntilReady(func() { a.handleNotificationClick(id) })
	})
	mygo.App.OnDidBecomeActive(func() { mygo.ClearNotifications() })
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		// The forwarded file or link reaches OnOpenFile/OnOpenURL
		// after this; bring the window forward first.
		a.showMainWindow()
	})
	// macOS close-to-hide: a quit closes every window through OnClose,
	// so track it here — set before the windows close, cleared if the
	// quit is canceled — and let the window close for real while it
	// runs. Clicking the Dock icon with no visible window brings the
	// hidden main window back.
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if shouldShowOnActivate(runtime.GOOS, hasVisibleWindows) {
			a.showMainWindow()
		}
	})
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) {
		a.handleMediaCommand(cmd, position)
	})
	// Claim the dianshi:// scheme for this install. It is declared in
	// mygo.json (urlSchemes), so the built .app lists it in Info.plist
	// and the Windows installer registers it; registering at launch
	// makes dianshi the default handler for it.
	// Development builds must not claim it: `mygo dev` runs a temporary
	// executable, and registering would point dianshi:// at that instead
	// of the installed app. The error is ignored: in `go run` there is
	// no bundle to declare it, and the app still works without being
	// the handler.
	if !mygo.IsDev() {
		_ = mygo.App.RegisterURLScheme("dianshi")
	}
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "电视",
			Width:           1120,
			Height:          760,
			MinWidth:        640,
			MinHeight:       420,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			BackgroundColor: "#0a0b0e",
			Vibrancy:        mygo.VibrancyGlass,
			Content:         ui.View(a.view),
		})
		a.window = win
		a.windowReady = true
		a.dispatch = win.Update
		a.watchUpdates()
		a.initDiscovery()
		a.restoreHistory()
		a.restoreFavorites()
		a.restoreMusicFavorites()
		a.restoreLiveState()
		a.restoreSearchHistory()
		a.restoreLatency()
		a.restoreSiteHealth()
		a.restoreTitleAliases()
		a.restorePreferences()
		a.restoreSeriesSkips()
		a.restoreSourceMemory()
		a.restorePanCredentials()
		a.restoreMediaServers()
		a.restoreSMB()
		a.restoreWebDAV()
		a.restoreOpenList()
		// MyGo can show the window on its first native query or update.
		a.restoreSavedSource()
		a.warmLiveSources()
		// DIANSHI_THUMB_TEST captures one still frame for a single URL, for
		// diagnosing the in-process live thumbnail pipeline.
		if testURL := strings.TrimSpace(os.Getenv("DIANSHI_THUMB_TEST")); testURL != "" {
			go func() {
				time.Sleep(4 * time.Second)
				a.captureChannelThumb(thumbRequest{key: "test", url: testURL})
				log.Printf("thumb-test: done")
			}()
		}
		// DIANSHI_START_TAB opens a section directly, for screenshots and
		// for launching straight into a habit: home, live, radio, music,
		// history, favorites, sources.
		if tab := strings.ToLower(strings.TrimSpace(os.Getenv("DIANSHI_START_TAB"))); tab != "" {
			type startEntry = struct {
				kind  routeKind
				label string
			}
			entries := append(append([]startEntry{}, tabs...), startEntry{routeAppearance, "外观"})
			for _, entry := range entries {
				if strings.Contains(strings.ToLower(entry.label), tab) || startTabName(entry.kind) == tab {
					// Keep it for the configuration apply that may still be in
					// flight, which otherwise resets the stack to the home page.
					a.startTab = int(entry.kind) + 1
					a.startTabAt = time.Now()
					a.nav = []routeKind{entry.kind}
					a.switchTab(entry.kind)
					// Session restore can still land a moment later and push its
					// own page, so hold the requested section for the first
					// seconds after launch.
					kind := entry.kind
					go func() {
						for i := 0; i < 7; i++ {
							time.Sleep(2500 * time.Millisecond)
							if a.closed || a.window == nil {
								return
							}
							a.window.Update(func() {
								a.startTab = int(kind) + 1
								a.startTabAt = time.Now()
								a.nav = []routeKind{kind}
								a.switchTab(kind)
							})
						}
					}()
					break
				}
			}
		}
		// DIANSHI_LIVE_CHANNEL names a station to start playing straight away,
		// DIANSHI_LIVE_PANEL=epg opens its schedule beside the picture, and
		// DIANSHI_REPLAY_PROBE=1 replays the latest finished programme, so the
		// catch-up flow can be captured without driving the mouse.
		if want := strings.TrimSpace(os.Getenv("DIANSHI_LIVE_CHANNEL")); want != "" {
			openEPG := strings.EqualFold(strings.TrimSpace(os.Getenv("DIANSHI_LIVE_PANEL")), "epg")
			probeReplay := strings.TrimSpace(os.Getenv("DIANSHI_REPLAY_PROBE")) == "1"
			go func() {
				for i := 0; i < 24; i++ {
					time.Sleep(1500 * time.Millisecond)
					if a.closed || a.window == nil {
						return
					}
					done := false
					a.window.Update(func() {
						if a.closed || len(a.live.channels) == 0 {
							return
						}
						target := strings.ToLower(want)
						for idx, ch := range a.live.channels {
							if !strings.Contains(strings.ToLower(ch.Name), target) {
								continue
							}
							a.playLiveChannel(idx, 0)
							if openEPG {
								a.panelOpen, a.panelTouched = true, true
								a.live.panelTab = 1
							}
							done = true
							return
						}
					})
					if !done {
						continue
					}
					if !probeReplay {
						return
					}
					// Wait for the schedule, then try the finished programmes
					// newest first until one really opens a replay stream.
					var guests []iptv.Program
					channel, stream := -1, 0
					for attempt := 0; attempt < 20 && len(guests) == 0; attempt++ {
						time.Sleep(1500 * time.Millisecond)
						if a.closed || a.window == nil {
							return
						}
						a.window.Update(func() {
							if a.closed || a.live.playingChannel < 0 {
								return
							}
							channel, stream = a.live.playingChannel, a.live.playingStream
							ch := a.live.channels[channel]
							progs := a.channelEPGPrograms(ch)
							now := a.liveNow()
							guests = guests[:0]
							for p := len(progs) - 1; p >= 0 && len(guests) < 6; p-- {
								if progs[p].EndedAt(now) {
									guests = append(guests, progs[p])
								}
							}
						})
					}
					probeLog(fmt.Sprintf("guests=%d channel=%d", len(guests), channel))
					for _, prog := range guests {
						if a.closed || a.window == nil {
							return
						}
						target := prog
						code, hasCode := "", false
						a.window.Update(func() {
							if a.closed || channel < 0 {
								return
							}
							code, hasCode = cntvCodeOf(a.live.channels[channel])
						})
						probeLog(fmt.Sprintf("guest %s %q code=%q ok=%v", target.Start.Format("15:04"), target.Title, code, hasCode))
						if !hasCode {
							continue
						}
						ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
						replay, _, err := iptv.ResolveCNTVReplay(ctx, a.live.epgClient, code, target.Start, target.Start)
						cancel()
						if err != nil {
							probeLog(fmt.Sprintf("  resolve failed: %v", err))
							continue
						}
						probeLog(fmt.Sprintf("  resolve ok: %s", replay))
						a.window.Update(func() {
							if a.closed {
								return
							}
							a.panelOpen, a.panelTouched = true, true
							a.live.panelTab = 1
							a.startCatchupPlayback(channel, stream, target, replay, nil)
						})
						for tick := 0; tick < 12; tick++ {
							time.Sleep(500 * time.Millisecond)
							live := false
							a.window.Update(func() { live = !a.closed && a.live.catchupProgram != nil })
							if live {
								probeLog("  replay is playing")
								return
							}
						}
						probeLog("  replay did not start")
					}
					return
				}
			}()
		}
		if runtime.GOOS == "windows" {
			win.SetWindowButtonsTheme(mygo.ThemeDark)
			fitMainWindow(win)
			win.OnUnmaximize(func() { win.Update(func() { fitMainWindow(win) }) })
		}
		a.setFullScreen(win.IsFullScreen())
		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if e == nil || len(e.Paths) == 0 {
				return
			}
			paths := append([]string(nil), e.Paths...)
			win.Update(func() {
				if !a.closed {
					a.handleDroppedFiles(paths)
				}
			})
		})
		win.OnEnterFullScreen(func() { win.Update(func() { a.setFullScreen(true) }) })
		win.OnLeaveFullScreen(func() {
			win.Update(func() {
				a.setFullScreen(false)
				if runtime.GOOS == "windows" {
					fitMainWindow(win)
				}
			})
		})
		// Library actions wait separately for the asynchronous restore.
		a.drainPending()
		win.OnClosed(a.close)
		// macOS: Cmd+W, the red button and the Close menu item hide
		// the window and keep the app in the Dock instead of
		// quitting; the heavy cleanup in close runs only on a real
		// quit (Cmd+Q), which OnBeforeQuit marks above. Playback
		// pauses and saves progress on hide so no sound plays on
		// in the background.
		win.OnClose(func(e *mygo.CloseEvent) {
			if !shouldHideOnClose(runtime.GOOS, a.quitting) {
				return
			}
			e.PreventDefault()
			win.Update(func() {
				a.pauseForWindowHide()
				win.Hide()
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// MyGo can center an oversized window outside the Windows work area or
// restore a saved rectangle that is only partially visible.
func fitMainWindow(win *mygo.Window) {
	if win.IsMaximized() || win.IsFullScreen() {
		return
	}
	bounds := win.Bounds()
	work := mygo.Screen.DisplayMatching(bounds).WorkArea
	if fitted := windowBoundsInWorkArea(bounds, work); fitted != bounds {
		win.SetBounds(fitted)
	}
}

func windowBoundsInWorkArea(bounds, work mygo.Rectangle) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return bounds
	}
	bounds.Width = min(bounds.Width, work.Width)
	bounds.Height = min(bounds.Height, work.Height)
	bounds.X = min(max(bounds.X, work.X), work.X+work.Width-bounds.Width)
	bounds.Y = min(max(bounds.Y, work.Y), work.Y+work.Height-bounds.Height)
	return bounds
}

// probeLog appends one line to the acceptance log used while checking the live
// replay flow headlessly.
func probeLog(line string) {
	path := strings.TrimSpace(os.Getenv("DIANSHI_REPLAY_PROBE_LOG"))
	if path == "" || line == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05"), line)
}
