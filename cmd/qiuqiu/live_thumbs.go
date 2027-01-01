package main

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Live thumbnails: one still frame per channel, captured with a bundled ffmpeg
// and cached on disk, then used as the channel's cover art. This is what turns
// the live wall into a picture grid instead of a wall of monograms.

const (
	channelThumbVersion  = "tv5"
	channelThumbMinBytes = 1500
	channelThumbWorkers  = 8
	channelThumbTimeout  = 13 * time.Second
	channelThumbCacheCap = 128
	channelThumbIndex    = "index.json"
	channelThumbBlanks   = "blank.json"
)

type thumbRequest struct {
	key  string
	name string
	url  string
}

type channelThumbState struct {
	mu      sync.Mutex
	dir     string
	seen    map[string]bool
	queue   []thumbRequest
	running bool
	bitmaps map[string]*ui.Bitmap
	order   []string
	// done holds the digests that already have a still frame on disk, so the
	// live wall can float every photographed channel to the front without a
	// stat call per card.
	done      map[string]bool
	indexed   bool
	doneCount int
	// names maps a channel name to the digest of a frame captured for any of
	// its sources, so one good source photographs every duplicate of the same
	// station.
	names   map[string]string
	pending int
	// blank holds the digests whose feed never gave a picture worth showing:
	// dead connections, and the slates some feeds park on between programmes.
	// The wall gives those stations the waiting art instead of a logo tile.
	blank map[string]bool
}

// ensureThumbIndexLocked loads the on-disk still frames into memory once.
// Caller holds thumbs.mu.
func (a *app) ensureThumbIndexLocked() {
	if a.thumbs.indexed {
		return
	}
	a.thumbs.indexed = true
	a.thumbs.done = map[string]bool{}
	a.thumbs.names = map[string]string{}
	a.thumbs.blank = map[string]bool{}
	dir := a.thumbsDirLocked()
	if dir == "" {
		return
	}
	if raw, err := os.ReadFile(filepath.Join(dir, channelThumbBlanks)); err == nil {
		blank := map[string]bool{}
		if json.Unmarshal(raw, &blank) == nil {
			a.thumbs.blank = blank
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".png") {
			continue
		}
		a.thumbs.done[strings.TrimSuffix(name, ".png")] = true
		a.thumbs.doneCount++
	}
	raw, err := os.ReadFile(filepath.Join(dir, channelThumbIndex))
	if err != nil {
		return
	}
	loaded := map[string]string{}
	if json.Unmarshal(raw, &loaded) == nil {
		for name, key := range loaded {
			if a.thumbs.done[key] {
				a.thumbs.names[name] = key
			}
		}
	}
}

// saveThumbIndexLocked persists the name→frame map. Caller holds thumbs.mu.
func (a *app) saveThumbIndexLocked() {
	dir := a.thumbs.dir
	if dir == "" {
		return
	}
	raw, err := json.Marshal(a.thumbs.names)
	if err != nil {
		return
	}
	tmp := filepath.Join(dir, channelThumbIndex+".tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(dir, channelThumbIndex))
}

// saveBlankIndexLocked persists the digests whose feed has no picture to give.
// Caller holds thumbs.mu.
func (a *app) saveBlankIndexLocked() {
	dir := a.thumbs.dir
	if dir == "" {
		return
	}
	raw, err := json.Marshal(a.thumbs.blank)
	if err != nil {
		return
	}
	tmp := filepath.Join(dir, channelThumbBlanks+".tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(dir, channelThumbBlanks))
}

// markThumbBlank records that a station's feed has nothing to photograph, so
// its card switches to the waiting art instead of a monogram tile.
func (a *app) markThumbBlank(key string) {
	if key == "" {
		return
	}
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	if a.thumbs.blank[key] || a.thumbs.done[key] {
		a.thumbs.mu.Unlock()
		return
	}
	a.thumbs.blank[key] = true
	a.saveBlankIndexLocked()
	a.thumbs.mu.Unlock()
	a.repaintThumbs()
}

// clearThumbBlank forgets the mark once a real frame arrives.
func (a *app) clearThumbBlank(key string) {
	if key == "" {
		return
	}
	a.thumbs.mu.Lock()
	defer a.thumbs.mu.Unlock()
	a.ensureThumbIndexLocked()
	if !a.thumbs.blank[key] {
		return
	}
	delete(a.thumbs.blank, key)
	a.saveBlankIndexLocked()
}

// markChannelBlank marks every line of a station as pictureless, which is what
// happens when playback itself fails on all of them.
func (a *app) markChannelBlank(ch iptv.Channel) {
	for _, stream := range ch.Streams {
		raw := strings.TrimSpace(stream.URL)
		if raw == "" {
			continue
		}
		a.markThumbBlank(thumbDigest(raw))
	}
}

// channelThumbBlank reports whether the station's feed gave no picture at all,
// which is the cue for the waiting art on its card.
func (a *app) channelThumbBlank(ch iptv.Channel) bool {
	raw := channelStreamURL(ch)
	if raw == "" {
		return false
	}
	key := thumbDigest(raw)
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	blank := a.thumbs.blank[key] && !a.thumbs.done[key]
	a.thumbs.mu.Unlock()
	return blank
}

// repaintThumbs repaints so a cover change lands without waiting for the next
// frame.
func (a *app) repaintThumbs() {
	if a.windowReady && a.window != nil {
		a.window.Update(func() {})
		a.window.Invalidate()
	}
}

// hasChannelThumb reports whether the channel already has a captured still
// frame, using the in-memory index (no filesystem access per card).
func (a *app) hasChannelThumb(ch iptv.Channel) bool {
	raw := channelStreamURL(ch)
	if raw == "" {
		return false
	}
	key := thumbDigest(raw)
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	ok := a.thumbs.done[key]
	a.thumbs.mu.Unlock()
	return ok
}

// thumbIndexVersion changes whenever a new still frame lands, so views that
// reorder by cover art know to rebuild.
func (a *app) thumbIndexVersion() int {
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	count := a.thumbs.doneCount
	a.thumbs.mu.Unlock()
	return count
}

func thumbDigest(raw string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(channelThumbVersion + "|" + raw))
	return strconv.FormatUint(h.Sum64(), 16)
}

func channelStreamURL(ch iptv.Channel) string {
	if len(ch.Streams) == 0 {
		return ""
	}
	return ch.Streams[0].URL
}

func (a *app) thumbsDirLocked() string {
	if a.thumbs.dir != "" {
		return a.thumbs.dir
	}
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	dir := filepath.Join(root, "thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	a.thumbs.dir = dir
	return dir
}

// channelThumbPath returns the cached still-frame path for a channel, or "".
// A frame captured for any other source of the same station is reused, which is
// what keeps the wall photographed when only some sources are usable.
func (a *app) channelThumbPath(ch iptv.Channel) string {
	raw := channelStreamURL(ch)
	key := ""
	if raw != "" {
		key = thumbDigest(raw)
	}
	a.thumbs.mu.Lock()
	dir := a.thumbsDirLocked()
	a.ensureThumbIndexLocked()
	ok := false
	if key != "" && a.thumbs.done[key] {
		ok = true
	}
	if !ok {
		if alt, has := a.thumbs.names[channelThumbName(ch)]; has && a.thumbs.done[alt] {
			key, ok = alt, true
		}
	}
	a.thumbs.mu.Unlock()
	if !ok || dir == "" {
		return ""
	}
	path := filepath.Join(dir, key+".png")
	if st, err := os.Stat(path); err != nil || st.Size() < channelThumbMinBytes {
		return ""
	}
	return path
}

// channelThumbName is the dedupe key for a station: its normalised name. Many
// playlists carry the same station under several sources.
func channelThumbName(ch iptv.Channel) string {
	name := strings.ToLower(strings.TrimSpace(ch.Name))
	name = strings.ReplaceAll(name, " ", "")
	name = strings.TrimSuffix(name, "hd")
	name = strings.TrimSuffix(name, "高清")
	return name
}

// liveDedupeKey collapses alternate sources of one station into a single card,
// so CCTV1 appears once and the wall reads CCTV1, CCTV2, CCTV3 …
func liveDedupeKey(ch iptv.Channel) string {
	if n, ok := cctvNumber(ch.Name); ok {
		suffix := ""
		upper := strings.ToUpper(ch.Name)
		if strings.Contains(upper, "+") {
			suffix = "+"
		}
		// 4K/8K feeds are separate channels with their own schedule.
		if strings.Contains(upper, strconv.Itoa(n)+"K") {
			suffix = "k"
		}
		return "cctv" + strconv.Itoa(n) + suffix
	}
	return channelThumbName(ch)
}

// cctvNumber gives the channel number for CCTV entries so the wall can read// CCTV1, CCTV2 … CCTV17 instead of whatever order the playlist used.
func cctvNumber(name string) (int, bool) {
	lower := strings.ToLower(name)
	idx := strings.Index(lower, "cctv")
	if idx < 0 {
		return 0, false
	}
	rest := strings.TrimLeft(lower[idx+4:], "- _")
	n, digits := 0, 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		n = n*10 + int(rest[digits]-'0')
		digits++
	}
	if digits == 0 {
		return 0, false
	}
	return n, true
}

// channelThumbBitmap decodes (and caches, bounded) the still frame for a
// channel so the card can paint it as cover art.
func (a *app) channelThumbBitmap(ch iptv.Channel) *ui.Bitmap {
	path := a.channelThumbPath(ch)
	if path == "" {
		return nil
	}
	a.thumbs.mu.Lock()
	if a.thumbs.bitmaps == nil {
		a.thumbs.bitmaps = map[string]*ui.Bitmap{}
	}
	if bmp, ok := a.thumbs.bitmaps[path]; ok {
		a.thumbs.mu.Unlock()
		return bmp
	}
	a.thumbs.mu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img == nil {
		return nil
	}
	bmp := ui.NewBitmap(img)

	a.thumbs.mu.Lock()
	if a.thumbs.bitmaps == nil {
		a.thumbs.bitmaps = map[string]*ui.Bitmap{}
	}
	a.thumbs.bitmaps[path] = bmp
	a.thumbs.order = append(a.thumbs.order, path)
	for len(a.thumbs.order) > channelThumbCacheCap {
		old := a.thumbs.order[0]
		a.thumbs.order = a.thumbs.order[1:]
		delete(a.thumbs.bitmaps, old)
	}
	a.thumbs.mu.Unlock()
	return bmp
}

// queueChannelThumbs schedules captures for channels that have no still frame
// yet and starts the workers on demand.
func (a *app) queueChannelThumbs(channels []iptv.Channel, limit int) {
	if ffmpegBinary() == "" {
		return
	}
	a.thumbs.mu.Lock()
	dir := a.thumbsDirLocked()
	if dir == "" {
		a.thumbs.mu.Unlock()
		return
	}
	if a.thumbs.seen == nil {
		a.thumbs.seen = map[string]bool{}
	}
	a.ensureThumbIndexLocked()
	added := 0
	for _, ch := range channels {
		if limit > 0 && added >= limit {
			break
		}
		raw := channelStreamURL(ch)
		if raw == "" {
			continue
		}
		key := thumbDigest(raw)
		if a.thumbs.seen[key] {
			continue
		}
		a.thumbs.seen[key] = true
		if a.thumbs.done[key] {
			continue
		}
		name := channelThumbName(ch)
		if alt, has := a.thumbs.names[name]; has && a.thumbs.done[alt] {
			// Another source of this station already gave us a picture.
			continue
		}
		a.thumbs.queue = append(a.thumbs.queue, thumbRequest{key: key, name: name, url: raw})
		added++
	}
	start := !a.thumbs.running && len(a.thumbs.queue) > 0
	if start {
		a.thumbs.running = true
	}
	a.thumbs.mu.Unlock()
	if start {
		go a.runChannelThumbs()
	}
}

func (a *app) runChannelThumbs() {
	var wg sync.WaitGroup
	for i := 0; i < channelThumbWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if a.closed {
					return
				}
				a.thumbs.mu.Lock()
				if len(a.thumbs.queue) == 0 {
					a.thumbs.mu.Unlock()
					return
				}
				req := a.thumbs.queue[0]
				a.thumbs.queue = a.thumbs.queue[1:]
				a.thumbs.mu.Unlock()
				a.captureChannelThumb(req)
			}
		}()
	}
	wg.Wait()

	a.thumbs.mu.Lock()
	a.thumbs.running = false
	if a.thumbs.pending > 0 {
		a.thumbs.pending = 0
		a.saveThumbIndexLocked()
	}
	again := len(a.thumbs.queue) > 0 && !a.closed
	if again {
		a.thumbs.running = true
	}
	a.thumbs.mu.Unlock()
	if again {
		go a.runChannelThumbs()
	}
}

func ffmpegBinary() string {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name = "ffmpeg.exe"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), name)
		if st, err := os.Stat(cand); err == nil && st.Size() > 1<<20 {
			return cand
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return ""
}

// splitStreamURL separates the URL from the pipe-delimited header list some
// playlists carry (…|User-Agent=…|Referer=…).
func splitStreamURL(raw string) (string, map[string]string) {
	parts := strings.Split(raw, "|")
	headers := map[string]string{}
	for _, part := range parts[1:] {
		fields := strings.FieldsFunc(part, func(r rune) bool { return r == '&' || r == ';' })
		for _, kv := range fields {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			headers[k] = strings.TrimSpace(v)
		}
	}
	return strings.TrimSpace(parts[0]), headers
}

func (a *app) captureChannelThumb(req thumbRequest) {
	exe := ffmpegBinary()
	if exe == "" {
		return
	}
	a.thumbs.mu.Lock()
	dir := a.thumbsDirLocked()
	a.thumbs.mu.Unlock()
	if dir == "" {
		return
	}
	out := filepath.Join(dir, req.key+".png")
	if st, err := os.Stat(out); err == nil && st.Size() >= channelThumbMinBytes {
		a.clearThumbBlank(req.key)
		return
	}
	target, headers := splitStreamURL(req.url)

	ua := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36"
	var extra []string
	for k, v := range headers {
		if strings.EqualFold(k, "User-Agent") {
			ua = v
			continue
		}
		extra = append(extra, k+": "+v)
	}
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error",
		"-rw_timeout", "8000000", "-user_agent", ua}
	if len(extra) > 0 {
		args = append(args, "-headers", strings.Join(extra, "\r\n")+"\r\n")
	}

	usable := func(path string) bool {
		st, err := os.Stat(path)
		return err == nil && st.Size() >= channelThumbMinBytes
	}

	// A live stream lands on whatever happens to be on air: a black fade, a
	// colour slate, or the "advertising space for rent" card some feeds park on
	// between programmes. Two frames about a second apart separate the cases:
	// television never stands still, so an identical pair is a slate, not a
	// picture, and the station earns the waiting art instead of a poster cover.
	// Both frames come out of a single ffmpeg connection, because opening the
	// stream twice doubles the handshakes and gets the wall throttled.
	prefix := filepath.Join(dir, req.key+".shot")
	matches, _ := filepath.Glob(prefix + ".*.png")
	for _, m := range matches {
		os.Remove(m)
	}
	frameArgs := append(append([]string{}, args...), "-i", target, "-t", "4",
		"-vf", "fps=5/6,scale=480:-2", "-frames:v", "2", "-y", prefix+".%02d.png")
	ctx, cancel := context.WithTimeout(context.Background(), channelThumbTimeout)
	cmd := exec.CommandContext(ctx, exe, frameArgs...)
	hideWindow(cmd)
	_ = cmd.Run()
	cancel()
	matches, _ = filepath.Glob(prefix + ".*.png")
	sort.Strings(matches)
	shots := matches[:0]
	for _, m := range matches {
		if usable(m) {
			shots = append(shots, m)
			continue
		}
		os.Remove(m)
	}
	if len(shots) == 0 {
		// Dead feed, nothing usable: the station gets the waiting art.
		a.markThumbBlank(req.key)
		return
	}
	first := shots[0]
	second := ""
	if len(shots) > 1 {
		second = shots[1]
	}
	blankFirst := thumbLooksBlank(first)
	blankSecond := second != "" && thumbLooksBlank(second)
	if blankFirst && (second == "" || blankSecond) {
		for _, m := range shots {
			os.Remove(m)
		}
		a.markThumbBlank(req.key)
		return
	}
	if second != "" && !blankFirst && !blankSecond && thumbLooksStatic(first, second) {
		for _, m := range shots {
			os.Remove(m)
		}
		a.markThumbBlank(req.key)
		return
	}
	// Prefer the frame that carries a picture; keep the other as the fallback
	// when only one of the pair was caught mid-fade.
	keep, drop := first, second
	if blankFirst {
		keep, drop = second, first
	}
	if drop != "" {
		os.Remove(drop)
	}
	_ = os.Rename(keep, out)
	a.clearThumbBlank(req.key)
	a.thumbs.mu.Lock()
	a.ensureThumbIndexLocked()
	if !a.thumbs.done[req.key] {
		a.thumbs.done[req.key] = true
		a.thumbs.doneCount++
	}
	if req.name != "" && a.thumbs.names[req.name] != req.key {
		a.thumbs.names[req.name] = req.key
		a.thumbs.pending++
		if a.thumbs.pending >= 8 {
			a.thumbs.pending = 0
			a.saveThumbIndexLocked()
		}
	}
	a.thumbs.mu.Unlock()
	// Repaint so the new cover appears without waiting for the next frame.
	if a.windowReady && a.window != nil {
		a.window.Update(func() {})
		a.window.Invalidate()
	}
}

// liveThumbCover paints a channel's still frame as 16:9 cover art, falling back
// to the logo tile while the capture is still queued.
func (a *app) liveThumbCover(c *ui.Context, ch iptv.Channel, w, h float32, bg ui.Color) bool {
	bmp := a.channelThumbBitmap(ch)
	if bmp == nil {
		return false
	}
	ui.Box(c).Size(w, h).Radius(7).Clip().Background(bg).Children(func() {
		ui.Image(c, bmp).Fill().Fit(ui.Cover).PassThrough()
	})
	return true
}

// thumbLooksStatic reports whether two frames shot a second apart are the same
// picture. Broadcast television never holds still that long, so an identical
// pair is a slate: the "advertising space for rent" cards, a station logo
// bumper, or a frozen feed. Those are the covers worth swapping for the waiting
// art, because a poster on the wall says less than an honest placeholder.
func thumbLooksStatic(first, second string) bool {
	load := func(path string) image.Image {
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			return nil
		}
		return img
	}
	ia, ib := load(first), load(second)
	if ia == nil || ib == nil {
		return false
	}
	ba, bb := ia.Bounds(), ib.Bounds()
	if ba.Dx() != bb.Dx() || ba.Dy() != bb.Dy() || ba.Dx() == 0 || ba.Dy() == 0 {
		return false
	}
	var sum, moving, hits float64
	step := 3
	for y := 0; y < ba.Dy(); y += step {
		for x := 0; x < ba.Dx(); x += step {
			ar, ag, ab, _ := ia.At(ba.Min.X+x, ba.Min.Y+y).RGBA()
			br, bg, bl, _ := ib.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			la := (0.299*float64(ar) + 0.587*float64(ag) + 0.114*float64(ab)) / 257
			lb := (0.299*float64(br) + 0.587*float64(bg) + 0.114*float64(bl)) / 257
			d := math.Abs(la - lb)
			sum += d
			if d > 8 {
				moving++
			}
			hits++
		}
	}
	if hits == 0 {
		return false
	}
	// A slate is pixel-for-pixel the same card shown twice; real television,
	// even a locked-off studio shot, shifts far more than half a percent of its
	// samples. Comparing every sample (not block averages) is what keeps a
	// talking head from being mistaken for a poster.
	return sum/hits < 2 && moving/hits < 0.005
}

// thumbLooksBlank decides whether a captured frame is worth showing. Streams
// fall back to a black screen, a flat colour bar or an "advertising space for
// rent" slate surprisingly often, and a grey rectangle on the wall is worse
// than the station's own logo.
func thumbLooksBlank(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return true
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return true
	}
	var sum, sq, hits, edge float64
	bins := map[uint32]int{}
	step := 4
	for y := b.Min.Y; y < b.Max.Y; y += step {
		prev := -1.0
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			l := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 257
			sum += l
			sq += l * l
			hits++
			if prev >= 0 && math.Abs(l-prev) > 18 {
				edge++
			}
			prev = l
			bins[(uint32(r>>12)<<8)|(uint32(g>>12)<<4)|uint32(bl>>12)]++
		}
	}
	if hits == 0 {
		return true
	}
	mean := sum / hits
	std := math.Sqrt(math.Max(0, sq/hits-mean*mean))
	var b1, b2, b3 int
	for _, n := range bins {
		switch {
		case n > b1:
			b3, b2, b1 = b2, b1, n
		case n > b2:
			b3, b2 = b2, n
		case n > b3:
			b3 = n
		}
	}
	top3 := float64(b1+b2+b3) / hits
	edgeRatio := edge / hits

	switch {
	case mean < 26 && std < 24: // black screen or fade
		return true
	case top3 > 0.82 && edgeRatio < 0.14: // flat slate with a caption
		return true
	case std < 20 && edgeRatio < 0.06: // washed-out colour bar
		return true
	}
	return false
}
