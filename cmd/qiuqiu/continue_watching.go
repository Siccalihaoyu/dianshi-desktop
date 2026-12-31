package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const continueWatchingLimit = 6

// Keep the history's newest-first order while hiding dismissed and finished items.
// The full history remains available even when a shortcut is dismissed.
func continueWatchingEntries(history []historyEntry) []historyEntry {
	entries := make([]historyEntry, 0, continueWatchingLimit)
	for _, e := range history {
		if e.HomeHidden || e.finished() || e.dedupKey() == "" {
			continue
		}
		entries = append(entries, e)
		if len(entries) == continueWatchingLimit {
			break
		}
	}
	return entries
}

// continueWatching is continueWatchingEntries over the entries that belong
// to currently saved accounts: another account's media titles, posters,
// and progress are not shown.
func (a *app) continueWatching() []historyEntry {
	visible := make([]historyEntry, 0, len(a.history.entries))
	for _, e := range a.history.entries {
		if !a.mediaEntryCurrent(e) {
			continue
		}
		if e.isNAS() && !a.historyAvailable(e) {
			continue
		}
		visible = append(visible, e)
	}
	return continueWatchingEntries(visible)
}

func (a *app) setContinueWatchingHidden(key string, hidden bool) {
	if key == "" {
		return
	}
	for i := range a.history.entries {
		entry := &a.history.entries[i]
		if entry.dedupKey() == key && entry.HomeHidden != hidden {
			entry.HomeHidden = hidden
			a.history.dirty = true
			a.flushHistory()
			return
		}
	}
}

// Starting this title again restores its home shortcut. Periodic history
// recording alone does not undo a dismissal.
func (a *app) revealContinueWatching(name string) {
	a.revealContinueWatchingKey(titleKey(name))
}

func (a *app) revealContinueWatchingKey(key string) {
	a.setContinueWatchingHidden(key, false)
}

func (a *app) openHistoryDetail(e historyEntry) {
	if e.isLocal() || e.isMedia() || e.isNAS() {
		return
	}
	a.openFavorite(favoriteEntry{
		Name:      e.Name,
		Pic:       e.Pic,
		ConfigURL: e.ConfigURL,
		EntryKey:  e.EntryKey,
		SiteKey:   e.SiteKey,
		VideoID:   e.VideoID,
	})
}

func continueWatchingSubline(e historyEntry, fav favoriteEntry, followed bool) string {
	var parts []string
	if e.Duration > 0 && e.Position < e.Duration {
		rem := time.Duration((e.Duration - e.Position) * float64(time.Second))
		if mins := int(rem.Minutes()); mins >= 1 {
			parts = append(parts, fmt.Sprintf("剩余 %d 分钟", mins))
		} else {
			parts = append(parts, "即将看完")
		}
	}
	if followed && fav.LatestEpisode != "" && fav.EpisodeCount > 0 {
		parts = append(parts, "更新至 "+fav.LatestEpisode)
	}
	return strings.Join(parts, " · ")
}

func (a *app) homeContinueWatchingSection(c *ui.Context, entries []historyEntry) {
	if len(entries) == 0 {
		return
	}
	if a.homeResumeIdx < 0 || a.homeResumeIdx >= len(entries) {
		a.homeResumeIdx = 0
	}
	e := entries[a.homeResumeIdx]
	available := a.historyAvailable(e)
	fav, followed := a.findFavorite(e.Name)
	p := paletteFor(c)

	ui.Column(c).Key("home-cw-section").FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			sectionTitle(c, "继续观看", 0, "")
			if len(entries) > 1 {
				switcher := ui.Row(c).Key("cw-switcher").Height(24).Padding(0, 4).Gap(2).Radius(12).
					Background(p.surface).Border(1, p.border).AlignItems(ui.Center).Shrink(0)
				switcher.Children(func() {
					prevBtn := ui.ButtonBase(c.Key("cw-prev")).Size(20, 20).Radius(10).Center().
						Cursor(ui.CursorPointer).Label("上一部继续观看").Tooltip("上一部")
					prevBg, prevFg := ui.Transparent, p.textMuted
					if prevBtn.Hovered() {
						prevBg, prevFg = p.surfaceHover, p.text
					}
					prevBtn.Background(prevBtn.AnimateColor("cw-prev-bg", prevBg, animColor))
					animPrevFg := prevBtn.AnimateColor("cw-prev-fg", prevFg, animColor)
					applyPressPose(prevBtn)
					prevBtn.Children(func() {
						ui.Icon(c, iconBack).Size(11, 11).TextColor(animPrevFg).PassThrough()
					})
					if prevBtn.Clicked() {
						a.homeResumeDir = -1
						a.homeResumeIdx = (a.homeResumeIdx - 1 + len(entries)) % len(entries)
					}

					ui.Text(c, fmt.Sprintf("%d/%d", a.homeResumeIdx+1, len(entries))).
						FontSize(11.5).TextColor(p.textMuted).FontFeatures("tnum").
						Padding(0, 3).SingleLine().ContentTransition(ctNumericDir(a.homeResumeDir < 0))

					nextBtn := ui.ButtonBase(c.Key("cw-next")).Size(20, 20).Radius(10).Center().
						Cursor(ui.CursorPointer).Label("下一部继续观看").Tooltip("下一部")
					nextBg, nextFg := ui.Transparent, p.textMuted
					if nextBtn.Hovered() {
						nextBg, nextFg = p.surfaceHover, p.text
					}
					nextBtn.Background(nextBtn.AnimateColor("cw-next-bg", nextBg, animColor))
					animNextFg := nextBtn.AnimateColor("cw-next-fg", nextFg, animColor)
					applyPressPose(nextBtn)
					nextBtn.Children(func() {
						ui.Icon(c, iconChevronRight).Size(11, 11).TextColor(animNextFg).PassThrough()
					})
					if nextBtn.Clicked() {
						a.homeResumeDir = 1
						a.homeResumeIdx = (a.homeResumeIdx + 1) % len(entries)
					}
				})
			}
			ui.Spacer(c)
			histLink := ui.ButtonBase(c.Key("cw-history-link")).Padding(3, 6).Radius(6).
				Cursor(ui.CursorPointer).Label("播放历史").Shrink(0)
			histFg := p.textMuted
			if histLink.Hovered() {
				histFg = p.text
			}
			animHistFg := histLink.AnimateColor("cw-hist-fg", histFg, animColor)
			applyPressPose(histLink)
			histLink.Children(func() {
				ui.Text(c, "播放历史 ›").FontSize(12).TextColor(animHistFg).SingleLine().PassThrough()
			})
			if histLink.Clicked() {
				a.switchTab(routeHistory)
			}
		})

		posterSrc := a.historyPoster(c, e)
		cwTrans := transContinueCard(a.homeResumeDir)
		cardHost := ui.Box(c.Key("home-cw-card-host")).FillWidth().Clip()
		if cwTrans.Exit != nil {
			cardHost.ChildExit(*cwTrans.Exit)
		}
		cardHost.Children(func() {
			card := ui.Box(c).Key("continue-" + e.dedupKey()).FillWidth().MinHeight(196).Clip().Transition(cwTrans)
			applySurface(card, p, 22).Children(func() {
				card.Border(1, ui.RGBA(255, 255, 255, 0.08)).
					Shadow(0, 20, 44, 0, ui.RGBA(0, 0, 0, 0.40)).
					InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.07))
				if card.Hovered() {
					card.Border(1, p.accentBorder).
						Shadow(0, 26, 52, 0, ui.RGBA(0, 0, 0, 0.52)).
						Shadow(0, 16, 40, 0, p.accent.Alpha(0.20))
				}

				if !p.reduceTransparency {
					ambient := ui.Box(c.Key("cw-ambient")).Absolute().Fill().ZIndex(-1).PassThrough()
					ambient.Children(func() {
						applyAmbientPoster(c, ambient, posterSrc, 0.24, 42, ui.LinearGradient{
							Angle: 90,
							Stops: []ui.GradientStop{
								{Color: ui.RGBA(0, 0, 0, 0.88), At: 0},
								{Color: ui.RGBA(0, 0, 0, 0.34), At: 0.46},
								{Color: ui.Transparent, At: 0.86},
							},
						})
					})
				}

				ui.Row(c).FillWidth().Padding(14).Gap(16).AlignItems(ui.Center).Children(func() {
					poster := ui.Box(c).Size(108, 162).Shrink(0).Radius(13).Clip().
						Background(p.cardPlaceholder).Border(1, ui.RGBA(255, 255, 255, 0.10)).
						Shadow(0, 12, 26, 0, ui.RGBA(0, 0, 0, 0.40)).
						Cursor(ui.CursorPointer).Label("继续观看 " + e.Name).Disabled(!available)
					poster.Children(func() {
						applyPosterImage(c, poster, posterSrc)
					})
					if poster.Clicked() {
						a.resume(e)
					}

					ui.Column(c).Grow(1).MinWidth(0).Gap(7).Padding(0, 26, 0, 0).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, e.Name).FontSize(20).Bold().LetterSpacing(-0.3).TextColor(p.text).SingleLine()
							if followed && a.followingHasNew(fav) {
								ui.Text(c, "已追 · 有新集").Shrink(0).Padding(2, 8).Radius(6).
									FontSize(10.5).Bold().Background(p.accentSoft).Border(1, p.accentBorder).
									TextColor(p.accentLightText).SingleLine()
							}
						})

						progressMeta := e.progress()
						if available {
							origin := e.Origin
							if e.isMedia() {
								srv, _ := a.mediaServerForHistory(e)
								origin = srv.displayName()
							}
							if origin != "" {
								progressMeta += " · " + origin
							}
						}
						ui.Text(c, progressMeta).FontSize(12.5).TextColor(p.textMuted).SingleLine()

						if e.Duration > 0 {
							// Remaining time already reads above; a bar here would
							// only repeat the same number in a thinner font.
						}

						if !available {
							missingLabel := "片源已移除"
							if e.isLocal() {
								missingLabel = "文件已移除"
							} else if e.isMedia() {
								missingLabel = "服务器已移除"
								if srv, ok := a.mediaServerByHistoryKey(e.SiteKey); ok && e.MediaUser != srv.UserID {
									missingLabel = "其他账号的记录"
								}
							}
							ui.Text(c, missingLabel).FontSize(12).TextColor(p.warning).SingleLine()
						} else if sub := continueWatchingSubline(e, fav, followed); sub != "" {
							ui.Text(c, sub).FontSize(11.5).TextColor(p.textFaint).SingleLine()
						}

						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
							ctaText := "继续播放"
							if ep := strings.TrimSpace(e.Episode); ep != "" && len([]rune(ep)) <= 8 {
								ctaText = "继续播放 · " + ep
							}
							resumeBtn := ui.ButtonBase(c.Key("cw-resume-"+e.dedupKey())).Height(36).Padding(0, 17).Gap(7).Radius(999).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("续播 " + e.Name).Disabled(!available)
							if available {
								resumeBtn.LinearGradient(primaryGradient(p)).
									Shadow(0, 6, 16, 0, p.accent.Alpha(0.34))
								if resumeBtn.Hovered() {
									resumeBtn.Shadow(0, 10, 22, 0, p.accent.Alpha(0.46))
								}
							} else {
								resumeBtn.Background(ui.RGBA(255, 255, 255, 0.06)).Border(1, p.border)
							}
							fg := p.accentText
							if !available {
								fg = p.textFaint
							}
							animFg := resumeBtn.AnimateColor("cw-res-fg", fg, animColor)
							applyPressPose(resumeBtn)
							resumeBtn.Children(func() {
								ui.Icon(c, iconPlay).Size(11, 11).TextColor(animFg).PassThrough()
								ui.Text(c, ctaText).FontSize(13).Bold().TextColor(animFg).SingleLine().PassThrough()
							})
							if resumeBtn.Clicked() {
								a.resume(e)
							}

							if e.isLocal() && posterSrc == nil {
								match := ghostButton(c.Key("cw-match-"+e.dedupKey()), "匹配封面").Height(36).Padding(0, 10).FontSize(13).
									Label("匹配封面 " + e.Name).Tooltip("搜索并选择视频封面")
								if match.Clicked() {
									a.openLocalPosterDialog(e)
								}
							}

							if !e.isLocal() && !e.isMedia() && a.library.root != nil {
								if ghostButton(c.Key("cw-detail-"+e.dedupKey()), "详情").Height(36).Padding(0, 14).FontSize(13).
									Label("继续观看详情 " + e.Name).Clicked() {
									a.openHistoryDetail(e)
								}
							}
						})

						if len(entries) > 1 {
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "其他在看：").FontSize(11.5).TextColor(p.textFaint).SingleLine().Shrink(0)
								shown := 0
								for idx, other := range entries {
									if idx == a.homeResumeIdx {
										continue
									}
									if shown > 0 {
										ui.Text(c, "·").FontSize(11.5).TextColor(p.textFaint).Shrink(0)
									}
									snippet := other.Name
									if ep := strings.TrimSpace(other.Episode); ep != "" && len([]rune(ep)) <= 6 {
										snippet += " " + ep
									} else if other.Duration > 0 {
										pct := int(max(0, min(other.Position/other.Duration, 1)) * 100)
										snippet += fmt.Sprintf(" %d%%", pct)
									}
									pick := ui.ButtonBase(c.Key("cw-pick-"+other.dedupKey())).Padding(2, 4).Radius(5).
										Cursor(ui.CursorPointer).Label("切换继续观看 " + other.Name)
									pickBg, pickFg := ui.Transparent, p.textMuted
									if pick.Hovered() {
										pickBg, pickFg = p.surfaceSubtle, p.text
									}
									pick.Background(pick.AnimateColor("cw-pick-bg", pickBg, animColor))
									animPickFg := pick.AnimateColor("cw-pick-fg", pickFg, animColor)
									applyPressPose(pick)
									pick.Children(func() {
										ui.Text(c, snippet).FontSize(11.5).TextColor(animPickFg).SingleLine().PassThrough()
									})
									if pick.Clicked() {
										if idx > a.homeResumeIdx {
											a.homeResumeDir = 1
										} else {
											a.homeResumeDir = -1
										}
										a.homeResumeIdx = idx
									}
									shown++
									if shown == 2 {
										break
									}
								}
							})
						}
					})
				})

				if available {
					ui.Row(c).Absolute().Right(18).Top(0).Bottom(0).AlignItems(ui.Center).PassThrough().Children(func() {
						fab := ui.ButtonBase(c.Key("cw-fab-"+e.dedupKey())).Size(56, 56).Radius(28).Center().Shrink(0).
							Cursor(ui.CursorPointer).Label("继续播放 " + e.Name)
						ring := ui.RGBA(255, 255, 255, 0.18)
						if fab.Hovered() {
							fab.LinearGradient(primaryGradient(p)).
								Shadow(0, 12, 28, 0, p.accent.Alpha(0.40))
							ring = p.accentBorder
						} else {
							fab.Background(ui.RGBA(12, 10, 20, 0.62)).
								Shadow(0, 10, 24, 0, ui.RGBA(0, 0, 0, 0.46))
						}
						fab.Border(1, fab.AnimateColor("cw-fab-ring", ring, animColor))
						applyPressPose(fab)
						fab.Children(func() {
							fg := p.text
							if fab.Hovered() {
								fg = p.accentText
							}
							ui.Icon(c, iconPlay).Size(20, 20).TextColor(fab.AnimateColor("cw-fab-fg", fg, animColor)).PassThrough()
						})
						if fab.Clicked() {
							a.resume(e)
						}
					})
				}

				dismissBtn := ui.ButtonBase(c.Key("dismiss-"+e.dedupKey())).
					Absolute().Top(10).Right(10).ZIndex(1).Size(24, 24).Radius(12).Center().
					Cursor(ui.CursorPointer).
					Label("从继续观看移除 " + e.Name).Tooltip("从继续观看隐藏")
				dismissBg := ui.Transparent
				dismissFg := p.textMuted
				if dismissBtn.Hovered() {
					dismissBg = p.surfaceHover
					dismissFg = p.text
				}
				dismissBtn.Background(dismissBtn.AnimateColor("dismiss-bg", dismissBg, animColor))
				applyPressPose(dismissBtn)
				dismissBtn.Children(func() {
					ui.Icon(c, iconClose).Size(13, 13).TextColor(dismissBtn.AnimateColor("dismiss-fg", dismissFg, animColor)).PassThrough()
				})
				if dismissBtn.Clicked() {
					key := e.dedupKey()
					name := e.Name
					a.homeResumeDir = 0
					a.setContinueWatchingHidden(key, true)
					if a.homeResumeIdx >= len(entries)-1 && a.homeResumeIdx > 0 {
						a.homeResumeIdx--
					}
					a.setUndoNotice("已隐藏「"+name+"」", "撤销", func() {
						a.setContinueWatchingHidden(key, false)
					})
				}
			})
		})
	})
}
