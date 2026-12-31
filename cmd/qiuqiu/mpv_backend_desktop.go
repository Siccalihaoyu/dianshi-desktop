//go:build darwin || (windows && (amd64 || arm64))

package main

import (
	"context"
	"errors"
	"math"
	"strconv"
	"sync"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
)

// This file holds everything that talks to libmpv. It is compiled only on the
// platforms mygo-player ships a libmpv build for (macOS and Windows); the
// Android / Linux builds get the stubs in mpv_backend_other.go instead.

func init() {
	openNativePlayer = func(target string, opts mediaOpenOptions) (mediaPlayer, error) {
		return openMPVPlayer(target, opts)
	}
	newNativeSeekPreview = func() seekPreviewBackend { return newMPVSeekPreviewBackend() }
}

// mpvMediaPlayer adapts github.com/arixbit/mygo-player (*mpvplayer.Player) to
// mediaPlayer and trackCapablePlayer.
type mpvMediaPlayer struct {
	p *mpvplayer.Player

	mu     sync.Mutex
	paused bool
	volume float64 // normalized [0, 1]
	rate   float64
	closed bool
}

func mpvMainPlayerOptions() mpvplayer.Options {
	preventSleep := false
	pauseOnLock := false
	// Leave HWDec empty so mygo-player chooses its platform-optimal default
	// (HWDecAutoSafe / VideoToolbox on macOS, HWDecAutoCopy / D3D11VA on Windows).
	// Disable mygo-player's built-in power hooks: qiuqiu's playbackPower owns
	// display wake assertions (including HLS near-EOF release), and an external
	// pause bypassing mpvMediaPlayer.Pause() would desync Playing() state.
	return mpvplayer.Options{
		Volume:            100,
		PreventSleep:      &preventSleep,
		PauseOnLockScreen: &pauseOnLock,
		ExtraOptions: map[string]string{
			// Generous forward/backward demuxer cache absorbs upstream jitter
			// on high-bitrate 4K streams and keeps short backward seeks instant.
			"cache":                  "yes",
			"demuxer-max-bytes":      "200MiB",
			"demuxer-max-back-bytes": "64MiB",
			"demuxer-readahead-secs": "120",
			"cache-pause-wait":       "2",
		},
	}
}

func openMPVPlayer(target string, opts mediaOpenOptions) (*mpvMediaPlayer, error) {
	p, err := mpvplayer.New(mpvMainPlayerOptions())
	if err != nil {
		return nil, err
	}
	if err := p.Open(target, opts.toMPV()); err != nil {
		_ = p.Close()
		return nil, err
	}
	return &mpvMediaPlayer{
		p:      p,
		paused: opts.Paused,
		volume: 1,
		rate:   1,
	}, nil
}

func (m *mpvMediaPlayer) Play() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.paused = false
	m.mu.Unlock()
	_ = m.p.Play()
}

func (m *mpvMediaPlayer) Pause() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.paused = true
	m.mu.Unlock()
	_ = m.p.Pause()
}

func (m *mpvMediaPlayer) Playing() bool {
	m.mu.Lock()
	closed, paused := m.closed, m.paused
	m.mu.Unlock()
	if closed || paused {
		return false
	}
	snap := m.p.Snapshot()
	return !snap.EOF && snap.Err == nil && snap.State != mpvplayer.StateError
}

func (m *mpvMediaPlayer) Ended() bool {
	snap := m.p.Snapshot()
	return snap.EOF || snap.State == mpvplayer.StateEnded
}

func (m *mpvMediaPlayer) Ready() bool {
	snap := m.p.Snapshot()
	switch snap.State {
	case mpvplayer.StatePlaying, mpvplayer.StatePaused, mpvplayer.StateEnded:
		return true
	case mpvplayer.StateBuffering:
		return snap.VideoWidth > 0 || m.p.FramesRendered() > 0
	default:
		return false
	}
}

func (m *mpvMediaPlayer) firstFrameReady() bool {
	if m.p.FramesRendered() > 0 {
		return true
	}
	snap := m.p.Snapshot()
	if snap.VideoWidth > 0 || len(snap.Tracks) == 0 {
		return false
	}
	for _, track := range snap.Tracks {
		if track.Type == mpvplayer.TrackVideo && track.Selected {
			return false
		}
	}
	return true // Audio-only media has no video frame to wait for.
}

func (m *mpvMediaPlayer) Buffering() bool {
	return m.p.Snapshot().State == mpvplayer.StateBuffering
}

func (m *mpvMediaPlayer) Size() (int, int) {
	snap := m.p.Snapshot()
	return snap.VideoWidth, snap.VideoHeight
}

func (m *mpvMediaPlayer) Duration() time.Duration {
	return m.p.Snapshot().Duration
}

func (m *mpvMediaPlayer) Position() time.Duration {
	return m.p.Snapshot().Position
}

func (m *mpvMediaPlayer) Seek(d time.Duration) {
	if d < 0 {
		d = 0
	}
	_ = m.p.Seek(d)
}

func (m *mpvMediaPlayer) Seekable() bool {
	return m.p.Snapshot().Seekable
}

func (m *mpvMediaPlayer) CachedRanges() []cacheRange {
	in := m.p.Snapshot().CachedRanges
	if len(in) == 0 {
		return nil
	}
	out := make([]cacheRange, len(in))
	for i, cr := range in {
		out[i] = cacheRange{Start: cr.Start, End: cr.End}
	}
	return out
}

func (m *mpvMediaPlayer) Rate() float64 {
	m.mu.Lock()
	r := m.rate
	m.mu.Unlock()
	if r <= 0 {
		return 1
	}
	return r
}

func (m *mpvMediaPlayer) SetRate(r float64) {
	if r <= 0 {
		r = 1
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.rate = r
	m.mu.Unlock()
	_ = m.p.SetSpeed(r)
}

func (m *mpvMediaPlayer) Volume() float64 {
	m.mu.Lock()
	v := m.volume
	m.mu.Unlock()
	return v
}

func (m *mpvMediaPlayer) SetVolume(v float64) {
	v = min(max(v, 0), 1)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.volume = v
	m.mu.Unlock()
	_ = m.p.SetVolume(v * 100)
}

func (m *mpvMediaPlayer) SetMuted(muted bool) {
	_ = m.p.SetMuted(muted)
}

func (m *mpvMediaPlayer) Err() error {
	return m.p.Snapshot().Err
}

func (m *mpvMediaPlayer) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.mu.Unlock()
	_ = m.p.Close()
}

func (m *mpvMediaPlayer) View(c *ui.Context) ui.Element {
	return mpvplayer.View(c, m.p)
}

func (m *mpvMediaPlayer) AudioTracks() []mediaTrack {
	return convertMPVTracks(m.p.AudioTracks())
}

func (m *mpvMediaPlayer) SelectAudioTrack(id int64) error {
	return m.p.SelectAudioTrack(id)
}

func (m *mpvMediaPlayer) SubtitleTracks() []mediaTrack {
	return convertMPVTracks(m.p.SubtitleTracks())
}

func (m *mpvMediaPlayer) SubtitleVisible() bool {
	return m.p.Snapshot().SubVisible
}

func (m *mpvMediaPlayer) SelectSubtitleTrack(id int64) error {
	return m.p.SelectSubtitleTrack(id)
}

func (m *mpvMediaPlayer) DisableSubtitleTrack() error {
	return m.p.DisableSubtitleTrack()
}

func (m *mpvMediaPlayer) AddSubtitleFile(path string) error {
	return m.p.AddSubtitleFile(path, mpvplayer.SubtitleSelect)
}

func (m *mpvMediaPlayer) CurrentHWDec() string {
	return m.p.CurrentHWDec()
}

func (m *mpvMediaPlayer) SetLoop(loop bool) error {
	return m.p.SetLoop(loop)
}

func (m *mpvMediaPlayer) SetSubtitleDelay(d time.Duration) error {
	return m.p.SetSubtitleDelay(d)
}

func (m *mpvMediaPlayer) SetSubtitleScale(scale float64) error {
	return m.p.SetSubtitleScale(scale)
}

func (m *mpvMediaPlayer) SetSubtitlePos(pos int) error {
	return m.p.SetSubtitlePos(pos)
}

func (m *mpvMediaPlayer) SetVideoRotate(deg int) error {
	return m.p.SetVideoRotate(deg)
}

func (m *mpvMediaPlayer) SetPanscan(v float64) error {
	return m.p.SetPanscan(v)
}

func (m *mpvMediaPlayer) SetPropertyString(name, value string) error {
	return m.p.SetPropertyString(name, value)
}

func (m *mpvMediaPlayer) GetPropertyString(name string) (string, error) {
	return m.p.GetPropertyString(name)
}

func (m *mpvMediaPlayer) VideoTracks() []mediaTrack {
	return convertMPVTracks(m.p.VideoTracks())
}

var (
	_ mediaPlayer         = (*mpvMediaPlayer)(nil)
	_ trackCapablePlayer  = (*mpvMediaPlayer)(nil)
	_ advancedMediaPlayer = (*mpvMediaPlayer)(nil)
	_ seekableMediaPlayer = (*mpvMediaPlayer)(nil)
)

func (o mediaOpenOptions) toMPV() mpvplayer.OpenOptions {
	return mpvplayer.OpenOptions{
		Headers:   o.Headers,
		UserAgent: o.UserAgent,
		Referrer:  o.Referrer,
		StartTime: o.StartTime,
		Paused:    o.Paused,
		Subtitles: o.Subtitles,
	}
}

// mpvSeekPreviewBackend manages a single muted, paused, small-viewport
// mygo-player (libmpv) instance dedicated exclusively to seek preview frames.
type mpvSeekPreviewBackend struct {
	mu           sync.RWMutex
	p            *mpvplayer.Player
	stateCh      chan struct{}
	openedTarget string
	openedRotate int
	renderW      int
	renderH      int
	lastPos      time.Duration
	frameSeq     uint64
	fileLoaded   bool
	hasRendered  bool
	closed       bool
}

func newMPVSeekPreviewBackend() *mpvSeekPreviewBackend {
	return &mpvSeekPreviewBackend{}
}

func (b *mpvSeekPreviewBackend) Close() {
	b.mu.Lock()
	b.closed = true
	b.frameSeq++
	p := b.p
	b.p = nil
	b.openedTarget = ""
	b.fileLoaded = false
	b.hasRendered = false
	b.mu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

func (b *mpvSeekPreviewBackend) resetPlayer() {
	b.mu.Lock()
	b.frameSeq++
	p := b.p
	b.p = nil
	b.openedTarget = ""
	b.openedRotate = 0
	b.fileLoaded = false
	b.hasRendered = false
	b.mu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

func (b *mpvSeekPreviewBackend) imageSourceFor(p *mpvplayer.Player, seq uint64) func() ui.ImageSource {
	return func() ui.ImageSource {
		b.mu.RLock()
		defer b.mu.RUnlock()
		if b.closed || b.p != p || p == nil || !b.hasRendered || b.frameSeq != seq {
			return nil
		}
		return p.ImageSource()
	}
}

func mpvLivePosition(p *mpvplayer.Player, fallback time.Duration) time.Duration {
	raw, err := p.GetPropertyString("time-pos")
	if err != nil || raw == "" {
		return fallback
	}
	sec, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(sec) || math.IsInf(sec, 0) || sec < 0 {
		return fallback
	}
	return time.Duration(sec * float64(time.Second))
}

func mpvSeekPreviewOptions(isLocal bool, onStateChange func()) mpvplayer.Options {
	keepOpen := true
	preventSleep := false
	pauseOnLock := false
	networkReconnect := false
	extra := map[string]string{
		"aid":                    "no",
		"sid":                    "no",
		"sub-auto":               "no",
		"cache":                  "yes",
		"cache-secs":             "3",
		"demuxer-readahead-secs": "1",
		"demuxer-max-bytes":      "16MiB",
		"demuxer-max-back-bytes": "2MiB",
		"vd-lavc-fast":           "yes",
		"vd-lavc-skiploopfilter": "all",
	}
	if !isLocal {
		// Land on nearest keyframe for remote streams instead of decoding
		// an entire GOP frame-by-frame to an exact millisecond.
		extra["hr-seek"] = "no"
	}
	return mpvplayer.Options{
		KeepOpen:          &keepOpen,
		StartMuted:        true,
		AudioOutput:       "null",
		NetworkReconnect:  &networkReconnect,
		PreventSleep:      &preventSleep,
		PauseOnLockScreen: &pauseOnLock,
		ExtraOptions:      extra,
		OnStateChange:     onStateChange,
	}
}

func (b *mpvSeekPreviewBackend) Fetch(ctx context.Context, media seekPreviewMedia, target, duration time.Duration, width, height, rotate int) (func() ui.ImageSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if media.target == "" {
		return nil, errors.New("seek preview: empty media target")
	}

	width &^= 1
	height &^= 1
	if width < 64 {
		width = seekPreviewRenderW
	}
	if height < 36 {
		height = seekPreviewRenderH
	}
	decodeTarget := clampPreviewDecodeTarget(target, duration)

	b.mu.RLock()
	closed := b.closed
	p := b.p
	openedTarget := b.openedTarget
	openedRotate := b.openedRotate
	renderW, renderH := b.renderW, b.renderH
	lastPos := b.lastPos
	frameSeq := b.frameSeq
	fileLoaded := b.fileLoaded
	hasRendered := b.hasRendered
	stateCh := b.stateCh
	b.mu.RUnlock()
	if closed {
		return nil, errors.New("seek preview: backend closed")
	}

	needOpen := p == nil || openedTarget != media.target
	if needOpen {
		b.resetPlayer()
		stateCh = make(chan struct{}, 1)
		newP, err := mpvplayer.New(mpvSeekPreviewOptions(media.isLocal, func() {
			signalNonBlocking(stateCh)
		}))
		if err != nil {
			return nil, err
		}
		newP.SetRenderSize(width, height)
		if rotate != 0 {
			_ = newP.SetVideoRotate(rotate)
		}

		openOpts := media.opts
		openOpts.Paused = true
		openOpts.Subtitles = nil
		openOpts.StartTime = decodeTarget
		openTarget := seekPreviewRequestURL(media.target, media.isLocal)
		if err := newP.Open(openTarget, openOpts.toMPV()); err != nil {
			_ = newP.Close()
			return nil, err
		}

		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			_ = newP.Close()
			return nil, errors.New("seek preview: backend closed")
		}
		b.frameSeq++
		frameSeq = b.frameSeq
		b.p = newP
		b.stateCh = stateCh
		b.openedTarget = media.target
		b.openedRotate = rotate
		b.renderW, b.renderH = width, height
		b.fileLoaded = false
		b.hasRendered = false
		b.mu.Unlock()
		p = newP
		fileLoaded = false
		hasRendered = false
	} else {
		if renderW != width || renderH != height {
			p.SetRenderSize(width, height)
			b.mu.Lock()
			b.renderW, b.renderH = width, height
			b.mu.Unlock()
		}
		if openedRotate != rotate {
			_ = p.SetVideoRotate(rotate)
			b.mu.Lock()
			b.openedRotate = rotate
			b.mu.Unlock()
		}
	}

	if !fileLoaded {
		pos, ok, err := waitForMPVPreviewLoad(ctx, p, stateCh)
		if err != nil {
			if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				b.resetPlayer()
			}
			return nil, err
		}
		b.mu.Lock()
		b.fileLoaded = true
		b.mu.Unlock()
		if ok {
			snap := p.Snapshot()
			if previewPositionMatches(pos, decodeTarget, duration, snap.EOF, media.isLocal) {
				b.mu.Lock()
				b.lastPos = pos
				b.hasRendered = true
				seq := b.frameSeq
				b.mu.Unlock()
				return b.imageSourceFor(p, seq), nil
			}
		}
		// Initial start time differed from requested target; fall through to explicit seek.
		hasRendered = false
	} else if hasRendered && p.FramesRendered() > 0 && absDuration(lastPos-decodeTarget) <= 80*time.Millisecond {
		if seeking, _ := p.GetPropertyString("seeking"); seeking != "yes" {
			livePos := mpvLivePosition(p, lastPos)
			if absDuration(livePos-decodeTarget) <= 120*time.Millisecond {
				return b.imageSourceFor(p, frameSeq), nil
			}
		}
	}

	// Invalidate rendered state before sending Seek so a canceled seek can
	// never reuse stale lastPos or expose a mutated texture under an old seq.
	b.mu.Lock()
	b.frameSeq++
	b.hasRendered = false
	seq := b.frameSeq
	b.mu.Unlock()

	beforeFrames := p.FramesRendered()
	var seekErr error
	if !media.isLocal {
		// Setting time-pos respects hr-seek=no (fast keyframe seek) rather than
		// mygo-player.Seek's absolute+exact full-GOP decode.
		seekErr = p.SetPropertyString("time-pos", strconv.FormatFloat(decodeTarget.Seconds(), 'f', 3, 64))
		if seekErr != nil {
			seekErr = p.Seek(decodeTarget)
		}
	} else {
		seekErr = p.Seek(decodeTarget)
	}
	if seekErr != nil {
		b.resetPlayer()
		return nil, seekErr
	}
	pos, err := waitForMPVPreviewSeek(ctx, p, stateCh, beforeFrames, decodeTarget, duration, media.isLocal)
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			b.resetPlayer()
		}
		return nil, err
	}
	b.mu.Lock()
	b.lastPos = pos
	b.hasRendered = true
	b.mu.Unlock()
	return b.imageSourceFor(p, seq), nil
}

func waitForMPVPreviewLoad(ctx context.Context, p *mpvplayer.Player, stateCh <-chan struct{}) (time.Duration, bool, error) {
	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		snap := p.Snapshot()
		if snap.Err != nil {
			return 0, false, snap.Err
		}
		loaded := snap.State == mpvplayer.StatePaused || snap.State == mpvplayer.StateEnded || (snap.VideoWidth > 0 && p.FramesRendered() > 0)
		if loaded && p.FramesRendered() > 0 {
			seeking, _ := p.GetPropertyString("seeking")
			if seeking != "yes" {
				return mpvLivePosition(p, snap.Position), true, nil
			}
		}
		select {
		case <-ctx.Done():
			return 0, false, ctx.Err()
		case <-stateCh:
		case <-ticker.C:
		}
	}
}

func waitForMPVPreviewSeek(ctx context.Context, p *mpvplayer.Player, stateCh <-chan struct{}, beforeFrames uint64, target, duration time.Duration, isLocal bool) (time.Duration, error) {
	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()

	var frameArrivedAt time.Time
	var lastSeenFrames uint64
	var settledSameFrameAt time.Time
	var lastPropPoll time.Time

	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		snap := p.Snapshot()
		if snap.Err != nil {
			return 0, snap.Err
		}
		frames := p.FramesRendered()
		// Avoid hammering libmpv's core thread with synchronous property RPCs
		// every 8ms while waiting for network I/O; query immediately once a new
		// frame renders, or at a modest 48ms cadence for same-frame settlement.
		shouldPollProps := frames > beforeFrames || lastPropPoll.IsZero() || time.Since(lastPropPoll) >= 48*time.Millisecond
		if shouldPollProps {
			lastPropPoll = time.Now()
			seeking, _ := p.GetPropertyString("seeking")
			livePos := mpvLivePosition(p, snap.Position)
			posOK := previewPositionMatches(livePos, target, duration, snap.EOF, isLocal)

			if seeking != "yes" {
				if frames > beforeFrames {
					if posOK {
						return livePos, nil
					}
					if frameArrivedAt.IsZero() || frames != lastSeenFrames {
						frameArrivedAt = time.Now()
						lastSeenFrames = frames
					} else if time.Since(frameArrivedAt) >= 350*time.Millisecond {
						return livePos, nil
					}
				} else if posOK && frames > 0 {
					if settledSameFrameAt.IsZero() {
						settledSameFrameAt = time.Now()
					} else if time.Since(settledSameFrameAt) >= 160*time.Millisecond {
						return livePos, nil
					}
				}
			} else {
				frameArrivedAt = time.Time{}
				lastSeenFrames = 0
				settledSameFrameAt = time.Time{}
			}
		}

		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-stateCh:
		case <-ticker.C:
		}
	}
}

func convertMPVTracks(in []mpvplayer.Track) []mediaTrack {
	if len(in) == 0 {
		return nil
	}
	out := make([]mediaTrack, len(in))
	for i, tr := range in {
		out[i] = mediaTrack{
			ID:               tr.ID,
			Title:            tr.Title,
			Lang:             tr.Lang,
			Codec:            tr.Codec,
			Width:            tr.Width,
			Height:           tr.Height,
			FPS:              tr.FPS,
			Channels:         tr.Channels,
			SampleRate:       tr.SampleRate,
			Selected:         tr.Selected,
			Default:          tr.Default,
			Forced:           tr.Forced,
			External:         tr.External,
			ExternalFilename: tr.ExternalFilename,
		}
	}
	return out
}
