package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The lyric screen is the one place where the app stops behaving like a video
// player. It keeps the artwork and the words on the same stage: the sleeve and
// its credits on the left, the sung line held in the middle of the right
// column, and one row of transport controls under both. The record itself tints
// the backdrop, so the screen belongs to the song instead of to the chrome.

type lyricLine struct {
	At   time.Duration
	Text string
}

// parseLyricLines turns an LRC body into timed lines. A line may carry several
// timestamps (a repeated chorus), and offset tags shift everything.
func parseLyricLines(raw string) []lyricLine {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	offset := time.Duration(0)
	var out []lyricLine
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[offset:") {
			if v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(line, "[offset:"), "]")); err == nil {
				offset = time.Duration(v) * time.Millisecond
			}
			continue
		}
		var stamps []time.Duration
		rest := line
		for strings.HasPrefix(rest, "[") {
			end := strings.Index(rest, "]")
			if end < 0 {
				break
			}
			tag := rest[1:end]
			rest = rest[end+1:]
			if at, ok := parseLyricStamp(tag); ok {
				stamps = append(stamps, at)
				continue
			}
			// A non-time tag such as [ti:] or [ar:] is metadata, not a stamp.
			stamps = nil
			break
		}
		text := strings.TrimSpace(rest)
		if len(stamps) == 0 || text == "" {
			continue
		}
		for _, at := range stamps {
			out = append(out, lyricLine{At: at - offset, Text: text})
		}
	}
	// Stable order by time; the source is usually sorted already.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].At < out[j-1].At; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func parseLyricStamp(tag string) (time.Duration, bool) {
	colon := strings.Index(tag, ":")
	if colon < 0 {
		return 0, false
	}
	mins, err := strconv.Atoi(strings.TrimSpace(tag[:colon]))
	if err != nil {
		return 0, false
	}
	rest := tag[colon+1:]
	secPart := rest
	frac := ""
	if dot := strings.IndexAny(rest, ".:"); dot >= 0 {
		secPart = rest[:dot]
		frac = rest[dot+1:]
	}
	secs, err := strconv.Atoi(strings.TrimSpace(secPart))
	if err != nil {
		return 0, false
	}
	ms := 0
	if frac != "" {
		frac = strings.TrimSpace(frac)
		if len(frac) > 3 {
			frac = frac[:3]
		}
		for len(frac) < 3 {
			frac += "0"
		}
		if v, err := strconv.Atoi(frac); err == nil {
			ms = v
		}
	}
	return time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second + time.Duration(ms)*time.Millisecond, true
}

// lyricCreditHeads are the credit lines a publisher bakes into the lyric body.
// They are not sung, so the stage keeps them out of the rolling window.
var lyricCreditHeads = []string{
	"作词", "作曲", "编曲", "制作人", "制作", "词", "曲", "混音", "母带",
	"录音", "配唱", "监制", "出品", "发行", "统筹", "企划", "吉他", "贝斯",
	"鼓", "键盘", "和声", "弦乐", "合声", "人声", "OP", "SP", "出品人",
	"特别鸣谢", "鸣谢", "总监制", "策划",
}

func lyricCreditLine(text string) bool {
	idx := strings.IndexAny(text, "：:")
	if idx <= 0 {
		return false
	}
	head := strings.TrimSpace(text[:idx])
	if head == "" || len([]rune(head)) > 8 {
		return false
	}
	for _, p := range lyricCreditHeads {
		if strings.HasPrefix(head, p) {
			return true
		}
	}
	return false
}

// stripLyricCredits drops the credit block but never empties the screen: when a
// track is nothing but credits the original lines stay.
func stripLyricCredits(lines []lyricLine) []lyricLine {
	if len(lines) < 4 {
		return lines
	}
	out := make([]lyricLine, 0, len(lines))
	for _, l := range lines {
		if lyricCreditLine(l.Text) {
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return lines
	}
	return out
}

// lyricCursor is the index of the line being sung at pos.
func lyricCursor(lines []lyricLine, pos time.Duration) int {
	idx := -1
	for i, l := range lines {
		if l.At <= pos {
			idx = i
			continue
		}
		break
	}
	return idx
}

// ensureMusicLyric loads the words for one track, once.
func (a *app) ensureMusicLyric(id string) {
	if id == "" {
		return
	}
	m := &a.music
	m.mu.Lock()
	if m.lyricID == id {
		m.mu.Unlock()
		return
	}
	m.lyricID = id
	m.lyricLoading = true
	m.lyricLines = nil
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		text, err := musicLyric(id)
		lines := stripLyricCredits(parseLyricLines(text))
		m.mu.Lock()
		if m.lyricID == id {
			if len(lines) == 0 {
				if err != nil {
					lines = []lyricLine{{Text: "歌词加载失败"}}
				} else {
					lines = []lyricLine{{Text: "这首歌没有歌词"}}
				}
			}
			m.lyricLines = lines
			m.lyricLoading = false
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

// musicNowPlaying reports whether the player is sounding a track rather than a
// channel or an episode, which decides the whole player layout.
func (a *app) musicNowPlaying() bool {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.playingID != ""
}

func (a *app) clearMusicNowPlaying() {
	m := &a.music
	m.mu.Lock()
	m.playingID = ""
	// The title, artist and sleeve stay behind on purpose: the bar at the bottom
	// still has to draw them while it fades out.
	m.lyricID = ""
	m.lyricLines = nil
	m.mu.Unlock()
}

// musicPlayerScreen replaces the video player for a track.
func (a *app) musicPlayerScreen(c *ui.Context) {
	p := paletteFor(c)
	m := &a.music
	m.mu.Lock()
	name := m.playingName
	artist := m.playingArtist
	cover := m.playingCover
	artistID, album := "", ""
	for _, t := range m.queue {
		if t.ID == m.playingID {
			artistID = t.ArtistID
			album = t.Album
			break
		}
	}
	lines := append([]lyricLine(nil), m.lyricLines...)
	lyricLoading := m.lyricLoading
	// The waiting dots play once per song, when the stage opens on it.
	if m.playingID != "" && m.dotsID != m.playingID {
		m.dotsID = m.playingID
		m.dotsSince = time.Now()
	}
	dotsAge := time.Since(m.dotsSince)
	m.mu.Unlock()
	_ = dotsAge

	var pos, dur time.Duration
	playing := false
	if a.player != nil {
		pos = a.player.Position()
		dur = a.player.Duration()
		playing = a.player.Playing()
	}

	tint, hasTint := a.musicCoverTint(cover)

	ui.Box(c.Key("music-stage")).Fill().LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: ui.RGBA(30, 32, 39, 1), At: 0}, {Color: ui.RGBA(14, 15, 20, 1), At: 0.55}, {Color: ui.RGBA(9, 10, 13, 1), At: 1}}}).Children(func() {
		// Backdrop: the sleeve itself, blurred hard and washed back, so the whole
		// screen takes the record's light instead of a flat colour ramp.
		bg := ui.Box(c.Key("music-backdrop")).Absolute().Fill().ZIndex(-1).PassThrough()
		bg.Background(ui.RGBA(9, 10, 13, 1))
		bg.Children(func() {
			applyAmbientPoster(c, bg, a.poster(c, cover), 0.52, 78, ui.LinearGradient{
				Angle: 90,
				Stops: []ui.GradientStop{
					{Color: ui.RGBA(6, 7, 10, 0.58), At: 0},
					{Color: ui.RGBA(6, 7, 10, 0.78), At: 0.5},
					{Color: ui.RGBA(6, 7, 10, 0.96), At: 1},
				},
			})
		})
		// A whisper of the sleeve's own colour over the blur, so the top of the
		// screen reads chromatic without flattening the artwork underneath.
		if hasTint {
			ui.Box(c.Key("music-glow")).Absolute().Fill().ZIndex(-1).PassThrough().
				LinearGradient(ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{Color: ui.RGBA(tint.R, tint.G, tint.B, 0.20), At: 0},
						{Color: ui.RGBA(tint.R, tint.G, tint.B, 0.05), At: 0.5},
						{Color: ui.RGBA(0, 0, 0, 0), At: 1},
					},
				})
		}
		// The sleeve and the words are laid out from the window itself, so the
		// stage reads the same on a laptop panel and on a big screen: the words
		// are always centred, and the sleeve grows into the margin beside them.
		stageW, stageH := c.Size()
		contentW := stageW - 50 - 56
		coverW := stageH * 0.30
		if coverW < 170 {
			coverW = 170
		}
		if coverW > 320 {
			coverW = 320
		}
		const sleeveGap = 48
		wordsW := contentW - 2*(coverW+sleeveGap)
		if wordsW > 720 {
			wordsW = 720
		}
		if wordsW < 360 {
			wordsW = 360
		}
		sideLeft := (contentW-wordsW)/2 - coverW - sleeveGap
		if sideLeft < 0 {
			sideLeft = 0
		}
		ui.Column(c).Fill().Padding(20, 50, 22, 56).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				back := ui.Row(c.Key("music-close")).Padding(6, 12).Radius(9).Gap(6).AlignItems(ui.Center).
					Cursor(ui.CursorPointer).Label("收起播放")
				back.Background(back.AnimateColor("music-close-bg", ui.RGBA(255, 255, 255, 0.05), animColor))
				back.Children(func() {
					ui.Text(c, "← 收起").FontSize(12).TextColor(p.textMuted).SingleLine()
				})
				applyPressPose(back)
				if back.Clicked() {
					a.minimizeMusic()
				}
			})

			ui.Row(c).FillWidth().Grow(1).AlignItems(ui.Center).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(sideLeft).Shrink(0)
					// Sleeve and credits: one column, centred on the artwork so the
					// block never looks pinned to the window edge.
					ui.Column(c).Width(coverW).Shrink(0).MinWidth(0).Gap(12).Children(func() {
						ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
							art := ui.Box(c).FillWidth().AspectRatio(1).Radius(24).Clip().Background(p.surfaceSubtle).
								Shadow(0, 24, 56, 0, ui.RGBA(0, 0, 0, 0.55))
							art.Children(func() {
								applyPosterImage(c, art, a.poster(c, cover))
							})
						})
						ui.Column(c).Gap(8).Children(func() {
							ui.Text(c, name).FontSize(30).Bold().TextColor(p.text).SingleLine()
							ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
								if artist != "" {
									who := ui.Text(c, artist).FontSize(15).TextColor(p.accentLightText).SingleLine().
										Cursor(ui.CursorPointer).Label("打开歌手 " + artist)
									if who.Clicked() && artistID != "" {
										a.openMusicArtist(artistID, artist)
									}
								}
								if artist != "" && album != "" {
									ui.Text(c, "·").FontSize(15).TextColor(p.textFaint).SingleLine()
								}
								if album != "" {
									ui.Text(c, truncateMusicLabel(album, 20)).FontSize(13.5).
										TextColor(p.textFaint).SingleLine()
								}
							})
						})
					})

					// Words, held around the line being sung. The column is capped so
					// one long line never stretches across the whole window.
					ui.Box(c).Width(sleeveGap).Shrink(0)
					ui.Column(c).Width(wordsW).Shrink(0).MinWidth(0).Gap(0).Children(func() {
						if lyricLoading {
							ui.Text(c, "正在加载歌词…").FontSize(14).TextColor(p.textFaint).
								SingleLine().TextAlign(ui.Center)
							return
						}
						if len(lines) == 0 {
							ui.Text(c, "暂无歌词").FontSize(14).TextColor(p.textFaint).
								SingleLine().TextAlign(ui.Center)
							return
						}
						// Before the first line there is nothing to follow yet, so the
						// stage waits with three dots that wink out in turn instead of
						// leaving a wall of dim text.
						if pos < lines[0].At {
							// One pass, then still: the dots wink out from the left, one
							// after another, and stay at rest until the vocal comes in.
							age := float32(dotsAge.Milliseconds())
							ui.Row(c).FillWidth().Justify(ui.Center).Gap(11).Children(func() {
								for i := 0; i < 3; i++ {
									const rest = float32(0.16)
									alpha := float32(0.9)
									start := 260 + float32(i)*240
									if age >= start+140 {
										alpha = rest
									} else if age >= start {
										k := (age - start) / 140
										alpha = 0.9 + (rest-0.9)*k
									}
									dot := ui.Box(c).Size(9, 9).Radius(5).
										Background(ui.RGBA(255, 255, 255, 1)).PassThrough()
									dot.Opacity(alpha)
								}
							})
							return
						}
						cur := lyricCursor(lines, pos)
						const span = 4
						start := cur - span
						if start < 0 {
							start = 0
						}
						end := cur + span + 1
						if end > len(lines) {
							end = len(lines)
						}
						for i := start; i < end; i++ {
							line := lines[i]
							dist := i - cur
							if dist < 0 {
								dist = -dist
							}
							size := float32(18)
							color := ui.RGBA(255, 255, 255, 0.26)
							switch dist {
							case 0:
								size = 27
								color = p.accent
							case 1:
								size = 19.5
								color = ui.RGBA(255, 255, 255, 0.52)
							case 2:
								color = ui.RGBA(255, 255, 255, 0.30)
							}
							row := ui.Row(c.Key(fmt.Sprintf("lyric-%d", i))).FillWidth().Padding(0, 7).
								Justify(ui.Center).Cursor(ui.CursorPointer).Label("跳到这句 " + line.Text)
							row.Children(func() {
								t := ui.Text(c, line.Text).FontSize(size).TextColor(color).
								TextAlign(ui.Center).Grow(1).MinWidth(0)
								if dist == 0 {
									t.Bold()
								}
							})
							if row.Clicked() && a.player != nil {
								a.player.Seek(line.At)
							}
						}
					})
				})
			})

			// Transport, held to a comfortable measure instead of the full width.
			ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(18).Children(func() {
					ui.Text(c, musicDurationLabel(int(pos/time.Second))).FontSize(11.5).
						FontFeatures("tnum").TextColor(p.textFaint).Width(44).Shrink(0).SingleLine()
					// A real slider, so the bar can be clicked or dragged to any
					seek := pos.Seconds()
					total := dur.Seconds()
					if total <= 0 {
						total = 1
					}
					bar := ui.SliderBase(c.Key("music-seek"), &seek, 0, total).Label("播放进度").
						Grow(1).MinWidth(0).Height(20)
					bar.Draw(func(pt *ui.Painter, r ui.Rect) {
						frac := float32(seek / total)
						if frac < 0 {
							frac = 0
						}
						if frac > 1 {
							frac = 1
						}
						trackY := r.Y + r.H/2 - 2
						pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 4}, ui.RGBA(255, 255, 255, 0.14), 2)
						pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W * frac, H: 4}, p.accent, 2)
						if bar.Hovered() {
							knobX := r.X + r.W*frac
							pt.Fill(ui.Rect{X: knobX - 6, Y: r.Y + r.H/2 - 6, W: 12, H: 12},
								ui.RGBA(255, 255, 255, 0.95), 6)
						}
					})
					if bar.Changed() && a.player != nil {
						a.player.Seek(time.Duration(seek * float64(time.Second)))
						a.syncNowPlayingState()
					}
					ui.Text(c, musicDurationLabel(int(dur/time.Second))).FontSize(11.5).
						FontFeatures("tnum").TextColor(p.textFaint).Width(44).Shrink(0).SingleLine()
					prev := ui.Box(c.Key("music-prev")).Size(34, 34).Radius(17).Center().Shrink(0).
						Cursor(ui.CursorPointer).Background(ui.RGBA(255, 255, 255, 0.06))
					prev.Children(func() {
						ui.Icon(c, iconPrev).Size(16, 16).TextColor(p.text).PassThrough()
					})
					if prev.Clicked() {
						if t, ok := a.musicQueueStep(-1); ok {
							a.playMusicTrack(t, nil)
						}
					}
					main := ui.Box(c.Key("music-toggle")).Size(46, 46).Radius(23).Center().Shrink(0).Cursor(ui.CursorPointer).
						Background(p.accent).Label("播放暂停")
					main.Children(func() {
						icon := iconPlay
						if playing {
							icon = iconPause
						}
						ui.Icon(c, icon).Size(17, 17).TextColor(ui.RGBA(16, 14, 10, 1)).PassThrough()
					})
					if main.Clicked() && a.player != nil {
						if playing {
							a.player.Pause()
						} else {
							a.player.Play()
						}
					}
					next := ui.Box(c.Key("music-next")).Size(34, 34).Radius(17).Center().Shrink(0).
						Cursor(ui.CursorPointer).Background(ui.RGBA(255, 255, 255, 0.06))
					next.Children(func() {
						ui.Icon(c, iconNext).Size(16, 16).TextColor(p.text).PassThrough()
					})
					if next.Clicked() {
						if t, ok := a.musicQueueStep(1); ok {
							a.playMusicTrack(t, nil)
						}
					}
					// One button, three modes: list order → repeat one → shuffle.
					mode := a.musicLoopMode()
					loop := ui.Box(c.Key("music-loop")).Size(34, 34).Radius(17).Center().Shrink(0).
						Cursor(ui.CursorPointer).Label("循环模式")
					tip := []string{"列表顺序", "单曲循环", "乱序播放"}
					if mode >= 0 && mode < len(tip) {
						loop.Tooltip(tip[mode])
					}
					loop.Background(loop.AnimateColor("music-loop-bg", func() ui.Color {
						if mode != 0 {
							return ui.RGBA(232, 184, 107, 0.16)
						}
						return ui.RGBA(255, 255, 255, 0.06)
					}(), animColor))
					loop.Children(func() {
						color := p.textMuted
						if mode != 0 {
							color = p.accent
						}
						icon := iconLoop
						if mode == 2 {
							icon = iconShuffle
						}
						ui.Icon(c, icon).Size(16, 16).TextColor(color).PassThrough()
						if mode == 1 {
							ui.Text(c, "1").FontSize(8.5).Bold().TextColor(p.accent).
								Absolute().Left(14).Top(12).SingleLine()
						}
					})
					if loop.Clicked() {
						a.toggleMusicLoop()
					}
					// Volume: icon mutes, the short slider rides next to it.
					vol := a.musicVolume()
					volBtn := ui.Box(c.Key("music-mute")).Size(34, 34).Radius(17).Center().Shrink(0).
						Cursor(ui.CursorPointer).Background(ui.RGBA(255, 255, 255, 0.06)).
						Label("静音")
					volBtn.Children(func() {
						icon := iconVolumeHigh
						if vol <= 0.001 {
							icon = iconVolumeMute
						}
						ui.Icon(c, icon).Size(16, 16).TextColor(p.text).PassThrough()
					})
					if volBtn.Clicked() {
						a.toggleMusicMute()
					}
					ui.Box(c).Width(74).Shrink(0).Height(20).Children(func() {
						v := a.musicVolume()
						vs := ui.SliderBase(c.Key("music-volume"), &v, 0, 1).Label("音量").Fill().Height(20)
						vs.Draw(func(pt *ui.Painter, r ui.Rect) {
							fr := float32(v)
							trackY := r.Y + r.H/2 - 2
							pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W, H: 4}, ui.RGBA(255, 255, 255, 0.14), 2)
							pt.Fill(ui.Rect{X: r.X, Y: trackY, W: r.W * fr, H: 4}, ui.RGBA(255, 255, 255, 0.55), 2)
						})
						if vs.Changed() {
							a.setMusicVolume(v)
						}
					})
					queueBtn := ui.Box(c.Key("music-queue")).Size(34, 34).Radius(17).Center().Shrink(0).
						Cursor(ui.CursorPointer).Label("播放列表")
					queueOpen := a.musicQueueOpen()
					queueBtn.Background(queueBtn.AnimateColor("music-queue-bg", func() ui.Color {
						if queueOpen {
							return ui.RGBA(255, 255, 255, 0.14)
						}
						return ui.RGBA(255, 255, 255, 0.06)
					}(), animColor))
					queueBtn.Children(func() {
						ui.Icon(c, iconPanelList).Size(16, 16).TextColor(p.text).PassThrough()
					})
					if queueBtn.Clicked() {
						a.toggleMusicQueue()
					}
				})
			})
		})
			if a.musicQueueOpen() {
				a.musicQueuePanel(c, p, cover)
			}
	})
}

// stopMusicPlayback closes the stage and forgets the track, so the page and the
// system panel both drop back to idle.
func (a *app) stopMusicPlayback() {
	a.clearMusicNowPlaying()
	a.closeCurrentPlayer()
	a.syncNowPlaying()
	if a.window != nil {
		a.window.Invalidate()
	}
}





