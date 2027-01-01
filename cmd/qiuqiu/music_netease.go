package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The 音乐 page is modelled on YesPlayMusic: a shelf of curated playlists, the
// charts, and a track list you can start from any row. Playback goes through an
// aggregation endpoint that hands back a real stream URL for the NetEase id, so
// the page never has to know about the vendor's signed-request machinery.

const (
	musicAPIBase    = "https://music-api.gdstudio.xyz/api.php"
	musicSource     = "netease"
	musicBoardURL   = "https://music.163.com/api/personalized/playlist?limit=12"
	musicToplistURL = "https://music.163.com/api/toplist"
	musicCoverSize  = "?param=440y440"
)

type musicTrack struct {
	ID       string
	Name     string
	Artist   string
	Album    string
	Duration int // seconds
	Cover    string
	ArtistID string
}

type musicPlaylist struct {
	ID        string
	Name      string
	Cover     string
	PlayCount int64
	Count     int
	Group     string // chart group key: main / cn / world / genre
	Update    string // chart cadence, e.g. 每周四更新
	Tracks    []musicTrack
}

// musicChartSpec is one curated chart. The vendor ships 66 of them, most of
// which nobody opens; these are the ones a desktop client puts on the shelf,
// with the foreign-language charts the page was missing.
type musicChartSpec struct {
	ID    string
	Name  string
	Group string
}

const (
	musicChartMain  = "main"  // the four headline charts
	musicChartCN    = "cn"    // more Chinese charts
	musicChartWorld = "world" // foreign charts
	musicChartGenre = "genre" // style charts
)

var musicChartCatalog = []musicChartSpec{
	// 主榜
	{"3778678", "热歌榜", musicChartMain},
	{"3779629", "新歌榜", musicChartMain},
	{"19723756", "飙升榜", musicChartMain},
	{"2884035", "原创榜", musicChartMain},
	// 外语：欧美 / 日韩 / 其他语种
	{"2809513713", "欧美热歌", musicChartWorld},
	{"2809577409", "欧美新歌", musicChartWorld},
	{"60198", "Billboard", musicChartWorld},
	{"180106", "UK 周榜", musicChartWorld},
	{"12225155968", "欧美 R&B", musicChartWorld},
	{"60131", "Oricon", musicChartWorld},
	{"5059644681", "日语榜", musicChartWorld},
	{"745956260", "韩语榜", musicChartWorld},
	{"6732051320", "俄语榜", musicChartWorld},
	{"7095271308", "泰语榜", musicChartWorld},
	{"6732014811", "越南语榜", musicChartWorld},
	{"27135204", "法国 NRJ", musicChartWorld},
	// 风格
	{"71384707", "古典", musicChartGenre},
	{"1978921795", "电音", musicChartGenre},
	{"3812895", "Beatport", musicChartGenre},
	{"5059633707", "摇滚", musicChartGenre},
	{"71385702", "ACG", musicChartGenre},
	{"3001890046", "VOCALOID", musicChartGenre},
	{"14028249541", "全球说唱", musicChartGenre},
	{"991319590", "中文说唱", musicChartGenre},
	// 华语更多
	{"5059642708", "国风", musicChartCN},
	{"5059661515", "民谣", musicChartCN},
	{"6723173524", "网络热歌", musicChartCN},
	{"5453912201", "黑胶爱听", musicChartCN},
}

// musicChartGroup is one labelled block of the chart shelf, in page order.
type musicChartGroup struct {
	Key   string
	Label string
	Note  string
	Lead  bool // headline row: wide cards with a rank number
}

var musicChartGroups = []musicChartGroup{
	{musicChartMain, "今日主榜", "每天刷新的四个总榜", true},
	{musicChartWorld, "外语榜", "欧美 / 日韩 / 小语种", false},
	{musicChartGenre, "风格榜", "按曲风切分", false},
	{musicChartCN, "华语更多", "国风 · 民谣 · 网络热歌", false},
}

// flexID accepts both "123" and 123, because the board and the playlist
// endpoint disagree on how they spell an id.
type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	*f = flexID(strings.Trim(string(b), `"`))
	return nil
}

var musicAPIClient = proxiedClient(14 * time.Second)

func musicGet(params map[string]string) ([]byte, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	req, err := http.NewRequest(http.MethodGet, musicAPIBase+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	resp, err := musicAPIClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("接口返回 %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 12<<20))
}

func musicVendorGet(target string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	req.Header.Set("Referer", "https://music.163.com/")
	resp, err := musicAPIClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("接口返回 %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 12<<20))
}

// musicSearch returns matching tracks, artist names collapsed into one line.
func musicSearch(name string, limit int) ([]musicTrack, error) {
	if tracks, err := musicSearchOfficial(name, limit); err == nil && len(tracks) > 0 {
		return tracks, nil
	}
	raw, err := musicGet(map[string]string{
		"types":  "search",
		"source": musicSource,
		"name":   name,
		"count":  strconv.Itoa(limit),
	})
	if err != nil {
		return nil, err
	}
	var items []struct {
		ID     flexID   `json:"id"`
		Name   string   `json:"name"`
		Artist []string `json:"artist"`
		Album  string   `json:"album"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	tracks := make([]musicTrack, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Name) == "" {
			continue
		}
		tracks = append(tracks, musicTrack{
			ID:     string(it.ID),
			Name:   cleanMusicTitle(it.Name),
			Artist: strings.Join(it.Artist, " / "),
			Album:  it.Album,
		})
	}
	return tracks, nil
}

// musicPlaylistDetail loads a playlist with its first tracks.
func musicPlaylistDetail(id string) (*musicPlaylist, error) {
	if p, err := musicPlaylistDetailOfficial(id); err == nil && len(p.Tracks) > 0 {
		return p, nil
	}
	raw, err := musicGet(map[string]string{"types": "playlist", "id": id})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Playlist struct {
			ID          flexID  `json:"id"`
			Name        string  `json:"name"`
			CoverImgURL string  `json:"coverImgUrl"`
			PlayCount   float64 `json:"playCount"`
			TrackCount  int     `json:"trackCount"`
			Tracks      []struct {
				ID   flexID `json:"id"`
				Name string `json:"name"`
				AR   []struct {
					Name string `json:"name"`
				} `json:"ar"`
				AL struct {
					Name string `json:"name"`
				} `json:"al"`
				DT int `json:"dt"`
			} `json:"tracks"`
		} `json:"playlist"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	p := payload.Playlist
	if strings.TrimSpace(p.Name) == "" {
		return nil, fmt.Errorf("歌单不存在")
	}
	out := &musicPlaylist{
		ID:        string(p.ID),
		Name:      p.Name,
		Cover:     musicCoverURL(p.CoverImgURL),
		PlayCount: int64(p.PlayCount),
		Count:     p.TrackCount,
	}
	for _, t := range p.Tracks {
		names := make([]string, 0, len(t.AR))
		for _, a := range t.AR {
			if n := strings.TrimSpace(a.Name); n != "" {
				names = append(names, n)
			}
		}
		out.Tracks = append(out.Tracks, musicTrack{
			ID:       string(t.ID),
			Name:     cleanMusicTitle(t.Name),
			Artist:   strings.Join(names, " / "),
			Album:    t.AL.Name,
			Duration: t.DT / 1000,
		})
	}
	if out.Count == 0 {
		out.Count = len(out.Tracks)
	}
	return out, nil
}

// musicStreamURL resolves the audio stream for one track. The site's player
// endpoint comes first, then the two aggregators that hand back a signed mp3.
func musicStreamURL(id string, seconds int) (string, error) {
	if u := musicStreamOfficial(id); u != "" && musicStreamLongEnough(u, seconds) {
		return u, nil
	}
	for _, base := range []string{"https://api.qijieya.cn/meting/", "https://api.injahow.cn/meting/"} {
		if u := musicStreamMeting(base, id); u != "" && musicStreamLongEnough(u, seconds) {
			return u, nil
		}
	}
	raw, err := musicGet(map[string]string{
		"types":  "url",
		"source": musicSource,
		"id":     id,
		"br":     "320",
	})
	if err == nil {
		var payload struct {
			URL  string `json:"url"`
			Size int64  `json:"size"`
		}
		if json.Unmarshal(raw, &payload) == nil && strings.TrimSpace(payload.URL) != "" &&
			musicStreamLongEnough(payload.URL, seconds) {
			return payload.URL, nil
		}
	}
	return "", fmt.Errorf("这首暂无版权")
}

// musicLyric fetches the LRC text for a track.
func musicLyric(id string) (string, error) {
	if text, err := musicLyricOfficial(id); err == nil && strings.TrimSpace(text) != "" {
		return text, nil
	}
	raw, err := musicGet(map[string]string{
		"types":  "lyric",
		"source": musicSource,
		"id":     id,
	})
	if err != nil {
		return "", err
	}
	var payload struct {
		Lyric string `json:"lyric"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	return payload.Lyric, nil
}

// musicBoard loads the curated shelf and the charts in one pass.
func musicBoard() ([]musicPlaylist, []musicPlaylist, error) {
	var (
		rec    []musicPlaylist
		charts []musicPlaylist
		wg     sync.WaitGroup
		recErr error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		raw, err := musicVendorGet(musicBoardURL)
		if err != nil {
			recErr = err
			return
		}
		var payload struct {
			Result []struct {
				ID        flexID  `json:"id"`
				Name      string  `json:"name"`
				PicURL    string  `json:"picUrl"`
				PlayCount float64 `json:"playCount"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			recErr = err
			return
		}
		for _, item := range payload.Result {
			if item.Name == "" || item.PicURL == "" {
				continue
			}
			rec = append(rec, musicPlaylist{
				ID:        string(item.ID),
				Name:      item.Name,
				Cover:     musicCoverURL(item.PicURL),
				PlayCount: int64(item.PlayCount),
			})
		}
	}()
	go func() {
		defer wg.Done()
		raw, err := musicVendorGet(musicToplistURL)
		if err != nil {
			return
		}
		var payload struct {
			List []struct {
				ID              flexID  `json:"id"`
				Name            string  `json:"name"`
				CoverImg        string  `json:"coverImgUrl"`
				PlayCount       float64 `json:"playCount"`
				UpdateFrequency string  `json:"updateFrequency"`
			} `json:"list"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return
		}
		byID := make(map[string]musicPlaylist, len(payload.List))
		for _, item := range payload.List {
			cover := strings.TrimSpace(item.CoverImg)
			if cover == "" {
				continue
			}
			byID[string(item.ID)] = musicPlaylist{
				ID:        string(item.ID),
				Name:      strings.TrimSpace(item.Name),
				Cover:     musicCoverURL(cover),
				PlayCount: int64(item.PlayCount),
				Update:    strings.TrimSpace(item.UpdateFrequency),
			}
		}
		// Keep the curated order: the catalogue's own listing mixes the useful
		// charts with car-brand and mini-game ones, and the shelf has to open on
		// the four headline charts rather than whatever the API lists first.
		for _, spec := range musicChartCatalog {
			pl, ok := byID[spec.ID]
			if !ok {
				continue
			}
			pl.Name = spec.Name
			pl.Group = spec.Group
			charts = append(charts, pl)
		}
	}()
	wg.Wait()
	if len(rec) == 0 && len(charts) == 0 {
		if recErr != nil {
			return nil, nil, recErr
		}
		return nil, nil, fmt.Errorf("没有取到歌单")
	}
	return rec, charts, nil
}

// musicChartsInGroup filters the shelf by group, preserving the curated order.
func musicChartsInGroup(charts []musicPlaylist, group string) []musicPlaylist {
	out := make([]musicPlaylist, 0, len(charts))
	for _, pl := range charts {
		if pl.Group == group {
			out = append(out, pl)
		}
	}
	return out
}

// cleanMusicTitle drops the "（原唱 周杰伦）" style suffixes that make a list
// unreadable, keeping the real title.
func cleanMusicTitle(name string) string {
	name = strings.TrimSpace(name)
	for _, sep := range []string{"（", "("} {
		if i := strings.Index(name, sep); i > 0 {
			name = strings.TrimSpace(name[:i])
		}
	}
	return name
}

// musicCoverURL asks the CDN for a square crop. Every cover goes through here so
// the charts and the shelves request the same size.
func musicCoverURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	switch {
	case strings.Contains(raw, "param="):
		return raw
	case strings.Contains(raw, "?"):
		return raw + "&param=440y440"
	default:
		return raw + "?param=440y440"
	}
}

func musicPlayCountLabel(n int64) string {
	switch {
	case n >= 100000000:
		return fmt.Sprintf("%.1f 亿次播放", float64(n)/100000000)
	case n >= 10000:
		return fmt.Sprintf("%.0f 万次播放", float64(n)/10000)
	case n > 0:
		return fmt.Sprintf("%d 次播放", n)
	}
	return ""
}

func musicDurationLabel(seconds int) string {
	if seconds <= 0 {
		return "--:--"
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
