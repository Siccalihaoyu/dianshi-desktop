package main

import (
	"context"
	"log"
	"path/filepath"
	"strings"

	"github.com/arixbit/qiuqiu-desktop/internal/catalog"
	"github.com/arixbit/qiuqiu-desktop/internal/titlealias"
)

// titleAliasFile holds the English→Chinese title pairs learned from naming
// sources, next to the source configuration.
const titleAliasFile = "title-alias.json"

func (a *app) restoreTitleAliases() {
	sourcePath, err := savedSourcePath()
	if err != nil {
		return
	}
	store := titlealias.New()
	if err := store.Load(filepath.Join(filepath.Dir(sourcePath), titleAliasFile)); err != nil {
		log.Printf("title-alias: %v", err)
	}
	a.titleAliases = store
}

// scanTitleLocalizer returns the title localizer for one scan: a page whose
// titles are written in English only (the priority film source) has them
// translated to the Chinese names other sites use, so the same film merges
// into one title with one source list. With a search query it first learns
// the naming pairs for that query.
func (a *app) scanTitleLocalizer(query string) func(ctx context.Context, videos []catalog.Video) {
	scanQuery := strings.Join(strings.Fields(strings.TrimSpace(query)), " ")
	return func(ctx context.Context, videos []catalog.Video) {
		if a.titleAliases == nil || !titlealias.NeedsLocalize(videos) {
			return
		}
		if scanQuery != "" {
			a.titleAliases.Ensure(ctx, scanQuery)
		}
		a.titleAliases.Rename(videos, scanQuery)
	}
}
