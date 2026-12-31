package main

import (
	"embed"
	"math"
	"sync"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo/ui"
)

// Radio has no picture to show, so the player would otherwise sit on a dead
// black rectangle. This stage carries the wait instead: a tuner left on a dark
// cloth, shot as a photograph, with the station plate and a live level meter
// laid over the lower edge.
//
// Everything that moves here is driven from the clock, so the stage keeps a
// steady 60 fps without owning any accumulator: the photograph breathes in a
// very slow push-in, the tuner's needle glows softly, a faint scan sweeps the
// frame now and then, the on-air tally pulses, and the level bars rise and
// settle. Only two small pieces of state exist: when the station last changed
// (so a new one arrives with its own entrance) and how far the plate has been
// lifted clear of the control dock.

//go:embed assets/radio-backdrop.jpg
var radioBackdropFS embed.FS

var (
	radioBackdropOnce sync.Once
	radioBackdropImg  ui.ImageSource
)

// loadRadioBackdrop returns the radio stage's photograph, decoded once.
func loadRadioBackdrop() ui.ImageSource {
	radioBackdropOnce.Do(func() {
		data, err := radioBackdropFS.ReadFile("assets/radio-backdrop.jpg")
		if err != nil {
			return
		}
		img, err := ui.DecodeImage(data)
		if err != nil {
			return
		}
		radioBackdropImg = img
	})
	return radioBackdropImg
}

// radioOnAir reports the station being listened to when the player is tuned to
// a radio channel rather than to television. Catch-up playback is a programme
// recording, never a live dial, so it does not count.
func (a *app) radioOnAir() (iptv.Channel, bool) {
	if !a.playingLive || a.live.catchupProgram != nil {
		return iptv.Channel{}, false
	}
	if a.live.playingChannel < 0 || a.live.playingChannel >= len(a.live.channels) {
		return iptv.Channel{}, false
	}
	ch := a.live.channels[a.live.playingChannel]
	if !isRadioChannel(ch) {
		return iptv.Channel{}, false
	}
	return ch, true
}

// radioStageMotion is the stage's motion bookkeeping. One player is on screen
// at a time, so package state is enough.
var radioStageMotion struct {
	key   string    // station the timers below belong to
	since time.Time // when that station took the stage
	lift  float32   // 0 = plate at rest, 1 = lifted clear of the control dock
	frame time.Time // last frame, for frame-rate independent smoothing
}

// radioStageBackdrop paints the radio stage in full: photograph, needle glow,
// scan, falloffs, the station plate and the level meter. It sits directly
// above the video surface and passes every pointer event through to it.
// controls tells it whether the player's control dock is on screen, so the
// plate can lift out of its way instead of colliding with it.
func (a *app) radioStageBackdrop(c *ui.Context, controls bool) {
	ch, ok := a.radioOnAir()
	if !ok {
		radioStageMotion.key = ""
		return
	}
	still := loadRadioBackdrop()
	if still == nil {
		return
	}
	c.After(16 * time.Millisecond) // 60 fps: the meter and the glow are painted from the clock
	now := c.Now()
	winW, winH := c.Size()

	station := radioTitle(ch.Name)
	if station == "" {
		station = ch.Name
	}
	freq := radioFrequency(ch.Name)
	programme := a.radioNowTitle(ch)

	// A new station gets its own entrance; the same one simply keeps playing.
	key := station + "\x00" + freq
	if key != radioStageMotion.key {
		radioStageMotion.key = key
		radioStageMotion.since = now
	}
	age := float32(now.Sub(radioStageMotion.since).Seconds())

	// Smooth the plate's lift toward the dock with a time-constant that does
	// not care about frame pacing (≈120 ms to settle).
	target := float32(0)
	if controls {
		target = 1
	}
	dt := float32(0.016)
	if !radioStageMotion.frame.IsZero() {
		dt = float32(math.Min(0.05, now.Sub(radioStageMotion.frame).Seconds()))
	}
	radioStageMotion.frame = now
	k := 1 - float32(math.Exp(float64(-dt/0.09)))
	radioStageMotion.lift += (target - radioStageMotion.lift) * k

	t := float64(now.UnixNano()) / 1e9

	// Entrance: the whole stage fades up, the plate arrives a beat later and
	// rises into place.
	stageIn := easeOutCubic(age / 0.42)
	plateIn := easeOutCubic((age - 0.14) / 0.55)

	// The photograph pushes in very slowly and never stops, which keeps a
	// still frame feeling alive without ever calling attention to itself.
	drift := float32(math.Sin(t*0.11)) // -1..1 over ~28 s
	zoom := 1.045 + 0.022*drift
	sway := drift * 5

	// Needle glow: a warm bloom on the dial that breathes once every ~4 s.
	glow := float32(0.055 + 0.045*(0.5+0.5*math.Sin(t*1.55)))
	// On-air tally: a studio lamp, not a strobe.
	tally := float32(0.62 + 0.38*(0.5+0.5*math.Sin(t*2.4)))

	// Scan: a faint warm band crosses the frame every 9 s, the way a tuner
	// sweeps its band.
	scanPhase := float32(math.Mod(t, 9.0) / 9.0)
	scanX := -260 + (winW+520)*scanPhase

	// Only while fading in: a persistent full-stage opacity layer costs a
	// composite pass on every frame.
	stage := ui.Box(c.Key("radio-stage-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
	if stageIn < 1 {
		stage = stage.Opacity(stageIn)
	}
	stage.Children(func() {
		// 1. The photograph, clipped so the slow push-in never leaves an edge.
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().PassThrough().Children(func() {
			ui.Image(c, still).Fill().Fit(ui.Cover).Cache().
				Scale(zoom, zoom).Translate(sway, sway*0.6).PassThrough()
		})

		// 2. Base darkening so the stage belongs to the app's night palette.
		ui.Box(c).Fill().Background(ui.RGBA(3, 5, 9, 0.26)).PassThrough()

		// 3. The dial's own light, breathing. Kept to a box around the needle
		// rather than the whole frame: a full-screen radial gradient is the
		// most expensive fill in the stage and its outer half is transparent.
		const glowSpan = 560
		glowX := float32(0.425)*winW - glowSpan/2
		glowY := float32(0.325)*winH - glowSpan/2
		ui.Box(c).Absolute().Left(glowX).Top(glowY).Width(glowSpan).Height(glowSpan).PassThrough().
			RadialGradient(ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5},
				Radius: glowSpan / 2,
				Stops: []ui.GradientStop{
					{Color: ui.RGBA(255, 198, 122, glow), At: 0},
					{Color: ui.RGBA(255, 180, 100, glow * 0.38), At: 0.42},
					{Color: ui.RGBA(255, 170, 90, 0), At: 1},
				},
			})

		// 4. The band sweep.
		ui.Box(c).Absolute().Top(0).Bottom(0).Left(scanX).Width(220).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 222, 178, 0), At: 0},
				{Color: ui.RGBA(255, 222, 178, 0.055), At: 0.5},
				{Color: ui.RGBA(255, 222, 178, 0), At: 1},
			}})

		// 5. Falloffs: the plate sits on the pale cloth along the bottom, so
		// it gets its own shadow to stand in.
		ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(420).
			LinearGradient(ui.LinearGradient{Angle: 0, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.90), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.52), At: 0.45},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()
		ui.Box(c).Absolute().Bottom(0).Left(0).Width(760).Height(380).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.60), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(150).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.46), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()

		// 6. The station plate. It lifts clear of the control dock when the
		// controls are up, and slides in when a station first takes the stage.
		lift := radioStageMotion.lift
		slide := float32(1-plateIn) * 22
		plate := ui.Column(c.Key("radio-station-plate")).Absolute().Left(64).Bottom(52+lift*92).
			Gap(0).PassThrough()
		if plateIn < 1 {
			plate = plate.Opacity(plateIn)
		}
		if slide > 0.05 {
			plate = plate.Translate(0, slide)
		}
		plate.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(0, 0, 14, 0).Children(func() {
				// A lit on-air tally, the way a studio box shows it.
				ui.Box(c).Width(8).Height(8).Radius(4).Background(playerCoral).Opacity(tally).
					Shadow(0, 0, 10, 0, ui.RGBA(227, 168, 87, 0.85))
				ui.Text(c, "正在播放 · 电台").FontSize(12).Bold().LetterSpacing(3).
					TextColor(ui.RGBA(255, 255, 255, 0.66)).SingleLine().
					TextShadow(0, 1, 10, ui.RGBA(0, 0, 0, 0.7)).PassThrough()
			})
			ui.Text(c, station).FontSize(46).Bold().TextColor(playerText).
				TextShadow(0, 2, 22, ui.RGBA(0, 0, 0, 0.72)).SingleLine().MaxWidth(900).PassThrough()

			ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(0, 0, 16, 0).Children(func() {
				if freq != "" {
					ui.Text(c, freq).FontSize(15).Bold().LetterSpacing(1.2).
						TextColor(ui.RGBA(227, 168, 87, 0.96)).SingleLine().
						TextShadow(0, 1, 10, ui.RGBA(0, 0, 0, 0.7)).PassThrough()
				}
				if programme != "" {
					ui.Text(c, programme).FontSize(16).
						TextColor(ui.RGBA(255, 255, 255, 0.80)).SingleLine().MaxWidth(620).
						TextShadow(0, 1, 12, ui.RGBA(0, 0, 0, 0.75)).PassThrough()
				} else if a.isLiveStream() {
					ui.Text(c, "正在直播").FontSize(15).
						TextColor(ui.RGBA(255, 255, 255, 0.56)).SingleLine().
						TextShadow(0, 1, 10, ui.RGBA(0, 0, 0, 0.7)).PassThrough()
				}
			})
			radioLevelMeter(c, t, easeOutCubic((age-0.28)/0.6))
		})
	})
}

// radioLevelMeter is the stage's clearest moving part: a row of level bars
// with peak marks, breathing the way a tuner's signal meter does. Heights come
// from the wall clock, so the row never repeats in lockstep and never sits
// still. rise (0..1) is the entrance ramp for a freshly tuned station.
func radioLevelMeter(c *ui.Context, t float64, rise float32) {
	const bars, barW, gap, meterH = 26, 3, 4, 32
	width := float32(bars*(barW+gap) - gap)
	ui.Box(c.Key("radio-level-meter")).Width(width).Height(meterH).PassThrough().
		Draw(func(pt *ui.Painter, r ui.Rect) {
			if r.W <= 8 || r.H <= 8 {
				return
			}
			for i := 0; i < bars; i++ {
				// Three waves at different speeds: two slow ones shape the
				// phrase, a fast ripple keeps the top edge alive.
				slow := 0.5 + 0.5*math.Sin(t*1.7+float64(i)*0.44)
				sway := 0.5 + 0.5*math.Sin(t*0.9+float64(i)*0.19+1.3)
				fast := 0.5 + 0.5*math.Sin(t*5.1+float64(i)*0.93)
				f := 0.14 + 0.86*(0.50*slow+0.30*sway+0.20*fast)*(0.55+0.45*math.Sin(float64(i)*0.21+0.8))
				f *= float64(rise)
				h := float32(math.Max(2, float64(r.H)*f))
				x := r.X + float32(i*(barW+gap))
				// Warmer toward the middle of the row, dimmer at the ends.
				edge := 1 - 0.55*math.Abs(float64(i-(bars-1)/2))/float64((bars-1)/2)
				pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - h, W: barW, H: h},
					ui.RGBA(232, 178, 104, float32(0.40+0.52*edge)), 1.5)

				// A peak mark rides a slower, latching-feeling wave just above
				// the bar, so the meter reads like hardware rather than a row
				// of bars driven by the same sine.
				peak := 0.34 + 0.62*(0.5+0.5*math.Sin(t*0.83+float64(i)*0.37+0.4))
				peak *= float64(rise)
				ph := float32(math.Max(float64(h)+4, float64(r.H)*peak))
				if ph > r.H {
					ph = r.H
				}
				pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - ph, W: barW, H: 2},
					ui.RGBA(255, 226, 180, float32(0.34+0.30*edge)), 1)
			}
		})
}
