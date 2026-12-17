package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// musicMiniBar is the strip that lives on the window's bottom edge while a song
// is sounding. It carries the entire transport — seek, order, volume, queue —
// so playback can be driven from anywhere in the browser, not only from the
// lyrics page.
func (a *app) musicMiniBar(c *ui.Context) {
	p := paletteFor(c)
	m := &a.music
	m.mu.Lock()
	name := m.playingName
	artist := m.playingArtist
	cover := m.playingCover
	m.mu.Unlock()

	alpha := a.musicBarAlpha()

	var pos, dur time.Duration
	playing := false
	if a.player != nil {
		pos = a.player.Position()
		dur = a.player.Duration()
		playing = a.player.Playing()
	}

	bar := ui.Row(c.Key("music-bar")).Fill().Padding(7, 12).Gap(9).Radius(16).AlignItems(ui.Center).
		Background(ui.RGBA(255, 255, 255, 0.12)).
		Border(1, ui.RGBA(255, 255, 255, 0.16)).TextColor(p.text).PassThrough()
	bar.Shadow(0, 12, 30, 0, ui.RGBA(0, 0, 0, 0.38))
	bar.Opacity(alpha)
	bar.Children(func() {
		bar.Children(func() {
			art := ui.Box(c.Key("music-bar-art")).Size(46, 46).Radius(11).Clip().
				Background(ui.RGBA(255, 255, 255, 0.06)).Cursor(ui.CursorPointer).Label("打开正在播放")
			art.Children(func() {
				applyPosterImage(c, art, a.poster(c, cover))
			})
			if art.Clicked() {
				a.restoreMusic()
			}

			ui.Column(c).Width(122).Shrink(0).Gap(1).Cursor(ui.CursorPointer).Label("打开正在播放").
				Children(func() {
					title := ui.Text(c, truncateMusicLabel(name, 11)).FontSize(12.5).
						TextColor(ui.RGBA(255, 255, 255, 0.96)).SingleLine()
					if title.Clicked() {
						a.restoreMusic()
					}
					if artist != "" {
						who := ui.Text(c, truncateMusicLabel(artist, 12)).FontSize(10.5).
							TextColor(ui.RGBA(255, 255, 255, 0.55)).SingleLine()
						if who.Clicked() {
							a.restoreMusic()
						}
					}
				})

			ui.Text(c, musicDurationLabel(int(pos/time.Second))).FontSize(10.5).
				FontFeatures("tnum").TextColor(ui.RGBA(255, 255, 255, 0.55)).Width(38).Shrink(0).SingleLine()

			seek := pos.Seconds()
			total := dur.Seconds()
			if total <= 0 {
				total = 1
			}
			slider := ui.SliderBase(c.Key("music-bar-seek"), &seek, 0, total).Label("播放进度").
				Grow(1).MinWidth(120).Height(20)
			slider.Draw(func(pt *ui.Painter, r ui.Rect) {
				frac := float32(seek / total)
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				trackY := r.Y + r.H/2 - 2
				pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 4}, ui.RGBA(255, 255, 255, 0.16), 2)
				pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W * frac, H: 4}, p.accent, 2)
				if slider.Hovered() {
					knobX := r.X + r.W*frac
					pt.Fill(ui.Rect{X: knobX - 5, Y: r.Y + r.H/2 - 5, W: 10, H: 10},
						ui.RGBA(255, 255, 255, 0.95), 5)
				}
			})
			if slider.Changed() && a.player != nil {
				a.player.Seek(time.Duration(seek * float64(time.Second)))
				a.syncNowPlayingState()
			}

			ui.Text(c, musicDurationLabel(int(dur/time.Second))).FontSize(10.5).
				FontFeatures("tnum").TextColor(ui.RGBA(255, 255, 255, 0.55)).Width(38).Shrink(0).SingleLine()

			a.musicBarIconButton(c, "music-bar-prev", iconPrev, false, "上一首", func() {
				if t, ok := a.musicQueueStep(-1); ok {
					a.playMusicTrack(t, nil)
				}
			})

			main := ui.Box(c.Key("music-bar-toggle")).Size(36, 36).Radius(18).Center().Shrink(0).
				Cursor(ui.CursorPointer).Background(p.accent).Label("播放暂停")
			main.Children(func() {
				icon := iconPlay
				if playing {
					icon = iconPause
				}
				ui.Icon(c, icon).Size(15, 15).TextColor(ui.RGBA(16, 14, 10, 1)).PassThrough()
			})
			if main.Clicked() && a.player != nil {
				if playing {
					a.player.Pause()
				} else {
					a.player.Play()
				}
				a.window.Invalidate()
			}

			a.musicBarIconButton(c, "music-bar-next", iconNext, false, "下一首", func() {
				if t, ok := a.musicQueueStep(1); ok {
					a.playMusicTrack(t, nil)
				}
			})

			// One button, three orders: list → repeat one → shuffle.
			mode := a.musicLoopMode()
			loopIcon := iconLoop
			if mode == 2 {
				loopIcon = iconShuffle
			}
			loop := ui.Box(c.Key("music-bar-loop")).Size(30, 30).Radius(15).Center().Shrink(0).
				Cursor(ui.CursorPointer).Label("循环模式")
			tips := []string{"列表顺序", "单曲循环", "乱序播放"}
			if mode >= 0 && mode < len(tips) {
				loop.Tooltip(tips[mode])
			}
			loop.Background(loop.AnimateColor("music-bar-loop-bg", func() ui.Color {
				if mode != 0 {
					return ui.RGBA(232, 184, 107, 0.22)
				}
				return ui.RGBA(255, 255, 255, 0.08)
			}(), animColor))
			loop.Children(func() {
				color := ui.RGBA(255, 255, 255, 0.72)
				if mode != 0 {
					color = p.accent
				}
				ui.Icon(c, loopIcon).Size(15, 15).TextColor(color).PassThrough()
				if mode == 1 {
					ui.Text(c, "1").FontSize(8).Bold().TextColor(p.accent).
						Absolute().Left(12).Top(10).SingleLine()
				}
			})
			if loop.Clicked() {
				a.toggleMusicLoop()
			}

			vol := a.musicVolume()
			a.musicBarIconButton(c, "music-bar-mute", func() *ui.SVG {
				if vol <= 0.001 {
					return iconVolumeMute
				}
				return iconVolumeHigh
			}(), false, "静音", func() {
				a.toggleMusicMute()
			})

			ui.Box(c).Width(58).Shrink(0).Height(20).Children(func() {
				v := a.musicVolume()
				vs := ui.SliderBase(c.Key("music-bar-volume"), &v, 0, 1).Label("音量").Fill().Height(20)
				vs.Draw(func(pt *ui.Painter, r ui.Rect) {
					fr := float32(v)
					trackY := r.Y + r.H/2 - 2
					pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 4}, ui.RGBA(255, 255, 255, 0.16), 2)
					pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W * fr, H: 4}, ui.RGBA(255, 255, 255, 0.62), 2)
				})
				if vs.Changed() {
					a.setMusicVolume(v)
				}
			})

			queueOpen := a.musicQueueOpen()
			queue := ui.Box(c.Key("music-bar-queue")).Size(30, 30).Radius(15).Center().Shrink(0).
				Cursor(ui.CursorPointer).Label("播放列表")
			queue.Background(queue.AnimateColor("music-bar-queue-bg", func() ui.Color {
				if queueOpen {
					return ui.RGBA(255, 255, 255, 0.22)
				}
				return ui.RGBA(255, 255, 255, 0.08)
			}(), animColor))
			queue.Children(func() {
				ui.Icon(c, iconPanelList).Size(15, 15).TextColor(ui.RGBA(255, 255, 255, 0.92)).PassThrough()
			})
			if queue.Clicked() {
				a.toggleMusicQueue()
			}

			a.musicBarIconButton(c, "music-bar-close", iconClose, false, "停止播放", func() {
				a.stopMusicPlayback()
			})
		})
	})
}

// musicBarIconButton is the shared 30px round control used by the bottom strip.
func (a *app) musicBarIconButton(c *ui.Context, key string, icon *ui.SVG, active bool, label string, onTap func()) {
	b := ui.Box(c.Key(key)).Size(30, 30).Radius(15).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(label)
	b.Background(b.AnimateColor(key+"-bg", func() ui.Color {
		if active {
			return ui.RGBA(255, 255, 255, 0.22)
		}
		return ui.RGBA(255, 255, 255, 0.08)
	}(), animColor))
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(ui.RGBA(255, 255, 255, 0.92)).PassThrough()
	})
	if b.Clicked() && onTap != nil {
		onTap()
	}
}




