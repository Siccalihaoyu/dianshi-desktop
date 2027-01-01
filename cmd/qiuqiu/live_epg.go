package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo/ui"
)

const liveGroupFavorites = "\x00favorites"

// liveGroupCatchup is the virtual group that lists only the channels whose
// playlist advertises replay (catchup) metadata: those are the ones whose past
// programmes can actually be watched again.
const liveGroupCatchup = "\x00catchup"

type liveLastChannel struct {
	SourceName  string    `json:"source_name,omitempty"`
	SourceURL   string    `json:"source_url,omitempty"`
	ChannelName string    `json:"channel_name"`
	Group       string    `json:"group,omitempty"`
	Logo        string    `json:"logo,omitempty"`
	StreamIndex int       `json:"stream_index,omitempty"`
	Updated     time.Time `json:"updated"`
}

type livePersistedState struct {
	Favorites []string         `json:"favorites,omitempty"`
	Last      *liveLastChannel `json:"last,omitempty"`
}

type liveStateStore struct {
	path      string
	favorites []string
	favSet    map[string]int // key -> order index for stable pinned sorting
	version   uint64
	last      *liveLastChannel
}

func liveFavoriteKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *liveStateStore) rebuildIndex() {
	if len(s.favorites) == 0 {
		s.favSet = nil
		return
	}
	s.favSet = make(map[string]int, len(s.favorites))
	clean := s.favorites[:0]
	for _, raw := range s.favorites {
		k := liveFavoriteKey(raw)
		if k == "" {
			continue
		}
		if _, dup := s.favSet[k]; dup {
			continue
		}
		s.favSet[k] = len(clean)
		clean = append(clean, k)
	}
	s.favorites = clean
}

func (s *liveStateStore) isFavorite(name string) bool {
	if len(s.favSet) == 0 {
		return false
	}
	_, ok := s.favSet[liveFavoriteKey(name)]
	return ok
}

func (s *liveStateStore) favoriteRank(name string) (int, bool) {
	if len(s.favSet) == 0 {
		return 0, false
	}
	rank, ok := s.favSet[liveFavoriteKey(name)]
	return rank, ok
}

func (s *liveStateStore) toggleFavorite(name string) bool {
	k := liveFavoriteKey(name)
	if k == "" {
		return false
	}
	s.version++
	if _, exists := s.favSet[k]; exists {
		s.favorites = slices.DeleteFunc(s.favorites, func(v string) bool { return liveFavoriteKey(v) == k })
		s.rebuildIndex()
		return false
	}
	s.favorites = append([]string{k}, s.favorites...)
	s.rebuildIndex()
	return true
}

func readLiveState(path string) (livePersistedState, error) {
	return readJSONFile[livePersistedState](path, "读取直播收藏与历史")
}

func (a *app) restoreLiveState() {
	sourcePath, err := savedSourcePath()
	if err != nil {
		return
	}
	path := filepath.Join(filepath.Dir(sourcePath), "live_state.json")
	a.live.state.path = path
	st, err := readLiveState(path)
	if err != nil {
		a.status = err.Error()
		return
	}
	a.live.state.favorites = st.Favorites
	a.live.state.last = st.Last
	a.live.state.rebuildIndex()
	a.live.state.version++
}

func (a *app) saveLiveState() {
	s := &a.live.state
	if s.path == "" {
		return
	}
	payload := livePersistedState{
		Favorites: s.favorites,
		Last:      s.last,
	}
	if err := writeJSONFile(s.path, payload); err != nil {
		a.status = "保存直播状态失败：" + err.Error()
	}
}

func (a *app) toggleLiveChannelFavorite(ch iptv.Channel) {
	added := a.live.state.toggleFavorite(ch.Name)
	a.saveLiveState()
	if added {
		a.setNotice("已收藏并置顶频道：" + ch.Name)
		if a.playingLive {
			a.showPlayerOSD("已收藏频道")
		}
	} else {
		if len(a.live.state.favorites) == 0 && a.live.group == liveGroupFavorites {
			a.live.group = ""
			a.live.resetLists = true
		}
		a.setNotice("已取消收藏：" + ch.Name)
		if a.playingLive {
			a.showPlayerOSD("已取消收藏")
		}
	}
}

func (a *app) recordLastLiveChannel(index, streamIndex int) {
	if index < 0 || index >= len(a.live.channels) {
		return
	}
	ch := a.live.channels[index]
	var srcName, srcURL string
	if a.live.selectedSource >= 0 && a.live.selectedSource < len(a.live.sources) {
		srcName = a.live.sources[a.live.selectedSource].Name
		srcURL = a.live.sources[a.live.selectedSource].URL
	}
	a.live.state.last = &liveLastChannel{
		SourceName:  srcName,
		SourceURL:   srcURL,
		ChannelName: ch.Name,
		Group:       ch.Group,
		Logo:        ch.Logo,
		StreamIndex: streamIndex,
		Updated:     a.liveNow(),
	}
	a.saveLiveState()
}

func (a *app) findLiveChannelByName(name string) int {
	key := liveFavoriteKey(name)
	if key == "" {
		return -1
	}
	for i, ch := range a.live.channels {
		if liveFavoriteKey(ch.Name) == key {
			return i
		}
	}
	return -1
}

func liveSourceMatches(src iptv.Source, last *liveLastChannel) bool {
	if last == nil {
		return false
	}
	if last.SourceURL != "" {
		return src.URL == last.SourceURL
	}
	return src.URL == "" && last.SourceName != "" && src.Name == last.SourceName
}

// lastLiveChannelTarget returns either an already loaded channel or a source
// to load first. Only older records without a source can match by name alone.
func (a *app) lastLiveChannelTarget(last *liveLastChannel) (source, channel int) {
	if last == nil || strings.TrimSpace(last.ChannelName) == "" {
		return -1, -1
	}
	if last.SourceURL == "" && last.SourceName == "" {
		return -1, a.findLiveChannelByName(last.ChannelName)
	}
	for i, src := range a.live.sources {
		if !liveSourceMatches(src, last) {
			continue
		}
		if i == a.live.selectedSource && len(a.live.channels) > 0 {
			return -1, a.findLiveChannelByName(last.ChannelName)
		}
		return i, -1
	}
	return -1, -1
}

func (a *app) resumeLastLiveChannel() {
	last := a.live.state.last
	if last == nil || strings.TrimSpace(last.ChannelName) == "" {
		return
	}
	play := func(idx int) {
		streamIdx := last.StreamIndex
		if streamIdx < 0 || streamIdx >= len(a.live.channels[idx].Streams) {
			streamIdx = 0
		}
		a.playLiveChannel(idx, streamIdx)
	}
	source, channel := a.lastLiveChannelTarget(last)
	if channel >= 0 {
		play(channel)
		return
	}
	// If the channel lives in another source, load that source and resume on arrival.
	if source >= 0 {
		a.prepareExternalPlayback()
		playGen := a.jobGen(jobPlay)
		a.loadLiveSourceThen(source, func() {
			if playGen != a.jobGen(jobPlay) {
				return
			}
			idx := a.findLiveChannelByName(last.ChannelName)
			if idx < 0 {
				a.setNotice("该直播源中已找不到频道：" + last.ChannelName)
				return
			}
			play(idx)
		})
		return
	}
	a.setNotice("当前直播源中未找到上次观看的频道：" + last.ChannelName)
}

// --- Channel Logo Rendering ---

func channelMonogram(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return "TV"
	}
	// Keep short ASCII prefixes like "CCTV", "BTV", or first 2 CJK runes.
	var ascii []byte
	for i := 0; i < len(s) && len(ascii) < 4; i++ {
		ch := s[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			ascii = append(ascii, ch)
		} else if len(ascii) > 0 {
			break
		} else {
			break
		}
	}
	if len(ascii) >= 2 {
		return strings.ToUpper(string(ascii))
	}
	var b strings.Builder
	count := 0
	for len(s) > 0 && count < 2 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		if r == ' ' || r == '-' || r == '_' {
			continue
		}
		b.WriteRune(r)
		count++
	}
	if b.Len() == 0 {
		return "TV"
	}
	return b.String()
}

func (a *app) renderChannelLogo(c *ui.Context, ch iptv.Channel, size float32) {
	bg, fg := channelMonogramTint(ch.Name)
	box := ui.Box(c).Size(size, size).Radius(8).Clip().Background(bg).Center()
	box.Children(func() {
		if src := a.poster(c, ch.Logo); src != nil {
			ui.Image(c, src).Fill().Fit(ui.Contain).Padding(3)
			return
		}
		fontSize := float32(11)
		if size < 30 {
			fontSize = 9
		}
		ui.Text(c, channelMonogram(ch.Name)).FontSize(fontSize).Bold().TextColor(fg).SingleLine()
	})
}

// channelLogoPlate fills the whole cover slot with the station's own mark when
// there is no frame to show. Radio never has a picture, and a centred logo
// reads as a deliberate tile instead of a missing image.
func (a *app) channelLogoPlate(c *ui.Context, ch iptv.Channel, w, h float32, mark string) {
	p := paletteFor(c)
	tr, tg, tb := channelTintRGB(ch.Name)
	bmp := a.channelLogoBitmap(ch.Name)
	var src ui.ImageSource
	if bmp == nil {
		src = a.poster(c, ch.Logo)
	}
	tintAlpha := float32(0.14)
	if bmp != nil || src != nil {
		tintAlpha = 0.05
	}
	ui.Box(c).Size(w, h).Radius(7).Clip().Background(p.surfaceSubtle).Border(1, p.border).Center().Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(tr, tg, tb, tintAlpha)).PassThrough()
		if bmp != nil {
			ui.Image(c, bmp).Size(w*0.74, h*0.74).Fit(ui.Contain).PassThrough()
			return
		}
		if src != nil {
			ui.Image(c, src).Size(w*0.52, h*0.62).Fit(ui.Contain).PassThrough()
			return
		}
		size := float32(16)
		if n := len([]rune(mark)); n > 6 {
			size = 12
		}
		ui.Text(c, mark).FontSize(size).Bold().TextColor(ui.RGBA(tr, tg, tb, 0.92)).SingleLine().PassThrough()
	})
}

// channelTintRGB derives a stable, muted hue from the channel name.
func channelTintRGB(name string) (uint8, uint8, uint8) {
	type tint struct{ r, g, b uint8 }
	tints := [...]tint{
		{232, 184, 107}, // amber
		{140, 191, 199}, // teal
		{158, 173, 222}, // indigo
		{222, 158, 168}, // rose
		{173, 204, 158}, // moss
		{194, 168, 224}, // violet
		{219, 194, 148}, // sand
		{153, 199, 224}, // sky
	}
	var hash uint32 = 2166136261
	for _, r := range name {
		hash ^= uint32(r)
		hash *= 16777619
	}
	t := tints[hash%uint32(len(tints))]
	return t.r, t.g, t.b
}

// channelMonogramTint gives every logo-less channel a stable, muted tile colour
// derived from its name, so a wall of cards reads as a design system instead of
// a row of identical grey squares.
func channelMonogramTint(name string) (ui.Color, ui.Color) {
	r, g, b := channelTintRGB(name)
	return ui.RGBA(r, g, b, 0.14), ui.RGBA(r, g, b, 0.92)
}

// --- EPG & Catchup ---

// isLiveStream reports whether playback is a real-time live broadcast
// rather than a seekable catchup replay or on-demand video.
func (a *app) isLiveStream() bool {
	if a.playingLive {
		return a.live.catchupProgram == nil
	}
	return a.playingDirectLive
}

func (a *app) liveNow() time.Time {
	if a.live.nowFn != nil {
		return a.live.nowFn()
	}
	return time.Now()
}

func (a *app) activeEPGURL() string {
	if a.live.epgURL != "" {
		return a.live.epgURL
	}
	if a.live.selectedSource >= 0 && a.live.selectedSource < len(a.live.sources) {
		return strings.TrimSpace(a.live.sources[a.live.selectedSource].EPG)
	}
	return ""
}

func (a *app) ensureEPGLoaded() {
	epgURL := a.activeEPGURL()
	if epgURL == "" || iptv.IsTemplateEPG(epgURL) {
		return
	}
	if a.live.xmltvCache != nil && a.live.xmltvCache[epgURL] != nil {
		return
	}
	var headers map[string]string
	if a.live.selectedSource >= 0 && a.live.selectedSource < len(a.live.sources) {
		headers = a.live.sources[a.live.selectedSource].Headers
	}
	client := a.live.epgClient
	a.live.diypLoadingKey = ""
	a.live.epgErr = ""
	a.run(jobEPG, "", func(ctx context.Context) (jobResult, error) {
		epg, err := iptv.FetchXMLTV(ctx, client, epgURL, headers)
		if err != nil {
			return jobResult{}, err
		}
		return jobResult{apply: func() {
			if a.live.xmltvCache == nil {
				a.live.xmltvCache = map[string]*iptv.EPG{}
			}
			a.live.xmltvCache[epgURL] = epg
			a.live.epgErr = ""
		}}, nil
	}, func(err error) {
		a.live.epgErr = err.Error()
	})
}

func (a *app) ensureChannelDIYPEPG(ch iptv.Channel) {
	epgURL := a.activeEPGURL()
	if epgURL == "" || !iptv.IsTemplateEPG(epgURL) {
		return
	}
	now := a.liveNow()
	key := diypCacheKey(epgURL, ch, now)
	if a.live.diypCache != nil {
		if _, ok := a.live.diypCache[key]; ok {
			a.live.epgErr = ""
			return
		}
	}
	if a.live.diypLoadingKey == key && a.running(jobEPG) {
		return
	}
	a.live.diypLoadingKey = key
	a.live.epgErr = ""
	var headers map[string]string
	if a.live.selectedSource >= 0 && a.live.selectedSource < len(a.live.sources) {
		headers = a.live.sources[a.live.selectedSource].Headers
	}
	client := a.live.epgClient
	a.run(jobEPG, "", func(ctx context.Context) (jobResult, error) {
		progs, err := iptv.FetchDIYPChannel(ctx, client, epgURL, ch, now, headers)
		if err != nil {
			return jobResult{}, err
		}
		return jobResult{apply: func() {
			if a.live.diypLoadingKey == key {
				a.live.diypLoadingKey = ""
			}
			if a.live.diypCache == nil {
				a.live.diypCache = map[string][]iptv.Program{}
			}
			a.live.diypCache[key] = progs
			a.live.epgErr = ""
		}}, nil
	}, func(err error) {
		if a.live.diypLoadingKey == key {
			a.live.diypLoadingKey = ""
		}
		a.live.epgErr = err.Error()
	})
}

func diypCacheKey(epgURL string, ch iptv.Channel, day time.Time) string {
	return epgURL + "\x00" + liveFavoriteKey(ch.Name) + "\x00" + day.Local().Format("2006-01-02")
}

// replayDay resolves the day the schedule panel is showing: today, or an
// earlier day while browsing the replay window.
func (a *app) replayDay() time.Time {
	now := a.liveNow()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	offset := a.live.replayDayOffset
	if offset < 0 {
		offset = 0
	}
	return day.AddDate(0, 0, -offset)
}

func (a *app) channelEPGPrograms(ch iptv.Channel) []iptv.Program {
	progs := a.sourceEPGPrograms(ch, a.replayDay())
	if len(progs) > 0 {
		return progs
	}
	return a.cntvPrograms(ch, a.replayDay())
}

// sourceEPGPrograms reads the programme guide the playlist's own EPG URL
// provides, which is empty for playlists that ship no EPG or an unreachable one.
func (a *app) sourceEPGPrograms(ch iptv.Channel, day time.Time) []iptv.Program {
	epgURL := a.activeEPGURL()
	if epgURL == "" {
		return nil
	}
	now := a.liveNow()
	if iptv.IsTemplateEPG(epgURL) {
		if a.live.diypCache != nil {
			return a.live.diypCache[diypCacheKey(epgURL, ch, now)]
		}
		return nil
	}
	if a.live.xmltvCache != nil {
		if guide := a.live.xmltvCache[epgURL]; guide != nil {
			return guide.ProgramsForDay(ch, day)
		}
	}
	return nil
}

func (a *app) channelEPGCurrent(ch iptv.Channel) (current, next *iptv.Program) {
	now := a.liveNow()
	if cur, nxt := a.sourceEPGCurrent(ch); cur != nil {
		return cur, nxt
	}
	if progs := a.cntvPrograms(ch, now); len(progs) > 0 {
		return iptv.CurrentAndNextPrograms(progs, now)
	}
	return nil, nil
}

// sourceEPGCurrent reports the current and next programme from the playlist's
// own EPG URL.
func (a *app) sourceEPGCurrent(ch iptv.Channel) (current, next *iptv.Program) {
	epgURL := a.activeEPGURL()
	if epgURL == "" {
		return nil, nil
	}
	now := a.liveNow()
	if iptv.IsTemplateEPG(epgURL) {
		if a.live.diypCache != nil {
			return iptv.CurrentAndNextPrograms(a.live.diypCache[diypCacheKey(epgURL, ch, now)], now)
		}
		return nil, nil
	}
	if a.live.xmltvCache != nil {
		if guide := a.live.xmltvCache[epgURL]; guide != nil {
			return guide.CurrentAndNext(ch, now)
		}
	}
	return nil, nil
}

func (a *app) playCatchupProgram(channelIndex, streamIndex int, prog iptv.Program) bool {
	if channelIndex < 0 || channelIndex >= len(a.live.channels) {
		return false
	}
	ch := a.live.channels[channelIndex]
	if streamIndex < 0 || streamIndex >= len(ch.Streams) {
		streamIndex = 0
	}
	replayURL, ok := iptv.CatchupURL(ch, streamIndex, prog, a.liveNow())
	if !ok {
		// The playlist has no catchup metadata for this channel; fall back to
		// the CCTV web schedule, which still holds seven days of the programme.
		if _, isCNTV := cntvCodeOf(ch); isCNTV {
			return a.playCNTVReplay(channelIndex, streamIndex, prog)
		}
		a.setNotice("该频道暂不支持回看或节目已超出回看天数")
		return false
	}
	return a.startCatchupPlayback(channelIndex, streamIndex, prog, replayURL, ch.Streams[streamIndex].Headers)
}

// startCatchupPlayback opens a resolved replay address and marks it as the
// current, seekable playback instead of a live stream.
func (a *app) startCatchupPlayback(channelIndex, streamIndex int, prog iptv.Program, replayURL string, headers map[string]string) bool {
	ch := a.live.channels[channelIndex]
	if streamIndex < 0 || streamIndex >= len(ch.Streams) {
		streamIndex = 0
	}
	a.prepareExternalPlayback()
	a.cancelJob(jobLive)
	started := time.Now()
	var opened bool
	lower := strings.ToLower(replayURL)
	if (strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtmp://")) && (mpvBackendSupported() || a.openMPV != nil) {
		opened = a.playDirectMPVURL(replayURL, headers)
	} else {
		opened = a.playURL(replayURL, headers)
	}
	if !opened {
		return false
	}
	a.playingLive = true
	a.live.playingChannel, a.live.playingStream = channelIndex, streamIndex
	a.live.started = started
	cp := prog
	a.live.catchupProgram = &cp
	a.syncNowPlaying()
	a.showPlayerOSD("开始回看：" + prog.Title)
	return true
}

// replayDayChips renders the replay window's dates above the programme list so
// the last seven days stay reachable instead of only today.
func (a *app) replayDayChips(c *ui.Context, ch iptv.Channel, days int, pad float32) {
	if days <= 0 {
		return
	}
	today := a.liveNow()
	base := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	ui.Row(c.Key("epg-days")).FillWidth().Padding(0, pad, 8, pad).Gap(6).Children(func() {
		for offset := 0; offset < days; offset++ {
			d := base.AddDate(0, 0, -offset)
			label := d.Format("01-02")
			switch offset {
			case 0:
				label = "今天"
			case 1:
				label = "昨天"
			case 2:
				label = "前天"
			}
			key := fmt.Sprintf("epg-day-%d", offset)
			selected := a.live.replayDayOffset == offset
			btn := ui.ButtonBase(c.Key(key)).Padding(5, 9).Radius(8).Center().Cursor(ui.CursorPointer).
				Label(label).Tooltip(d.Format("2006-01-02") + " 节目单")
			bg := ui.RGBA(255, 255, 255, 0.06)
			border := ui.RGBA(255, 255, 255, 0.12)
			if selected {
				bg = playerCoralSoft
				border = playerCoralBorder
			} else if btn.Hovered() {
				bg = ui.RGBA(255, 255, 255, 0.14)
			}
			btn.Background(btn.AnimateColor("epgday-bg-"+label, bg, animColor)).Border(1, border)
			applyPressPose(btn)
			btn.Children(func() {
				color := playerMutedText
				if selected {
					color = playerText
				}
				ui.Text(c, label).FontSize(11).Bold().TextColor(color).SingleLine().PassThrough()
			})
			if btn.Clicked() && !selected {
				a.live.replayDayOffset = offset
			}
		}
	})
}

// panelChannelEPG renders the current channel's daily program schedule and
// clickable catchup replay buttons for past broadcasts.
func (a *app) panelChannelEPG(c *ui.Context, pad float32) {
	live := &a.live
	if live.playingChannel < 0 || live.playingChannel >= len(live.channels) {
		return
	}
	ch := live.channels[live.playingChannel]
	day := a.replayDay()
	a.ensureCNTVGuide(ch, day)
	a.ensureCNTVIndex(ch, day)
	if days := a.panelReplayDays(ch); days > 0 {
		a.replayDayChips(c, ch, days, pad)
	}
	progs := a.channelEPGPrograms(ch)
	if len(progs) == 0 {
		loading, reason := a.cntvGuideStatus(ch, day)
		epgURL := a.activeEPGURL()
		ui.Box(c).FillWidth().Padding(0, pad).Children(func() {
			switch {
			case loading || a.running(jobEPG):
				ui.Text(c, "正在加载节目单…").FontSize(13).TextColor(ui.RGBA(248, 249, 255, 0.75))
			case reason != "":
				ui.Text(c, reason).FontSize(12).TextColor(ui.RGB(255, 166, 130))
			case live.epgErr != "":
				ui.Text(c, "节目单加载失败："+live.epgErr).FontSize(12).TextColor(ui.RGB(255, 166, 130))
			case epgURL == "":
				ui.Text(c, "当前直播源未提供 EPG 节目单地址。").FontSize(13).TextColor(ui.RGBA(248, 249, 255, 0.72))
			default:
				ui.Text(c, "暂无该频道当日节目单").FontSize(13).TextColor(ui.RGBA(248, 249, 255, 0.72))
			}
		})
		return
	}
	now := a.liveNow()
	scrollOuterRight, scrollContentRight := panelScrollInsets(pad)
	ui.Box(c).FillWidth().Grow(1).MinHeight(0).Padding(0, scrollOuterRight, 0, 0).Children(func() {
		ui.Scroll(c).FillWidth().FillHeight().Padding(0, scrollContentRight, 0, pad).Gap(6).ScrollbarStyle(panelScrollbar).KeepScrollbars(true).Children(func() {
			// The replay buttons appear only for the slots the platform really
			// published on demand; while that is still being checked the list
			// says so instead of showing buttons that would fail.
			if a.cntvIndexPending(ch, day) {
				ui.Row(c).FillWidth().Padding(2, 4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "正在核对可回看的节目…").FontSize(11).TextColor(playerMutedText).SingleLine()
				})
			}
			for i, prog := range progs {
				isLive := prog.LiveAt(now)
				isCatchup := live.catchupProgram != nil && live.catchupProgram.Start.Equal(prog.Start) && live.catchupProgram.Title == prog.Title
				replayURL, canReplay := a.programReplay(ch, day, prog, now)
				bg := ui.RGBA(255, 255, 255, 0.05)
				border := ui.RGBA(255, 255, 255, 0.08)
				if isLive || isCatchup {
					bg = playerCoralSoft
					border = playerCoralBorder
				}
				ui.Row(c.Key(fmt.Sprintf("epg-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(11).
					AlignItems(ui.Center).
					Background(bg).Border(1, border).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, prog.TimeRange()).FontSize(11).TextColor(playerMutedText).SingleLine()
							if isCatchup {
								ui.Text(c, "回看中").FontSize(10).Bold().TextColor(ui.RGB(255, 198, 130)).SingleLine()
							} else if isLive {
								ui.Text(c, "播出中").FontSize(10).Bold().TextColor(ui.RGB(142, 230, 178)).SingleLine()
							}
						})
						title := ui.Text(c, prog.Title).FontSize(12.5).SingleLine()
						if isLive || isCatchup {
							title.Bold()
						}
					})
					if canReplay {
						if playerPopoverSmallChip(c, "回看", "回看 "+prog.Title, "回看 "+prog.Title).Clicked() {
							if replayURL != "" {
								a.startCatchupPlayback(live.playingChannel, live.playingStream, prog, replayURL, nil)
							} else {
								a.playCatchupProgram(live.playingChannel, live.playingStream, prog)
							}
						}
					}
				})
			}
		})
	})
}

func (a *app) liveLastResumeBar(c *ui.Context, channel int) {
	if (a.live.group != "" && a.live.group != liveGroupFavorites) || strings.TrimSpace(a.live.query) != "" {
		return
	}
	last := a.live.state.last
	p := paletteFor(c)
	sub := last.Group
	if channel >= 0 {
		if cur, _ := a.channelEPGCurrent(a.live.channels[channel]); cur != nil {
			sub = "正在播出：" + cur.Title
		}
	}
	bar := ui.Row(c).Key("live-last-resume").FillWidth().Margin(0, scrollGutter, 0, 0).Padding(10, 14).Gap(10).AlignItems(ui.Center).
		Transition(transInlineReveal)
	applySurface(bar, p, 11).Children(func() {
		ui.Box(c.Key("live-resume-dot")).Size(7, 7).Radius(4).Background(p.accent).PassThrough()
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "上次观看 · "+last.ChannelName).FontSize(13).Bold().TextColor(p.text).SingleLine()
			if sub != "" {
				ui.Text(c, "·  "+sub).FontSize(12.5).TextColor(p.textMuted).SingleLine().Grow(1).MinWidth(0)
			}
		})
		resumeBtn := ui.ButtonBase(c.Key("live-last-resume-btn")).Height(32).Padding(0, 14).Gap(6).Radius(9).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("恢复上次频道")
		bg := p.accent
		if resumeBtn.Hovered() {
			bg = p.accentHover
		}
		resumeBtn.Background(resumeBtn.AnimateColor("lres-bg", bg, animColor))
		applyPressPose(resumeBtn)
		resumeBtn.Children(func() {
			ui.Icon(c, iconPlay).Size(11, 11).TextColor(p.accentText).PassThrough()
			ui.Text(c, "继续观看").FontSize(12.5).Bold().TextColor(p.accentText).SingleLine().PassThrough()
		})
		if resumeBtn.Clicked() {
			a.resumeLastLiveChannel()
		}
	})
}
