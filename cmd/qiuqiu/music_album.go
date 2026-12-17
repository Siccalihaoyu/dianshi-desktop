package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// One record: its cover, when it came out, and the songs in track order. The
// public album endpoint carries all of it in a single answer.

func musicAlbumDetail(id string) (musicAlbum, []musicTrack, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return musicAlbum{}, nil, fmt.Errorf("缺少专辑编号")
	}
	raw, err := musicOfficialGet("/api/v1/album/" + url.PathEscape(id))
	if err != nil {
		return musicAlbum{}, nil, err
	}
	var payload struct {
		Album struct {
			ID          flexID `json:"id"`
			Name        string `json:"name"`
			PicURL      string `json:"picUrl"`
			PublishTime int64  `json:"publishTime"`
			Size        int    `json:"size"`
		} `json:"album"`
		Songs []struct {
			ID   flexID `json:"id"`
			Name string `json:"name"`
			AR   []struct {
				ID   flexID `json:"id"`
				Name string `json:"name"`
			} `json:"ar"`
			DT int `json:"dt"`
		} `json:"songs"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return musicAlbum{}, nil, err
	}
	al := payload.Album
	out := musicAlbum{ID: string(al.ID), Name: al.Name, Cover: musicCoverURL(al.PicURL), Count: al.Size}
	if al.PublishTime > 0 {
		out.Year = musicAlbumYear(al.PublishTime)
	}
	tracks := make([]musicTrack, 0, len(payload.Songs))
	for _, s := range payload.Songs {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			continue
		}
		names := make([]string, 0, len(s.AR))
		artistID := ""
		for _, a := range s.AR {
			if n := strings.TrimSpace(a.Name); n != "" {
				names = append(names, n)
			}
			if artistID == "" {
				artistID = string(a.ID)
			}
		}
		tracks = append(tracks, musicTrack{
			ID:       string(s.ID),
			Name:     name,
			Artist:   strings.Join(names, " / "),
			ArtistID: artistID,
			Album:    al.Name,
			Duration: s.DT,
			Cover:    musicCoverURL(al.PicURL),
		})
	}
	return out, tracks, nil
}

// musicAlbumYear reads a record's year from its publish timestamp.
func musicAlbumYear(ms int64) int {
	if ms <= 0 {
		return 0
	}
	return time.Unix(ms/1000, 0).Year()
}
