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
	// Light skins paint a pale page, so the slate is built the same way: a
	// daylight veil over the art instead of a night one. Without that switch the
	// skin's dark text would sit on a dark hero and disappear.
	light := activeSkin != nil && activeSkin.Light
	veil, edge := ui.RGBA(7, 6, 13, 0.58), ui.RGBA(255, 255, 255, 0.11)
	shadeTop, shadeMid, shadeEnd := ui.RGBA(8, 7, 14, 0.95), ui.RGBA(9, 8, 16, 0.74), ui.RGBA(8, 7, 14, 0.10)
	meltMid, meltEnd := ui.RGBA(8, 7, 14, 0.55), ui.RGBA(7, 6, 12, 0.92)
	ring, titleShadow, posterShadow := ui.RGBA(255, 255, 255, 0.26), ui.RGBA(0, 0, 0, 0.46), ui.RGBA(0, 0, 0, 0.66)
	chartShadow := ui.RGBA(0, 0, 0, 0.22)
	if light {
		veil, edge = ui.RGBA(255, 255, 255, 0.72), ui.RGBA(0, 0, 0, 0.08)
		shadeTop, shadeMid, shadeEnd = ui.RGBA(255, 255, 255, 0.94), ui.RGBA(255, 255, 255, 0.66), ui.RGBA(255, 255, 255, 0.12)
		meltMid, meltEnd = ui.RGBA(255, 255, 255, 0.60), ui.RGBA(252, 252, 254, 0.94)
		ring, titleShadow, posterShadow = ui.RGBA(0, 0, 0, 0.10), ui.RGBA(255, 255, 255, 0.72), ui.RGBA(0, 0, 0, 0.22)
		chartShadow = ui.RGBA(0, 0, 0, 0.05)
		_ = chartShadow
	}
	idx := a.homeHeroIdx
	if idx < 0 {
		idx = -idx
	}
	idx %= len(subjects)
	subject := subjects[idx]
	src := a.poster(c, subject.Cover)

	hero := ui.Box(c.Key("home-billboard")).FillWidth().Height(348).Radius(30).Clip().
		Background(p.cardPlaceholder).Border(1, edge).
		Shadow(0, 16, 34, 0, ui.RGBA(0, 0, 0, 0.36))
	hero.Children(func() {
		// Key art as an atmospheric backdrop: heavily blurred and dimmed so it
		// reads as light and colour, never as a stretched poster.
		if src != nil {
			ui.Box(c.Key("billboard-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().Children(func() {
				ui.Image(c, src).Fill().Fit(ui.Cover).Blur(38).Opacity(1).Cache().PassThrough()
			})
		}
		ui.Box(c.Key("billboard-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(veil).PassThrough()
		// A violet-to-mint aurora washes over the art so the panel carries the
		// house colour instead of whatever the poster happens to be.
		ui.Box(c.Key("billboard-aurora")).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(ui.LinearGradient{
			Angle: 118,
			Stops: []ui.GradientStop{
				{Color: p.accent.Alpha(0.46), At: 0},
				{Color: p.accent.Alpha(0.18), At: 0.38},
				{Color: p.gold.Alpha(0.12), At: 0.72},
				{Color: p.gold.Alpha(0.03), At: 1},
			},
		}).PassThrough()
		ui.Box(c.Key("billboard-shade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(ui.LinearGradient{
			Angle: 22,
			Stops: []ui.GradientStop{
				{Color: shadeTop, At: 0},
				{Color: shadeMid, At: 0.46},
				{Color: shadeEnd, At: 1},
			},
		}).PassThrough()
		// A hairline of light on the top edge, the way a milled glass panel
		// catches a ceiling strip.
		ui.Box(c.Key("billboard-rim")).Absolute().Top(0).Left(0).Right(0).Height(1).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0},
				{Color: ring, At: 0.32},
				{Color: ui.RGBA(255, 255, 255, 0.06), At: 1},
			}}).PassThrough()
		// The bottom of the slate dissolves into the page, so the panel floats as
		// light rather than sitting on the canvas as a slab.
		ui.Box(c.Key("billboard-melt")).Absolute().Left(0).Right(0).Bottom(0).Height(64).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0), At: 0},
				{Color: meltMid, At: 0.6},
				{Color: meltEnd, At: 1},
			}}).PassThrough()
		ui.Row(c.Key("billboard-body")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(34, 36, 34, 36).Gap(30).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(14).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					chip := ui.Row(c).Padding(4, 11).Radius(999).Gap(6).AlignItems(ui.Center).
						Background(p.accentPillBg).Border(1, p.accentPillBorder).
						InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.10))
					chip.Children(func() {
						ui.Text(c, label).FontSize(10).Bold().LetterSpacing(1.2).
							TextColor(p.accentLightText).SingleLine().PassThrough()
					})
					if subject.Rating != "" && subject.Rating != "0" {
						rating := ui.Row(c).Padding(3, 9).Radius(999).Gap(4).AlignItems(ui.Center).
							Background(p.goldSoft).Border(1, p.goldBorder)
						rating.Children(func() {
							ui.Icon(c, iconStarFilled).Size(11, 11).TextColor(p.gold).PassThrough()
							ui.Text(c, subject.Rating).FontSize(12).Bold().TextColor(p.gold).SingleLine().PassThrough()
						})
					}
					if subject.Rank > 0 {
						statPill(c, fmt.Sprintf("榜单 No.%d", subject.Rank), false)
					}
				})
				ui.Text(c, subject.Title).FontSize(artDisplay).Bold().LetterSpacing(-1.4).
					TextShadow(0, 12, 30, titleShadow).SingleLine()
				meta := subject.Episodes
				if meta == "" {
					meta = fmt.Sprintf("%s · 在榜 %d 部", label, len(subjects))
				}
				ui.Text(c, meta).FontSize(12.5).LetterSpacing(0.4).TextColor(p.textMuted).SingleLine()
				ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(10, 0, 0, 0).Children(func() {
					if primaryButton(c, "▶  立即播放").Clicked() {
						a.openTitleWithScore(subject.Title, subject.Cover, nil, subject.Rating)
					}
					if glassButton(c, "换一部").Clicked() {
						a.homeHeroIdx = (idx + 1) % len(subjects)
					}
					ui.Text(c, fmt.Sprintf("%02d / %02d", idx+1, len(subjects))).FontSize(artMicro + 0.5).
						LetterSpacing(0.8).TextColor(p.textFaint).SingleLine().FontFeatures("tnum")
				})
			})
			if len(subjects) > 1 {
				// Charts read better as an editorial list than as a floating card:
				// big two-digit index, title, hairline between entries.
				chart := ui.Column(c).Width(236).Shrink(0).Gap(0).Children(func() {
					ui.Text(c, "本榜单 TOP 3").FontSize(artMicro).Bold().LetterSpacing(1.6).
						TextColor(p.accentLightText).SingleLine().Padding(0, 0, 10, 0)
					for i := 0; i < 3 && i < len(subjects); i++ {
						row := ui.Row(c).FillWidth().Height(42).Gap(10).AlignItems(ui.Center)
						row.Children(func() {
							rankNumeral(c, i+1, i == 0)
							ui.Text(c, subjects[i].Title).FontSize(12.5).TextColor(p.textMuted).
								SingleLine().Grow(1).MinWidth(0).PassThrough()
						})
						if i < 2 {
							hairline(c, 0.07)
						}
					}
				})
				if !light {
					chart.Shadow(0, 18, 40, 0, chartShadow)
				}
			}
			// Poster: hairline ring, inner highlight and a violet bloom so the art
			// lifts off the slate.
			posterBox := ui.Box(c).Size(192, 288).Radius(24).Clip().Shrink(0).
				Background(p.cardPlaceholder).Border(1, ui.RGBA(255, 255, 255, 0.16)).
				Shadow(0, 34, 64, 0, posterShadow).
				Shadow(0, 20, 46, 0, p.accent.Alpha(0.24)).
				InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.10))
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
		sectionTitle(c, label, len(subjects), "部")
		ui.Spacer(c)
		// The row is wider than the window and grows again with 加载更多, so it
		// always ships with a way to reach the far end.
		a.shelfArrows(c, p, key, st, 3*(160+14))
		if hasMore {
			if glassButton(c, "加载更多").Clicked() {
				a.loadMoreDiscovery()
			}
		}
	})
	row := ui.ScrollHorizontal(c.Key(key)).FillWidth().Height(278).Gap(14).
		Scrollbars(false).TrackScroll(st)
	row.Children(func() {
		for i, subject := range subjects {
			rank := i + 1
			cell := ui.Box(c).Width(160).Height(268).Shrink(0)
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
				rankBadge := ui.Box(c).Absolute().Right(9).Top(9).Padding(2, 7).Radius(999).
					Background(ui.RGBA(8, 7, 14, 0.62)).
					Border(1, ui.RGBA(255, 255, 255, 0.14))
				rankBadge.Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", rank)).FontSize(10.5).Bold().
						LetterSpacing(0.6).FontFeatures("tnum").
						TextColor(ui.RGBA(255, 255, 255, 0.90)).SingleLine().PassThrough()
				})
			})
		}
	})
}
