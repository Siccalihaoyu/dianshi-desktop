package main

import (
	"math/rand"
	"time"

	"github.com/egoist/mygo/ui"
)

// The launch sequence, in three beats:
//
//	1. a horizontal electric current sweeps across the dark glass, charging it,
//	2. the beam settles into a hairline and the raster opens vertically, the way
//	   an old CRT finds its picture,
//	3. the raster dissolves into the already-painted app while the brand mark and
//	   slogan breathe in over it and leave with the scanlines.
//
// It plays once per process and never blocks the shell: the app is built on the
// very same frame, underneath.
const (
	crtBlack  = 110 * time.Millisecond // glass still dark
	crtSpark  = 360 * time.Millisecond // current runs left → right
	crtSettle = 80 * time.Millisecond  // beam holds, charging
	crtOpen   = 430 * time.Millisecond // hairline opens into the raster
	crtHold   = 60 * time.Millisecond  // white peak, no ink yet
	crtInk    = 150 * time.Millisecond // mark + slogan resolve on the raster
	crtStay   = 430 * time.Millisecond // brand rests on the white
	crtFade   = 340 * time.Millisecond // ink and raster dissolve together
	crtTail   = 360 * time.Millisecond // scanlines + vignette settle

	crtRise = crtBlack + crtSpark + crtSettle + crtOpen + crtHold       // raster is full
	crtInkAt = crtRise                                                // brand starts on white
	crtFadeAt = crtInkAt + crtInk + crtStay                          // brand and raster leave together
	crtTotal  = crtFadeAt + crtFade + crtTail
)

type launchSplashState struct {
	start time.Time
	done  bool
}

func clamp01(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t
}

// easeOutCubic keeps the raster's arrival quick and settles it softly.
func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	u := 1 - t
	return 1 - u*u*u
}

// launchSplash paints the current + CRT turn-on on top of everything until it is done.
func (a *app) launchSplash(c *ui.Context) {
	s := &a.splash
	if s.done {
		return
	}
	now := c.Now()
	if s.start.IsZero() {
		s.start = now
	}
	elapsed := now.Sub(s.start)
	if elapsed >= crtTotal {
		s.done = true
		return
	}
	c.After(16 * time.Millisecond)

	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}

	sparkT := clamp01(float32(elapsed-crtBlack) / float32(crtSpark))
	openT := easeOutCubic(float32(elapsed-crtBlack-crtSpark-crtSettle) / float32(crtOpen))
	after := elapsed - crtFadeAt
	fadeT := easeOutCubic(float32(after) / float32(crtFade))

	raster := clamp01(1 - fadeT) // white raster dissolving into the app
	glass := raster              // dark glass behind it lives exactly as long
	tail := clamp01(1 - float32(after)/float32(crtFade+crtTail))
	// the brand is printed on the raster, so it arrives on white and leaves with it
	ink := clamp01(float32(elapsed-crtInkAt) / float32(crtInk)) * raster

	ui.Box(c.Key("launch-splash")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(3, 4, 8, glass)).PassThrough().Children(func() {
		// Beat 1 — the current. A comet of light runs across the glass with a
		// violet wake, a hot white head and sparks that re-roll as it travels.
		if sparkT < 1 {
			ui.Box(c.Key("crt-current")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				headX := r.X + r.W*easeOutCubic(sparkT)
				cyr := r.Y + r.H/2

				// ambient charge: a soft violet band along the whole beam, feathered
				// top and bottom so it reads as glow rather than a bar
				pt.FillGradient(ui.Rect{X: r.X, Y: cyr - 70, W: max(2, headX-r.X), H: 140},
					ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: ui.RGBA(124, 92, 255, 0), At: 0},
						{Color: ui.RGBA(124, 92, 255, 0.09), At: 0.5},
						{Color: ui.RGBA(124, 92, 255, 0), At: 1},
					}}, 0)

				// the wake: violet behind, white-hot at the head
				if tailW := headX - r.X; tailW > 2 {
					pt.FillGradient(ui.Rect{X: r.X, Y: cyr - 1, W: tailW, H: 2},
						ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
							{Color: ui.RGBA(124, 92, 255, 0.34), At: 0},
							{Color: ui.RGBA(158, 150, 255, 0.72), At: 0.55},
							{Color: ui.RGBA(244, 250, 255, 1), At: 1},
						}}, 1)
					// the line's own halo, so the beam still glows at 1:1 pixel size
					pt.FillGradient(ui.Rect{X: r.X, Y: cyr - 6, W: tailW, H: 12},
						ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
							{Color: ui.RGBA(120, 96, 255, 0.03), At: 0},
							{Color: ui.RGBA(132, 148, 255, 0.09), At: 0.62},
							{Color: ui.RGBA(186, 214, 255, 0.17), At: 1},
						}}, 6)
				}
				// bloom at the head: three tapered layers, so the hot spot reads as
				// light falling off instead of a rounded chip
				pt.Fill(ui.Rect{X: headX - 60, Y: cyr - 17, W: 64, H: 34},
					ui.RGBA(150, 205, 255, 0.07), 17)
				pt.Fill(ui.Rect{X: headX - 34, Y: cyr - 9, W: 38, H: 18},
					ui.RGBA(200, 232, 255, 0.16), 9)
				pt.Fill(ui.Rect{X: headX - 17, Y: cyr - 4.5, W: 21, H: 9},
					ui.RGBA(255, 255, 255, 0.34), 4.5)
				pt.Fill(ui.Rect{X: headX - 4.5, Y: cyr - 1.5, W: 9, H: 3},
					ui.RGBA(255, 255, 255, 1), 1.5)

				// sparks: a few short filaments trailing the head, re-rolled every 45ms
				rng := rand.New(rand.NewSource(int64(elapsed / (45 * time.Millisecond))))
				for i := 0; i < 5; i++ {
					sx := headX - 30 - float32(rng.Intn(130))
					if sx < r.X {
						continue
					}
					length := 5 + float32(rng.Intn(16))
					y := cyr - 2
					if rng.Intn(2) == 0 {
						y = cyr - 2 - length
					}
					alpha := 0.14 + float32(rng.Intn(26))/100
					pt.Fill(ui.Rect{X: sx, Y: y, W: 1.2, H: length},
						ui.RGBA(198, 228, 255, alpha), 0.6)
				}
			})
		}

		// Beat 2 — the raster: a hairline first, then the picture opens from the
		// centre of the glass.
		if raster > 0 {
			rw := float32(2)
			if sparkT >= 1 {
				rw = w
			}
			rh := float32(2)
			if openT > 0 {
				rh = max(2, h*openT)
			}
			rx := (w - rw) / 2
			ry := (h - rh) / 2
			tint := ui.RGBA(250, 252, 255, raster)
			if sparkT < 1 {
				tint = ui.RGBA(255, 255, 255, 0.92 * raster)
			}
			beam := ui.Box(c.Key("crt-raster")).Absolute().Left(rx).Top(ry).Width(rw).Height(rh).
				Radius(min(2, rh/2)).Background(tint).
				Shadow(0, 0, 30, 0, ui.RGBA(150, 220, 255, 0.55*raster)).
				Shadow(0, 0, 96, 0, ui.RGBA(120, 190, 255, 0.28*raster)).
				PassThrough()
			beam.Children(func() {
				ui.Box(c).Fill().Radius(min(2, rh/2)).
					LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: ui.RGBA(255, 255, 255, 0.30 * raster), At: 0},
						{Color: ui.RGBA(255, 255, 255, 0.00), At: 0.28},
						{Color: ui.RGBA(255, 255, 255, 0.00), At: 0.72},
						{Color: ui.RGBA(255, 255, 255, 0.34 * raster), At: 1},
					}}).PassThrough()
			})
		}

		// Scanlines ride the raster and linger a moment on the app.
		if tail > 0 {
			ui.Box(c.Key("crt-scanlines")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				alpha := 0.10 * tail
				line := ui.RGBA(0, 0, 0, alpha)
				for y := r.Y; y < r.Y+r.H; y += 3 {
					pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, line, 0)
				}
			})
		}

		// Vignette: dark rounded glass edges, which is what sells the CRT.
		if tail > 0 {
			edge := 0.24 * tail
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(h*0.18).
				LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, edge), At: 0},
					{Color: ui.RGBA(0, 0, 0, 0), At: 1},
				}}).PassThrough()
			ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(h*0.22).
				LinearGradient(ui.LinearGradient{Angle: 0, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, edge*1.2), At: 0},
					{Color: ui.RGBA(0, 0, 0, 0), At: 1},
				}}).PassThrough()
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(w*0.12).
				LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, edge*0.9), At: 0},
					{Color: ui.RGBA(0, 0, 0, 0), At: 1},
				}}).PassThrough()
			ui.Box(c).Absolute().Top(0).Bottom(0).Right(0).Width(w*0.12).
				LinearGradient(ui.LinearGradient{Angle: 270, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, edge*0.9), At: 0},
					{Color: ui.RGBA(0, 0, 0, 0), At: 1},
				}}).PassThrough()
		}

		// Beat 3 — the brand is printed on the raster itself: it resolves on the
		// white, rests there, and dissolves out with the picture instead of popping
		// in over the app.
		if ink > 0 {
			ui.Column(c.Key("brand-reveal")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Center().Gap(0).Opacity(ink).Translate(0, 78).Children(func() {
				rise := float32(1-ink) * 10
				tile := ui.Box(c.Key("brand-tile")).Size(136, 136).Radius(41).
					LinearGradient(auroraGlow).
					Shadow(0, 26, 56, -14, ui.RGBA(93, 63, 214, 0.46)).
					InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.34)).
					Margin(0, 0, 30+rise, 0)
				tile.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Image(c, brandSource()).Size(126, 126).Fit(ui.Contain).PassThrough()
					})
				})
				ui.Text(c, "电视").FontSize(52).Bold().LetterSpacing(13).
					TextColor(ui.RGBA(11, 10, 22, 0.96)).SingleLine().
					Margin(0, 0, 17+rise, 0)
				ui.Text(c, "把世界，放回电视。").FontSize(17).LetterSpacing(4).
					TextColor(ui.RGBA(36, 32, 58, 0.76)).SingleLine().
					Margin(0, 0, 12+rise, 0)
				ui.Text(c, "EVERYTHING · ONE SCREEN").FontSize(10.5).Bold().LetterSpacing(4.2).
					TextColor(ui.RGBA(74, 67, 102, 0.50)).SingleLine()
			})
		}
	})
}
