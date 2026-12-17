package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// openMusicAlbum loads one record and everything on it.
func (a *app) openMusicAlbum(id string) {
	id = trimSpaceASCII(id)
	if id == "" {
		return
	}
	m := &a.music
	m.mu.Lock()
	if m.albumID == id && (m.albumLoading || len(m.albumTracks) > 0) {
		m.mu.Unlock()
		return
	}
	m.albumID = id
	m.albumLoading = true
	m.albumErr = ""
	m.albumTracks = nil
	m.album = musicAlbum{ID: id}
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		album, tracks, err := musicAlbumDetail(id)
		m.mu.Lock()
		if m.albumID == id {
			m.albumLoading = false
			if err != nil {
				m.albumErr = fmt.Sprint(err)
			}
			m.album = album
			m.albumTracks = tracks
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

func (a *app) closeMusicAlbum() {
	m := &a.music
	m.mu.Lock()
	m.albumID = ""
	m.album = musicAlbum{}
	m.albumTracks = nil
	m.albumErr = ""
	m.mu.Unlock()
	a.refreshMusicPage()
}

// musicAlbumView is one record: sleeve, year, and its songs in order.
func (a *app) musicAlbumView(c *ui.Context, p appPalette) {
	m := &a.music
	m.mu.Lock()
	album := m.album
	tracks := append([]musicTrack(nil), m.albumTracks...)
	loading := m.albumLoading
	errText := m.albumErr
	playing := m.playingID
	loadingID := m.loadingID
	m.mu.Unlock()

	ui.Column(c).Fill().Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			back := ui.Row(c.Key("album-back")).Padding(5, 11).Radius(8).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("返回歌手页")
			back.Background(back.AnimateColor("album-back-bg", ui.RGBA(255, 255, 255, 0.04), animColor))
			back.Children(func() {
				ui.Text(c, "← 返回").FontSize(12).TextColor(p.textMuted).SingleLine()
			})
			applyPressPose(back)
			if back.Clicked() {
				a.closeMusicAlbum()
			}
			ui.Box(c).Grow(1).Height(1)
		})

		ui.Scroll(c.Key("album-scroll")).Fill().Gap(18).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			ui.Row(c).FillWidth().Gap(22).AlignItems(ui.End).Children(func() {
				art := ui.Box(c.Key("album-art")).Size(160, 160).Radius(14).Clip().
					Background(p.surfaceSubtle).Shrink(0).Shadow(0, 12, 30, 0, ui.RGBA(0, 0, 0, 0.45))
				art.Children(func() {
					applyPosterImage(c, art, a.poster(c, album.Cover))
				})
				ui.Column(c).Gap(6).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, "专辑").FontSize(10.5).TextColor(p.textFaint).SingleLine()
					ui.Text(c, album.Name).FontSize(26).Bold().TextColor(p.text).SingleLine()
					meta := ""
					if album.Year > 0 {
						meta = fmt.Sprintf("%d", album.Year)
					}
					if album.Count > 0 {
						if meta != "" {
							meta += " · "
						}
						meta += fmt.Sprintf("%d 首", album.Count)
					}
					if meta != "" {
						ui.Text(c, meta).FontSize(12).TextColor(p.textMuted).SingleLine()
					}
					if len(tracks) > 0 {
						ui.Row(c).Gap(8).Padding(8, 0, 0, 0).Children(func() {
							if primaryButton(c, "播放专辑").Clicked() {
								a.playMusicFromLibrary(tracks[0], tracks)
							}
						})
					}
				})
			})
			if loading {
				ui.Text(c, "正在加载专辑…").FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if errText != "" {
				ui.Text(c, "加载失败："+errText).FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if len(tracks) > 0 {
				a.musicTrackList(c, p, tracks, playing, loadingID, false)
			}
		})
	})
}

// trimSpaceASCII keeps the album id clean without dragging in a new import at
// every call site.
func trimSpaceASCII(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

