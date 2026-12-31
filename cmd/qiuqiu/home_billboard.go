package main

import (
	"fmt"

	"github.com/arixbit/qiuqiu-desktop/internal/catalog"
	"github.com/arixbit/qiuqiu-desktop/internal/douban"
	"github.com/egoist/mygo/ui"
)

// homeBillboard is the top-of-home feature panel: one recommendation, laid out
// like a broadcast slate — label, oversized title, action row — with the poster
// itself standing beside the copy instead of being stretched behind it.
func (a *app) homeBillboard(c *ui.Context, kind douban.Kind, subjects []douban.Subject, label string) {
	if len(subjects) == 0 {
		return
	}
	p := paletteFor(c)
	idx := a.homeHeroIdx
	if idx < 0 {
		idx = -idx
	}
	idx %= len(subjects)
	subject := subjects[idx]
	src := a.poster(c, subject.Cover)

	hero := ui.Box(c.Key("home-billboard")).FillWidth().Height(330).Radius(28).Clip().
		Background(p.cardPlaceholder).Border(1, ui.RGBA(255, 255, 255, 0.10)).
		Shadow(0, 14, 30, 0, ui.RGBA(0, 0, 0, 0.34))
	hero.Children(func() {
		// Key art as an atmospheric backdrop: heavily blurred and dimmed so it
		// reads as light and colour, never as a stretched poster.
		if src != nil {
			ui.Box(c.Key("billboard-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Children(func() {
				ui.Image(c, src).Fill().Fit(ui.Cover).Blur(30).Opacity(1).Cache().PassThrough()
			})
		}
		ui.Box(c.Key("billboard-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.RGBA(7, 6, 13, 0.54)).PassThrough()
		// A violet-to-mint aurora washes over the art so the panel carries the
		// house colour instead of whatever the poster happens to be.
		ui.Box(c.Key("billboard-aurora")).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(ui.LinearGradient{
			Angle: 118,
			Stops: []ui.GradientStop{
				{Color: p.accent.Alpha(0.42), At: 0},
				{Color: p.accent.Alpha(0.16), At: 0.38},
				{Color: p.gold.Alpha(0.10), At: 0.72},
				{Color: p.gold.Alpha(0.03), At: 1},
			},
		}).PassThrough()
		ui.Box(c.Key("billboard-shade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(ui.LinearGradient{
			Angle: 22,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(8, 7, 14, 0.94), At: 0},
				{Color: ui.RGBA(9, 8, 16, 0.72), At: 0.48},
				{Color: ui.RGBA(8, 7, 14, 0.12), At: 1},
			},
		}).PassThrough()
		// A hairline of light on the top edge, the way a milled glass panel
		// catches a ceiling strip.
		ui.Box(c.Key("billboard-rim")).Absolute().Top(0).Left(0).Right(0).Height(1).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0},
				{Color: ui.RGBA(255, 255, 255, 0.22), At: 0.32},
				{Color: ui.RGBA(255, 255, 255, 0.06), At: 1},
			}}).PassThrough()
		ui.Row(c.Key("billboard-body")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(30, 34, 30, 34).Gap(28).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(12).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					chip := ui.Row(c).Padding(4, 11).Radius(999).Gap(6).AlignItems(ui.Center).
						Background(p.accentPillBg).Border(1, p.accentPillBorder)
					chip.Children(func() {
						ui.Text(c, label).FontSize(10.5).Bold().LetterSpacing(0.6).
							TextColor(p.accentLightText).SingleLine().PassThrough()
					})
					if subject.Rating != "" && subject.Rating != "0" {
						rating := ui.Row(c).Padding(4, 9).Radius(999).Gap(4).AlignItems(ui.Center).
							Background(ui.RGBA(255, 255, 255, 0.07)).Border(1, ui.RGBA(255, 255, 255, 0.12))
						rating.Children(func() {
							ui.Icon(c, iconStarFilled).Size(11, 11).TextColor(p.gold).PassThrough()
							ui.Text(c, subject.Rating).FontSize(12).Bold().TextColor(p.gold).SingleLine().PassThrough()
						})
					}
					if subject.Rank > 0 {
						ui.Text(c, fmt.Sprintf("榜单第 %d 位", subject.Rank)).FontSize(11.5).
							LetterSpacing(0.3).TextColor(p.textFaint).SingleLine().FontFeatures("tnum")
					}
				})
				ui.Text(c, subject.Title).FontSize(50).Bold().LetterSpacing(-1).
					TextShadow(0, 10, 26, ui.RGBA(0, 0, 0, 0.42)).SingleLine()
				meta := subject.Episodes
				if meta == "" {
					meta = fmt.Sprintf("%s · 在榜 %d 部", label, len(subjects))
				}
				ui.Text(c, meta).FontSize(13).LetterSpacing(0.2).TextColor(p.textMuted).SingleLine()
				ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(8, 0, 0, 0).Children(func() {
					if primaryButton(c, "▶  立即播放").Clicked() {
						a.openTitleWithScore(subject.Title, subject.Cover, nil, subject.Rating)
					}
					if glassButton(c, "换一部").Clicked() {
						a.homeHeroIdx = (idx + 1) % len(subjects)
					}
					ui.Text(c, fmt.Sprintf("%d / %d", idx+1, len(subjects))).FontSize(11.5).
						TextColor(p.textFaint).SingleLine().FontFeatures("tnum")
				})
			})
			if len(subjects) > 1 {
				ui.Column(c).Width(226).Shrink(0).Padding(16, 18).Radius(20).Gap(11).
					Background(ui.RGBA(10, 9, 18, 0.34)).
					Border(1, ui.RGBA(255, 255, 255, 0.10)).
					InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.06)).
					Children(func() {
					ui.Text(c, "本榜单前三").FontSize(10.5).Bold().LetterSpacing(1.4).TextColor(p.textFaint).SingleLine()
					for i := 0; i < 3 && i < len(subjects); i++ {
						row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center)
						row.Children(func() {
							ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(15).Bold().TextColor(p.textFaint).
								Width(14).FontFeatures("tnum").SingleLine()
							ui.Text(c, subjects[i].Title).FontSize(12.5).TextColor(p.textMuted).
								SingleLine().Grow(1).MinWidth(0)
						})
					}
				})
			}
			posterBox := ui.Box(c).Size(178, 268).Radius(22).Clip().Shrink(0).
				Background(p.cardPlaceholder).Border(1, ui.RGBA(255, 255, 255, 0.14)).
				Shadow(0, 30, 60, 0, ui.RGBA(0, 0, 0, 0.62))
			posterBox.Children(func() {
				applyPosterImage(c, posterBox, src)
			})
		})
	})
}

// homePosterRow renders one carousel of posters with rank numerals, the way a
// streaming shelf reads: a title, a hint of what is next, and one scroll line.
func (a *app) homePosterRow(c *ui.Context, key, label string, subjects []douban.Subject, kind douban.Kind, hasMore bool) {
	p := paletteFor(c)
	st := a.shelfState(key)
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(17).Bold().SingleLine()
		ui.Text(c, fmt.Sprintf("%d 部", len(subjects))).FontSize(11.5).TextColor(p.textFaint).
			SingleLine().FontFeatures("tnum")
		ui.Spacer(c)
		// The row is wider than the window and grows again with 加载更多, so it
		// always ships with a way to reach the far end.
		a.shelfArrows(c, p, key, st, 3*(152+12))
		if hasMore {
			if glassButton(c, "加载更多").Clicked() {
				a.loadMoreDiscovery()
			}
		}
	})
	row := ui.ScrollHorizontal(c.Key(key)).FillWidth().Height(262).Gap(12).
		Scrollbars(false).TrackScroll(st)
	row.Children(func() {
		for i, subject := range subjects {
			rank := i + 1
			cell := ui.Box(c).Width(152).Height(252).Shrink(0)
			cell.Children(func() {
				badge := discoveryBadge(kind, subject)
				if kind == douban.Top250 && subject.Rating != "" {
					badge = "豆瓣 " + subject.Rating
				}
				card := a.videoCard(c, catalog.Video{
					ID:      catalog.ID(subject.ID),
					Name:    subject.Title,
					Pic:     subject.Cover,
					Remarks: subject.Episodes,
				}, badge, false)
				if card.Clicked() {
					a.openTitleWithScore(subject.Title, subject.Cover, nil, subject.Rating)
				}
				rankBadge := ui.Box(c).Absolute().Right(8).Top(7).Padding(1, 5).Radius(5).
					Background(ui.RGBA(10, 12, 16, 0.72))
				rankBadge.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", rank)).FontSize(11).Bold().
						TextColor(ui.RGBA(255, 255, 255, 0.86)).SingleLine().PassThrough()
				})
			})
		}
	})
}

