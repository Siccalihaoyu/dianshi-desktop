package main

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
)

// Everything the lyric stage needs besides the words: loop mode, volume, the
// queue drawer, and the reduced form that stays at the bottom of the window
// when the stage is put away.

var iconLoop = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M5.2 9.6A3.6 3.6 0 0 1 8.8 6h8.4" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M14.6 3.6l3 2.4-3 2.4" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/><path d="M18.8 14.4a3.6 3.6 0 0 1-3.6 3.6H6.8" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M9.4 20.4l-3-2.4 3-2.4" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

var iconShuffle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4.5 7.5h3.2c1 0 1.9.5 2.5 1.3l3.6 6.4c.6.8 1.5 1.3 2.5 1.3h2.2" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M16.4 4.6l3 2.9-3 2.9" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/><path d="M4.5 16.5h3.2c1 0 1.9-.5 2.5-1.3l1-1.8" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/><path d="M16.4 13.6l3 2.9-3 2.9" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/><path d="M13.2 9.6l1.1-1.9c.6-.8 1.5-1.3 2.5-1.3h1.3" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>`))

// randIntn keeps the shuffle choice out of the import list at the call site.
func randIntn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(time.Now().UnixNano() % int64(n))
}

// --- Stage state -----------------------------------------------------------

func (a *app) minimizeMusic() {
	m := &a.music
	m.mu.Lock()
	m.mini = true
	m.queueOpen = false
	m.mu.Unlock()
	a.refreshMusicPage()
}

func (a *app) restoreMusic() {
	m := &a.music
	m.mu.Lock()
	m.mini = false
	m.mu.Unlock()
	a.refreshMusicPage()
}

func (a *app) musicMinimized() bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mini
}

// musicBarVisible reports whether the bottom bar should be drawn: while a song
// is sounding anywhere in the browser, plus the short fade after leaving. The
// strip is part of the shell, not the stage: the stage owns the whole window.
func (a *app) musicBarVisible() bool {
	if os.Getenv("DIANSHI_MUSIC_BAR") == "1" {
		return true
	}
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.playingID != "" {
		return true
	}
	return !m.miniFadeUntil.IsZero() && time.Now().Before(m.miniFadeUntil)
}

func (a *app) musicBarAlpha() float32 {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.miniFadeUntil.IsZero() {
		return 1
	}
	left := time.Until(m.miniFadeUntil)
	if left <= 0 {
		m.miniFadeUntil = time.Time{}
		return 0
	}
	frac := float32(left) / float32(240*time.Millisecond)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return frac
}

// dismissMusicForOtherMedia is the rule for leaving 音乐: the bar fades out and
// the song stops the moment another surface (live TV, radio, a film) takes the
// window, because one player cannot carry two streams.
func (a *app) dismissMusicForOtherMedia() {
	m := &a.music
	m.mu.Lock()
	if m.playingID == "" || !m.miniFadeUntil.IsZero() {
		m.mu.Unlock()
		return
	}
	m.mini = false
	m.queueOpen = false
	m.miniFadeUntil = time.Now().Add(240 * time.Millisecond)
	m.mu.Unlock()
	a.stopMusicPlayback()
}

func (a *app) musicLoopMode() int {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loopMode
}

func (a *app) toggleMusicLoop() {
	m := &a.music
	m.mu.Lock()
	m.loopMode = (m.loopMode + 1) % 3
	m.mu.Unlock()
	a.refreshMusicPage()
}

func (a *app) musicQueueOpen() bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.queueOpen
}

func (a *app) toggleMusicQueue() {
	m := &a.music
	m.mu.Lock()
	m.queueOpen = !m.queueOpen
	m.mu.Unlock()
	a.refreshMusicPage()
}

// --- Volume ----------------------------------------------------------------

func (a *app) musicVolume() float64 {
	if a.player == nil {
		return a.savedVolume
	}
	return a.player.Volume()
}

func (a *app) setMusicVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	a.savedVolume = v
	a.muted = v <= 0.001
	if a.player != nil {
		a.player.SetVolume(v)
		a.player.SetMuted(a.muted)
	}
	if a.window != nil {
		a.window.Invalidate()
	}
}

func (a *app) toggleMusicMute() {
	if a.musicVolume() > 0.001 {
		a.muted = true
		if a.player != nil {
			a.player.SetMuted(true)
		}
		if a.window != nil {
			a.window.Invalidate()
		}
		return
	}
	if a.savedVolume <= 0.001 {
		a.savedVolume = 0.8
	}
	a.muted = false
	if a.player != nil {
		a.player.SetMuted(false)
		a.player.SetVolume(a.savedVolume)
	}
	if a.window != nil {
		a.window.Invalidate()
	}
}


// musicMinimizedPlaying is true while the bar is the only place a live song can
// be seen; the caller keeps frames coming so the progress line moves.
func (a *app) musicMinimizedPlaying() bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.playingID != "" && m.mini
}

// --- Queue drawer ----------------------------------------------------------

// musicCurrentTrack returns the song that is loaded right now, so repeat-one
// can start it again from the top.
func (a *app) musicCurrentTrack() (musicTrack, bool) {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.queue {
		if t.ID == m.playingID {
			return t, true
		}
	}
	if m.playingID == "" {
		return musicTrack{}, false
	}
	return musicTrack{ID: m.playingID, Name: m.playingName, Artist: m.playingArtist, Cover: m.playingCover}, true
}



func (a *app) musicQueuePanel(c *ui.Context, p appPalette, cover string) {
	m := &a.music
	m.mu.Lock()
	queue := append([]musicTrack(nil), m.queue...)
	playingID := m.playingID
	m.mu.Unlock()

	// Frosted white card parked in the bottom-right corner: it floats over the
	// stage instead of reflowing the sleeve or the words. Three tracks is the
	// window it shows before scrolling — enough to read the order, small enough
	// to leave the lyrics alone.
	rows := len(queue)
	if rows > 3 {
		rows = 3
	}
	cardH := float32(62) + float32(rows)*46
	if cardH < 130 {
		cardH = 130
	}
	ui.Box(c.Key("music-queue-panel")).Absolute().Right(16).Bottom(100).Width(300).Height(cardH).
		Radius(16).Border(1, ui.RGBA(255, 255, 255, 0.24)).
		Background(ui.RGBA(255, 255, 255, 0.16)).Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, 0.42)).
		Children(func() {
		ui.Column(c).Fill().Padding(18, 22, 10, 14).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "播放列表").FontSize(14).TextColor(ui.RGBA(255, 255, 255, 0.96)).SingleLine()
				ui.Text(c, fmt.Sprintf("%d 首", len(queue))).FontSize(11).
					FontFeatures("tnum").TextColor(ui.RGBA(255, 255, 255, 0.55)).SingleLine()
				ui.Box(c).Grow(1).Height(1).Background(ui.RGBA(0, 0, 0, 0)).PassThrough()
				closeBtn := ui.Box(c.Key("music-queue-close")).Size(24, 24).Radius(12).Center().Shrink(0).
					Cursor(ui.CursorPointer).Background(ui.RGBA(255, 255, 255, 0.12)).Label("关闭列表")
				closeBtn.Children(func() {
					ui.Icon(c, iconClose).Size(11, 11).TextColor(ui.RGBA(255, 255, 255, 0.8)).PassThrough()
				})
				if closeBtn.Clicked() {
					a.toggleMusicQueue()
				}
			})
			if len(queue) == 0 {
				ui.Text(c, "还没有队列，从歌单或榜单里点一首开始").FontSize(12).
					TextColor(ui.RGBA(255, 255, 255, 0.5))
				return
			}
			ui.Scroll(c.Key("music-queue-scroll")).Fill().Gap(2).ScrollbarStyle(appScrollbar).Children(func() {
				for i, t := range queue {
					idx := i
					track := t
					row := ui.Row(c.Key(fmt.Sprintf("music-queue-row-%s-%d", track.ID, i))).FillWidth().
						Height(44).Padding(2, 8).Radius(8).Gap(10).AlignItems(ui.Center).
						Cursor(ui.CursorPointer).Label("播放 " + track.Name)
					current := track.ID == playingID
					bg := ui.RGBA(0, 0, 0, 0)
					switch {
					case current:
						bg = ui.RGBA(255, 255, 255, 0.20)
					case row.Hovered():
						bg = ui.RGBA(255, 255, 255, 0.10)
					}
					row.Background(row.AnimateColor(fmt.Sprintf("queue-bg-%d", idx), bg, animColor))
					row.Children(func() {
						numColor := ui.RGBA(255, 255, 255, 0.45)
						if current {
							numColor = ui.RGBA(255, 255, 255, 0.85)
						}
						ui.Text(c, fmt.Sprintf("%02d", idx+1)).FontSize(10.5).FontFeatures("tnum").
							TextColor(numColor).Width(20).Shrink(0).SingleLine()
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							nameColor := ui.RGBA(255, 255, 255, 0.94)
							if current {
								nameColor = ui.RGBA(255, 255, 255, 1)
							}
							name := ui.Text(c, track.Name).FontSize(12.5).TextColor(nameColor).SingleLine()
							if current {
								name.Bold()
							}
							if track.Artist != "" {
								ui.Text(c, track.Artist).FontSize(10.5).
									TextColor(ui.RGBA(255, 255, 255, 0.55)).SingleLine()
							}
						})
						ui.Text(c, musicDurationLabel(track.Duration)).FontSize(10.5).
							FontFeatures("tnum").TextColor(ui.RGBA(255, 255, 255, 0.45)).Width(36).Shrink(0).SingleLine()
					})
					if current && a.musicQueueRevealNeeded(track.ID) {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
					}
					if row.Clicked() {
						a.playMusicTrack(track, queue)
					}
				}
			})
		})
	})
	_ = cover
}

// musicQueueRevealNeeded reports, once per track, that the queue should scroll
// the sounding row into view — when the list is opened or the song changes.
func (a *app) musicQueueRevealNeeded(id string) bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.queueRevealID == id {
		return false
	}
	m.queueRevealID = id
	return true
}
