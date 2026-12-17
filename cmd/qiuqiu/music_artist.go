package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// An artist page needs three things: the header (name, portrait, size), the
// songs people actually play, and the records behind them. All three sit on the
// same public endpoint family the rest of the 音乐 page uses.

type musicArtist struct {
	ID         string
	Name       string
	Cover      string
	AlbumCount int
	SongCount  int
	Brief      string
}

type musicAlbum struct {
	ID    string
	Name  string
	Cover string
	Year  int
	Count int
}

func musicArtistInfo(id string) (musicArtist, error) {
	raw, err := musicOfficialGet("/api/v1/artist/" + url.PathEscape(id))
	if err != nil {
		return musicArtist{}, err
	}
	var payload struct {
		Artist struct {
			ID        flexID `json:"id"`
			Name      string `json:"name"`
			PicURL    string `json:"picUrl"`
			Img1v1URL string `json:"img1v1Url"`
			BriefDesc string `json:"briefDesc"`
			AlbumSize int    `json:"albumSize"`
			MusicSize int    `json:"musicSize"`
		} `json:"artist"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return musicArtist{}, err
	}
	a := payload.Artist
	if strings.TrimSpace(a.Name) == "" {
		return musicArtist{}, fmt.Errorf("没有这位歌手")
	}
	cover := a.PicURL
	// img1v1 is the silhouette placeholder; only fall back to it when the real
	// portrait is missing.
	if cover == "" || strings.Contains(cover, "5639395138885805") {
		cover = a.Img1v1URL
	}
	return musicArtist{
		ID:         string(a.ID),
		Name:       a.Name,
		Cover:      musicCoverURL(cover),
		AlbumCount: a.AlbumSize,
		SongCount:  a.MusicSize,
		Brief:      strings.TrimSpace(a.BriefDesc),
	}, nil
}

func musicArtistTopSongs(id string, limit int) ([]musicTrack, error) {
	raw, err := musicOfficialGet("/api/artist/top/song?id=" + url.QueryEscape(id))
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
			AL struct {
				Name   string `json:"name"`
				PicURL string `json:"picUrl"`
			} `json:"al"`
			DT int `json:"dt"`
		} `json:"songs"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make([]musicTrack, 0, len(payload.Songs))
	for _, s := range payload.Songs {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			continue
		}
		artistID := ""
		var names []string
		for _, a := range s.AR {
			if n := strings.TrimSpace(a.Name); n != "" {
				names = append(names, n)
			}
			if artistID == "" {
				artistID = strings.TrimSpace(string(a.ID))
			}
		}
		out = append(out, musicTrack{
			ID:       string(s.ID),
			Name:     cleanMusicTitle(name),
			Artist:   strings.Join(names, " / "),
			Album:    s.AL.Name,
			Duration: s.DT / 1000,
			Cover:    musicCoverURL(s.AL.PicURL),
			ArtistID: artistID,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func musicArtistAlbums(id string, limit int) ([]musicAlbum, error) {
	if limit <= 0 {
		limit = 12
	}
	raw, err := musicOfficialGet(fmt.Sprintf("/api/artist/albums/%s?limit=%d&offset=0", url.PathEscape(id), limit))
	if err != nil {
		return nil, err
	}
	var payload struct {
		HotAlbums []struct {
			ID          flexID `json:"id"`
			Name        string `json:"name"`
			PicURL      string `json:"picUrl"`
			Size        int    `json:"size"`
			PublishTime int64  `json:"publishTime"`
		} `json:"hotAlbums"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make([]musicAlbum, 0, len(payload.HotAlbums))
	for _, a := range payload.HotAlbums {
		if strings.TrimSpace(a.Name) == "" {
			continue
		}
		year := 0
		if a.PublishTime > 0 {
			year = musicAlbumYear(a.PublishTime)
		}
		out = append(out, musicAlbum{
			ID:    string(a.ID),
			Name:  a.Name,
			Cover: musicCoverURL(a.PicURL),
			Year:  year,
			Count: a.Size,
		})
	}
	return out, nil
}
