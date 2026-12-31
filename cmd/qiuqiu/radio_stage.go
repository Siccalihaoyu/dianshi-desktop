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
// black rectangle. This still carries the stage instead: a tuner left on a
// dark cloth, shot as a photograph, with the station plate and a live level
// meter laid over the lower edge.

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

// radioStageBackdrop paints the radio stage in full: photograph, falloff, the
// station plate and the level meter. It sits directly above the video surface
// and passes every pointer event through to it.
func (a *app) radioStageBackdrop(c *ui.Context) {
	ch, ok := a.radioOnAir()
	if !ok {
		return
	}
	still := loadRadioBackdrop()
	if still == nil {
		return
	}
	c.After(33 * time.Millisecond) // the level meter is painted from the clock
	now := c.Now()

	station := radioTitle(ch.Name)
	if station == "" {
		station = ch.Name
	}
	freq := radioFrequency(ch.Name)
	programme := a.radioNowTitle(ch)

	ui.Box(c.Key("radio-stage-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Children(func() {
		ui.Image(c, still).Fill().Fit(ui.Cover).Cache().PassThrough()
		ui.Box(c).Fill().Background(ui.RGBA(3, 5, 9, 0.26)).PassThrough()

		// The photograph carries a pale cloth along its lower edge, so the
		// station plate gets its own falloff to sit on.
		ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(420).
			LinearGradient(ui.LinearGradient{Angle: 0, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.90), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.52), At: 0.45},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()
		ui.Box(c).Absolute().Bottom(0).Left(0).Width(720).Height(360).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.62), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(150).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.46), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0), At: 1},
			}}).PassThrough()

		ui.Column(c.Key("radio-station-plate")).Absolute().Left(64).Bottom(52).Gap(0).PassThrough().Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(0, 0, 14, 0).Children(func() {
				// A lit on-air tally, the way a studio box shows it.
				ui.Box(c).Width(8).Height(8).Radius(4).Background(playerCoral).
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
			radioLevelMeter(c, now)
		})
	})
}

// radioLevelMeter is the stage's one moving part: a row of level bars that
// breathe the way a tuner's signal meter does. Every bar's height comes from
// the wall clock, so there is no state to carry between frames.
func radioLevelMeter(c *ui.Context, now time.Time) {
	const bars, barW, gap, meterH = 26, 3, 4, 30
	width := float32(bars*(barW+gap) - gap)
	ui.Box(c.Key("radio-level-meter")).Width(width).Height(meterH).PassThrough().
		Draw(func(pt *ui.Painter, r ui.Rect) {
			if r.W <= 8 || r.H <= 8 {
				return
			}
			t := float64(now.UnixNano()) / 1e9
			for i := 0; i < bars; i++ {
				// Two slow waves and a fast ripple, so the row never repeats in
				// lockstep and never sits still.
				slow := 0.5 + 0.5*math.Sin(t*1.9+float64(i)*0.42)
				fast := 0.5 + 0.5*math.Sin(t*5.3+float64(i)*0.97)
				f := 0.16 + 0.84*(0.62*slow+0.38*fast)*(0.55+0.45*math.Sin(float64(i)*0.21+0.8))
				h := float32(math.Max(3, float64(r.H)*f))
				x := r.X + float32(i*(barW+gap))
				// Warmer toward the middle of the row, dimmer at the ends.
				edge := 1 - 0.55*math.Abs(float64(i-(bars-1)/2))/float64((bars-1)/2)
				pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - h, W: barW, H: h},
					ui.RGBA(232, 178, 104, float32(0.42+0.5*edge)), 1.5)
			}
		})
}