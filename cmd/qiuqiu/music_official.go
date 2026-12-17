package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func readLimited(resp *http.Response) ([]byte, error) {
	return io.ReadAll(io.LimitReader(resp.Body, 12<<20))
}

// The public music.163.com endpoints answer a plain GET with the site's own
// headers, no signed request and no cookie. They are the primary source: the
// third-party aggregator used earlier went down with a Cloudflare 521 and took
// search, playlists and playback with it, while these kept answering.

const musicOfficialBase = "https://music.163.com"

var musicOfficialClient = proxiedClient(16 * time.Second)

func musicOfficialGet(path string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, musicOfficialBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	req.Header.Set("Referer", musicOfficialBase+"/")
	req.Header.Set("Accept", "*/*")
	resp, err := musicOfficialClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("接口返回 %d", resp.StatusCode)
	}
	return readLimited(resp)
}

// musicPlaylistDetailOfficial pulls one playlist: the v6 detail gives the
// header plus the first ten tracks, and the trackIds list is then resolved in a
// single batch call so the page opens with a full list instead of ten rows.
func musicPlaylistDetailOfficial(id string) (*musicPlaylist, error) {
	raw, err := musicOfficialGet("/api/v6/playlist/detail?id=" + url.QueryEscape(id))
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
			TrackIDs []struct {
				ID flexID `json:"id"`
			} `json:"trackIds"`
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
		Cover:     p.CoverImgURL + musicCoverSize,
		PlayCount: int64(p.PlayCount),
		Count:     p.TrackCount,
	}
	ids := make([]string, 0, len(p.TrackIDs))
	for _, t := range p.TrackIDs {
		if v := strings.TrimSpace(string(t.ID)); v != "" {
			ids = append(ids, v)
		}
	}
	if len(ids) > 200 {
		ids = ids[:200]
	}
	if len(ids) > 0 {
		if songs, err := musicSongDetails(ids); err == nil && len(songs) > 0 {
			out.Tracks = songs
		}
	}
	if len(out.Tracks) == 0 {
		for _, t := range p.Tracks {
			out.Tracks = append(out.Tracks, musicTrack{
				ID:       string(t.ID),
				Name:     cleanMusicTitle(t.Name),
				Artist:   joinArtistNames(t.AR),
				Album:    t.AL.Name,
				Duration: t.DT / 1000,
			})
		}
	}
	if out.Count == 0 {
		out.Count = len(out.Tracks)
	}
	return out, nil
}

func joinArtistNames(ar []struct {
	Name string `json:"name"`
}) string {
	names := make([]string, 0, len(ar))
	for _, a := range ar {
		if n := strings.TrimSpace(a.Name); n != "" {
			names = append(names, n)
		}
	}
	return strings.Join(names, " / ")
}

// musicSongDetails resolves a batch of ids in one request; 100 ids per call is
// what the endpoint accepts comfortably.
func musicSongDetails(ids []string) ([]musicTrack, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("没有曲目")
	}
	raw, err := musicOfficialGet("/api/song/detail?ids=[" + strings.Join(ids, ",") + "]")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Songs []struct {
			ID   flexID `json:"id"`
			Name string `json:"name"`
			AR   []struct {
				ID   flexID `json:"id"`
				Name string `json:"name"`
			} `json:"ar"`
			Artists []struct {
				ID   flexID `json:"id"`
				Name string `json:"name"`
			} `json:"artists"`
			AL struct {
				Name   string `json:"name"`
				PicURL string `json:"picUrl"`
			} `json:"al"`
			Album struct {
				Name   string `json:"name"`
				PicURL string `json:"picUrl"`
			} `json:"album"`
			DT       int `json:"dt"`
			Duration int `json:"duration"`
		} `json:"songs"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make([]musicTrack, 0, len(payload.Songs))
	for _, s := range payload.Songs {
		artist := ""
		artistID := ""
		{
			names := make([]string, 0, len(s.AR))
			for _, a := range s.AR {
				if n := strings.TrimSpace(a.Name); n != "" {
					names = append(names, n)
				}
				if artistID == "" {
					artistID = strings.TrimSpace(string(a.ID))
				}
			}
			artist = strings.Join(names, " / ")
		}
		if artist == "" {
			names := make([]string, 0, len(s.Artists))
			for _, a := range s.Artists {
				if n := strings.TrimSpace(a.Name); n != "" {
					names = append(names, n)
				}
			}
			artist = strings.Join(names, " / ")
		}
		if artistID == "" {
			for _, a := range s.Artists {
				if v := strings.TrimSpace(string(a.ID)); v != "" {
					artistID = v
					break
				}
			}
		}
		album := s.AL.Name
		cover := s.AL.PicURL
		if album == "" {
			album = s.Album.Name
		}
		if cover == "" {
			cover = s.Album.PicURL
		}
		ms := s.DT
		if ms == 0 {
			ms = s.Duration
		}
		out = append(out, musicTrack{
			ID:       string(s.ID),
			Name:     cleanMusicTitle(s.Name),
			Artist:   artist,
			Album:    album,
			Duration: ms / 1000,
			Cover:    musicCoverURL(cover),
			ArtistID: artistID,
		})
	}
	return out, nil
}

// musicSearchOfficial is the site's own search; it recognises the same ids the
// rest of the page uses.
func musicSearchOfficial(name string, limit int) ([]musicTrack, error) {
	if limit <= 0 {
		limit = 30
	}
	q := url.Values{}
	q.Set("s", name)
	q.Set("type", "1")
	q.Set("limit", fmt.Sprint(limit))
	q.Set("offset", "0")
	raw, err := musicOfficialGet("/api/search/get?" + q.Encode())
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result struct {
			Songs []struct {
				ID   flexID `json:"id"`
				Name string `json:"name"`
				AR   []struct {
					ID   flexID `json:"id"`
					Name string `json:"name"`
				} `json:"ar"`
				Artists []struct {
					ID   flexID `json:"id"`
					Name string `json:"name"`
				} `json:"artists"`
				AL struct {
					Name   string `json:"name"`
					PicURL string `json:"picUrl"`
				} `json:"al"`
				Album struct {
					Name   string `json:"name"`
					PicURL string `json:"picUrl"`
				} `json:"album"`
				DT       int `json:"dt"`
				Duration int `json:"duration"`
			} `json:"songs"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make([]musicTrack, 0, len(payload.Result.Songs))
	for _, s := range payload.Result.Songs {
		artist := ""
		artistID := ""
		{
			names := make([]string, 0, len(s.AR))
			for _, a := range s.AR {
				if n := strings.TrimSpace(a.Name); n != "" {
					names = append(names, n)
				}
				if artistID == "" {
					artistID = strings.TrimSpace(string(a.ID))
				}
			}
			artist = strings.Join(names, " / ")
		}
		if artist == "" {
			names := make([]string, 0, len(s.Artists))
			for _, a := range s.Artists {
				if n := strings.TrimSpace(a.Name); n != "" {
					names = append(names, n)
				}
			}
			artist = strings.Join(names, " / ")
		}
		if artistID == "" {
			for _, a := range s.Artists {
				if v := strings.TrimSpace(string(a.ID)); v != "" {
					artistID = v
					break
				}
			}
		}
		album := s.AL.Name
		cover := s.AL.PicURL
		if album == "" {
			album = s.Album.Name
		}
		if cover == "" {
			cover = s.Album.PicURL
		}
		ms := s.DT
		if ms == 0 {
			ms = s.Duration
		}
		out = append(out, musicTrack{
			ID:       string(s.ID),
			Name:     cleanMusicTitle(s.Name),
			Artist:   artist,
			Album:    album,
			Duration: ms / 1000,
			Cover:    musicCoverURL(cover),
			ArtistID: artistID,
		})
	}
	return out, nil
}

// musicStreamOfficial asks the player endpoint for a real stream. It answers
// with a 320 kbps URL even for a signed-out caller, which is what makes the
// page playable without a NetEase account.
func musicStreamOfficial(id string) string {
	raw, err := musicOfficialGet("/api/song/enhance/player/url?id=" + url.QueryEscape(id) +
		"&ids=[" + id + "]&br=320000")
	if err != nil {
		return ""
	}
	var payload struct {
		Data []struct {
			URL  string `json:"url"`
			Code int    `json:"code"`
			Size int64  `json:"size"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}
	for _, d := range payload.Data {
		if u := strings.TrimSpace(d.URL); strings.HasPrefix(u, "http") {
			return u
		}
	}
	return ""
}

// musicStreamMeting follows the aggregator's redirect to the mp3 it points at;
// the location is a short-lived signed URL, so it is handed to the player as is.
func musicStreamMeting(base, id string) string {
	noRedir := &http.Client{
		Timeout: 14 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	// proxiedClient builds its own transport; reuse that so the request goes
	// through the same route as everything else.
	if t, ok := musicOfficialClient.Transport.(*http.Transport); ok {
		noRedir.Transport = t
	}
	req, err := http.NewRequest(http.MethodGet, base+"?type=url&id="+url.QueryEscape(id), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	req.Header.Set("Referer", musicOfficialBase+"/")
	resp, err := noRedir.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if loc := strings.TrimSpace(resp.Header.Get("Location")); strings.HasPrefix(loc, "http") {
		return loc
	}
	if resp.StatusCode == http.StatusOK {
		// Some deployments stream the audio straight back instead of redirecting.
		if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "audio") || strings.Contains(ct, "octet") {
			return base + "?type=url&id=" + url.QueryEscape(id)
		}
	}
	return ""
}

// musicLyricOfficial returns the LRC body, or an empty string when the track has
// none.
func musicLyricOfficial(id string) (string, error) {
	raw, err := musicOfficialGet("/api/song/lyric?id=" + url.QueryEscape(id) + "&lv=1&kv=1&tv=-1")
	if err != nil {
		return "", err
	}
	var payload struct {
		LRC struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	return payload.LRC.Lyric, nil
}
