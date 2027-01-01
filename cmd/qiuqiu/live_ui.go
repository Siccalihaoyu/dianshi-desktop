package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/config"
	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo/ui"
)

const liveChannelTwoColumnsAt = 660

type liveFilterCache struct {
	ptr        *iptv.Channel
	length     int
	group      string
	query      string
	favVersion uint64
	replayVer  uint64
	radio      bool
	indices    []int
	valid      bool
}

// liveThumbOrder caches the "channels with cover art first" arrangement so the
// wall keeps a stable order while the user scrolls.
type liveThumbOrder struct {
	valid      bool
	ptr        *iptv.Channel
	length     int
	group      string
	query      string
	len        int
	favVersion uint64
	indices    []int
}

// radioGroupHints mark the channel groups that hold radio stations, so the
// 电台 page can show them alone while 直播 keeps the television channels.
var radioGroupHints = []string{"电台", "广播", "收音机", "radio", "fm", "音乐台"}

// isRadioChannel reports whether a channel belongs to a radio group.
func isRadioChannel(ch iptv.Channel) bool {
	text := strings.ToLower(ch.Group)
	for _, hint := range radioGroupHints {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}

type liveBrowser struct {
	url, input, query, group string
	radioOnly                bool
	importOpen, restore      bool
	importWasOpen            bool
	importBackup             bool
	importErr                string
	importJobGen             uint64
	sources                  []iptv.Source
	cachedChannels           map[string][]iptv.Channel
	cachedEPG                map[string]string
	staleChannels            map[string]bool
	selectedSource           int
	channels                 []iptv.Channel
	epgURL                   string
	xmltvCache               map[string]*iptv.EPG
	diypCache                map[string][]iptv.Program
	diypLoadingKey           string
	epgErr                   string
	epgClient                *http.Client
	cntvOff                  bool // 关闭央视网节目单/回看兜底（测试用）
	nowFn                    func() time.Time
	state                    liveStateStore
	panelTab                 int // 0=频道, 1=节目单
	replayDayOffset          int // 节目单查看的日期偏移，0=今天，最大到可回看天数
	catchupProgram           *iptv.Program
	groupsCache              []string
	groupCountsCache         map[string]int
	groupsCachePtr           *iptv.Channel
	groupsCacheLen           int
	groupsCacheRadio         bool
	groupsCacheValid         bool
	favCountCache            int
	favCountCachePtr         *iptv.Channel
	favCountCacheLen         int
	favCountCacheVer         uint64
	favCountCacheRadio       bool
	favCountCacheValid       bool
	catchupCountCache        int
	catchupCountCachePtr     *iptv.Channel
	catchupCountCacheLen     int
	catchupCountCacheVer     uint64
	catchupCountCacheRadio   bool
	catchupCountCacheValid   bool
	filteredAllCache         liveFilterCache
	filteredQueryCache       liveFilterCache
	thumbOrder               liveThumbOrder
	radioOrder               liveThumbOrder
	channelList              ui.ListState
	channelListCols          int
	panelChannelList         ui.ListState
	resetLists               bool
	playingChannel           int
	playingStream            int
	attempts                 int
	started                  time.Time
	skeletonSince            time.Time
}

func channelsPtr(channels []iptv.Channel) *iptv.Channel {
	if len(channels) == 0 {
		return nil
	}
	return &channels[0]
}

func (l *liveBrowser) groups() []string {
	ptr, n := channelsPtr(l.channels), len(l.channels)
	if l.groupsCacheValid && l.groupsCachePtr == ptr && l.groupsCacheLen == n && l.groupsCacheRadio == l.radioOnly {
		return l.groupsCache
	}
	counts := make(map[string]int, 16)
	groups := make([]string, 0, 16)
	for _, channel := range l.channels {
		if channel.Group == "" {
			continue
		}
		if isRadioChannel(channel) != l.radioOnly {
			continue
		}
		if counts[channel.Group] == 0 {
			groups = append(groups, channel.Group)
		}
		counts[channel.Group]++
	}
	l.groupsCache = groups
	l.groupCountsCache = counts
	l.groupsCachePtr = ptr
	l.groupsCacheLen = n
	l.groupsCacheRadio = l.radioOnly
	l.groupsCacheValid = true
	// Radio groups carry an explicit order prefix (01 国内 → 04 音乐), so honour
	// it; the live tab keeps biggest-first because its groups are ad hoc.
	sort.SliceStable(groups, func(i, j int) bool {
		if l.radioOnly {
			if ri, rj := radioGroupRank(groups[i]), radioGroupRank(groups[j]); ri != rj {
				return ri < rj
			}
			return groups[i] < groups[j]
		}
		if ri, rj := liveGroupRank(groups[i]), liveGroupRank(groups[j]); ri != rj {
			return ri < rj
		}
		if counts[groups[i]] != counts[groups[j]] {
			return counts[groups[i]] > counts[groups[j]]
		}
		return groups[i] < groups[j]
	})
	return groups
}

// tvChannelRank puts broadcast television ahead of internet-only channels.
func tvChannelRank(ch iptv.Channel) int {
	name, lower := ch.Name, strings.ToLower(ch.Name)
	switch {
	case strings.Contains(lower, "cctv") || strings.Contains(name, "央视"):
		return 0
	case strings.Contains(name, "卫视"):
		return 1
	case strings.Contains(name, "翡翠") || strings.Contains(name, "TVB") ||
		strings.Contains(name, "凤凰") || strings.Contains(name, "香港") ||
		strings.Contains(name, "澳门") || strings.Contains(name, "台湾") ||
		strings.Contains(name, "港台"):
		return 2
	case strings.Contains(name, "频道") || strings.Contains(name, "电视") || strings.Contains(name, "台"):
		return 3
	case isRadioChannel(ch):
		return 9
	default:
		return 5
	}
}

// liveGroupRank keeps the station groups (CCTV / 卫视 / 港澳台 / 地方) at the top
// of the group rail, ahead of IP feeds and third-party live rooms.
func liveGroupRank(group string) int {
	switch {
	case strings.Contains(group, "央视") || strings.Contains(group, "CCTV") || strings.Contains(strings.ToLower(group), "cctv"):
		return 0
	case strings.Contains(group, "卫视"):
		return 1
	case strings.Contains(group, "港澳") || strings.Contains(group, "港台") ||
		strings.Contains(group, "台湾") || strings.Contains(group, "香港") ||
		strings.Contains(group, "澳门"):
		return 2
	case strings.Contains(group, "国内") || strings.Contains(group, "地方") || strings.Contains(group, "频道"):
		return 3
	case strings.Contains(group, "体育") || strings.Contains(group, "电影") ||
		strings.Contains(group, "纪录") || strings.Contains(group, "少儿") ||
		strings.Contains(group, "新闻"):
		return 4
	case strings.Contains(group, "华视界"):
		return 6
	default:
		return 5
	}
}

func (l *liveBrowser) groupCount(group string) int {
	l.groups()
	return l.groupCountsCache[group]
}

func (l *liveBrowser) favoriteCount() int {
	ptr, n, ver := channelsPtr(l.channels), len(l.channels), l.state.version
	if l.favCountCacheValid && l.favCountCachePtr == ptr && l.favCountCacheLen == n && l.favCountCacheVer == ver && l.favCountCacheRadio == l.radioOnly {
		return l.favCountCache
	}
	count := 0
	if len(l.state.favSet) > 0 {
		for _, ch := range l.channels {
			if isRadioChannel(ch) != l.radioOnly {
				continue
			}
			if l.state.isFavorite(ch.Name) {
				count++
			}
		}
	}
	l.favCountCache = count
	l.favCountCachePtr = ptr
	l.favCountCacheLen = n
	l.favCountCacheVer = ver
	l.favCountCacheRadio = l.radioOnly
	l.favCountCacheValid = true
	return count
}

// catchupCount is how many channels in this browser can really replay a past
// programme, which is what the 「可回看」 group lists. A channel only counts once
// its replay has been confirmed, so the group never overstates.
func (l *liveBrowser) catchupCount(day time.Time) int {
	ptr, n := channelsPtr(l.channels), len(l.channels)
	ver := cntvCache.version()
	if l.catchupCountCacheValid && l.catchupCountCachePtr == ptr && l.catchupCountCacheLen == n && l.catchupCountCacheRadio == l.radioOnly && l.catchupCountCacheVer == ver {
		return l.catchupCountCache
	}
	count := 0
	for _, ch := range l.channels {
		if isRadioChannel(ch) != l.radioOnly {
			continue
		}
		if liveChannelReplays(ch, day) {
			count++
		}
	}
	l.catchupCountCache = count
	l.catchupCountCachePtr = ptr
	l.catchupCountCacheLen = n
	l.catchupCountCacheVer = ver
	l.catchupCountCacheRadio = l.radioOnly
	l.catchupCountCacheValid = true
	return count
}

// liveChannelReplays is the one rule for "this channel can replay": the playlist
// declares catchup, or the CCTV platform was confirmed to hold a past programme.
func liveChannelReplays(ch iptv.Channel, day time.Time) bool {
	return iptv.SupportsReplay(ch) || cntvReplayVerified(ch, day)
}

func (l *liveBrowser) filteredChannels(withQuery bool) []int {
	query := ""
	cache := &l.filteredAllCache
	if withQuery {
		query = strings.ToLower(strings.TrimSpace(l.query))
		cache = &l.filteredQueryCache
	}
	ptr, n := channelsPtr(l.channels), len(l.channels)
	favVer := l.state.version
	replayVer := cntvCache.version()
	if cache.valid && cache.ptr == ptr && cache.length == n && cache.group == l.group && cache.query == query && cache.radio == l.radioOnly && cache.favVersion == favVer && cache.replayVer == replayVer {
		return cache.indices
	}
	indices := make([]int, 0, n)
	day := time.Now()
	for i, channel := range l.channels {
		if isRadioChannel(channel) != l.radioOnly {
			continue
		}
		if l.group == liveGroupFavorites {
			if !l.state.isFavorite(channel.Name) {
				continue
			}
		} else if l.group == liveGroupCatchup {
			if !liveChannelReplays(channel, day) {
				continue
			}
		} else if l.group != "" && channel.Group != l.group {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(channel.Name), query) {
			continue
		}
		indices = append(indices, i)
	}
	// Float favorited/pinned channels to the top while preserving relative order.
	if len(l.state.favSet) > 0 && len(indices) > 1 {
		sort.SliceStable(indices, func(a, b int) bool {
			ra, oka := l.state.favoriteRank(l.channels[indices[a]].Name)
			rb, okb := l.state.favoriteRank(l.channels[indices[b]].Name)
			if oka != okb {
				return oka
			}
			if oka && okb {
				return ra < rb
			}
			return false
		})
	}
	*cache = liveFilterCache{
		ptr:        ptr,
		length:     n,
		group:      l.group,
		query:      query,
		favVersion: favVer,
		replayVer:  replayVer,
		radio:      l.radioOnly,
		indices:    indices,
		valid:      true,
	}
	return indices
}

func liveSourceCacheKey(source iptv.Source) string {
	if source.URL == "" {
		return ""
	}
	if len(source.Headers) == 0 {
		return source.URL
	}
	keys := make([]string, 0, len(source.Headers))
	for k := range source.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(source.URL)
	for _, k := range keys {
		b.WriteByte('\x00')
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(source.Headers[k])
	}
	return b.String()
}

// liveSourceIsRadio reports whether a saved live source feeds 电台 rather than
// 直播. Loaded channel data is authoritative; before a source has been read,
// its name and address decide.
func (a *app) liveSourceIsRadio(source iptv.Source) bool {
	if channels := a.activeLiveChannelCache()[liveSourceCacheKey(source)]; len(channels) > 0 {
		for _, channel := range channels {
			if isRadioChannel(channel) {
				return true
			}
		}
		return false
	}
	text := strings.ToLower(source.Name + " " + source.URL)
	for _, hint := range []string{"电台", "广播", "收音机", "radio"} {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}

// tabLiveSources lists the sources shown on the current tab, keeping their
// indexes in live.sources for loading.
func (a *app) tabLiveSources() []int {
	indices := make([]int, 0, len(a.live.sources))
	for i, source := range a.live.sources {
		if a.liveSourceIsRadio(source) == a.live.radioOnly {
			indices = append(indices, i)
		}
	}
	return indices
}

func cloneLiveChannels(channels []iptv.Channel) []iptv.Channel {
	if len(channels) == 0 {
		return nil
	}
	out := make([]iptv.Channel, len(channels))
	for i, ch := range channels {
		ch.Streams = make([]iptv.Stream, len(ch.Streams))
		for j, st := range channels[i].Streams {
			ch.Streams[j] = iptv.Stream{URL: st.URL, Headers: maps.Clone(st.Headers)}
		}
		out[i] = ch
	}
	return out
}

func cloneLiveChannelsMap(m map[string][]iptv.Channel) map[string][]iptv.Channel {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string][]iptv.Channel, len(m))
	for k, v := range m {
		if len(v) > 0 {
			out[k] = cloneLiveChannels(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if v = strings.TrimSpace(v); v != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (a *app) activeLiveChannelCache() map[string][]iptv.Channel {
	if a.live.url != "" {
		return a.live.cachedChannels
	}
	return a.library.liveChannels
}

func (a *app) setActiveLiveChannelCache(key string, channels []iptv.Channel) {
	copied := cloneLiveChannels(channels)
	if a.live.url != "" {
		if a.live.cachedChannels == nil {
			a.live.cachedChannels = map[string][]iptv.Channel{}
		}
		a.live.cachedChannels[key] = copied
		return
	}
	if a.library.liveChannels == nil {
		a.library.liveChannels = map[string][]iptv.Channel{}
	}
	a.library.liveChannels[key] = copied
}

func (a *app) activeLiveEPGCache() map[string]string {
	if a.live.url != "" {
		return a.live.cachedEPG
	}
	return a.library.liveEPG
}

func (a *app) setActiveLiveEPGCache(key, epgURL string) {
	epgURL = strings.TrimSpace(epgURL)
	if a.live.url != "" {
		if epgURL == "" {
			delete(a.live.cachedEPG, key)
			return
		}
		if a.live.cachedEPG == nil {
			a.live.cachedEPG = map[string]string{}
		}
		a.live.cachedEPG[key] = epgURL
		return
	}
	if epgURL == "" {
		delete(a.library.liveEPG, key)
		return
	}
	if a.library.liveEPG == nil {
		a.library.liveEPG = map[string]string{}
	}
	a.library.liveEPG[key] = epgURL
}

func (a *app) applyLivePlaylist(index int, channels []iptv.Channel, epgURL string) {
	// Real TV stations lead the list: CCTV and 卫视 first, then 港台, then the
	// rest, with radio pulled to the end so 直播 never opens on a music stream.
	if len(channels) > 1 {
		channels = append([]iptv.Channel(nil), channels...)
		sort.SliceStable(channels, func(i, j int) bool {
			ri, rj := tvChannelRank(channels[i]), tvChannelRank(channels[j])
			if ri != rj {
				return ri < rj
			}
			return false
		})
	}
	a.live.channels, a.live.selectedSource = channels, index
	a.live.group, a.live.query = "", ""
	a.live.skeletonSince = time.Time{}
	a.live.channelList, a.live.panelChannelList = ui.ListState{}, ui.ListState{}
	if epgURL == "" && index >= 0 && index < len(a.live.sources) {
		epgURL = a.live.sources[index].EPG
	}
	a.live.epgURL = strings.TrimSpace(epgURL)
	a.live.epgErr = ""
	a.live.diypLoadingKey = ""
	a.cancelJob(jobEPG)
	a.ensureEPGLoaded()
	// Cover art and station marks start loading as soon as the playlist lands,
	// i.e. on app start, so the wall is already photographed before the user
	// scrolls to it. Radio has no frames to shoot, only marks.
	go func(list []iptv.Channel, wantFrames bool) {
		tv := make([]iptv.Channel, 0, len(list))
		radio := make([]iptv.Channel, 0, 64)
		for _, ch := range list {
			if isRadioChannel(ch) {
				radio = append(radio, ch)
			} else {
				tv = append(tv, ch)
			}
		}
		// Radio first: every one of those cards depends on a station mark, while
		// a TV card can still fall back to a captured frame.
		a.queueChannelLogos(radio, 700)
		a.queueChannelLogos(tv, 700)
		if wantFrames {
			a.queueChannelThumbs(tv, 420)
		}
	}(channels, !a.live.radioOnly)
	a.warmLivePlaybackConnections(channels)
}

// warmLivePlaybackConnections pre-opens upstream connections for the hosts
// behind the channels now on screen, so pressing play does not wait for a cold
// TLS handshake to catvod's Cloudflare edges.
func (a *app) warmLivePlaybackConnections(channels []iptv.Channel) {
	if len(channels) == 0 || a.live.radioOnly {
		return
	}
	p, err := a.ensureProxy()
	if err != nil || p == nil {
		return
	}
	seenHost := map[string]bool{}
	targets := make([]string, 0, 12)
	for _, ch := range channels {
		if len(targets) >= 12 {
			break
		}
		if isRadioChannel(ch) {
			continue
		}
		for _, s := range ch.Streams {
			u := iptv.UnwrapCatvodStreamURL(strings.TrimSpace(s.URL))
			parsed, perr := url.Parse(u)
			if perr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				continue
			}
			host := strings.ToLower(parsed.Host)
			if seenHost[host] {
				break
			}
			seenHost[host] = true
			targets = append(targets, u)
			break
		}
	}
	if len(targets) > 0 {
		p.WarmHosts(targets)
	}
}

// liveDisplayIndices keeps the wall in station order (CCTV1 → CCTV17, then
// 卫视 and the rest) while letting a photographed source lead its duplicates.
// It recomputes only when the selection changes, so scrolling never reshuffles
// under the pointer.
func (a *app) liveDisplayIndices(indices []int) []int {
	l := &a.live
	if len(indices) < 2 {
		return indices
	}
	if l.radioOnly {
		return a.radioDisplayIndices(indices)
	}
	c := &l.thumbOrder
	ptr := channelsPtr(l.channels)
	if c.valid && c.ptr == ptr && c.length == len(l.channels) && c.group == l.group &&
		c.query == l.query && c.len == len(indices) && c.favVersion == l.state.version {
		return c.indices
	}
	type item struct {
		idx  int
		has  bool
		fav  bool
		rank int
		num  int
		cctv bool
		name string
		key  string
	}
	items := make([]item, len(indices))
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	for k, idx := range indices {
		ch := l.channels[idx]
		has := false
		if raw := channelStreamURL(ch); raw != "" {
			has = a.thumbs.done[thumbDigest(raw)]
		}
		if !has {
			if alt, ok := a.thumbs.names[channelThumbName(ch)]; ok && a.thumbs.done[alt] {
				has = true
			}
		}
		_, fav := l.state.favoriteRank(ch.Name)
		num, isCCTV := cctvNumber(ch.Name)
		items[k] = item{idx: idx, has: has, fav: fav, rank: tvChannelRank(ch),
			num: num, cctv: isCCTV, name: channelThumbName(ch), key: liveDedupeKey(ch)}
	}
	a.thumbs.mu.Unlock()
	sort.SliceStable(items, func(x, y int) bool {
		ix, iy := items[x], items[y]
		if ix.fav != iy.fav {
			return ix.fav
		}
		// Photographed stations own the first screen; inside each half the wall
		// still reads CCTV1, CCTV2, CCTV3 …
		if ix.has != iy.has {
			return ix.has
		}
		if ix.cctv != iy.cctv {
			return ix.cctv
		}
		if ix.cctv && iy.cctv && ix.num != iy.num {
			return ix.num < iy.num
		}
		if ix.rank != iy.rank {
			return ix.rank < iy.rank
		}
		return ix.name < iy.name
	})
	out := make([]int, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		// One card per station: CCTV1 appears once, then CCTV2, and so on. The
		// sort above already put the photographed source of a duplicate first.
		if it.key != "" && seen[it.key] {
			continue
		}
		seen[it.key] = true
		out = append(out, it.idx)
	}
	*c = liveThumbOrder{valid: true, ptr: ptr, length: len(l.channels), group: l.group,
		query: l.query, len: len(indices), favVersion: l.state.version, indices: out}
	return out
}

// radioDisplayIndices orders the radio page for listening rather than for the
// television wall: real broadcasters first, television audio simulcasts last,
// then 国内 → 港台 → 国际 → 音乐.
func (a *app) radioDisplayIndices(indices []int) []int {
	l := &a.live
	c := &l.radioOrder
	ptr := channelsPtr(l.channels)
	if c.valid && c.ptr == ptr && c.length == len(l.channels) && c.group == l.group &&
		c.query == l.query && c.len == len(indices) && c.favVersion == l.state.version {
		return c.indices
	}
	type item struct {
		idx   int
		fav   bool
		simul bool
		freq  bool
		group int
		name  string
		key   string
		cnr   bool
		cnrNo int
	}
	items := make([]item, len(indices))
	for k, idx := range indices {
		ch := l.channels[idx]
		_, fav := l.state.favoriteRank(ch.Name)
		cnrNo, isCNR := cnrNumber(ch.Name)
		items[k] = item{
			idx:   idx,
			fav:   fav,
			simul: strings.Contains(ch.Name, "伴音"),
			freq:  radioFrequency(ch.Name) != "",
			group: radioGroupRank(ch.Group),
			name:  ch.Name,
			key:   radioDedupeName(ch.Name),
			cnr:   isCNR,
			cnrNo: cnrNo,
		}
	}
	sort.SliceStable(items, func(x, y int) bool {
		ix, iy := items[x], items[y]
		if ix.fav != iy.fav {
			return ix.fav
		}
		// 央广系 opens the page: 中国之声, 经济之声, 音乐之声, then CNR-4 … CNR-16.
		if ix.cnr != iy.cnr {
			return ix.cnr
		}
		if ix.cnr && iy.cnr && ix.cnrNo != iy.cnrNo {
			return ix.cnrNo < iy.cnrNo
		}
		if ix.simul != iy.simul {
			return !ix.simul
		}
		if ix.freq != iy.freq {
			return ix.freq
		}
		if ix.group != iy.group {
			return ix.group < iy.group
		}
		return ix.name < iy.name
	})
	out := make([]int, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		if it.key != "" && seen[it.key] {
			continue
		}
		seen[it.key] = true
		out = append(out, it.idx)
	}
	if dbg := os.Getenv("DIANSHI_DEDUPE_DEBUG"); dbg != "" {
		if f, err := os.OpenFile(dbg, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "in=%d out=%d keys[0..2]=%q,%q\n", len(indices), len(out),
				items[0].key, items[min(1, len(items)-1)].key)
			f.Close()
		}
	}
	*c = liveThumbOrder{valid: true, ptr: ptr, length: len(l.channels), group: l.group,
		query: l.query, len: len(indices), favVersion: l.state.version, indices: out}
	return out
}

func (a *app) setLiveSources(sources []iptv.Source) {
	a.cancelJob(jobEPG)
	a.live.sources = sources
	a.live.channels = nil
	a.live.selectedSource = -1
	a.live.epgURL = ""
	a.live.epgErr = ""
	a.live.diypLoadingKey = ""
	a.live.group, a.live.query = "", ""
	a.live.channelList, a.live.panelChannelList = ui.ListState{}, ui.ListState{}
}

// showLive loads what the live tab needs when it comes on show.
func (a *app) showLive() {
	a.showChannelTab(false)
}

// showRadio opens the same channel browser on the radio groups alone.
func (a *app) showRadio() {
	a.showChannelTab(true)
}

// showChannelTab enters 直播 (radio=false) or 电台 (radio=true). One channel
// table can carry both television and radio sources; each tab lists only the
// sources of its own kind and switches over when the selected source belongs
// to the other tab, so neither page opens on "这个来源没有频道".
func (a *app) showChannelTab(radio bool) {
	a.live.radioOnly = radio
	a.live.group = ""
	a.live.query = ""
	a.live.channelList, a.live.panelChannelList = ui.ListState{}, ui.ListState{}
	if a.live.restore {
		a.importLive(a.live.url)
		return
	}
	if len(a.live.sources) == 0 {
		return
	}
	selected := a.live.selectedSource
	if selected >= 0 && selected < len(a.live.sources) && a.liveSourceIsRadio(a.live.sources[selected]) == radio {
		return
	}
	for i, source := range a.live.sources {
		if a.liveSourceIsRadio(source) == radio {
			a.loadLiveSource(i)
			return
		}
	}
	if selected < 0 {
		a.loadLiveSource(0)
	}
}

func (a *app) importLive(raw string) {
	a.loadLiveImport(raw, true)
}

// warmLiveSources loads the saved live subscription in the background at
// startup when no cached channel list exists yet, so 直播源 and 直播 show the
// saved sources no matter which page the user opens first. Until it succeeds
// live.restore stays set, so opening 直播 or 电台 retries with a visible message.
func (a *app) warmLiveSources() {
	if !a.live.restore || a.live.url == "" {
		return
	}
	raw := cleanUserURL(a.live.url)
	a.run(jobLive, "", func(ctx context.Context) (jobResult, error) {
		doc, err := config.Load(ctx, bundledSourceURL(raw), "", nil)
		if err != nil {
			return jobResult{}, err
		}
		if len(doc.Lives) == 0 {
			return jobResult{}, fmt.Errorf("这个地址里没有直播频道，请检查直播源地址")
		}
		return jobResult{apply: func() {
			if a.live.url != raw || !a.live.restore {
				return
			}
			a.setLiveImport(raw, doc.Lives)
			if a.persist {
				if err := a.saveLiveSource(raw); err != nil {
					a.setBackgroundError("保存直播地址失败：" + err.Error())
				}
			}
			if len(a.live.sources) > 0 {
				a.loadLiveSource(0)
			}
		}}, nil
	}, func(err error) {
		a.setBackgroundError(jobError("加载直播源", err))
	})
}

func (a *app) refreshLive(raw string) {
	a.loadLiveImport(raw, false)
}

// refreshCache is the sidebar's top-level 刷新缓存 action: one press brings
// every source back to the latest state. It drops the cached vod
// configuration and live channel lists, then pulls the active VOD config and
// live source again (new sites show up, signed stream addresses are renewed).
// Favorites, viewing history and source settings are left untouched.
func (a *app) refreshCache() {
	if a.running(jobLive) || a.running(jobConfig) || a.running(jobSourceProfile) {
		a.setNotice("正在刷新，请稍候…")
		return
	}
	liveRaw := cleanUserURL(a.live.url)
	vodRaw := cleanUserURL(a.browser.configURL)
	if liveRaw == "" && vodRaw == "" {
		a.setNotice("还没有片源，先去「片源管理」添加")
		return
	}
	refreshingVOD := false
	if vodRaw != "" {
		refreshingVOD = true
		a.refreshConfig(vodRaw)
	}
	if liveRaw == "" {
		return
	}
	keepIndex := a.live.selectedSource
	a.live.importErr = ""
	a.run(jobLive, "刷新缓存", func(ctx context.Context) (jobResult, error) {
		doc, err := config.Load(ctx, bundledSourceURL(liveRaw), "", nil)
		if err != nil {
			return jobResult{}, err
		}
		if len(doc.Lives) == 0 {
			return jobResult{}, fmt.Errorf("这个地址里没有直播频道，请检查直播源地址")
		}
		return jobResult{apply: func() {
			a.live.cachedChannels = nil
			a.live.cachedEPG = nil
			a.live.staleChannels = nil
			if path, err := a.resolvedSourcePath(); err == nil {
				_ = removeFileIfExists(liveCachePath(path))
			}
			if keepIndex < 0 || keepIndex >= len(doc.Lives) {
				keepIndex = 0
			}
			a.applyLiveImport(liveRaw, doc.Lives, false)
			if len(a.live.sources) > 0 {
				a.loadLiveSource(keepIndex)
			}
			if refreshingVOD {
				a.setNotice("缓存已刷新，已重新拉取片源配置与直播频道")
			} else {
				a.setNotice("缓存已刷新，已重新拉取最新频道")
			}
		}}, nil
	}, func(err error) {
		a.setBackgroundError(jobError("刷新缓存", err))
	})
}

func (a *app) openLiveDialog() {
	a.live.importBackup = false
	a.live.input = a.live.url
	a.live.importErr = ""
	a.live.importJobGen = 0
	a.live.importOpen = true
}

func (a *app) loadLiveImport(raw string, switchToLive bool) {
	a.loadLiveImportMode(raw, switchToLive, false)
}

func (a *app) loadLiveImportFromDialog(raw string) {
	if a.live.importBackup {
		if err := a.saveSourceProfile(true, sourceProfile{URL: raw}); err != nil {
			a.live.importErr = err.Error()
			return
		}
		a.live.importOpen = false
		a.setNotice("已保存备用直播源")
		return
	}
	a.loadLiveImportMode(raw, true, true)
}

func (a *app) loadLiveImportMode(raw string, switchToLive, fromDialog bool) {
	raw = cleanUserURL(raw)
	if raw == "" {
		msg := "请先粘贴直播频道表地址"
		if a.live.importOpen {
			a.live.importErr = msg
		} else {
			a.setNotice(msg)
		}
		return
	}
	a.live.importErr = ""
	a.run(jobLive, "导入直播", func(ctx context.Context) (jobResult, error) {
		doc, err := config.Load(ctx, bundledSourceURL(raw), "", nil)
		if err != nil {
			return jobResult{}, err
		}
		if len(doc.Lives) == 0 {
			return jobResult{}, fmt.Errorf("这个地址里没有直播频道，请粘贴 M3U、TXT 频道表或含直播的影视配置")
		}
		return jobResult{apply: func() {
			if fromDialog {
				a.live.importJobGen = 0
			}
			a.applyLiveImport(raw, doc.Lives, switchToLive)
		}}, nil
	}, func(err error) {
		if fromDialog {
			a.live.importJobGen = 0
		}
		msg := jobError("导入直播", err)
		if a.live.importOpen {
			a.live.importErr = msg
		} else if !switchToLive {
			a.setBackgroundError(msg)
		} else {
			a.status = msg
		}
	})
	if fromDialog {
		a.live.importJobGen = a.jobGen(jobLive)
	}
}

// applyLiveImport makes a channel list the live source. A list imported on its
// own takes priority over the lives of the film library.
func (a *app) applyLiveImport(raw string, sources []iptv.Source, switchToLive bool) {
	a.setLiveImport(raw, sources)
	if switchToLive {
		a.switchTab(routeLive)
	} else {
		a.setNotice("直播源已刷新")
	}
	if a.persist {
		if err := a.saveLiveSource(raw); err != nil {
			msg := "保存直播地址失败：" + err.Error()
			if !switchToLive {
				a.setBackgroundError(msg)
			} else {
				a.status = msg
			}
		}
	}
}

func (a *app) setLiveImport(raw string, sources []iptv.Source) {
	prevURL := a.live.url
	if prevURL != raw {
		a.live.cachedChannels = nil
		a.live.cachedEPG = nil
		a.live.staleChannels = nil
	} else if len(a.live.cachedChannels) > 0 {
		a.live.staleChannels = make(map[string]bool, len(a.live.cachedChannels))
		for k := range a.live.cachedChannels {
			a.live.staleChannels[k] = true
		}
	}
	a.setLiveSources(sources)
	a.live.url, a.live.input, a.live.restore, a.live.importOpen, a.live.importErr = raw, raw, false, false, ""
}

// removeLive forgets the separately imported list; the lives of the film
// library, if any, show again.
func (a *app) removeLive() {
	a.cancelJob(jobLive)
	a.live.url, a.live.input, a.live.restore = "", "", false
	a.live.cachedChannels = nil
	a.live.cachedEPG = nil
	a.live.staleChannels = nil
	var lives []iptv.Source
	if root := a.library.root; root != nil {
		lives = append(lives, root.Lives...)
	}
	for _, document := range a.library.documents {
		if document.doc != a.library.root {
			lives = append(lives, document.doc.Lives...)
		}
	}
	a.setLiveSources(lives)
	a.setNotice("已移除直播源")
	if a.persist {
		if err := a.saveLiveSource(""); err != nil {
			a.status = "移除直播源失败：" + err.Error()
		}
	}
}

func (a *app) loadLiveSource(index int) {
	a.loadLiveSourceThen(index, nil)
}

func (a *app) loadLiveSourceThen(index int, after func()) {
	if index < 0 || index >= len(a.live.sources) {
		return
	}
	apply := func(channels []iptv.Channel, epg string) {
		a.applyLivePlaylist(index, channels, epg)
		if after != nil {
			after()
		}
	}
	source := a.live.sources[index]
	key := liveSourceCacheKey(source)
	var cached []iptv.Channel
	stale := false
	if key != "" {
		cached = a.activeLiveChannelCache()[key]
		if a.live.url != "" && a.live.staleChannels[key] {
			stale = true
		}
	}
	if !stale && len(cached) > 0 {
		a.cancelJob(jobLive)
		cachedEPG := source.EPG
		if cachedEPG == "" {
			cachedEPG = a.activeLiveEPGCache()[key]
		}
		apply(cloneLiveChannels(cached), cachedEPG)
		return
	}
	expectedLiveURL := a.live.url
	expectedConfigURL := a.browser.configURL
	var fail func(error)
	if stale && len(cached) > 0 {
		fallback := cloneLiveChannels(cached)
		fallbackEPG := source.EPG
		if fallbackEPG == "" {
			fallbackEPG = a.activeLiveEPGCache()[key]
		}
		fail = func(err error) {
			if a.live.url == expectedLiveURL && a.browser.configURL == expectedConfigURL &&
				index < len(a.live.sources) && liveSourceCacheKey(a.live.sources[index]) == key {
				delete(a.live.staleChannels, key)
				apply(fallback, fallbackEPG)
			}
			a.status = jobError("加载频道", err)
		}
	}
	a.run(jobLive, "加载频道", func(ctx context.Context) (jobResult, error) {
		pl, err := config.LivePlaylist(ctx, source, nil)
		if err != nil {
			return jobResult{}, err
		}
		return jobResult{apply: func() {
			if a.live.url != expectedLiveURL || a.browser.configURL != expectedConfigURL ||
				index >= len(a.live.sources) || liveSourceCacheKey(a.live.sources[index]) != key {
				return
			}
			apply(pl.Channels, pl.EPG)
			if key != "" {
				delete(a.live.staleChannels, key)
				a.setActiveLiveChannelCache(key, pl.Channels)
				a.setActiveLiveEPGCache(key, pl.EPG)
				if a.persist {
					if a.live.url != "" {
						_ = a.saveLiveCache()
					} else if a.library.root != nil && a.browser.configURL != "" {
						_ = a.saveConfigCache()
					}
				}
			}
		}}, nil
	}, fail)
}

func (a *app) playLiveChannel(index, streamIndex int) {
	if index < 0 || index >= len(a.live.channels) || streamIndex < 0 || streamIndex >= len(a.live.channels[index].Streams) {
		return
	}
	a.prepareExternalPlayback()
	// A pending playlist switch would make the player's channel index point
	// to a different list after playback starts.
	a.cancelJob(jobLive)
	a.startLiveChannel(index, streamIndex, 0)
}

func (a *app) startLiveChannel(index, streamIndex, attempts int) bool {
	channel := a.live.channels[index]
	wasLive := a.playingLive && a.player != nil
	open, touched := a.panelOpen, a.panelTouched
	for attempts < len(channel.Streams) {
		stream := channel.Streams[streamIndex]
		stream.URL = iptv.UnwrapCatvodStreamURL(stream.URL)
		attempts++
		u, err := url.Parse(strings.TrimSpace(stream.URL))
		scheme := ""
		if err == nil {
			scheme = strings.ToLower(u.Scheme)
		}
		started := time.Now()
		var opened bool
		switch {
		case err == nil && u.Host != "" && (scheme == "http" || scheme == "https"):
			opened = a.playURL(stream.URL, stream.Headers)
		case err == nil && u.Host != "" && (scheme == "rtsp" || scheme == "rtmp") && (mpvBackendSupported() || a.openMPV != nil):
			opened = a.playDirectMPVURL(stream.URL, stream.Headers)
		default:
			if mpvBackendSupported() {
				a.status = "该频道使用暂不支持的直播协议（当前支持 HTTP/HTTPS、RTSP、RTMP）"
			} else {
				a.status = "该频道使用非 HTTP 直播协议，桌面端暂不支持直接播放"
			}
		}
		// Keep a still-playing channel's identity if a switch failed before
		// reaching the player backend.
		if opened || a.player == nil {
			a.live.playingChannel, a.live.playingStream = index, streamIndex
			a.live.started, a.live.attempts = started, attempts
		}
		if opened {
			if wasLive {
				a.panelOpen, a.panelTouched = open, touched
			}
			a.playingLive = true
			a.live.catchupProgram = nil
			if a.player != nil {
				a.player.SetRate(1)
			}
			a.recordLastLiveChannel(index, streamIndex)
			a.ensureChannelDIYPEPG(channel)
			a.ensureCNTVGuide(channel, a.replayDay())
			a.syncNowPlaying()
			return true
		}
		streamIndex = (streamIndex + 1) % len(channel.Streams)
	}
	return false
}

// liveGroupRow renders a live channel group item in the left sidebar, matching
// the player channel panel's coral selection styling.
func liveGroupRow(c *ui.Context, key, label, a11yLabel string, count int, selected bool, icon *ui.SVG, iconColor ui.Color) ui.Element {
	p := paletteFor(c)
	if a11yLabel == "" {
		a11yLabel = label
	}
	row := ui.Row(c.Key(key)).FillWidth().Height(40).Padding(0, 12, 0, 12).Gap(8).Radius(12).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(a11yLabel)
	targetBg := ui.Transparent
	targetBorder := ui.Transparent
	targetFg := p.textMuted
	countColor := p.textFaint
	countBg := p.surfaceSubtle
	if selected {
		targetBg = p.accentPillBg
		targetBorder = p.accentPillBorder
		targetFg = p.text
		countColor = p.accentLightText
		countBg = p.accent.Alpha(0.22)
	} else if row.Hovered() {
		targetBg = p.surfaceHover
		targetFg = p.text
	}
	fg := animateButtonChrome(row, "lgrp", targetBg, targetBorder, targetFg)
	animCount := row.AnimateColor("lgrp-cnt", countColor, animColor)
	animCountBg := row.AnimateColor("lgrp-cnt-bg", countBg, animColor)
	applyPressPose(row)
	if selected {
		row.LinearGradient(ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{
			{Color: p.accent.Alpha(0.26), At: 0},
			{Color: p.gold.Alpha(0.08), At: 1},
		}}).Border(1, p.accentBorder).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.08))
	}
	row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(iconColor).PassThrough()
		}
		text := ui.Text(c, label).FontSize(13).SingleLine().TextColor(fg).Grow(1).MinWidth(0).PassThrough()
		if selected {
			text.Bold()
		}
		if count >= 0 {
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(11).Bold().FontFeatures("tnum").
				Padding(2, 7).Radius(999).Background(animCountBg).TextColor(animCount).
				SingleLine().ContentTransition(ctNumeric).PassThrough()
		}
	})
	return row
}

// channelEPGSummary is the hover preview: what is on now and what follows.
func (a *app) channelEPGSummary(ch iptv.Channel) string {
	programs := a.channelEPGPrograms(ch)
	if len(programs) == 0 {
		return ""
	}
	now := a.liveNow()
	parts := make([]string, 0, 3)
	for _, program := range programs {
		if !program.End.After(now) {
			continue
		}
		parts = append(parts, program.Start.Format("15:04")+" "+program.Title)
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "节目单　" + strings.Join(parts, "   ·   ")
}

func liveChannelMeta(channel iptv.Channel, hasEPG bool) string {
	streamCount := len(channel.Streams)
	switch {
	case streamCount > 1:
		return fmt.Sprintf("%d 条线路", streamCount)
	case !hasEPG && channel.Group != "":
		return channel.Group
	case !hasEPG:
		return "1 条线路"
	default:
		return ""
	}
}

// tidyChannelName normalizes the several spellings of a CCTV channel that
// different sources ship ("CCTV3", "CCTV 3", "cctv-3") so the wall reads as one
// consistent ladder. Everything else is left exactly as the source names it.
func tidyChannelName(name string) string {
	upper := strings.ToUpper(name)
	if !strings.HasPrefix(upper, "CCTV") || len(name) <= 4 {
		return name
	}
	rest := name[4:]
	rest = strings.TrimPrefix(rest, "-")
	rest = strings.TrimPrefix(rest, " ")
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i == 0 || i > 3 {
		return name
	}
	num, tail := rest[:i], rest[i:]
	if tail != "" {
		switch {
		case strings.HasPrefix(tail, " "), strings.HasPrefix(tail, "+"),
			strings.HasPrefix(tail, "（"), strings.HasPrefix(tail, "("):
		case tail[0] >= 'A' && tail[0] <= 'Z':
			// "4K", "8K HD" are their own feeds, not the SD channel.
			return name
		default:
			return name
		}
	}
	return "CCTV-" + num + tail
}

// liveCatchupBadge marks a channel card that can really replay a past
// programme, with the length of the replay window. It is drawn only after the
// platform confirmed a replay exists, so no card promises what it cannot play.
func liveCatchupBadge(c *ui.Context, p appPalette, ch iptv.Channel, days int) {
	label := "可回看"
	hint := "该频道支持回放已播出的节目"
	if days > 0 {
		label = fmt.Sprintf("回看 %d 天", days)
		hint = fmt.Sprintf("该频道支持回放最近 %d 天已播出的节目", days)
	}
	ui.Row(c).Shrink(0).Height(18).Padding(0, 7).Radius(999).AlignItems(ui.Center).
		Background(p.accentSoft).Border(1, p.accentBorder).Label(label).Tooltip(hint).Children(func() {
		ui.Text(c, label).FontSize(9.5).Bold().TextColor(p.accentLightText).SingleLine()
	})
}

// liveWaitingCover stands in for a station that gave no picture: a dead feed
// or an ad slate. The still that backs the loading screen turns to mush at
// 120×68, so the tile states the same thing in the interface's own language: the
// switched-off set, dimmed, with the reason spelled out underneath.
func (a *app) liveWaitingCover(c *ui.Context, p appPalette, w, h float32) {
	ui.Box(c).Size(w, h).Radius(7).Clip().Background(p.surfaceSubtle).Border(1, p.border).
		Center().Children(func() {
		ui.Column(c).Shrink(0).Gap(5).AlignItems(ui.Center).PassThrough().Children(func() {
			ui.Box(c).Shrink(0).Size(26, 26).Center().Children(func() {
				ui.Icon(c, iconTvOff).Size(26, 26).TextColor(p.textMuted.Alpha(0.78)).PassThrough()
			})
			ui.Text(c, "等待信号").FontSize(9.5).Bold().TextColor(p.textMuted).SingleLine()
		})
	})
}

func (a *app) liveChannelCard(c *ui.Context, index int, isLast bool) {
	live := &a.live
	channel := live.channels[index]
	p := paletteFor(c)
	fav := live.state.isFavorite(channel.Name)

	card := ui.Row(c).Key(fmt.Sprintf("live-channel-%d", index)).Grow(1).MinWidth(0).Height(96).
		Padding(12, 14).Gap(13).AlignItems(ui.Center)
	applyInteractiveSurface(card, p, 18, card.Hovered())
	if card.Hovered() {
		card.Shadow(0, 16, 32, 0, ui.RGBA(0, 0, 0, 0.42)).
			Shadow(0, 12, 28, 0, p.accent.Alpha(0.16))
	}
	if isLast {
		card.Border(1, card.AnimateColor("lcard-last-bd", p.accentBorder, animColor))
		// Recently watched earns a standing accent rule at the leading edge,
		// the way a "now playing" row is marked in a guide.
		ui.Box(c.Key("live-last-rule")).Absolute().Left(0).Top(18).Bottom(18).Width(3).Radius(3).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: p.accent, At: 0},
				{Color: p.gold.Alpha(0.65), At: 1},
			}}).PassThrough()
	}
	card.Children(func() {
		mainArea := ui.Row(c).Grow(1).MinWidth(0).FillHeight().Gap(11).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Label("播放 " + channel.Name)
		applyPressPose(mainArea)
		if summary := a.channelEPGSummary(channel); summary != "" {
			mainArea.Tooltip(summary)
		} else {
			mainArea.Tooltip(channel.Name)
		}
		mainArea.Children(func() {
			if live.radioOnly {
				// Radio has no picture at all: a marked tile beats a grey hole.
				a.channelLogoPlate(c, channel, 120, 68, radioMark(channel.Name))
			} else if a.channelThumbBlank(channel) {
				// Nothing to photograph ever showed up: show the waiting set
				// rather than a logo tile over a station that cannot play.
				a.liveWaitingCover(c, p, 120, 68)
			} else if !a.liveThumbCover(c, channel, 120, 68, p.surfaceSubtle) {
				a.channelLogoPlate(c, channel, 120, 68, channelMonogram(channel.Name))
				a.queueChannelThumbs([]iptv.Channel{channel}, 1)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					cardTitle := tidyChannelName(channel.Name)
					if live.radioOnly {
						// The frequency lives in the badge; the title keeps the full station name.
						cardTitle = radioTitle(channel.Name)
					}
					ui.Text(c, cardTitle).FontSize(14).Bold().TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
				})
				epgNow, _ := a.channelEPGCurrent(channel)
				nowTitle := ""
				if epgNow != nil {
					nowTitle = epgNow.Title
				} else if live.radioOnly {
					nowTitle = a.radioNowTitle(channel)
				}
				if nowTitle != "" {
					dotColor := p.success
					if isLast {
						dotColor = p.accent
					}
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(5, 5).Radius(3).Background(dotColor).PassThrough()
						ui.Text(c, "正在播出："+nowTitle).FontSize(11.5).TextColor(p.textMuted).SingleLine().Grow(1).MinWidth(0)
					})
				}
				meta := liveChannelMeta(channel, epgNow != nil)
				if live.radioOnly {
					var parts []string
					if f := radioFrequency(channel.Name); f != "" {
						parts = append(parts, f)
					}
					if g := radioGroupLabel(channel.Group); g != "" {
						parts = append(parts, g)
					}
					if n := len(channel.Streams); n > 1 {
						parts = append(parts, fmt.Sprintf("%d 条线路", n))
					}
					if len(parts) > 0 {
						meta = strings.Join(parts, "   ·   ")
					}
				}
				canReplay := false
				replayDays := 0
				if !live.radioOnly {
					a.ensureCNTVProbe(channel, a.liveNow())
					replayDays = replayWindowDays(channel, a.liveNow())
					canReplay = replayDays > 0
				}
				if meta != "" || canReplay {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if meta != "" {
							ui.Text(c, meta).FontSize(10.5).TextColor(p.textFaint).SingleLine().Grow(1).MinWidth(0)
						} else {
							ui.Spacer(c)
						}
						// The replay window sits on the metadata line so the
						// station name keeps its full width.
						if canReplay {
							liveCatchupBadge(c, p, channel, replayDays)
						}
					})
				}
			})
		})
		if mainArea.Clicked() {
			a.playLiveChannel(index, 0)
		}
		starIcon := iconStarOutline
		starLabel := "收藏 " + channel.Name
		starBg := p.surfaceSubtle
		starBorder := p.border
		starFg := p.textMuted
		if fav {
			starIcon = iconStarFilled
			starLabel = "取消收藏 " + channel.Name
			starBg = p.goldSoft
			starBorder = p.goldBorder
			starFg = p.gold
		}
		starBtn := ui.ButtonBase(c.Key(fmt.Sprintf("live-fav-%d", index))).Size(30, 30).Radius(8).Center().
			Cursor(ui.CursorPointer).Label(starLabel).Tooltip(starLabel)
		if !fav && starBtn.Hovered() {
			starBg = p.surfaceHover
			starBorder = p.borderControl
			starFg = p.text
		}
		animStarFg := animateButtonChrome(starBtn, "lfav", starBg, starBorder, starFg)
		applyPressPose(starBtn)
		starBtn.Children(func() {
			ui.Icon(c, starIcon).Size(14, 14).TextColor(animStarFg).ContentTransition(ctIcon).PassThrough()
		})
		if starBtn.Clicked() {
			a.toggleLiveChannelFavorite(channel)
		}
	})
}

func (a *app) liveLoadingPlaceholder(c *ui.Context) {
	if skeletonReady(c, &a.live.skeletonSince, true, skeletonShowDelay) {
		liveChannelListSkeleton(c, "live-skeleton", "正在加载频道…")
	} else {
		ui.Box(c.Key("live-wait")).Grow(1).FillWidth().Label("正在加载频道…").PassThrough()
	}
}

func (a *app) liveView(c *ui.Context) {
	live := &a.live
	p := paletteFor(c)
	restoring := len(live.sources) == 0 && a.running(jobLive) && live.url != "" && !live.importOpen
	if len(live.sources) == 0 && !restoring {
		live.skeletonSince = time.Time{}
		title, hint := "添加直播源，开始看电视", "支持 M3U、TXT 频道表，以及影视配置中附带的直播。"
		if live.radioOnly {
			title, hint = "添加直播源，开始听电台", "支持 M3U、TXT 频道表；频道表里带电台、广播分组的内容会集中在电台页。"
		}
		emptyStateWithAction(c, title, hint, "添加直播源", func() {
			a.openLiveDialog()
		})
		return
	}
	ui.Column(c).Fill().Gap(12).Children(func() {
		tabSources := a.tabLiveSources()
		showSources := len(tabSources) > 1
		showSearch := len(live.channels) > 20 || live.query != ""
		showLoading := !showSources && len(live.channels) == 0 && a.running(jobLive)
		groups := live.groups()
		kindUnit := "频道"
		if live.radioOnly {
			kindUnit = "电台"
		}
		// One control line opens the page: the source tabs and the search sit on
		// the same row, so the channel wall starts right under them. The section
		// no longer carries a title block — the sidebar names the page, and every
		// row saved goes to the channels.
		if len(live.channels) > 0 || showLoading || showSearch {
			ui.Row(c).FillWidth().Padding(0, scrollGutter, 0, 0).AlignItems(ui.Center).Gap(14).Children(func() {
				if showSources {
					ui.ScrollHorizontal(c).Key("live-source-tabs").Grow(1).MinWidth(0).Gap(18).
						Scrollbars(false).AlignItems(ui.End).Children(func() {
						for _, i := range tabSources {
							source := live.sources[i]
							if underlineTab(c, "live-source", fmt.Sprintf("live-source-%d", i), source.Name, i == live.selectedSource).Clicked() {
								a.loadLiveSource(i)
							}
						}
					})
				} else {
					ui.Spacer(c)
				}
				if showSearch {
					sf := ui.SearchField(c, &live.query).Label("频道搜索").Placeholder("搜索" + kindUnit).Width(230).Radius(999).Shrink(0)
					sfBorder := p.border
					if sf.Hovered() {
						sfBorder = p.borderControl
					}
					sf.Border(1, sf.AnimateColor("live-sf-bd", sfBorder, animColor))
					if p.reduceTransparency {
						sf.Background(p.surface)
					} else {
						sf.Material(p.searchMat)
					}
					if sf.Changed() {
						live.channelList = ui.ListState{}
					}
				} else if showLoading {
					ui.Text(c, "正在读取频道…").FontSize(listSummaryFontSize).TextColor(p.textFaint).SingleLine().Shrink(0)
				}
			})
		}
		if len(live.channels) == 0 {
			if a.running(jobLive) {
				a.liveLoadingPlaceholder(c)
			} else {
				live.skeletonSince = time.Time{}
				title, hint := "这个直播来源没有频道", "可切换上方其他直播来源，或更换直播源地址。"
				if live.radioOnly {
					title, hint = "这个直播来源没有电台频道", "可切换上方其他直播来源，或更换带电台分组的频道表。"
				}
				emptyStateWithAction(c, title, hint, "更换直播源", func() {
					a.openLiveDialog()
				})
			}
			return
		}
		live.skeletonSince = time.Time{}
		resumeSource, resumeChannel := a.lastLiveChannelTarget(live.state.last)
		// The last channel of the other section is not a valid resume target
		// here: a radio station must not surface on 直播, nor the reverse.
		if resumeChannel >= 0 && resumeChannel < len(live.channels) &&
			isRadioChannel(live.channels[resumeChannel]) != live.radioOnly {
			resumeSource, resumeChannel = -1, -1
		}
		if resumeSource >= 0 || resumeChannel >= 0 {
			// A television channel is not a radio resume target: on 电台 only a
			// station the viewer actually listened to earns the resume bar.
			if !live.radioOnly || resumeChannel >= 0 {
				a.liveLastResumeBar(c, resumeChannel)
			}
		}
		allLabel, allCount := "全部频道", len(live.filteredChannels(false))
		if live.radioOnly {
			allLabel = "全部电台"
		}
		hasFavs := len(live.state.favorites) > 0
		if !hasFavs && live.group == liveGroupFavorites {
			live.group = ""
			live.resetLists = true
		}
		catchupCount := 0
		if !live.radioOnly {
			a.prewarmCNTVReplay()
			catchupCount = live.catchupCount(a.liveNow())
		}
		if catchupCount == 0 && live.group == liveGroupCatchup {
			live.group = ""
			live.resetLists = true
		}
		if live.resetLists {
			live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
			live.resetLists = false
		}
		hasSidebar := len(groups) > 0 || hasFavs || catchupCount > 0
		ui.Row(c).Grow(1).FillWidth().MinHeight(0).Gap(16).Children(func() {
			if hasSidebar {
				ui.Scroll(c).Width(180).FillHeight().Padding(0, 10, 0, 0).Gap(2).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
					ui.Text(c, "分组").FontSize(10.5).TextColor(p.textFaint).SingleLine().Padding(0, 4, 6, 4)
					if liveGroupRow(c, "grp-all", allLabel, allLabel, allCount, live.group == "", nil, ui.Transparent).Clicked() {
						if live.group != "" {
							live.group = ""
							live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
						}
					}
					if hasFavs {
						if liveGroupRow(c, "grp-fav", "收藏频道", "收藏频道", live.favoriteCount(), live.group == liveGroupFavorites, iconStarFilled, p.gold).Clicked() {
							if live.group != liveGroupFavorites {
								live.group = liveGroupFavorites
								live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
							}
						}
					}
					if catchupCount > 0 {
						if liveGroupRow(c, "grp-catchup", "可回看", "可回看频道", catchupCount, live.group == liveGroupCatchup, iconCatchup, p.accentLightText).Clicked() {
							if live.group != liveGroupCatchup {
								live.group = liveGroupCatchup
								live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
							}
						}
					}
					for _, group := range groups {
						if liveGroupRow(c, "grp-"+group, group, group, live.groupCount(group), live.group == group, nil, ui.Transparent).Clicked() {
							if live.group != group {
								live.group = group
								live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
							}
						}
					}
				})
			}
			indices := live.filteredChannels(true)
			indices = a.liveDisplayIndices(indices)
			if len(indices) == 0 {
				title, hint := "没有找到匹配的频道", "可以清空当前筛选条件，查看全部频道。"
				if live.radioOnly {
					title, hint = "没有找到匹配的电台", "可以清空当前筛选条件，查看全部电台。"
				}
				emptyStateWithAction(c, title, hint, "清空筛选", func() {
					live.query = ""
					live.group = ""
					live.channelList, live.panelChannelList = ui.ListState{}, ui.ListState{}
				})
				return
			}
			winW, _ := c.Size()
			sideW, _ := a.sidebarLayout(winW)
			contentWidth := max(0, winW-20-sideW-10-16)
			listWidth := contentWidth
			if hasSidebar {
				listWidth = max(0, contentWidth-164-16)
			}
			cols := 1
			if listWidth >= liveChannelTwoColumnsAt {
				cols = 2
			}
			if listWidth >= 1060 {
				cols = 3
			}
			if live.channelListCols != cols {
				live.channelListCols = cols
				live.channelList = ui.ListState{}
			}
			rowCount := (len(indices) + cols - 1) / cols
			live.channelList.Key = func(row int) any {
				start := row * cols
				parts := make([]string, 0, cols)
				for i := 0; i < cols && start+i < len(indices); i++ {
					parts = append(parts, strconv.Itoa(indices[start+i]))
				}
				return strings.Join(parts, "-")
			}
			live.channelList.Label = func(row int) string {
				start := row * cols
				names := make([]string, 0, cols)
				for i := 0; i < cols && start+i < len(indices); i++ {
					names = append(names, live.channels[indices[start+i]].Name)
				}
				return strings.Join(names, " / ")
			}
			list := ui.List(c, &live.channelList, rowCount, func(rowIndex int) {
				start := rowIndex * cols
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					for col := 0; col < cols; col++ {
						pos := start + col
						if pos >= len(indices) {
							ui.Box(c).Grow(1).MinWidth(0)
							continue
						}
						idx := indices[pos]
						a.liveChannelCard(c, idx, idx == resumeChannel)
					}
				})
			}).Grow(1).MinWidth(0).FillHeight().Padding(0, scrollGutter, 0, 0).Gap(10).ScrollbarStyle(scrollbarStyle(p))
			_ = list
		})
	})
}

func (a *app) liveDialog(c *ui.Context) {
	live := &a.live
	if live.importOpen && !live.importWasOpen {
		if !live.importBackup && live.input == "" && live.url != "" {
			live.input = live.url
		}
		live.importWasOpen = true
	}
	p := paletteFor(c)
	_, winH := c.Size()
	keyedDialog(c, "dlg-live", &live.importOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(p.dialogScrim).Transition(transDialogScrim)
		panel.Width(520).MaxWidth(520).MaxHeight(max(float32(240), winH-32)).Padding(24).Gap(12).Radius(26).TextColor(p.text)
		applyPane(panel, p, p.dialogMat)
		applyDialogPanelPose(c, panel)
		title := "添加直播源"
		hint := "粘贴直播频道表地址（支持 M3U、TXT 或含直播的影视配置）。"
		if live.url != "" {
			title = "更换直播源"
			hint = "导入成功后启用新地址。原地址保留在片源管理，你的频道收藏都会保留。"
		}
		if live.importBackup {
			title = "添加备用直播源"
			hint = "保存频道表地址后，可在「片源管理」中手动启用。"
		}
		ui.Text(c, title).FontSize(dialogTitleFontSize).Bold()
		ui.Scroll(c).FillWidth().MaxHeight(max(float32(120), winH-176)).Gap(12).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			ui.Text(c, hint).TextColor(p.textMuted)
			if ui.TextInput(c, &live.input).Label("直播地址").Placeholder("https://example.com/channels.m3u").FillWidth().AutoFocus().Submitted() {
				if !a.running(jobLive) {
					a.loadLiveImportFromDialog(live.input)
				}
			}
			if live.importErr != "" {
				ui.Text(c.Key("live-import-err"), live.importErr).FontSize(13).TextColor(p.warning).Transition(transInlineBanner)
			}
		})
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			if glassButton(c, "取消").Clicked() {
				live.importOpen = false
			}
			submitLabel := "导入"
			if live.importBackup {
				submitLabel = "保存备用"
			} else if a.running(jobLive) {
				submitLabel = "导入中…"
			}
			if primaryButton(c, submitLabel).Disabled(a.running(jobLive)).Clicked() {
				a.loadLiveImportFromDialog(live.input)
			}
		})
	})
	if !live.importOpen && live.importWasOpen {
		live.importWasOpen = false
		live.importErr = ""
		if live.importJobGen != 0 {
			a.cancelJobIfGen(jobLive, live.importJobGen)
			live.importJobGen = 0
		}
	}
}

// advanceLive tries each alternative once when the player fails or never starts.
func (a *app) advanceLive(p mediaPlayer) {
	if !a.playingLive || a.live.catchupProgram != nil || p == nil || a.live.playingChannel < 0 || a.live.playingChannel >= len(a.live.channels) {
		return
	}
	if p.Err() == nil && (p.Ready() || time.Since(a.live.started) < 15*time.Second) {
		return
	}
	count := len(a.live.channels[a.live.playingChannel].Streams)
	if a.live.attempts >= count {
		a.status = fmt.Sprintf("该频道的 %d 条线路均未能启动，请稍后重试", count)
		// Every line is dead: swap the card's cover for the waiting art so the
		// wall stops advertising a station that cannot open.
		a.markChannelBlank(a.live.channels[a.live.playingChannel])
		return
	}
	if !a.startLiveChannel(a.live.playingChannel, (a.live.playingStream+1)%count, a.live.attempts) {
		a.live.attempts = count
		a.markChannelBlank(a.live.channels[a.live.playingChannel])
	}
}
