package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Station marks: the playlists ship no tvg-logo, so a channel would otherwise
// only ever have a still frame or a typed monogram. A public logo library is
// queried once per station and cached next to the thumbnails, which is what
// turns the radio page from coloured tiles into recognisable stations.

const (
	logoWorkers   = 6
	logoMinBytes  = 600
	logoCacheCap  = 180
	logoIndexFile = "index.json"
	logoDirName   = "logos"
)

// logoBases are tried in order for every candidate spelling. jsDelivr resolves
// cleanly on networks where the plain epg host is DNS-poisoned, and both serve
// the same community-maintained station-mark set.
var logoBases = []string{
	"https://epg.112114.xyz/logo/",
	"https://cdn.jsdelivr.net/gh/fanmingming/live@main/tv/",
	"https://live.fanmingming.com/tv/",
}

type logoStore struct {
	once    sync.Once
	mu      sync.Mutex
	dir     string
	index   map[string]string
	seen    map[string]bool
	queue   []string
	running bool
	pending int

	bmu   sync.Mutex
	bmp   map[string]*ui.Bitmap
	order []string
}

var logoState = logoStore{}

var logoHTTP = proxiedClient(9 * time.Second)

func (s *logoStore) load() {
	root, err := mygo.App.Path(mygo.PathUserData)
	if err == nil {
		dir := filepath.Join(root, logoDirName)
		if os.MkdirAll(dir, 0o755) == nil {
			s.dir = dir
		}
	}
	s.index = map[string]string{}
	s.seen = map[string]bool{}
	if s.dir == "" {
		return
	}
	if raw, err := os.ReadFile(filepath.Join(s.dir, logoIndexFile)); err == nil {
		_ = json.Unmarshal(raw, &s.index)
	}
}

func (s *logoStore) saveLocked() {
	if s.dir == "" {
		return
	}
	if raw, err := json.Marshal(s.index); err == nil {
		_ = os.WriteFile(filepath.Join(s.dir, logoIndexFile), raw, 0o644)
	}
}

// logoCandidates lists the spellings a station may be filed under, most exact
// first. "CCTV-1 综合" reaches "CCTV1", "CNR-1 中国之声" reaches "中国之声".
func logoCandidates(name string) []string {
	out := make([]string, 0, 6)
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || len([]rune(v)) > 24 {
			return
		}
		for _, existing := range out {
			if existing == v {
				return
			}
		}
		out = append(out, v)
	}
	add(name)
	trimmed := name
	for {
		start := strings.IndexAny(trimmed, "(（")
		if start < 0 {
			break
		}
		rest := trimmed[start:]
		endIdx, endLen := -1, 1
		if i := strings.Index(rest, ")"); i >= 0 {
			endIdx = i
		}
		if i := strings.Index(rest, "）"); i >= 0 && (endIdx < 0 || i < endIdx) {
			endIdx, endLen = i, len("）")
		}
		if endIdx < 0 {
			break
		}
		trimmed = trimmed[:start] + rest[endIdx+endLen:]
	}
	add(trimmed)
	if n, ok := cctvNumber(name); ok {
		add("CCTV" + strconv.Itoa(n))
		add("CCTV-" + strconv.Itoa(n))
	}
	if n, ok := cnrNumber(name); ok {
		add("CNR" + strconv.Itoa(n))
		add("CNR-" + strconv.Itoa(n))
	}
	for _, suffix := range []string{"HD", "4K", "高清", "超清", "标清", "蓝光"} {
		trimmed = strings.TrimSuffix(strings.TrimSpace(trimmed), suffix)
	}
	add(trimmed)
	if fields := strings.Fields(trimmed); len(fields) > 1 {
		add(fields[0])
		add(fields[len(fields)-1])
	}
	return out
}

func downloadStationLogo(name string) []byte {
	cands := logoCandidates(name)
	for _, base := range logoBases {
		for _, cand := range cands {
			target := base + url.PathEscape(cand) + ".png"
			resp, err := logoHTTP.Get(target)
			if err != nil {
				continue
			}
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
			resp.Body.Close()
			if readErr != nil || resp.StatusCode != http.StatusOK || len(body) < logoMinBytes {
				continue
			}
			if !bytes.HasPrefix(body, []byte{0x89, 'P', 'N', 'G'}) {
				continue
			}
			return body
		}
	}
	return nil
}

// queueChannelLogos lines up logo lookups for the channels that have none yet.
func (a *app) queueChannelLogos(channels []iptv.Channel, limit int) {
	s := &logoState
	s.once.Do(s.load)
	s.mu.Lock()
	if s.dir == "" {
		s.mu.Unlock()
		return
	}
	added := 0
	for _, ch := range channels {
		if limit > 0 && added >= limit {
			break
		}
		name := strings.TrimSpace(ch.Name)
		if name == "" || s.seen[name] {
			continue
		}
		if _, ok := s.index[name]; ok {
			continue
		}
		s.seen[name] = true
		s.queue = append(s.queue, name)
		added++
	}
	start := !s.running && len(s.queue) > 0
	if start {
		s.running = true
	}
	s.mu.Unlock()
	if start {
		go a.runLogoWorkers()
	}
}

func (a *app) runLogoWorkers() {
	s := &logoState
	var wg sync.WaitGroup
	for i := 0; i < logoWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			streak := 0
			for {
				if a.closed {
					return
				}
				s.mu.Lock()
				if len(s.queue) == 0 {
					s.mu.Unlock()
					return
				}
				name := s.queue[0]
				s.queue = s.queue[1:]
				dir := s.dir
				s.mu.Unlock()

				body := downloadStationLogo(name)
				if body == nil {
					// A miss is normal (many overseas entries have no mark), but a
					// long unbroken run usually means the host stopped answering:
					// back off instead of hammering it, and stop this worker if it
					// stays that way so we never spin on a dead network.
					streak++
					if streak%25 == 0 {
						time.Sleep(2 * time.Second)
					}
					if streak >= 80 {
						return
					}
					continue
				}
				streak = 0

				file := thumbDigest("logo|" + name) + ".png"
				if err := os.WriteFile(filepath.Join(dir, file), body, 0o644); err != nil {
					continue
				}
				s.mu.Lock()
				s.index[name] = file
				s.pending++
				if s.pending >= 12 {
					s.pending = 0
					s.saveLocked()
				}
				s.mu.Unlock()
			}
		}()
	}
	wg.Wait()
	s.mu.Lock()
	// A second batch (radio) is often queued while the first is still running,
	// so keep the pool alive whenever work was added in the meantime.
	restart := len(s.queue) > 0 && !a.closed
	if !restart {
		s.running = false
	}
	s.saveLocked()
	s.mu.Unlock()
	if a.windowReady && a.window != nil {
		a.window.Update(func() {})
		a.window.Invalidate()
	}
	if restart {
		go a.runLogoWorkers()
	}
}

// channelLogoBitmap returns the cached station mark for a channel name.
func (a *app) channelLogoBitmap(name string) *ui.Bitmap {
	s := &logoState
	s.once.Do(s.load)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	s.bmu.Lock()
	if bmp, ok := s.bmp[name]; ok {
		s.bmu.Unlock()
		return bmp
	}
	s.bmu.Unlock()

	s.mu.Lock()
	file, ok := s.index[name]
	dir := s.dir
	s.mu.Unlock()
	if !ok || dir == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil
	}
	bmp := ui.NewBitmap(img)

	s.bmu.Lock()
	if s.bmp == nil {
		s.bmp = map[string]*ui.Bitmap{}
	}
	s.bmp[name] = bmp
	s.order = append(s.order, name)
	if len(s.order) > logoCacheCap {
		drop := s.order[:len(s.order)/2]
		for _, key := range drop {
			delete(s.bmp, key)
		}
		s.order = append([]string(nil), s.order[len(drop):]...)
	}
	s.bmu.Unlock()
	return bmp
}
