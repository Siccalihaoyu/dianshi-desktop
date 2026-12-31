package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// 收藏页的三个分类：电视台、影片、音乐。
const (
	favCategoryTV    = "tv"
	favCategoryVideo = "video"
	favCategoryMusic = "music"
)

func (a *app) favCategory() string {
	switch a.favCategoryID {
	case favCategoryTV, favCategoryVideo, favCategoryMusic:
		return a.favCategoryID
	}
	return favCategoryVideo
}

// --- 音乐收藏 ---------------------------------------------------------------

type musicFavorite struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Artist   string    `json:"artist,omitempty"`
	Album    string    `json:"album,omitempty"`
	Duration int       `json:"duration,omitempty"`
	Cover    string    `json:"cover,omitempty"`
	Added    time.Time `json:"added"`
}

type musicFavoritesStore struct {
	path    string
	entries []musicFavorite
	readErr error
}

func (a *app) restoreMusicFavorites() {
	sourcePath, err := savedSourcePath()
	if err != nil {
		a.musicFavs.readErr = err
		return
	}
	a.musicFavs.path = filepath.Join(filepath.Dir(sourcePath), "music_favorites.json")
	a.musicFavs.entries, a.musicFavs.readErr = readJSONFile[[]musicFavorite](a.musicFavs.path, "读取音乐收藏")
}

func (a *app) saveMusicFavorites(entries []musicFavorite) error {
	if a.musicFavs.path != "" {
		if err := writeJSONFile(a.musicFavs.path, entries); err != nil {
			return err
		}
	}
	a.musicFavs.entries = entries
	a.musicFavs.readErr = nil
	return nil
}

func (a *app) isMusicFavorite(id string) bool {
	if id == "" {
		return false
	}
	for _, e := range a.musicFavs.entries {
		if e.ID == id {
			return true
		}
	}
	return false
}

func (a *app) toggleMusicFavorite(track musicTrack) {
	if strings.TrimSpace(track.ID) == "" {
		return
	}
	kept := make([]musicFavorite, 0, len(a.musicFavs.entries)+1)
	existed := false
	for _, e := range a.musicFavs.entries {
		if e.ID == track.ID {
			existed = true
			continue
		}
		kept = append(kept, e)
	}
	if existed {
		if err := a.saveMusicFavorites(kept); err != nil {
			a.setNotice("保存音乐收藏失败：" + err.Error())
			return
		}
		a.setNotice("已取消收藏歌曲：" + track.Name)
		a.refreshMusicPage()
		return
	}
	entry := musicFavorite{
		ID:       track.ID,
		Name:     track.Name,
		Artist:   track.Artist,
		Album:    track.Album,
		Duration: track.Duration,
		Cover:    track.Cover,
		Added:    time.Now(),
	}
	entries := append([]musicFavorite{entry}, kept...)
	if err := a.saveMusicFavorites(entries); err != nil {
		a.setNotice("保存音乐收藏失败：" + err.Error())
		return
	}
	a.setNotice("已收藏歌曲：" + track.Name)
	a.refreshMusicPage()
}

func (a *app) musicFavoriteTracks() []musicTrack {
	out := make([]musicTrack, 0, len(a.musicFavs.entries))
	for _, e := range a.musicFavs.entries {
		out = append(out, musicTrack{
			ID:       e.ID,
			Name:     e.Name,
			Artist:   e.Artist,
			Album:    e.Album,
			Duration: e.Duration,
			Cover:    e.Cover,
		})
	}
	return out
}

// --- 收藏页 -----------------------------------------------------------------

// favoritesCategoryTabs draws the three pill tabs with live counts.
func (a *app) favoritesCategoryTabs(c *ui.Context) {
	p := paletteFor(c)
	counts := map[string]int{
		favCategoryTV:    len(a.live.state.favorites),
		favCategoryVideo: len(a.favorites.entries),
		favCategoryMusic: len(a.musicFavs.entries),
	}
	specs := []struct {
		id, label, unit string
	}{
		{favCategoryTV, "电视台", "个"},
		{favCategoryVideo, "影片", "部"},
		{favCategoryMusic, "音乐", "首"},
	}
	current := a.favCategory()
	ui.Column(c).FillWidth().Padding(0, scrollGutter, 0, 0).Gap(12).Children(func() {
		ui.Column(c).Gap(5).Children(func() {
			ui.Text(c, "COLLECTION").FontSize(artMicro).Bold().LetterSpacing(2.6).
				TextColor(p.accentLightText).SingleLine()
			ui.Text(c, "收藏").FontSize(artH1).Bold().LetterSpacing(-0.8).
				TextShadow(0, 8, 22, ui.RGBA(0, 0, 0, 0.30)).SingleLine()
			ui.Text(c, "追剧、电视台和音乐收藏，都收在这一页。").FontSize(artBody).
				TextColor(p.textMuted).SingleLine()
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(18).Children(func() {
			ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Gap(8).Scrollbars(false).Children(func() {
				for _, spec := range specs {
					spec := spec
					selected := spec.id == current
					btn := ui.ButtonBase(c.Key("fav-cat-"+spec.id)).Height(34).Padding(0, 14).Radius(999).
						Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Label(fmt.Sprintf("收藏分类 %s", spec.label))
					bg := ui.RGBA(255, 255, 255, 0.035)
					border := p.borderControl
					fg := p.textMuted
					countFg := p.textFaint
					if selected {
						bg, border, fg, countFg = p.accentSoft, p.accentBorder, p.accentLightText, p.accentLightText
					} else if btn.Hovered() {
						bg, border, fg = p.surfaceHover, p.borderControl, p.text
					}
					animFg := animateButtonChrome(btn, "favcat", bg, border, fg)
					applyPressPose(btn)
					btn.Children(func() {
						if spec.id == favCategoryTV {
							ui.Icon(c, iconStarFilled).Size(12, 12).TextColor(animFg).PassThrough()
						}
						ui.Text(c, spec.label).FontSize(12.5).Bold().TextColor(animFg).SingleLine().PassThrough()
						ui.Text(c, fmt.Sprintf("%d %s", counts[spec.id], spec.unit)).FontSize(11).
							FontFeatures("tnum").TextColor(countFg).SingleLine().PassThrough()
					})
					if btn.Clicked() && !selected {
						a.favCategoryID = spec.id
					}
				}
			})
		})
	})
}

func (a *app) favoritesView(c *ui.Context) {
	cat := a.favCategory()
	ui.Column(c).Fill().Gap(12).Children(func() {
		a.favoritesCategoryTabs(c)
		ui.Column(c).Key("fav-body-" + cat).Grow(1).FillWidth().MinHeight(0).Children(func() {
			switch cat {
			case favCategoryTV:
				a.favoritesTVView(c)
			case favCategoryMusic:
				a.favoritesMusicView(c)
			default:
				a.favoritesVideoView(c)
			}
		})
	})
}

// ensureLiveForFavorites makes sure the saved live playlist is parsed, so the
// 电视台 tab can show channel details even before 直播 has been opened. A failed
// load is retried at most every ten seconds instead of every frame.
func (a *app) ensureLiveForFavorites() {
	l := &a.live
	if len(l.channels) > 0 || a.running(jobLive) {
		return
	}
	phase := "load"
	if len(l.sources) == 0 {
		if !l.restore || l.url == "" {
			return
		}
		phase = "import"
	}
	if a.favLiveRetryPhase != phase {
		a.favLiveRetryPhase = phase
		a.favLiveRetryAt = time.Time{}
	}
	if time.Now().Before(a.favLiveRetryAt) {
		return
	}
	a.favLiveRetryAt = time.Now().Add(10 * time.Second)
	if phase == "import" {
		a.importLive(l.url)
		return
	}
	index := l.selectedSource
	if index < 0 || index >= len(l.sources) {
		index = 0
	}
	a.loadLiveSource(index)
}

func (a *app) favoritesTVView(c *ui.Context) {
	p := paletteFor(c)
	l := &a.live
	names := l.state.favorites
	if len(names) == 0 {
		emptyStateWithAction(c, "还没有收藏电视台", "在「直播」或「电台」里点频道卡片右侧的 ☆，收藏的频道会集中显示在这里。", "去直播看看", func() {
			a.switchTab(routeLive)
		})
		return
	}
	a.ensureLiveForFavorites()
	if len(l.channels) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(8).Children(func() {
			ui.Text(c, "正在加载频道列表…").FontSize(14).TextColor(p.textMuted)
		})
		return
	}
	byName := make(map[string]int, len(l.channels))
	for i, ch := range l.channels {
		k := liveFavoriteKey(ch.Name)
		if k == "" {
			continue
		}
		if _, ok := byName[k]; !ok {
			byName[k] = i
		}
	}
	indices := make([]int, 0, len(names))
	for _, key := range names {
		if idx, ok := byName[liveFavoriteKey(key)]; ok {
			indices = append(indices, idx)
		}
	}
	if len(indices) == 0 {
		emptyStateWithAction(c, "收藏的频道不在当前直播源里", "可以换回原来的直播源，或去直播页重新收藏其他频道。", "去直播看看", func() {
			a.switchTab(routeLive)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, fmt.Sprintf("已收藏 %d 个频道 · 按收藏顺序排列，点击即可播放", len(indices))).
			FontSize(listSummaryFontSize).FontFeatures("tnum").TextColor(p.textMuted).SingleLine()
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(0, scrollGutter, 0, 0).Gap(8).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			for i, idx := range indices {
				a.favoriteTVRow(c, p, idx, i)
			}
		})
	})
}

func (a *app) favoriteTVRow(c *ui.Context, p appPalette, idx, order int) {
	ch := a.live.channels[idx]
	row := ui.Row(c).Key(fmt.Sprintf("fav-tv-%d", order)).FillWidth().Height(64).Padding(10, 14).Radius(10).Gap(12).AlignItems(ui.Center)
	applyInteractiveSurface(row, p, 10, row.Hovered())
	row.Children(func() {
		main := ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label("播放 " + ch.Name)
		applyPressPose(main)
		main.Children(func() {
			tile := ui.Box(c).Size(40, 40).Radius(10).Center().Shrink(0).
				Background(p.surfaceSubtle).Border(1, p.border).PassThrough()
			tile.Children(func() {
				ui.Text(c, channelMonogram(ch.Name)).FontSize(13).Bold().TextColor(p.text).SingleLine().PassThrough()
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tidyChannelName(ch.Name)).FontSize(14).Bold().TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
					if isRadioChannel(ch) {
						ui.Box(c).Padding(2, 5).Radius(4).Background(p.surfaceSubtle).Border(1, p.border).Shrink(0).Children(func() {
							ui.Text(c, "电台").FontSize(8.5).Bold().TextColor(p.textFaint).SingleLine().PassThrough()
						})
					}
				})
				var parts []string
				if g := ch.Group; g != "" {
					parts = append(parts, g)
				}
				if n := len(ch.Streams); n > 1 {
					parts = append(parts, fmt.Sprintf("%d 条线路", n))
				}
				if len(parts) > 0 {
					ui.Text(c, strings.Join(parts, "   ·   ")).FontSize(11).TextColor(p.textFaint).SingleLine()
				}
			})
		})
		if main.Clicked() {
			a.playLiveChannel(idx, 0)
		}
		starBtn := ui.ButtonBase(c.Key(fmt.Sprintf("fav-tv-star-%d", order))).Size(30, 30).Radius(8).Center().
			Cursor(ui.CursorPointer).Label("取消收藏 " + ch.Name).Tooltip("取消收藏")
		animStar := animateButtonChrome(starBtn, "favtv", p.goldSoft, p.goldBorder, p.gold)
		applyPressPose(starBtn)
		starBtn.Children(func() {
			ui.Icon(c, iconStarFilled).Size(14, 14).TextColor(animStar).PassThrough()
		})
		if starBtn.Clicked() {
			a.toggleLiveChannelFavorite(ch)
		}
	})
}

func (a *app) favoritesMusicView(c *ui.Context) {
	p := paletteFor(c)
	tracks := a.musicFavoriteTracks()
	if len(tracks) == 0 {
		emptyStateWithAction(c, "还没有收藏音乐", "在「音乐」页的歌曲列表里点 ☆，收藏的歌会集中显示在这里。", "去音乐看看", func() {
			a.switchTab(routeMusic)
		})
		return
	}
	m := &a.music
	m.mu.Lock()
	playing, loadingID := m.playingID, m.loadingID
	m.mu.Unlock()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, fmt.Sprintf("已收藏 %d 首歌 · 点击任意一首播放，点 ☆ 取消收藏", len(tracks))).
			FontSize(listSummaryFontSize).FontFeatures("tnum").TextColor(p.textMuted).SingleLine()
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(0, scrollGutter, 0, 0).Gap(2).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			a.musicTrackList(c, p, tracks, playing, loadingID, false)
		})
	})
}
