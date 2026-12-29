// Package titlealias bridges original (English) film titles and the Chinese
// titles mainland sources use, so a site that only knows a film's English
// name joins the same title groups and source lists as the Chinese-named
// entries.
//
// Mappings are learned from Maoyan's public search suggestions, keyed by the
// searched title, and cached in a small JSON file. Every title asks at most
// once, so lookups stay gentle with the suggestion endpoint.
package titlealias

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/arixbit/qiuqiu-desktop/internal/catalog"
	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

const (
	positiveTTL  = 30 * 24 * time.Hour
	negativeTTL  = 2 * time.Hour
	fetchTimeout = 4 * time.Second
	minGap       = 350 * time.Millisecond
	maxSlotWait  = 1500 * time.Millisecond
	burst        = 12
	burstWindow  = time.Minute

	maoyanSearchURL = "https://m.maoyan.com/ajax/search?kw=%s&cityId=1&stype=-1"
	maoyanMobileUA  = "Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36"
)

// Pair is one title as a naming source lists it: the Chinese name, the
// original (English) name when it has one, and the release year.
type Pair struct {
	Zh   string `json:"zh"`
	En   string `json:"en,omitempty"`
	Year string `json:"year,omitempty"`
}

type record struct {
	Updated int64  `json:"updated"`
	Entries []Pair `json:"entries"`
}

type file struct {
	Queries map[string]record `json:"queries"`
}

type call struct {
	done chan struct{}
}

// Store holds the cached mappings. A nil Store is valid and does nothing.
type Store struct {
	mu       sync.Mutex
	path     string
	queries  map[string]record
	index    map[string][]Pair // aliasKey(English name) → pairs
	inflight map[string]*call
	sent     []time.Time
	last     time.Time
	client   *http.Client
}

// New returns a store that fetches on demand; call Load to bring back what
// earlier runs already learned.
func New() *Store {
	return &Store{
		queries: map[string]record{},
		index:   map[string][]Pair{},
		client:  httpx.NewClient(fetchTimeout),
	}
}

// Load reads the persisted mappings from path (missing file is fine).
func (s *Store) Load(path string) error {
	if s == nil {
		return nil
	}
	data, err := readFile[file](path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	s.queries = data.Queries
	if s.queries == nil {
		s.queries = map[string]record{}
	}
	s.rebuildIndexLocked()
	return nil
}

func readFile[T any](path string) (T, error) {
	var zero T
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return zero, nil
	}
	if err != nil {
		return zero, err
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return zero, fmt.Errorf("读取片名别名：%w", err)
	}
	return value, nil
}

// writeFile replaces path in one step, so a crash keeps the old file.
func writeFile(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".title-alias-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// aliasKey strips case, spaces and punctuation so "ZOOTOPIA 2", "Zootopia 2"
// and "Zootopia: 2" compare equal. It only makes sense for Latin titles.
func aliasKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func hasLatinLetters(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

func titleKey(name string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(name), "《》"))
}

// NeedsLocalize reports whether a page carries any title written without
// Chinese characters, i.e. a title another site's Chinese entries cannot merge
// with as-is.
func NeedsLocalize(videos []catalog.Video) bool {
	for i := range videos {
		name := strings.TrimSpace(videos[i].Name)
		if name != "" && !containsHan(name) && hasLatinLetters(name) {
			return true
		}
	}
	return false
}

func queryKey(query string) string {
	return titleKey(strings.Join(strings.Fields(strings.TrimSpace(query)), " "))
}

var seasonSuffixRe = regexp.MustCompile(`(?:\s*[（(]?(?:第[一二三四五六七八九十百零〇0-9]+季|Season\s*\d+)[）)]?)$`)

// normalizeZh tidies a Chinese name from the naming source: collapses spaces
// and drops the season suffix so a season entry joins its series
// ("绝命毒师  第五季" → "绝命毒师"), matching how the sites name shows.
func normalizeZh(name string) string {
	zh := strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
	for range 3 {
		next := strings.TrimSpace(seasonSuffixRe.ReplaceAllString(zh, ""))
		if next == "" || next == zh {
			break
		}
		zh = next
	}
	return zh
}

func aliasYear(rt string) string {
	rt = strings.TrimSpace(rt)
	if len(rt) < 4 {
		return ""
	}
	y, err := strconv.Atoi(rt[:4])
	if err != nil || y < 1890 || y > 2100 {
		return ""
	}
	return rt[:4]
}

func (s *Store) rebuildIndexLocked() {
	index := make(map[string][]Pair, len(s.queries)*4)
	seen := map[string]bool{}
	for _, rec := range s.queries {
		for _, pair := range rec.Entries {
			key := aliasKey(pair.En)
			if key == "" || pair.Zh == "" {
				continue
			}
			id := key + "\x00" + pair.Zh + "\x00" + pair.Year
			if seen[id] {
				continue
			}
			seen[id] = true
			index[key] = append(index[key], pair)
		}
	}
	s.index = index
}

// takeSlotLocked keeps lookups gentle: requests leave spaced apart and the
// burst per minute is bounded. It returns how long to wait before sending,
// and false when the budget is spent (a transient miss that caches nothing,
// so a later title asks again).
func (s *Store) takeSlotLocked() (time.Duration, bool) {
	now := time.Now()
	keep := s.sent[:0]
	for _, at := range s.sent {
		if now.Sub(at) < burstWindow {
			keep = append(keep, at)
		}
	}
	s.sent = keep
	if len(s.sent) >= burst {
		return 0, false
	}
	slot := now
	if next := s.last.Add(minGap); next.After(slot) {
		slot = next
	}
	wait := slot.Sub(now)
	if wait > maxSlotWait {
		return 0, false
	}
	s.sent = append(s.sent, slot)
	s.last = slot
	return wait, true
}

// Ensure learns the naming pairs for a searched title, once. Concurrent
// callers for the same query wait for the one lookup in flight.
func (s *Store) Ensure(ctx context.Context, query string) {
	if s == nil {
		return
	}
	q := strings.Join(strings.Fields(strings.TrimSpace(query)), " ")
	key := queryKey(q)
	if key == "" {
		return
	}
	s.mu.Lock()
	if rec, ok := s.queries[key]; ok {
		age := time.Since(time.Unix(rec.Updated, 0))
		ttl := positiveTTL
		if len(rec.Entries) == 0 {
			ttl = negativeTTL
		}
		if age >= 0 && age < ttl {
			s.mu.Unlock()
			return
		}
	}
	if c, busy := s.inflight[key]; busy {
		s.mu.Unlock()
		select {
		case <-c.done:
		case <-ctx.Done():
		}
		return
	}
	c := &call{done: make(chan struct{})}
	if s.inflight == nil {
		s.inflight = map[string]*call{}
	}
	s.inflight[key] = c
	allowed := false
	wait, reserved := s.takeSlotLocked()
	if reserved {
		s.mu.Unlock()
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
				allowed = true
			case <-ctx.Done():
			}
			timer.Stop()
		} else {
			allowed = true
		}
	} else {
		s.mu.Unlock()
	}

	var pairs []Pair
	ok := false
	if allowed {
		pairs, ok = s.fetchMaoyan(ctx, q)
	}

	s.mu.Lock()
	delete(s.inflight, key)
	if ok {
		if s.queries == nil {
			s.queries = map[string]record{}
		}
		s.queries[key] = record{Updated: time.Now().Unix(), Entries: pairs}
		s.rebuildIndexLocked()
	}
	close(c.done)
	path := s.path
	s.mu.Unlock()
	if ok && path != "" {
		s.persist(path)
	}
}

func (s *Store) persist(path string) {
	s.mu.Lock()
	snap := file{Queries: make(map[string]record, len(s.queries))}
	for k, v := range s.queries {
		snap.Queries[k] = v
	}
	s.mu.Unlock()
	if err := writeFile(path, snap); err != nil {
		log.Printf("title-alias save: %v", err)
	}
}

type maoyanResponse struct {
	Movies struct {
		List []struct {
			Name    string `json:"nm"`
			English string `json:"enm"`
			Release string `json:"rt"`
		} `json:"list"`
	} `json:"movies"`
}

func (s *Store) fetchMaoyan(ctx context.Context, query string) ([]Pair, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fmt.Sprintf(maoyanSearchURL, url.QueryEscape(query)), nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", maoyanMobileUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://m.maoyan.com/")
	client := s.client
	if client == nil {
		client = httpx.NewClient(fetchTimeout)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer httpx.DrainAndClose(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, exceeded, err := httpx.ReadLimit(resp.Body, resp.ContentLength, 2<<20)
	if err != nil || exceeded {
		return nil, false
	}
	var payload maoyanResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false
	}
	pairs := make([]Pair, 0, len(payload.Movies.List))
	seen := map[string]bool{}
	for _, item := range payload.Movies.List {
		zh := normalizeZh(item.Name)
		if zh == "" || !containsHan(zh) {
			continue
		}
		en := strings.TrimSpace(item.English)
		if containsHan(en) {
			// Already localized (a Chinese original title): not an English alias.
			en = ""
		}
		pair := Pair{Zh: zh, En: en, Year: aliasYear(item.Release)}
		id := pair.En + "\x00" + pair.Zh + "\x00" + pair.Year
		if seen[id] {
			continue
		}
		seen[id] = true
		pairs = append(pairs, pair)
	}
	return pairs, true
}

// Rename rewrites a page's English-only titles to the Chinese names other
// sites know them by. query is the scan's query when there is one; a title
// that is itself the query keeps its name, so its own page still matches it.
func (s *Store) Rename(videos []catalog.Video, query string) {
	if s == nil || len(videos) == 0 {
		return
	}
	q := strings.Join(strings.Fields(strings.TrimSpace(query)), " ")
	qKey := titleKey(q)
	qLatin := q != "" && !containsHan(q)
	qAlias := aliasKey(q)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range videos {
		name := strings.TrimSpace(videos[i].Name)
		if name == "" || containsHan(name) {
			continue
		}
		if qLatin && qAlias != "" && aliasKey(name) == qAlias {
			continue
		}
		if zh := s.matchLocked(name, videos[i].Year, qKey, q); zh != "" {
			videos[i].Name = zh
		}
	}
}

func (s *Store) matchLocked(name, year, qKey, q string) string {
	key := aliasKey(name)
	if key == "" {
		return ""
	}
	if cands := s.index[key]; len(cands) > 0 {
		if zh := pick(cands, year); zh != "" {
			return zh
		}
	}
	// The searched title's own entry: sites often title a show with only part
	// of its English name (e.g. "Harry Potter"), so the release year ties the
	// result to the Chinese title being searched.
	if qKey != "" && containsHan(q) {
		if zh, ok := s.exactForQueryLocked(qKey, year); ok {
			return zh
		}
	}
	return ""
}

func (s *Store) exactForQueryLocked(qKey, year string) (string, bool) {
	year = strings.TrimSpace(year)
	if year == "" {
		return "", false
	}
	rec, ok := s.queries[qKey]
	if !ok {
		return "", false
	}
	for _, pair := range rec.Entries {
		if titleKey(pair.Zh) == qKey && pair.Year == year {
			return pair.Zh, true
		}
	}
	return "", false
}

// pick chooses the Chinese name for a title from the pairs known for its
// English name: the same release year wins, then a single unambiguous name,
// then the nearest year.
func pick(cands []Pair, year string) string {
	if len(cands) == 0 {
		return ""
	}
	year = strings.TrimSpace(year)
	if year != "" {
		for _, c := range cands {
			if c.Year == year {
				return c.Zh
			}
		}
	}
	first := cands[0].Zh
	allSame := first != ""
	for _, c := range cands {
		if c.Zh != first {
			allSame = false
			break
		}
	}
	if allSame {
		return first
	}
	if year == "" {
		return ""
	}
	yv, err := strconv.Atoi(year)
	if err != nil {
		return ""
	}
	best := ""
	bestDiff := 1 << 30
	for _, c := range cands {
		cv, err := strconv.Atoi(c.Year)
		if err != nil {
			continue
		}
		diff := cv - yv
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			best = c.Zh
		}
	}
	return best
}