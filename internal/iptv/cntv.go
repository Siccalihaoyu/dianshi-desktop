package iptv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

// CNTV replay is the one seven-day catch-up path that works from a plain
// home connection: the CCTV web platform publishes both the schedule and the
// on-demand pages for what it aired, so a channel whose playlist never
// advertises catchup can still be replayed by finding the matching video.

// CNTVReplayDays is how far back the CCTV web schedule goes.
const CNTVReplayDays = 7

const (
	cntvEPGURL      = "https://api.cntv.cn/epg/getEpgInfoByChannelNew?c=%s&serviceId=tvcctv&t=json&d=%s"
	cntvColumnURL   = "https://api.cntv.cn/NewVideo/getVideoListByColumn?id=%s&n=%d&sort=desc&p=%d&mode=0&serviceId=tvcctv"
	cntvHLSTemplate = "https://hls.cntv.lxdns.com/asp/hls/main/0303000a/3/default/%s/main.m3u8?maxbr=2048"
	cntvMaxBody     = 4 << 20
)

// ErrCNTVNoReplay is returned when a programme aired but the platform has no
// on-demand copy of it to replay.
var ErrCNTVNoReplay = errors.New("央视网暂无该节目的回看视频")

var cntvColumnIDRe = regexp.MustCompile(`TOPC\d+`)

// CNTVChannelCode maps a channel's display name onto the code the CCTV web
// schedule uses ("CCTV-13 新闻" -> "cctv13"). Channels the web schedule does
// not cover are reported as unsupported.
func CNTVChannelCode(name string) (string, bool) {
	n := strings.ToUpper(strings.TrimSpace(name))
	if n == "" {
		return "", false
	}
	n = strings.NewReplacer(" ", "", "－", "-", "—", "-", "_", "-", "频道", "").Replace(n)
	if !strings.HasPrefix(n, "CCTV") {
		return "", false
	}
	rest := strings.TrimPrefix(n, "CCTV")
	rest = strings.TrimLeft(rest, "-")
	if rest == "" {
		return "", false
	}
	if strings.HasPrefix(rest, "5+") {
		return "cctv5plus", true
	}
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits == 0 {
		return "", false
	}
	num, err := strconv.Atoi(rest[:digits])
	if err != nil || num <= 0 {
		return "", false
	}
	tail := rest[digits:]
	switch {
	case strings.HasPrefix(tail, "K"):
		switch num {
		case 4:
			return "cctv4k", true
		case 8:
			return "cctv8k", true
		}
		return "", false
	case strings.HasPrefix(tail, "+"):
		if num == 5 {
			return "cctv5plus", true
		}
		return "", false
	}
	// The web schedule has no separate feed for CCTV-9 and CCTV-14, so
	// asking for them returns an empty guide and nothing to replay.
	if num == 9 || num == 14 || num > 17 {
		return "", false
	}
	return "cctv" + strconv.Itoa(num), true
}

// SupportsReplay reports whether the playlist itself carries catchup metadata,
// i.e. a replay address can be built without asking any web service.
//
// The CCTV web schedule can replay some channels too, but not every programme it
// lists was published on demand. Whether a channel or a single slot really
// replays is therefore decided at runtime from CNTVReplayIndex, and only then
// marked in the interface.
func SupportsReplay(ch Channel) bool {
	return SupportsCatchup(ch)
}

// ReplayDays reports the replay window the playlist declares, so the interface
// can state it on the card. Channels replayed through the CCTV web schedule
// report their window only once a replay has actually been confirmed.
func ReplayDays(ch Channel) int {
	if ch.CatchupDays > 0 {
		return ch.CatchupDays
	}
	return 0
}

// CNTVProgram is one entry of the CCTV web schedule, carrying the column page
// the replay resolver needs to locate the aired item.
type CNTVProgram struct {
	Program
	ColumnURL     string
	ColumnVideos  string
	streamHorizon time.Time
}

type cntvEPGEntry struct {
	Title    string `json:"title"`
	StartAt  int64  `json:"startTime"`
	EndAt    int64  `json:"endTime"`
	Column   string `json:"column_url"`
	Videos   string `json:"columnBackvideourl"`
	ShowTime string `json:"showTime"`
}

// FetchCNTVGuide loads one channel-day of the CCTV web schedule.
func FetchCNTVGuide(ctx context.Context, client *http.Client, code string, day time.Time) ([]CNTVProgram, error) {
	code = strings.TrimSpace(strings.ToLower(code))
	if code == "" {
		return nil, nil
	}
	if client == nil {
		client = defaultEPGClient()
	}
	u := fmt.Sprintf(cntvEPGURL, url.QueryEscape(code), day.Local().Format("20060102"))
	body, err := cntvGet(ctx, client, u)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data map[string]struct {
			List []cntvEPGEntry `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析央视网节目单失败：%w", err)
	}
	entry, ok := parsed.Data[code]
	if !ok {
		return nil, nil
	}
	out := make([]CNTVProgram, 0, len(entry.List))
	for _, item := range entry.List {
		title := strings.TrimSpace(item.Title)
		if title == "" || item.StartAt <= 0 {
			continue
		}
		start := time.Unix(item.StartAt, 0)
		end := start
		if item.EndAt > item.StartAt {
			end = time.Unix(item.EndAt, 0)
		}
		out = append(out, CNTVProgram{
			Program:      Program{Title: title, Start: start, End: end},
			ColumnURL:    strings.TrimSpace(item.Column),
			ColumnVideos: strings.TrimSpace(item.Videos),
		})
	}
	return out, nil
}

// ResolveCNTVReplay finds the on-demand video for the programme that started at
// start on the given channel-day and returns its HLS address.
func ResolveCNTVReplay(ctx context.Context, client *http.Client, code string, day, start time.Time) (string, string, error) {
	if client == nil {
		client = defaultEPGClient()
	}
	guide, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		return "", "", err
	}
	var match *CNTVProgram
	for i := range guide {
		delta := guide[i].Start.Sub(start)
		if delta < 0 {
			delta = -delta
		}
		if delta <= 3*time.Minute {
			match = &guide[i]
			break
		}
	}
	if match == nil {
		return "", "", ErrCNTVNoReplay
	}
	columnIDs := []string{}
	for _, raw := range []string{match.ColumnURL, match.ColumnVideos} {
		if raw == "" {
			continue
		}
		id, err := cntvColumnID(ctx, client, raw)
		if err == nil && id != "" {
			columnIDs = append(columnIDs, id)
		}
	}
	for _, id := range columnIDs {
		if guid, ok := cntvFindVideo(ctx, client, id, match.Start); ok {
			return fmt.Sprintf(cntvHLSTemplate, guid), match.Title, nil
		}
	}
	return "", "", ErrCNTVNoReplay
}

// CNTVReplayProbe checks cheaply whether a channel-day has any replayable
// programme at all: it walks the schedule newest first, resolves each column
// once, and stops at the first clip it can confirm. A card may only advertise
// replay when this returns true.
func CNTVReplayProbe(ctx context.Context, client *http.Client, code string, day time.Time) (string, bool, error) {
	if client == nil {
		client = defaultEPGClient()
	}
	guide, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		return "", false, err
	}
	now := time.Now()
	triedColumns := map[string]bool{}
	tried := 0
	for i := len(guide) - 1; i >= 0 && tried < 6; i-- {
		prog := guide[i]
		if prog.End.After(now) {
			continue
		}
		fresh := false
		for _, raw := range []string{prog.ColumnURL, prog.ColumnVideos} {
			if raw != "" && !triedColumns[raw] {
				fresh = true
			}
		}
		if !fresh {
			continue
		}
		for _, raw := range []string{prog.ColumnURL, prog.ColumnVideos} {
			if raw == "" || triedColumns[raw] {
				continue
			}
			triedColumns[raw] = true
			tried++
			id, err := cntvColumnID(ctx, client, raw)
			if err != nil || id == "" {
				continue
			}
			if guid := cntvMatchVideo(cntvColumnPage(ctx, client, id, 1), prog.Start); guid != "" {
				return fmt.Sprintf(cntvHLSTemplate, guid), true, nil
			}
		}
	}
	return "", false, nil
}

// CNTVReplayIndex maps the start of every programme of one channel-day onto the
// on-demand address the platform really published for it. Programmes missing
// from the map never made it to the on-demand pages, so the interface can hide
// their replay button instead of offering one that fails after a click.
func CNTVReplayIndex(ctx context.Context, client *http.Client, code string, day time.Time) (map[int64]string, error) {
	if client == nil {
		client = defaultEPGClient()
	}
	guide, err := FetchCNTVGuide(ctx, client, code, day)
	if err != nil {
		return nil, err
	}
	local := day.Local()
	dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)
	now := time.Now()
	columnIDs := map[string]string{}
	columnVideos := map[string][]cntvVideo{}
	out := make(map[int64]string, len(guide))
	for _, prog := range guide {
		if prog.End.After(now) {
			continue
		}
		for _, raw := range []string{prog.ColumnURL, prog.ColumnVideos} {
			if raw == "" {
				continue
			}
			id, seen := columnIDs[raw]
			if !seen {
				id, _ = cntvColumnID(ctx, client, raw)
				columnIDs[raw] = id
			}
			if id == "" {
				continue
			}
			videos, loaded := columnVideos[id]
			if !loaded {
				videos = cntvColumnVideos(ctx, client, id, dayStart)
				columnVideos[id] = videos
			}
			if guid := cntvMatchVideo(videos, prog.Start); guid != "" {
				out[prog.Start.Unix()] = fmt.Sprintf(cntvHLSTemplate, guid)
				break
			}
		}
	}
	return out, nil
}

// cntvColumnVideos reads a column's newest clips until the listing reaches
// dayStart, so every programme of the day is covered without asking for pages
// the day cannot be on.
func cntvColumnVideos(ctx context.Context, client *http.Client, columnID string, dayStart time.Time) []cntvVideo {
	var out []cntvVideo
	for page := 1; page <= 5; page++ {
		list := cntvColumnPage(ctx, client, columnID, page)
		if len(list) == 0 {
			break
		}
		out = append(out, list...)
		oldest, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(list[len(list)-1].Time), time.Local)
		if err != nil || oldest.Before(dayStart) {
			break
		}
	}
	return out
}

func cntvColumnPage(ctx context.Context, client *http.Client, columnID string, page int) []cntvVideo {
	const perPage = 60
	u := fmt.Sprintf(cntvColumnURL, url.QueryEscape(columnID), perPage, page)
	body, err := cntvGet(ctx, client, u)
	if err != nil {
		return nil
	}
	var parsed struct {
		Data struct {
			List []cntvVideo `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	return parsed.Data.List
}

// cntvMatchVideo picks the clip that aired at start, or "" when the column
// never published this slot.
func cntvMatchVideo(list []cntvVideo, start time.Time) string {
	const exactWindow = 2 * time.Minute
	nearestWindow := 45 * time.Minute
	var best string
	var bestDelta time.Duration
	var near string
	var nearDelta, nearLate time.Duration
	for _, item := range list {
		if item.GUID == "" {
			continue
		}
		aired, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(item.Time), time.Local)
		if err != nil {
			continue
		}
		delta := aired.Sub(start)
		late := delta
		if late < 0 {
			late = -late
		}
		if late <= exactWindow && (best == "" || late < bestDelta) {
			best, bestDelta = strings.TrimSpace(item.GUID), late
		}
		if late <= nearestWindow {
			// Prefer a clip that begins at or just before the slot, so the
			// replay opens at the moment the programme actually started.
			startsEarly := delta <= 30*time.Second
			better := near == ""
			if !better && startsEarly != (nearLate <= 30*time.Second) {
				better = startsEarly
			}
			if !better && startsEarly == (nearLate <= 30*time.Second) && late < nearDelta {
				better = true
			}
			if better {
				near, nearDelta, nearLate = strings.TrimSpace(item.GUID), late, delta
			}
		}
	}
	if best != "" {
		return best
	}
	return near
}

// cntvColumnID reads the column identifier out of a CCTV column page.
func cntvColumnID(ctx context.Context, client *http.Client, pageURL string) (string, error) {
	body, err := cntvGet(ctx, client, pageURL)
	if err != nil {
		return "", err
	}
	id := cntvColumnIDRe.Find(body)
	if id == nil {
		return "", ErrCNTVNoReplay
	}
	return string(id), nil
}

type cntvVideo struct {
	Title string `json:"title"`
	Time  string `json:"time"`
	GUID  string `json:"guid"`
}

// cntvFindVideo walks a column's newest videos and returns the one that aired
// at start. News blocks are cut into many clips, so a slot rarely starts on an
// exact clock time: an exact hit wins, otherwise the closest clip aired within
// the same block is used so long rolling programmes still replay.
func cntvFindVideo(ctx context.Context, client *http.Client, columnID string, start time.Time) (string, bool) {
	videos := cntvColumnVideos(ctx, client, columnID, start.AddDate(0, 0, -2))
	guid := cntvMatchVideo(videos, start)
	return guid, guid != ""
}

// cntvGet fetches one CCTV web API endpoint the way a browser would.
func cntvGet(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	req.Header.Set("Referer", "https://tv.cctv.com/")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer httpx.DrainAndClose(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("央视网接口返回 HTTP %d", resp.StatusCode)
	}
	body, _, err := httpx.ReadLimit(resp.Body, resp.ContentLength, cntvMaxBody)
	return body, err
}
