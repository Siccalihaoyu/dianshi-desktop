package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The 音乐 page follows YesPlayMusic's shape: the shelf of curated playlists
// first, then the charts, then a full track list you can start from any row.
// Everything comes from the same vendor catalogue the desktop client uses, so
// covers, artist names and durations are real rather than placeholders.

const (
	musicCardWidth = 168
	musicCardCover = 168
	musicTrackRowH = 42
)

// musicHomeView is the landing view: search, curated shelf, charts.
func (a *app) musicHomeView(c *ui.Context, p appPalette) {
	m := &a.music
	m.mu.Lock()
	loading := m.homeLoading
	errText := m.homeErr
	rec := append([]musicPlaylist(nil), m.recommended...)
	charts := append([]musicPlaylist(nil), m.charts...)
	searching := m.searchLoading
	searchQuery := m.searchQuery
	searchTracks := append([]musicTrack(nil), m.searchTracks...)
	note := m.note
	playing := m.playingID
	loadingID := m.loadingID
	m.mu.Unlock()

	ui.Column(c).Fill().Gap(16).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			sf := ui.SearchField(c, &a.music.query).Label("音乐搜索").
				Placeholder("歌名、歌手或专辑，中英日韩都行").Grow(1).MaxWidth(560).MinWidth(0).Radius(999)
			sfBorder := p.borderControl
			if sf.Hovered() {
				sfBorder = ui.RGBA(255, 255, 255, 0.22)
			}
			sf.Border(1, sf.AnimateColor("music-sf-bd", sfBorder, animColor))
			if p.reduceTransparency {
				sf.Background(p.surface)
			} else {
				sf.Material(p.searchMat).Shadow(0, 6, 16, 0, ui.RGBA(0, 0, 0, 0.22))
			}
			if sf.Submitted() {
				a.searchMusicTracks(a.music.query)
			}
			if primaryButton(c, "搜索").Clicked() {
				a.searchMusicTracks(a.music.query)
			}
		})
		if note != "" {
			ui.Row(c).FillWidth().Padding(9, 12).Radius(9).Gap(8).AlignItems(ui.Center).
				Background(ui.RGBA(226, 148, 92, 0.14)).Border(1, ui.RGBA(226, 148, 92, 0.32)).Children(func() {
				ui.Text(c, note).FontSize(12.5).TextColor(p.text).SingleLine()
			})
		}
		if searchQuery != "" {
			ui.Scroll(c.Key("music-search-scroll")).Fill().Gap(10).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, "搜索 \u201c"+searchQuery+"\u201d").FontSize(15.5).Bold().SingleLine().Grow(1).MinWidth(0)
					if ui.Text(c, "返回推荐").FontSize(12).TextColor(p.accentLightText).SingleLine().Clicked() {
						m.mu.Lock()
						m.searchQuery = ""
						m.searchTracks = nil
						m.mu.Unlock()
					}
				})
				if searching {
					ui.Text(c, "正在搜索…").FontSize(12.5).TextColor(p.textMuted).SingleLine()
				} else if len(searchTracks) == 0 {
					emptyState(c, "没有找到歌曲", "换个歌名或歌手试试。")
				} else {
					a.musicTrackList(c, p, searchTracks, playing, loadingID, false)
				}
			})
			return
		}
		ui.Scroll(c.Key("music-home-scroll")).Fill().Gap(18).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			if loading && len(rec) == 0 && len(charts) == 0 {
				ui.Text(c, "正在加载歌单…").FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if errText != "" {
				ui.Text(c, "歌单加载失败："+errText).FontSize(12.5).TextColor(p.textMuted).SingleLine()
			}
			if len(charts) > 0 {
				sectionTitle(c, "排行榜", len(charts), "榜")
				for gi, group := range musicChartGroups {
					rows := musicChartsInGroup(charts, group.Key)
					if len(rows) == 0 {
						continue
					}
					if gi > 0 {
						ui.Box(c).FillWidth().Height(6)
					}
					musicChartGroupHeader(c, p, group, len(rows))
					perRow := 4
					for start := 0; start < len(rows); start += perRow {
						end := start + perRow
						if end > len(rows) {
							end = len(rows)
						}
						ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
							for i := start; i < end; i++ {
								a.musicChartRow(c, p, rows[i], i, group.Lead)
							}
						})
					}
				}
			}
			if len(rec) > 0 {
				recState := a.shelfState("music-recommended")
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					sectionTitle(c, "推荐歌单", len(rec), "个")
					ui.Spacer(c)
					a.shelfArrows(c, p, "music-recommended", recState, 3*(musicCardWidth+14))
				})
				shelf := ui.ScrollHorizontal(c.Key("music-recommended")).FillWidth().Height(208).
					Gap(14).Scrollbars(false).TrackScroll(recState)
				shelf.Children(func() {
					for i, pl := range rec {
						a.musicPlaylistCard(c, p, pl, i, false)
					}
				})
			}
			a.musicRadioCrossLink(c)
		})
	})
}

// musicChartGroupHeader labels one block of the chart shelf: the block name, a
// one-line note about what is in it, and how many charts it holds.
func musicChartGroupHeader(c *ui.Context, p appPalette, group musicChartGroup, total int) {
	ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Padding(6, 0, 0, 0).Children(func() {
		ui.Box(c).Size(3, 13).Radius(2).Shrink(0).LinearGradient(primaryGradient(p))
		ui.Text(c, group.Label).FontSize(14).Bold().LetterSpacing(-0.1).TextColor(p.text).SingleLine().Shrink(0)
		if group.Note != "" {
			ui.Text(c, group.Note).FontSize(11.5).TextColor(p.textFaint).SingleLine().Shrink(0)
		}
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%d 榜", total)).FontSize(11).FontFeatures("tnum").
			TextColor(p.textFaint).SingleLine().Shrink(0)
	})
}

// musicChartRow is one chart: a horizontal card that shares the row width with
// its siblings, so four charts fill the page instead of huddling in the
// top-left corner. Headline charts carry their rank; the rest carry the chart's
// refresh cadence.
func (a *app) musicChartRow(c *ui.Context, p appPalette, pl musicPlaylist, index int, lead bool) {
	card := ui.Row(c.Key(fmt.Sprintf("music-chart-%s-%d", pl.ID, index))).Grow(1).MinWidth(0).
		Height(88).Padding(10).Gap(12).Radius(16).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label("打开榜单 " + pl.Name).Tooltip(pl.Name)
	bg := p.surface
	border := p.border
	if card.Hovered() {
		bg, border = p.surfaceHover, p.borderControl
	}
	card.Background(card.AnimateColor("music-chart-bg", bg, animColor)).
		Border(1, card.AnimateColor("music-chart-bd", border, animColor))
	meta := pl.Update
	if meta == "" || lead {
		if count := musicPlayCountLabel(pl.PlayCount); count != "" {
			meta = count
		}
	}
	card.Children(func() {
		cover := ui.Box(c).Size(68, 68).Radius(12).Clip().Shrink(0).
			Background(p.surfaceSubtle).
			Border(1, ui.RGBA(255, 255, 255, 0.08)).
			Shadow(0, 10, 22, 0, ui.RGBA(0, 0, 0, 0.32))
		if card.Hovered() {
			cover.Shadow(0, 16, 30, 0, ui.RGBA(0, 0, 0, 0.48)).
				Shadow(0, 12, 28, 0, p.accent.Alpha(0.18))
		}
		cover.Children(func() {
			applyPosterImage(c, cover, a.poster(c, pl.Cover))
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				if lead {
					ui.Text(c, fmt.Sprintf("%02d", index+1)).FontSize(10).Bold().LetterSpacing(0.8).
						FontFeatures("tnum").TextColor(p.accent).Shrink(0)
				}
				ui.Text(c, truncateMusicLabel(pl.Name, 12)).FontSize(13).Bold().
					LetterSpacing(-0.1).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
			})
			if meta != "" {
				ui.Text(c, meta).FontSize(11).FontFeatures("tnum").
					TextColor(p.textFaint).SingleLine()
			} else {
				ui.Text(c, "榜单").FontSize(11).TextColor(p.textFaint).SingleLine()
			}
		})
	})
	applyCardPose(card)
	if card.Clicked() {
		a.openMusicPlaylist(pl)
	}
}

// musicPlaylistCard is one shelf tile: square artwork, name, play count.
func (a *app) musicPlaylistCard(c *ui.Context, p appPalette, pl musicPlaylist, index int, chart bool) {
	card := ui.Column(c.Key(fmt.Sprintf("music-pl-%s-%d", pl.ID, index))).Width(musicCardWidth).Shrink(0).
		Gap(9).Cursor(ui.CursorPointer).Label("打开歌单 " + pl.Name).Tooltip(pl.Name)
	card.Children(func() {
		cover := ui.Box(c).Size(musicCardCover, musicCardCover).Radius(16).Clip().
			Background(p.surfaceSubtle).
			Border(1, ui.RGBA(255, 255, 255, 0.08)).
			Shadow(0, 12, 26, 0, ui.RGBA(0, 0, 0, 0.34)).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.07))
		if card.Hovered() {
			cover.Shadow(0, 20, 40, 0, ui.RGBA(0, 0, 0, 0.52)).
				Shadow(0, 14, 34, 0, p.accent.Alpha(0.20))
		}
		cover.Children(func() {
			applyPosterImage(c, cover, a.poster(c, pl.Cover))
			if chart {
				ui.Text(c, fmt.Sprintf("%02d", index+1)).FontSize(10).Bold().
					LetterSpacing(0.8).FontFeatures("tnum").TextColor(p.accentText).
					Absolute().Top(8).Left(8).Padding(2, 8).Radius(999).
					LinearGradient(primaryGradient(p)).
					Shadow(0, 4, 10, 0, p.accent.Alpha(0.38)).PassThrough()
			}
			if pl.PlayCount > 0 {
				ui.Text(c, musicPlayCountLabel(pl.PlayCount)).FontSize(10).
					LetterSpacing(0.2).TextColor(ui.RGBA(255, 255, 255, 0.88)).Absolute().Bottom(8).Left(8).
					Padding(2, 7).Radius(999).Background(ui.RGBA(6, 6, 11, 0.52)).
					Border(1, ui.RGBA(255, 255, 255, 0.12)).PassThrough()
			}
		})
		ui.Text(c, truncateMusicLabel(pl.Name, 13)).FontSize(12.5).Bold().LetterSpacing(-0.1).TextColor(p.text).
			SingleLine().Width(musicCardWidth)
	})
	applyCardPose(card)
	if card.Clicked() {
		a.openMusicPlaylist(pl)
	}
}

// musicPlaylistView shows one playlist with its tracks.
func (a *app) musicPlaylistView(c *ui.Context, p appPalette) {
	m := &a.music
	m.mu.Lock()
	title := m.openName
	cover := m.openCover
	count := m.openCount
	loading := m.openLoading
	errText := m.openErr
	tracks := append([]musicTrack(nil), m.openTracks...)
	note := m.note
	playing := m.playingID
	loadingID := m.loadingID
	m.mu.Unlock()

	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			back := ui.Row(c.Key("music-back")).Padding(5, 11).Radius(8).Gap(6).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("返回音乐首页")
			back.Background(back.AnimateColor("music-back-bg", ui.RGBA(255, 255, 255, 0.04), animColor))
			back.Children(func() {
				ui.Text(c, "← 返回").FontSize(12).TextColor(p.textMuted).SingleLine()
			})
			applyPressPose(back)
			if back.Clicked() {
				a.closeMusicPlaylist()
			}
			ui.Box(c).Grow(1).Height(1)
			if count > 0 {
				ui.Text(c, fmt.Sprintf("%d 首", count)).FontSize(listSummaryFontSize).
					FontFeatures("tnum").TextColor(p.textFaint).Shrink(0)
			}
		})
		if note != "" {
			ui.Row(c).FillWidth().Padding(9, 12).Radius(9).Gap(8).AlignItems(ui.Center).
				Background(ui.RGBA(226, 148, 92, 0.14)).Border(1, ui.RGBA(226, 148, 92, 0.32)).Children(func() {
				ui.Text(c, note).FontSize(12.5).TextColor(p.text).SingleLine()
			})
		}
		ui.Scroll(c.Key("music-tracks-scroll")).Fill().Gap(4).ScrollbarStyle(scrollbarStyle(p)).Children(func() {
			if len(cover) > 0 || title != "" {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Padding(2, 2, 12, 2).Children(func() {
					art := ui.Box(c).Size(92, 92).Radius(10).Clip().Background(p.surfaceSubtle).Shrink(0)
					art.Children(func() {
						applyPosterImage(c, art, a.poster(c, cover))
					})
					ui.Column(c).Gap(6).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, title).FontSize(18).Bold().TextColor(p.text).SingleLine()
						line := "歌单"
						if len(tracks) > 0 {
							line = fmt.Sprintf("%d 首 · 点任意一首开始播放", len(tracks))
						}
						ui.Text(c, line).FontSize(12).TextColor(p.textMuted).SingleLine()
						ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0, 0, 0).Children(func() {
							if len(tracks) > 0 {
								if primaryButton(c, "播放全部").Clicked() {
									a.playMusicFromLibrary(tracks[0], tracks)
								}
							}
						})
					})
				})
			}
			switch {
			case loading:
				ui.Text(c, "正在加载歌曲…").FontSize(12.5).TextColor(p.textMuted).SingleLine()
			case errText != "":
				ui.Text(c, "加载失败："+errText).FontSize(12.5).TextColor(p.textMuted).SingleLine()
			case len(tracks) == 0:
				emptyState(c, "这个歌单是空的", "换一个歌单试试。")
			default:
				a.musicTrackList(c, p, tracks, playing, loadingID, false)
			}
		})
	})
}

// musicTrackList renders numbered rows, the way the desktop client does.
func (a *app) musicTrackList(c *ui.Context, p appPalette, tracks []musicTrack, playing, loadingID string, albumColumn bool) {
	for i, track := range tracks {
		row := ui.Row(c.Key(fmt.Sprintf("music-track-%s-%d", track.ID, i))).FillWidth().
			Height(musicTrackRowH).Padding(4, 14).Radius(8).Gap(14).AlignItems(ui.Center)
		bg := ui.RGBA(0, 0, 0, 0)
		current := track.ID == playing
		switch {
		case current:
			bg = ui.RGBA(232, 184, 107, 0.10)
		case row.Hovered():
			bg = ui.RGBA(255, 255, 255, 0.045)
		}
		row.Background(row.AnimateColor(fmt.Sprintf("track-bg-%d", i), bg, animColor))
		row.Children(func() {
			main := ui.Row(c).Grow(1).MinWidth(0).Gap(14).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label("播放 " + track.Name + " " + track.Artist)
			applyPressPose(main)
			main.Children(func() {
				num := fmt.Sprintf("%02d", i+1)
				numColor := p.textFaint
				if current {
					num = "▶"
					numColor = p.accent
				}
				ui.Text(c, num).FontSize(11.5).FontFeatures("tnum").TextColor(numColor).
					Width(26).Shrink(0).SingleLine()
				ui.Column(c).Width(320).Shrink(0).Children(func() {
					nameColor := p.text
					if current {
						nameColor = p.accent
					}
					ui.Text(c, track.Name).FontSize(13).TextColor(nameColor).SingleLine()
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					if albumColumn {
						ui.Text(c, track.Album).FontSize(11.5).TextColor(p.textFaint).SingleLine()
						return
					}
					artist := track.Artist
					if artist == "" {
						artist = track.Album
					}
					who := ui.Text(c, artist).FontSize(11.5).SingleLine()
					if track.ArtistID != "" {
						who.Cursor(ui.CursorPointer).TextColor(p.textMuted).Label("打开歌手 " + artist)
						if who.Hovered() {
							who.TextColor(p.accentLightText)
						}
						if who.Clicked() {
							a.openMusicArtist(track.ArtistID, track.Artist)
						}
					} else {
						who.TextColor(p.textMuted)
					}
				})
				if loadingID == track.ID {
					ui.Text(c, "获取中…").FontSize(11).TextColor(p.accentLightText).Width(64).Shrink(0).SingleLine()
				} else {
					ui.Text(c, musicDurationLabel(track.Duration)).FontSize(11).FontFeatures("tnum").
						TextColor(p.textFaint).Width(46).Shrink(0).SingleLine()
				}
			})
			if main.Clicked() {
				a.playMusicFromLibrary(track, tracks)
			}
			// 收藏歌曲：点亮后进入「收藏 → 音乐」。
			fav := a.isMusicFavorite(track.ID)
			starIcon := iconStarOutline
			starLabel := "收藏 " + track.Name
			starBg, starBorder, starFg := p.surfaceSubtle, p.border, p.textMuted
			if fav {
				starIcon = iconStarFilled
				starLabel = "取消收藏 " + track.Name
				starBg, starBorder, starFg = p.goldSoft, p.goldBorder, p.gold
			}
			starBtn := ui.ButtonBase(c.Key(fmt.Sprintf("music-fav-%s-%d", track.ID, i))).Size(26, 26).Radius(8).Center().
				Shrink(0).Cursor(ui.CursorPointer).Label(starLabel).Tooltip(starLabel)
			if !fav && starBtn.Hovered() {
				starBg, starBorder, starFg = p.surfaceHover, p.borderControl, p.text
			}
			animStarFg := animateButtonChrome(starBtn, "mstar", starBg, starBorder, starFg)
			applyPressPose(starBtn)
			starBtn.Children(func() {
				ui.Icon(c, starIcon).Size(13, 13).TextColor(animStarFg).PassThrough()
			})
			if starBtn.Clicked() {
				a.toggleMusicFavorite(track)
			}
			play := ui.Box(c).Size(26, 26).Radius(13).Center().Shrink(0).
				Background(func() ui.Color {
					if current {
						return ui.RGBA(232, 184, 107, 0.18)
					}
					return p.surfaceSubtle
				}())
			play.Children(func() {
				ui.Icon(c, iconPlay).Size(11, 11).TextColor(p.text).PassThrough()
			})
			if play.Clicked() {
				a.playMusicFromLibrary(track, tracks)
			}
		})
	}
}

// --- state & loading ---

func (a *app) ensureMusicHome() {
	m := &a.music
	m.mu.Lock()
	if m.homeOnce || m.homeLoading {
		m.mu.Unlock()
		return
	}
	m.homeLoading = true
	m.mu.Unlock()
	go func() {
		rec, charts, err := musicBoard()
		m.mu.Lock()
		m.homeLoading = false
		m.homeOnce = true
		if err != nil {
			m.homeErr = err.Error()
		} else {
			m.homeErr = ""
			m.recommended, m.charts = rec, charts
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

func (a *app) openMusicPlaylist(pl musicPlaylist) {
	m := &a.music
	m.mu.Lock()
	if m.openID == pl.ID && (m.openLoading || len(m.openTracks) > 0) {
		m.mu.Unlock()
		return
	}
	m.openID = pl.ID
	m.openName = pl.Name
	m.openCover = pl.Cover
	m.openCount = pl.Count
	m.openTracks = nil
	m.openErr = ""
	m.openLoading = true
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		detail, err := musicPlaylistDetail(pl.ID)
		m.mu.Lock()
		m.openLoading = false
		if err != nil {
			m.openErr = err.Error()
		} else {
			m.openName = detail.Name
			m.openCover = detail.Cover
			m.openCount = detail.Count
			m.openTracks = detail.Tracks
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

func (a *app) closeMusicPlaylist() {
	m := &a.music
	m.mu.Lock()
	m.openID = ""
	m.openTracks = nil
	m.openErr = ""
	m.mu.Unlock()
	a.refreshMusicPage()
}

func (a *app) searchMusicTracks(raw string) {
	query := strings.TrimSpace(raw)
	if query == "" {
		return
	}
	m := &a.music
	m.mu.Lock()
	m.searchQuery = query
	m.searchTracks = nil
	m.searchLoading = true
	m.note = ""
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		tracks, err := musicSearch(query, 40)
		m.mu.Lock()
		m.searchLoading = false
		if err != nil {
			m.note = "搜索失败：" + err.Error()
		} else {
			m.searchTracks = tracks
			if len(tracks) == 0 {
				m.note = "没有找到 " + query
			}
		}
		m.mu.Unlock()
		a.refreshMusicPage()
	}()
}

// playMusicTrack resolves the stream URL in the background, then hands it to the
// shared player on the UI thread.
// playMusicFromLibrary is a tap inside the library (shelf card, playlist row,
// album or artist song): the song opens its own surface, never the mini strip.
func (a *app) playMusicFromLibrary(track musicTrack, queue []musicTrack) {
	m := &a.music
	m.mu.Lock()
	m.mini = false
	m.mu.Unlock()
	a.playMusicTrack(track, queue)
}

func (a *app) playMusicTrack(track musicTrack, queue []musicTrack) {
	m := &a.music
	m.mu.Lock()
	if m.loadingID == track.ID {
		m.mu.Unlock()
		return
	}
	m.loadingID = track.ID
	m.note = ""
	m.mu.Unlock()
	a.refreshMusicPage()
	go func() {
		stream, err := musicStreamURL(track.ID, track.Duration)
		if err != nil {
			// The label moved this one off the site: find the same recording
			// somewhere else on the web before calling the song unplayable.
			stream, err = musicWebStreamURL(track.Name, track.Artist, track.Duration), nil
			if stream == "" {
				err = fmt.Errorf("这首暂无版权")
			}
		}
		m.mu.Lock()
		m.loadingID = ""
		if err != nil {
			m.note = track.Name + "：" + err.Error()
			m.mu.Unlock()
			a.refreshMusicPage()
			return
		}
		m.mu.Unlock()
		if a.window == nil {
			return
		}
		a.window.Update(func() {
			a.prepareExternalPlayback()
			a.cancelJob(jobLive)
			if a.playURL(stream, nil) {
				m.mu.Lock()
				m.playingID = track.ID
				m.playingName = track.Name
				m.playingArtist = track.Artist
				cover := track.Cover
				if cover == "" && queue != nil {
					for _, t := range queue {
						if t.ID == track.ID && t.Cover != "" {
							cover = t.Cover
							break
						}
					}
				}
				m.playingCover = cover
				if queue != nil {
					m.queue = append([]musicTrack(nil), queue...)
				}
				m.mu.Unlock()
				a.ensureMusicLyric(track.ID)
				a.startMusicTicker()
				a.syncNowPlaying()
			} else {
				m.mu.Lock()
				m.note = "无法播放：" + track.Name
				m.mu.Unlock()
			}
			a.window.Invalidate()
		})
	}()
}

// musicQueueStep returns the neighbouring track in the playlist that is
// currently playing, so next/previous behave like the desktop client's.
func (a *app) musicQueueStep(step int) (musicTrack, bool) {
	m := &a.music
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.queue) == 0 || m.playingID == "" {
		return musicTrack{}, false
	}
	idx := -1
	for i, t := range m.queue {
		if t.ID == m.playingID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return musicTrack{}, false
	}
	// Shuffle mode picks any other song; manual next/prev keep walking the list
	// so the queue still feels predictable under the hand.
	if m.loopMode == 2 && step > 0 && len(m.queue) > 1 {
		start := randIntn(len(m.queue))
		for i := 0; i < len(m.queue); i++ {
			cand := (start + i) % len(m.queue)
			if cand != idx {
				return m.queue[cand], true
			}
		}
	}
	next := idx + step
	if next < 0 || next >= len(m.queue) {
		return musicTrack{}, false
	}
	return m.queue[next], true
}

// musicPlayingLabel describes the track that is sounding, for Now Playing.
func (a *app) musicPlayingLabel() string {
	m := &a.music
	m.mu.Lock()
	name := m.playingName
	artist := m.playingArtist
	id := m.playingID
	m.mu.Unlock()
	if id == "" || name == "" {
		return ""
	}
	if artist != "" {
		return name + " · " + artist
	}
	return name
}

// startMusicTicker keeps the lyric screen redrawing while a track sounds; the
// words have to move with the audio, and nothing else ticks this stage.
func (a *app) startMusicTicker() {
	m := &a.music
	m.mu.Lock()
	if m.ticking {
		m.mu.Unlock()
		return
	}
	m.ticking = true
	m.mu.Unlock()
	go func() {
		for {
			time.Sleep(350 * time.Millisecond)
			m.mu.Lock()
			on := m.playingID != ""
			if !on {
				m.ticking = false
			}
			m.mu.Unlock()
			if !on {
				return
			}
			if a.window != nil {
				a.window.Invalidate()
			}
		}
	}()
}

func (a *app) refreshMusicPage() {
	if a.windowReady && a.window != nil {
		a.window.Update(func() {})
		a.window.Invalidate()
	}
}

// musicTestHooks lets a headless run open a playlist or start a track straight
// from the environment, which is how this page is verified without a mouse.
func (a *app) musicTestHooks() {
	m := &a.music
	// Verification hook: close whatever playlist a restored session left open so
	// the chart shelf itself can be photographed. It runs every frame, because
	// the session restore can land after the first one.
	if os.Getenv("DIANSHI_MUSIC_HOME") == "1" {
		m.mu.Lock()
		open := m.openID
		m.mu.Unlock()
		if open != "" {
			a.closeMusicPlaylist()
		}
	}
	m.mu.Lock()
	if m.hooksDone {
		m.mu.Unlock()
		return
	}
	m.hooksDone = true
	m.mu.Unlock()
	// These two replay on every frame while the variable is set, so a session
	// restore that lands after launch cannot push the page back.
	if id := strings.TrimSpace(os.Getenv("DIANSHI_MUSIC_PLAYLIST")); id != "" {
		m.mu.Lock()
		open := m.openID
		m.mu.Unlock()
		if open == "" {
			a.openMusicPlaylist(musicPlaylist{ID: id, Name: "排行榜"})
		}
	}
	if id := strings.TrimSpace(os.Getenv("DIANSHI_MUSIC_PLAY")); id != "" {
		m.mu.Lock()
		bare := m.playingID == ""
		m.mu.Unlock()
		if bare {
			go func() {
				if tracks, err := musicSongDetails([]string{id}); err == nil && len(tracks) > 0 {
					a.playMusicFromLibrary(tracks[0], tracks)
					return
				}
				a.playMusicTrack(musicTrack{ID: id, Name: "测试曲目"}, nil)
			}()
		}
	}
	if os.Getenv("DIANSHI_MUSIC_DEMO") == "1" {
		m.mu.Lock()
		bare := m.playingID == ""
		m.mu.Unlock()
		if bare {
			a.window.Update(func() {
				m.mu.Lock()
				m.playingID = "d5"
				m.playingName = "成都"
				m.playingArtist = "赵雷"
				m.playingCover = ""
				m.queue = []musicTrack{
					{ID: "d1", Name: "我记得", Artist: "赵雷", Album: "暑前街少年", Duration: 330},
					{ID: "d2", Name: "朵", Artist: "赵雷", Album: "无法长大", Duration: 254},
					{ID: "d3", Name: "画", Artist: "赵雷", Album: "赵小雷", Duration: 264},
					{ID: "d4", Name: "南方姑娘", Artist: "赵雷", Album: "赵小雷", Duration: 333},
					{ID: "d5", Name: "成都", Artist: "赵雷", Album: "无法长大", Duration: 328},
					{ID: "d6", Name: "理想", Artist: "赵雷", Album: "无法长大", Duration: 300},
					{ID: "d7", Name: "十九岁", Artist: "赵雷", Album: "赵小雷", Duration: 245},
					{ID: "d8", Name: "北京的冬天", Artist: "赵雷", Album: "赵小雷", Duration: 288},
				}
				if os.Getenv("DIANSHI_MUSIC_LYRICS") == "1" {
					m.lyricLoading = false
					m.lyricLines = []lyricLine{
						{At: 9 * time.Second, Text: "让我掉下眼泪的 不止昨夜的酒"},
						{At: 14 * time.Second, Text: "让我依依不舍的 不止你的温柔"},
					}
				}
				m.mini = false
				m.mu.Unlock()
				a.refreshMusicPage()
			})
		}
	}
	if id := strings.TrimSpace(os.Getenv("DIANSHI_MUSIC_ARTIST")); id != "" {
		m.mu.Lock()
		open := m.artistID
		m.mu.Unlock()
		if open == "" {
			a.openMusicArtist(id, "")
		}
	}
	if id := strings.TrimSpace(os.Getenv("DIANSHI_MUSIC_ALBUM")); id != "" {
		m.mu.Lock()
		open := m.albumID
		m.mu.Unlock()
		if open == "" {
			a.openMusicAlbum(id)
		}
	}
	if os.Getenv("DIANSHI_MUSIC_QUEUE") == "1" {
		m.mu.Lock()
		open := m.queueOpen
		if !open {
			m.queueOpen = true
		}
		m.mu.Unlock()
	}
	if os.Getenv("DIANSHI_DEBUG_QUEUE") == "1" {
		m.mu.Lock()
		state := m.queueOpen
		m.mu.Unlock()
		fmt.Fprintf(os.Stderr, "debug: queueOpen=%v env=[%s] mini=%v\n", state, os.Getenv("DIANSHI_MUSIC_QUEUE"), a.musicMinimized())
	}
	if os.Getenv("DIANSHI_MUSIC_MINI") == "1" {
		go func() {
			time.Sleep(5 * time.Second)
			if a.window == nil {
				return
			}
			a.window.Update(func() { a.minimizeMusic() })
		}()
	}
	if v := strings.TrimSpace(os.Getenv("DIANSHI_MUSIC_LOOPMODE")); v != "" {
		var mode int
		if _, err := fmt.Sscanf(v, "%d", &mode); err == nil && mode >= 0 && mode <= 2 {
			m.mu.Lock()
			m.loopMode = mode
			m.mu.Unlock()
		}
	}
}

// truncateMusicLabel keeps a shelf caption to one line; the widget does not
// ellipsise single-line text, so the cut happens here.
func truncateMusicLabel(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}

// musicAutoSkip steps past a track the service will not hand out (licensing or
// a dead stream) so a playlist keeps playing instead of stalling on one row.
func (a *app) musicAutoSkip(failed musicTrack) {
	m := &a.music
	m.mu.Lock()
	left := m.skipLeft
	if left <= 0 || len(m.queue) < 2 {
		m.mu.Unlock()
		return
	}
	m.skipLeft--
	queue := append([]musicTrack(nil), m.queue...)
	m.mu.Unlock()
	if t, ok := a.musicQueueStep(1); ok && t.ID != failed.ID {
		a.playMusicFromLibrary(t, queue)
	}
}
