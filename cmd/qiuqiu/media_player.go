package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// mediaPlayer is the common playback contract between qiuqiu's UI and the
// active video engine: mygo-player (libmpv zero-copy Metal on macOS;
// double-buffered ui.Bitmap + D3D11VA on Windows amd64/arm64), with automatic
// fallback to MyGo's built-in system ui.VideoPlayer on other platforms and in
// headless unit tests.
type mediaPlayer interface {
	Play()
	Pause()
	Playing() bool
	Ended() bool
	Ready() bool
	Buffering() bool
	Size() (w, h int)
	Duration() time.Duration
	Position() time.Duration
	Seek(time.Duration)
	Rate() float64
	SetRate(float64)
	Volume() float64
	SetVolume(float64)
	SetMuted(bool)
	Err() error
	Close()
	View(c *ui.Context) ui.Element
}

// mediaTrack describes one video, audio, or subtitle stream exposed by
// track-capable playback engines such as mygo-player.
type mediaTrack struct {
	ID               int64
	Title            string
	Lang             string
	Codec            string
	Width            int
	Height           int
	FPS              float64
	Channels         int
	SampleRate       int
	Selected         bool
	Default          bool
	Forced           bool
	External         bool
	ExternalFilename string
}

// trackCapablePlayer is optionally implemented by mediaPlayer backends that
// support live audio track switching, embedded/external subtitles, and hwdec
// introspection.
type trackCapablePlayer interface {
	AudioTracks() []mediaTrack
	SelectAudioTrack(id int64) error
	SubtitleTracks() []mediaTrack
	SubtitleVisible() bool
	SelectSubtitleTrack(id int64) error
	DisableSubtitleTrack() error
	AddSubtitleFile(path string) error
	CurrentHWDec() string
}

// seekableMediaPlayer is optionally implemented by mediaPlayer backends that
// report runtime seekability (for example libmpv's seekable property on live
// catchup vs VOD streams).
type seekableMediaPlayer interface {
	Seekable() bool
}

// cacheRangeMediaPlayer is optionally implemented by mediaPlayer backends (such
// as mygo-player / libmpv) that expose contiguous buffered time spans in the
// demuxer cache so the seek bar can render buffered progress.
type cacheRangeMediaPlayer interface {
	CachedRanges() []cacheRange
}

// advancedMediaPlayer is optionally implemented by mediaPlayer backends (such
// as mygo-player / libmpv) that expose loop control, typed subtitle/video
// fine-tuning, arbitrary property getters/setters, and video track metadata.
type advancedMediaPlayer interface {
	SetLoop(loop bool) error
	SetSubtitleDelay(d time.Duration) error
	SetSubtitleScale(scale float64) error
	SetSubtitlePos(pos int) error
	SetVideoRotate(deg int) error
	SetPanscan(v float64) error
	SetPropertyString(name, value string) error
	GetPropertyString(name string) (string, error)
	VideoTracks() []mediaTrack
}

// firstFramePlayer is optionally implemented by backends that can tell a real
// first visible frame from a merely advancing media clock.
type firstFramePlayer interface {
	firstFrameReady() bool
}

func mpvBackendSupported() bool {
	return mpvBackendSupportedFor(runtime.GOOS, runtime.GOARCH)
}

func mpvBackendSupportedFor(goos, goarch string) bool {
	return goos == "darwin" || (goos == "windows" && (goarch == "amd64" || goarch == "arm64"))
}

// systemMediaPlayer adapts MyGo's built-in *ui.VideoPlayer to mediaPlayer.
type systemMediaPlayer struct {
	p *ui.VideoPlayer
}

func wrapSystemPlayer(p *ui.VideoPlayer) mediaPlayer {
	if p == nil {
		return nil
	}
	return &systemMediaPlayer{p: p}
}

func (s *systemMediaPlayer) Play()                      { s.p.Play() }
func (s *systemMediaPlayer) Pause()                     { s.p.Pause() }
func (s *systemMediaPlayer) Playing() bool              { return s.p.Playing() }
func (s *systemMediaPlayer) Ended() bool                { return s.p.Ended() }
func (s *systemMediaPlayer) Ready() bool                { return s.p.Ready() }
func (s *systemMediaPlayer) Buffering() bool            { return s.p.Buffering() }
func (s *systemMediaPlayer) Size() (int, int)           { return s.p.Size() }
func (s *systemMediaPlayer) Duration() time.Duration    { return s.p.Duration() }
func (s *systemMediaPlayer) Position() time.Duration    { return s.p.Position() }
func (s *systemMediaPlayer) Seek(d time.Duration)       { s.p.Seek(d) }
func (s *systemMediaPlayer) Rate() float64              { return s.p.Rate() }
func (s *systemMediaPlayer) SetRate(r float64)          { s.p.SetRate(r) }
func (s *systemMediaPlayer) Volume() float64            { return s.p.Volume() }
func (s *systemMediaPlayer) SetVolume(v float64)        { s.p.SetVolume(v) }
func (s *systemMediaPlayer) SetMuted(m bool)            { s.p.SetMuted(m) }
func (s *systemMediaPlayer) Err() error                 { return s.p.Err() }
func (s *systemMediaPlayer) Close()                     { s.p.Close() }
func (s *systemMediaPlayer) View(c *ui.Context) ui.Element {
	return ui.Video(c, s.p)
}



// openMediaWithFallback tries mygo-player first on supported platforms, then
// gracefully falls back to the system player when mygo-player is unsupported
// (such as Windows before v0.2).
func openMediaWithFallback(target string, opts mediaOpenOptions, fallback func(string) (*ui.VideoPlayer, error)) (mediaPlayer, error) {
	if openNativePlayer == nil {
		return nil, errors.ErrUnsupported
	}
	mpv, err := openNativePlayer(target, opts)
	if err == nil {
		return mpv, nil
	}
	if errors.Is(err, errors.ErrUnsupported) {
		vp, ferr := fallback(target)
		if ferr != nil {
			return nil, ferr
		}
		return wrapSystemPlayer(vp), nil
	}
	// If libmpv failed to load in an unpackaged environment for a container the
	// system decoder handles natively, fall back cleanly instead of blocking playback.
	if isSystemContainer(target) {
		if vp, ferr := fallback(target); ferr == nil {
			return wrapSystemPlayer(vp), nil
		}
	}
	return nil, err
}

func isSystemContainer(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		lower = lower[:i]
	}
	for _, ext := range []string{".mp4", ".mov", ".m4v", ".m3u8"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func trackDisplayTitle(t mediaTrack) string {
	// libmpv reports an externally added subtitle under a noisy title such as
	// "srt" or "en.srt"; prefer the explicit title, otherwise the subtitle
	// file's basename.
	if title := strings.TrimSpace(t.Title); title != "" && t.External && !isRawSubtitleExt(title) {
		return title
	}
	if t.External && t.ExternalFilename != "" {
		base := t.ExternalFilename
		if i := strings.IndexAny(base, "?#"); i >= 0 {
			base = base[:i]
		}
		base = base[strings.LastIndexAny(base, `/\`)+1:]
		if base != "" {
			return base
		}
	}
	return strings.TrimSpace(t.Title)
}

// isRawSubtitleExt reports whether s is just a subtitle file extension, the
// placeholder libmpv uses as a title for external subtitles.
func isRawSubtitleExt(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "srt", "ass", "ssa", "vtt", "sub", "sup":
		return true
	}
	return false
}

func formatAudioTrackLabel(t mediaTrack, idx int) string {
	var parts []string
	lang := displayTrackLang(t.Lang)
	if title := trackDisplayTitle(t); title != "" && !(lang != "" && strings.EqualFold(title, t.Lang)) {
		parts = append(parts, title)
	}
	if lang != "" && (len(parts) == 0 || !strings.Contains(strings.ToLower(parts[0]), strings.ToLower(lang))) {
		parts = append(parts, lang)
	}
	if len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("音轨 %d", idx+1))
	}
	codec := formatTrackCodec(t.Codec)
	ch := formatTrackChannels(t.Channels)
	if codec != "" && ch != "" {
		parts = append(parts, codec+" "+ch)
	} else if codec != "" {
		parts = append(parts, codec)
	} else if ch != "" {
		parts = append(parts, ch)
	}
	return strings.Join(parts, " · ")
}

func formatSubtitleTrackLabel(t mediaTrack, idx int) string {
	var parts []string
	lang := displayTrackLang(t.Lang)
	if title := trackDisplayTitle(t); title != "" && !(lang != "" && strings.EqualFold(title, t.Lang)) {
		parts = append(parts, title)
	}
	if lang != "" && (len(parts) == 0 || !strings.Contains(strings.ToLower(parts[0]), strings.ToLower(lang))) {
		parts = append(parts, lang)
	}
	if len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("字幕 %d", idx+1))
	}
	if t.Forced {
		parts = append(parts, "强制")
	}
	if codec := formatTrackCodec(t.Codec); codec != "" {
		parts = append(parts, codec)
	}
	if t.External {
		parts = append(parts, "外挂")
	}
	return strings.Join(parts, " · ")
}

func displayTrackLang(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	switch c {
	case "", "und", "unk", "mis", "zxx", "mul":
		return ""
	case "zh", "zho", "chi", "zh-cn", "zh-hans", "chs", "sc", "cmn":
		return "中文"
	case "zh-tw", "zh-hk", "zh-hant", "cht", "tc":
		return "繁体中文"
	case "yue", "cantonese":
		return "粤语"
	}
	base := c
	if i := strings.IndexAny(base, "-_"); i > 0 {
		base = base[:i]
	}
	switch base {
	case "en", "eng":
		return "English"
	case "ja", "jpn":
		return "日语"
	case "ko", "kor":
		return "韩语"
	case "fr", "fra", "fre":
		return "法语"
	case "de", "deu", "ger":
		return "德语"
	case "es", "spa":
		return "西班牙语"
	case "ru", "rus":
		return "俄语"
	case "yue":
		return "粤语"
	case "zh", "zho", "chi", "cmn":
		return "中文"
	default:
		return languageName(code)
	}
}

func formatTrackCodec(codec string) string {
	c := strings.ToLower(strings.TrimSpace(codec))
	switch c {
	case "":
		return ""
	case "eac3":
		return "E-AC-3"
	case "ac3":
		return "AC-3"
	case "truehd":
		return "TrueHD"
	case "dts":
		return "DTS"
	case "aac":
		return "AAC"
	case "flac":
		return "FLAC"
	case "opus":
		return "Opus"
	case "subrip":
		return "SRT"
	case "hdmv_pgs_subtitle":
		return "PGS"
	case "webvtt":
		return "VTT"
	default:
		return strings.ToUpper(c)
	}
}

func formatTrackChannels(ch int) string {
	switch ch {
	case 1:
		return "1.0"
	case 2:
		return "2.0"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	default:
		if ch > 0 {
			return fmt.Sprintf("%dch", ch)
		}
		return ""
	}
}
