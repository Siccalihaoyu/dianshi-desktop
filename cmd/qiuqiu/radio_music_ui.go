package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/config"
	"github.com/arixbit/qiuqiu-desktop/internal/library"
	"github.com/egoist/mygo/ui"
)

// musicHub is the 音乐 page's own state: the search box, the curated shelf and
// charts it pulled from the catalogue, the playlist currently open, and which
// track is playing.
type musicHub struct {
	query        string
	artists      []string
	artistsTried bool

	mu           sync.Mutex
	homeOnce     bool
	homeLoading  bool
	homeErr      string
	recommended  []musicPlaylist
	charts       []musicPlaylist

	openID      string
	openName    string
	openCover   string
	openCount   int
	openLoading bool
	openErr     string
	openTracks  []musicTrack

	searchQuery   string
	searchLoading bool
	searchTracks  []musicTrack

	playingID     string
	playingName   string
	playingArtist string
	playingCover  string
	loadingID     string
	note          string
	queue         []musicTrack
	hooksDone     bool
	ticking       bool
	lyricID       string
	lyricLoading  bool
	lyricLines    []lyricLine

	artistID      string
	artistName    string
	artistLoading bool
	artistErr     string
	artistInfo    musicArtist
	artistSongs   []musicTrack
	artistAlbums  []musicAlbum
	artistAll     bool

	// Player chrome: the stage can be minimised to a bar at the bottom of the
	// window, the queue can be opened over it, and playback honours a loop mode.
	mini          bool
	skipLeft      int // auto-skips left before a queue gives up
	queueRevealID  string // last track the queue scrolled to
	dotsID         string
	dotsSince      time.Time
	miniFadeUntil time.Time
	queueOpen     bool
	loopMode      int
	albumID       string
	album         musicAlbum
	albumTracks   []musicTrack
	albumLoading  bool
	albumErr      string
}

// musicArtistsEndpoint is the local helper's genre list: real artist names, so
// the 音乐 page has somewhere to start besides an empty search box.
const musicArtistsEndpoint = "http://127.0.0.1:18900/cms/song/api.php?ac=list&pg=1"

// ensureMusicArtists reads the artist rail once. The helper runs on loopback and
// answers in milliseconds; the timeout only protects the first paint when it is
// not running, in which case the page simply has no rail.
func (a *app) ensureMusicArtists() {
	if a.music.artistsTried {
		return
	}
	a.music.artistsTried = true
	client := &http.Client{Timeout: 900 * time.Millisecond}
	resp, err := client.Get(musicArtistsEndpoint)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var payload struct {
		Class []struct {
			Name string `json:"type_name"`
		} `json:"class"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return
	}
	seen := make(map[string]bool)
	for _, class := range payload.Class {
		name := strings.TrimSpace(class.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		a.music.artists = append(a.music.artists, name)
		if len(a.music.artists) >= 6 {
			break
		}
	}
}

// startTabName is the ASCII name DIANSHI_START_TAB accepts for a tab.
func startTabName(kind routeKind) string {
	switch kind {
	case routeHome:
		return "home"
	case routeLive:
		return "live"
	case routeRadio:
		return "radio"
	case routeMusic:
		return "music"
	case routeHistory:
		return "history"
	case routeFavorites:
		return "favorites"
	case routeSources:
		return "sources"
	case routeAppearance:
		return "appearance"
	}
	return ""
}

// radioView renders the channel browser on the radio groups alone.
func (a *app) radioView(c *ui.Context) {
	if !a.live.radioOnly {
		a.live.radioOnly = true
		a.live.group = ""
		a.live.resetLists = true
	}
	a.liveView(c)
}

// musicSiteHints recognize the music sites of an imported configuration, so the
// 音乐 page can list them and a music search can ignore every other site.
var musicSiteHints = []string{
	"music", "song", "kuwo", "kugou", "migu", "netease", "qqmusic", "yinyue",
	"音乐", "酷我", "酷狗", "咪咕", "网易云", "汽水",
}

func isMusicSite(site config.Site) bool {
	// Spider sites (drpy and friends) load their runtime from the upstream repo,
	// which 404s often enough that a music site built on one is a dead end. The
	// 音乐 page stays on plain JSON APIs that answer on their own.
	if site.Type != 1 {
		return false
	}
	text := strings.ToLower(site.Key + " " + site.Name + " " + site.API)
	for _, hint := range musicSiteHints {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}

// musicEntries lists the music sites of every reachable configuration.
func (a *app) musicEntries() []library.Entry {
	l := &a.library
	if l.root == nil {
		return nil
	}
	var entries []library.Entry
	seen := make(map[string]bool)
	for _, document := range l.reachableDocuments(nil) {
		for _, site := range document.doc.Sites {
			if site.Kind.Unsupported() {
				continue
			}
			if !isMusicSite(site) {
				continue
			}
			entry := library.Entry{Config: document.doc, Site: site, Line: document.line}
			if key := entry.Key(); !seen[key] {
				seen[key] = true
				entries = append(entries, entry)
			}
		}
	}
	return entries
}

// musicSkip keeps a music search on the music sites: every other entry of every
// reachable configuration is skipped by the library scan.
func (a *app) musicSkip() map[string]bool {
	l := &a.library
	if l.root == nil {
		return nil
	}
	skip := make(map[string]bool)
	keep := make(map[string]bool)
	for _, entry := range a.musicEntries() {
		keep[entry.Key()] = true
	}
	for _, document := range l.reachableDocuments(nil) {
		for _, site := range document.doc.Sites {
			entry := library.Entry{Config: document.doc, Site: site, Line: document.line}
			if key := entry.Key(); !keep[key] {
				skip[key] = true
			}
		}
	}
	if len(keep) == 0 {
		return nil
	}
	return skip
}

// searchMusic searches only the music sites, then shows the shared result page.
func (a *app) searchMusic(raw string) {
	query := strings.TrimSpace(raw)
	if query == "" {
		a.setNotice("请输入歌名、歌手或 MV 名称")
		return
	}
	if a.library.root == nil {
		a.setNotice("请先添加片源，再搜索音乐")
		return
	}
	skip := a.musicSkip()
	if skip == nil {
		a.setNotice("当前片源里没有识别到音乐站点")
		return
	}
	if err := a.searchHistory.record(query); err != nil {
		a.status = "搜索记录保存失败：" + err.Error()
	}
	a.pendingLibrary = nil
	a.focusSearchGrid = true
	a.cancelJob(jobTitle)
	for len(a.nav) > 1 {
		a.pop()
	}
	a.push(routeSearch)
	a.browser.query = query
	a.library.search.skipOverride = skip
	a.startScan(&a.library.search, query, false)
}

// musicView is the 音乐 page: the curated shelf, a playlist's track list, or the
// result of a search, all on one surface.
func (a *app) musicView(c *ui.Context) {
	p := paletteFor(c)
	// The cross-link to live music stations needs the playlist in memory; load it
	// in the background the first time this page is opened.
	if len(a.live.channels) == 0 && len(a.live.sources) > 0 && !a.running(jobLive) {
		index := a.live.selectedSource
		if index < 0 {
			index = 0
		}
		a.loadLiveSource(index)
	}
	a.ensureMusicHome()
	a.musicTestHooks()
	a.music.mu.Lock()
	open := a.music.openID
	artist := a.music.artistID
	album := a.music.albumID
	a.music.mu.Unlock()
	if album != "" {
		a.musicAlbumView(c, p)
		return
	}
	if artist != "" {
		a.musicArtistView(c, p)
		return
	}
	if open != "" {
		a.musicPlaylistView(c, p)
		return
	}
	a.musicHomeView(c, p)
}

// musicArtistCircle is one artist in the circular shelf: a gradient disc with the
// first character of the name, the way a streaming app shows artists it has no
// portrait for.
func (a *app) musicArtistCircle(c *ui.Context, artist string) {
	p := paletteFor(c)
	tintA, tintB := musicCoverTints(artist)
	cell := ui.Column(c.Key("music-artist-"+artist)).Width(88).Height(106).Shrink(0).Gap(7).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("搜索 " + artist).Tooltip("搜索 " + artist + " 的歌")
	cell.Children(func() {
		disc := ui.Box(c).Size(80, 80).Radius(40).Clip()
		disc.Background(tintA).LinearGradient(ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: tintA, At: 0},
				{Color: tintB, At: 1},
			},
		})
		disc.Children(func() {
			initial := "♪"
			for _, r := range artist {
				initial = string(r)
				break
			}
			ui.Text(c, initial).FontSize(30).Bold().TextColor(ui.RGBA(255, 255, 255, 0.92)).PassThrough()
		})
		ui.Text(c, artist).FontSize(11.5).TextColor(p.textMuted).SingleLine().MaxWidth(86)
	})
	applyPressPose(cell)
	if cell.Clicked() {
		a.music.query = artist
		a.searchMusic(artist)
	}
}

// musicSiteCard is a cover-first tile in the 音乐 page: artwork band, title, and a
// floating play affordance, closer to a streaming app shelf than a settings row.
func (a *app) musicSiteCard(c *ui.Context, entry library.Entry, index int) {
	p := paletteFor(c)
	card := ui.Column(c.Key(fmt.Sprintf("music-site-%d", index))).Grow(1).MinWidth(0).
		Radius(16).Clip().Cursor(ui.CursorPointer).Label("进入 " + entry.Label())
	applyInteractiveSurface(card, p, 16, card.Hovered())
	tintA, tintB := musicCoverTints(entry.Label())
	card.Children(func() {
		cover := ui.Box(c).FillWidth().Height(124).Clip().LinearGradient(ui.LinearGradient{
			Angle: 135,
			Stops: []ui.GradientStop{
				{Color: tintA, At: 0},
				{Color: tintB, At: 1},
			},
		})
		cover.Children(func() {
			ui.Icon(c, navIconMusic).Size(46, 46).TextColor(ui.RGBA(255, 255, 255, 0.86)).
				Absolute().Top(24).Left(22).PassThrough()
			ui.Text(c, entry.Label()).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.72)).
				Absolute().Bottom(10).Left(22).Right(22).SingleLine().PassThrough()
		})
		ui.Row(c).FillWidth().Padding(12, 15, 13, 15).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				title := "音乐站点"
				if entry.Site.Type == 1 {
					title = "歌曲与 MV 全集"
				} else if entry.Site.Type == 0 && entry.Site.API != "" {
					title = "网页接口站点"
				}
				ui.Text(c, title).FontSize(14.5).Bold().TextColor(p.text).SingleLine()
				ui.Text(c, "点开即听").FontSize(11.5).TextColor(p.textFaint).SingleLine()
			})
			play := ui.Box(c).Size(36, 36).Radius(18).Center().Shrink(0).Background(p.accent)
			play.Children(func() {
				ui.Icon(c, iconPlay).Size(15, 15).TextColor(ui.RGBA(16, 14, 10, 1)).PassThrough()
			})
		})
	})
	if card.Clicked() {
		a.openSite(entry)
	}
}

// musicCoverTints derives a stable two-stop cover gradient from the site name.
func musicCoverTints(name string) (ui.Color, ui.Color) {
	pairs := [...][6]uint8{
		{232, 154, 74, 120, 48, 96},   // amber → plum
		{64, 120, 160, 28, 62, 96},    // steel blue → deep navy
		{150, 92, 168, 62, 40, 96},    // violet → indigo
		{70, 140, 120, 26, 74, 72},    // jade → forest
		{190, 96, 96, 104, 36, 60},    // brick → wine
		{96, 108, 168, 40, 44, 92},    // periwinkle → slate
	}
	var hash uint32 = 2166136261
	for _, r := range name {
		hash ^= uint32(r)
		hash *= 16777619
	}
	pair := pairs[hash%uint32(len(pairs))]
	return ui.RGBA(pair[0], pair[1], pair[2], 0.95), ui.RGBA(pair[3], pair[4], pair[5], 0.98)
}

// musicRadioCrossLink hands the listener over to 电台 when they want live music
// stations instead of songs on demand.
func (a *app) musicRadioCrossLink(c *ui.Context) {
	p := paletteFor(c)
	const musicGroup = "04 电台·音乐"
	count := 0
	for _, channel := range a.live.channels {
		if channel.Group == musicGroup {
			count++
		}
	}
	if count == 0 {
		return
	}
	row := ui.Row(c.Key("music-radio-cross")).FillWidth().Padding(13, 15, 13, 15).Gap(12).
		Radius(14).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("去电台听音乐台")
	row.Background(row.AnimateColor("music-cross-bg", p.accentPillBg, animColor)).
		Border(1, p.accentPillBorder)
	applyPressPose(row)
	row.Children(func() {
		ui.Icon(c, navIconRadio).Size(18, 18).TextColor(p.accentLightText).Shrink(0)
		ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, "电台里的音乐台").FontSize(13.5).Bold().TextColor(p.text).SingleLine()
			ui.Text(c, fmt.Sprintf("%d 个 24 小时音乐台，点开就能听", count)).FontSize(11.5).
				TextColor(p.textMuted).SingleLine().FontFeatures("tnum")
		})
		ui.Text(c, "去听 →").FontSize(12.5).TextColor(p.accentLightText).Shrink(0)
	})
	if row.Clicked() {
		a.switchTab(routeRadio)
		a.live.group = musicGroup
		a.live.resetLists = true
	}
}



