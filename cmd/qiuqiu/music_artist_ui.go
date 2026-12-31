package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// openMusicArtist loads one artist: portrait and counts, their most played
// songs, and the records those songs come from.
func (a *app) openMusicArtist(id, name string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	m := &a.music
	m.mu.Lock()
	if m.artistID == id && (m.artistLoading || len(m.artistSongs) > 0) {
		m.mu.Unlock()
		return
	}
	m.artistID = id
	m.artistName = name
	m.artistLoading = true
	m.artistErr = ""
	m.artistSongs = nil
	m.artistAlbums = nil
	m.artistInfo = musicArtist{}
	m.artistAll = false
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		info, infoErr := musicArtistInfo(id)
		songs, songsErr := musicArtistTopSongs(id, 50)
		albums, _ := musicArtistAlbums(id, 12)
		m.mu.Lock()
		if m.artistID == id {
			m.artistLoading = false
			if infoErr != nil && songsErr != nil {
				m.artistErr = fmt.Sprint(infoErr)
			}
			m.artistInfo = info
			if name != "" {
				m.artistName = name
			}
			if info.Name != "" {
				m.artistName = info.Name
			}
			m.artistSongs = songs
			m.artistAlbums = albums
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

func (a *app) closeMusicArtist() {
	m := &a.music
	m.mu.Lock()
	m.artistID = ""
	m.artistSongs = nil
	m.artistAlbums = nil
	m.artistInfo = musicArtist{}
	m.artistErr = ""
	m.artistAll = false
	m.mu.Unlock()
	a.refreshMusicPage()
}

// musicArtistOpen reports whether the artist page owns the window right now.
func (a *app) musicArtistOpen() bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.artistID != ""
}

// musicArtistStandalone paints the artist page over a running song: same
// surface as the rest of the app, without the tab shell, so the 「返回」 chip can
// drop straight back into the lyrics.
func (a *app) musicArtistStandalone(c *ui.Context) {
	ui.Themed(c.Key("artist-standalone"), appDarkTheme(c)).Fill().Children(func() {
		p := paletteFor(c)
		ui.Box(c).Fill().LinearGradient(p.backdrop).TextColor(p.text).Children(func() {
			ui.Row(c).Fill().Padding(10).Children(func() {
				ui.Box(c).Grow(1).FillHeight().MinWidth(0).Clip().Padding(46, 26, 40, 14).Children(func() {
					a.musicArtistView(c, p)
				})
			})
		})
	})
}

// musicArtistView is the artist page: header, most played songs, records.
func (a *app) musicArtistView(c *ui.Context, p appPalette) {
	m := &a.music
	m.mu.Lock()
	loading := m.artistLoading
	errText := m.artistErr
	info := m.artistInfo
	name := m.artistName
	songs := append([]musicTrack(nil), m.artistSongs...)
	albums := append([]musicAlbum(nil), m.artistAlbums...)
	playing := m.playingID
	loadingID := m.loadingID
	showAll := m.artistAll
	m.mu.Unlock()

	visible := songs
	if !showAll && len(visible) > 10 {
		visible = visible[:10]
	}

	ui.Column(c).Fill().Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			back := ui.Row(c.Key("artist-back")).Padding(5, 11).Radius(8).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("返回音乐页")
			back.Background(back.AnimateColor("artist-back-bg", ui.RGBA(255, 255, 255, 0.04), animColor))
			back.Children(func() {
				ui.Text(c, "← 返回").FontSize(12).TextColor(p.textMuted).SingleLine()
			})
			applyPressPose(back)
			if back.Clicked() {
				a.closeMusicArtist()
			}
			ui.Box(c).Grow(1).Height(1)
		})

		ui.Scroll(c.Key("artist-scroll")).Fill().Gap(18).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
				face := ui.Box(c).Size(112, 112).Radius(56).Clip().Background(p.surfaceSubtle).Shrink(0)
				face.Children(func() {
					applyPosterImage(c, face, a.poster(c, info.Cover))
				})
				ui.Column(c).Gap(6).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontSize(24).Bold().TextColor(p.text).SingleLine()
					meta := ""
					if info.SongCount > 0 || info.AlbumCount > 0 {
						meta = fmt.Sprintf("%d 首单曲 · %d 张专辑", info.SongCount, info.AlbumCount)
					}
					if meta != "" {
						ui.Text(c, meta).FontSize(12).TextColor(p.textMuted).SingleLine()
					}
					if brief := strings.TrimSpace(info.Brief); brief != "" {
						ui.Text(c, truncateMusicLabel(brief, 62)).FontSize(11.5).TextColor(p.textFaint).SingleLine()
					}
					if len(songs) > 0 {
						ui.Row(c).Gap(8).Padding(6, 0, 0, 0).Children(func() {
							if primaryButton(c, "播放热门").Clicked() {
								a.playMusicFromLibrary(songs[0], songs)
							}
						})
					}
				})
			})
			if loading {
				ui.Text(c, "正在加载歌手…").FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if errText != "" {
				ui.Text(c, "加载失败："+errText).FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if len(visible) > 0 {
				ui.Text(c, "热门歌曲").FontSize(15.5).Bold().SingleLine()
				a.musicTrackList(c, p, visible, playing, loadingID, true)
				if len(songs) > 10 {
					label := fmt.Sprintf("查看全部 %d 首", len(songs))
					if showAll {
						label = "收起"
					}
					ui.Row(c).Children(func() {
						more := ui.Row(c.Key("artist-more")).Padding(4, 13).Radius(8).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Label(label)
						more.Background(more.AnimateColor("artist-more-bg", ui.RGBA(255, 255, 255, 0.04), animColor))
						more.Children(func() {
							ui.Text(c, label).FontSize(12).TextColor(p.accentLightText).SingleLine()
						})
						applyPressPose(more)
						if more.Clicked() {
							m.mu.Lock()
							m.artistAll = !m.artistAll
							m.mu.Unlock()
							a.refreshMusicPage()
						}
					})
				}
			}
			if len(albums) > 0 {
				ui.Text(c, "专辑").FontSize(15.5).Bold().SingleLine()
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Start).Children(func() {
					for i, al := range albums {
						if i >= 7 {
							break
						}
						card := ui.Column(c.Key(fmt.Sprintf("artist-al-%s-%d", al.ID, i))).Width(180).Shrink(0).Gap(7).
							Cursor(ui.CursorPointer).Label("打开专辑 " + al.Name)
						card.Children(func() {
							art := ui.Box(c).Size(180, 180).Radius(12).Clip().Background(p.surfaceSubtle)
							art.Children(func() {
								applyPosterImage(c, art, a.poster(c, al.Cover))
							})
							nameColor := p.text
							if card.Hovered() {
								nameColor = p.accentLightText
							}
							ui.Text(c, truncateMusicLabel(al.Name, 14)).FontSize(12.5).TextColor(nameColor).
								SingleLine().Width(180)
							year := ""
							if al.Year > 0 {
								year = fmt.Sprintf("%d", al.Year)
							}
							if year != "" {
								ui.Text(c, year).FontSize(11).TextColor(p.textFaint).SingleLine()
							}
						})
						if card.Clicked() {
							a.openMusicAlbum(al.ID)
						}
					}
				})
			}
		})
	})
}
