package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Some rows in the catalogue have no stream behind them: the label pulled the
// track off the site, or it only hands out a paid preview. Instead of skipping
// the song, the player asks 咪咕音乐 for the same recording — its search and its
// listener endpoint answer without a login — and only takes a hit that really
// serves audio, so a dead link never reaches the speakers.

const (
	miguSearchURL = "https://pd.musicapp.migu.cn/MIGUM3.0/v1.0/content/search_all.do"
	miguListenURL = "https://app.c.nf.migu.cn/MIGUM2.0/v1.0/content/sub/listenSong.do"
	miguUA        = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1"
	miguChannel   = "0146921"
	webUA         = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
	webTimeout    = 9 * time.Second
)

var webClient = &http.Client{Timeout: webTimeout}

type webHit struct {
	Name       string
	Artists    string
	Copyright  string
	ContentID  string
	HasLicense bool
}

// musicWebStreamURL resolves the same recording from the open web for a track
// the site will not serve. Title and artist both have to agree, so a cover, a
// remix or a live cut does not stand in for the song the listener picked.
func musicWebStreamURL(name, artist string, seconds int) string {
	title := strings.TrimSpace(name)
	if title == "" {
		return ""
	}
	query := title
	if a := strings.TrimSpace(artist); a != "" {
		if i := strings.IndexAny(a, "、,&/"); i > 0 {
			a = strings.TrimSpace(a[:i])
		}
		query += " " + a
	}
	hits, err := musicWebSearchMigu(query)
	if err != nil {
		return ""
	}
	for _, hit := range hits {
		if !hit.HasLicense || hit.Copyright == "" || hit.ContentID == "" {
			continue
		}
		if musicWebEdition(name, hit.Name) || musicWebScore(name, artist, hit) < 3 {
			continue
		}
		for _, flag := range []string{"HQ", "PQ", "LQ"} {
			u := musicWebMiguStream(hit, flag)
			if u != "" && musicWebServesAudio(u) && musicWebFits(u, seconds) {
				return u
			}
		}
	}
	return ""
}

// musicWebScore rates a hit: same title 2 (one containing the other 1), plus 1
// for a shared artist and 1 more when the artist list matches outright.
func musicWebScore(name, artist string, hit webHit) int {
	want := musicWebTitles(name)
	got := musicWebTitles(hit.Name)
	score := 0
	for _, w := range want {
		for _, g := range got {
			switch {
			case w != "" && w == g:
				if score < 2 {
					score = 2
				}
			case w != "" && g != "" && (strings.Contains(g, w) || strings.Contains(w, g)):
				if score < 1 {
					score = 1
				}
			}
		}
	}
	if score == 0 {
		return 0
	}
	mine := musicWebArtists(artist)
	theirs := musicWebArtists(hit.Artists)
	shared := false
	for _, a := range mine {
		for _, b := range theirs {
			if a == "" || b == "" {
				continue
			}
			if a == b {
				return score + 2
			}
			if strings.Contains(b, a) || strings.Contains(a, b) {
				shared = true
			}
		}
	}
	if shared {
		score++
	}
	return score
}

// musicWebTitles normalises a title, with and without an artist prefix some
// charts carry as "artist - song".
func musicWebTitles(s string) []string {
	out := []string{musicWebNormal(s)}
	if i := strings.LastIndex(s, "-"); i > 0 && i < len(s)-1 {
		if t := musicWebNormal(s[i+1:]); t != "" && t != out[0] {
			out = append(out, t)
		}
	}
	return out
}

// musicWebNormal strips credit noise — spaces, brackets, punctuation — so
// "左转灯 (1000 Times +1)" and "左转灯" compare equal.
func musicWebNormal(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '(', '（', '[':
			depth++
			continue
		case ')', '）', ']':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth > 0 {
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 0x4e00 && r <= 0x9fff) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func musicWebArtists(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == '、' || r == ',' || r == '&' || r == '/' || r == ';' || r == '，'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.ToLower(strings.TrimSpace(f)); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// musicWebSearchMigu asks 咪咕 for candidates.
func musicWebSearchMigu(query string) ([]webHit, error) {
	u := miguSearchURL + "?text=" + url.QueryEscape(query) +
		"&pageNo=1&pageSize=12&isCopyright=1&searchSwitch=" + url.QueryEscape(`{"song":1}`)
	raw, err := miguGet(u)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Code string `json:"code"`
		Data struct {
			Result []struct {
				Name        string          `json:"name"`
				Copyright   string          `json:"copyright"`
				CopyrightID string          `json:"copyrightId"`
				ContentID   string          `json:"contentId"`
				Singers     json.RawMessage `json:"singers"`
			} `json:"result"`
		} `json:"songResultData"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	hits := make([]webHit, 0, len(payload.Data.Result))
	for _, r := range payload.Data.Result {
		hits = append(hits, webHit{
			Name:       strings.ReplaceAll(r.Name, "&nbsp;", " "),
			Artists:    miguSingers(r.Singers),
			Copyright:  strings.TrimSpace(r.CopyrightID),
			ContentID:  strings.TrimSpace(r.ContentID),
			HasLicense: strings.TrimSpace(r.Copyright) == "1",
		})
	}
	return hits, nil
}

// miguSingers reads the artist list, which the search answers both as a string
// and as objects depending on the result.
func miguSingers(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single
	}
	var list []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &list) == nil {
		names := make([]string, 0, len(list))
		for _, s := range list {
			if s.Name != "" {
				names = append(names, s.Name)
			}
		}
		return strings.Join(names, ",")
	}
	return ""
}

// musicWebMiguStream builds the listener URL for one hit at one quality.
func musicWebMiguStream(hit webHit, flag string) string {
	return fmt.Sprintf("%s?toneFlag=%s&netType=00&userId=15548614588710179085069&ua=Android_migu"+
		"&version=5.1&copyrightId=%s&contentId=%s&resourceType=2&channel=0",
		miguListenURL, flag, url.QueryEscape(hit.Copyright), url.QueryEscape(hit.ContentID))
}

// musicWebServesAudio checks the first kilobyte, so an error page dressed as an
// mp3 does not count as a hit.
func musicWebServesAudio(u string) bool {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", webUA)
	req.Header.Set("Range", "bytes=0-2047")
	resp, err := webClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return false
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "audio") &&
		!strings.Contains(ct, "octet-stream") && !strings.Contains(ct, "mpeg") {
		return false
	}
	buf := make([]byte, 2048)
	n, _ := io.ReadFull(resp.Body, buf)
	return n > 512
}

func miguGet(u string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", miguUA)
	req.Header.Set("channel", miguChannel)
	resp, err := webClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("migu: status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<21))
}

// musicStreamBytes reads the total size of a stream, or 0 when the server will
// not say.
func musicStreamBytes(u string) int64 {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return 0
	}
	req.Header.Set("User-Agent", webUA)
	req.Header.Set("Range", "bytes=0-0")
	resp, err := webClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 && i < len(cr)-1 {
			if total, err := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64); err == nil {
				return total
			}
		}
	}
	if n := resp.ContentLength; n > 1 {
		return n
	}
	return 0
}

// musicStreamLongEnough rejects a stream that is only a preview. Some services
// answer with a 30-second clip, which must not pass for the whole song: a real
// mp3 of n seconds carries well over 11 kB per second.
func musicStreamLongEnough(u string, seconds int) bool {
	if seconds <= 0 || u == "" {
		return true
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", webUA)
	req.Header.Set("Range", "bytes=0-0")
	resp, err := webClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	cr := resp.Header.Get("Content-Range")
	if i := strings.LastIndex(cr, "/"); i >= 0 && i < len(cr)-1 {
		if total, err := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64); err == nil && total > 0 {
			return total >= int64(seconds)*11000
		}
	}
	return true
}

// musicWebEdition reports a hit that is a different cut of the song — live,
// cover, slowed, an instrumental — while the song being replaced is not.
func musicWebEdition(want, hit string) bool {
	markers := []string{"live", "现场", "cover", "翻唱", "纯音乐", "伴奏", "剪辑", "片段",
		"remix", "dj", "sped", "slowed", "reverb", "铃声", "vocal", "inst"}
	w := strings.ToLower(want)
	h := strings.ToLower(hit)
	for _, m := range markers {
		if strings.Contains(h, m) && !strings.Contains(w, m) {
			return true
		}
	}
	return false
}

// musicWebFits requires the stream to be about as long as the song it stands
// in for: 咪咕 serves 128 kbps mp3, so a few seconds per kilobyte of drift is
// fine but a live version twice as long is not.
func musicWebFits(u string, seconds int) bool {
	total := musicStreamBytes(u)
	if total <= 0 || seconds <= 0 {
		return true
	}
	low := int64(seconds) * 11000
	high := int64(seconds) * 24000
	return total >= low && total <= high
}

