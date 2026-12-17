package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/douban"
	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
	"github.com/arixbit/qiuqiu-desktop/internal/tmdb"
)

// doubanPosterSearcher finds artwork straight from Douban's title search: no
// poster service, no token, no shared cache. Each lookup asks the web and the
// picked image is downloaded right away.
type doubanPosterSearcher struct {
	client *douban.Client
}

func newDoubanPosterSearcher() localPosterSearcher {
	return doubanPosterSearcher{client: &douban.Client{HTTP: httpx.NewClient(8 * time.Second)}}
}

func (s doubanPosterSearcher) Search(ctx context.Context, title, year string, kind tmdb.Kind) ([]tmdb.Match, error) {
	suggestions, err := s.client.Suggest(ctx, title)
	if err != nil {
		return nil, err
	}
	matches := make([]tmdb.Match, 0, len(suggestions))
	for index, item := range suggestions {
		itemKind := tmdb.Movie
		if item.Type == "tv" || strings.TrimSpace(item.Episode) != "" {
			itemKind = tmdb.TV
		}
		if kind != "" && itemKind != kind {
			continue
		}
		if year != "" && item.Year != year {
			continue
		}
		id, err := strconv.Atoi(item.ID)
		if err != nil || id <= 0 {
			// Keep the row addressable even if Douban returns a non-numeric id.
			id = index + 1
		}
		matches = append(matches, tmdb.Match{
			ID:            id,
			Kind:          itemKind,
			Title:         item.Title,
			OriginalTitle: item.SubTitle,
			Year:          item.Year,
			PosterURL:     item.Img,
		})
	}
	return matches, nil
}
