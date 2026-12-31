package main

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
)

// Radio "now playing": the only honest source of a current programme name is
// the stream itself. Some feeds carry an ICY StreamTitle, most Chinese relay
// feeds do not, so the card simply falls back to its group and line count.

type radioNowEntry struct {
	title string
	at    time.Time
}

var radioNowState = struct {
	mu    sync.Mutex
	items map[string]radioNowEntry
	busy  map[string]bool
}{items: map[string]radioNowEntry{}, busy: map[string]bool{}}

// radioNowSem keeps the metadata probes from starving the thumbnail workers.
var radioNowSem = make(chan struct{}, 2)

// radioNowTitle returns the cached programme line and refreshes it in the
// background when it is missing or older than 90 seconds.
func (a *app) radioNowTitle(ch iptv.Channel) string {
	raw := channelStreamURL(ch)
	if raw == "" {
		return ""
	}
	key := thumbDigest(raw)
	radioNowState.mu.Lock()
	entry, cached := radioNowState.items[key]
	if cached && time.Since(entry.at) < 90*time.Second {
		radioNowState.mu.Unlock()
		return entry.title
	}
	if radioNowState.busy[key] {
		radioNowState.mu.Unlock()
		return entry.title
	}
	radioNowState.busy[key] = true
	radioNowState.mu.Unlock()

	go func() {
		radioNowSem <- struct{}{}
		title := fetchICYTitle(raw)
		<-radioNowSem

		radioNowState.mu.Lock()
		delete(radioNowState.busy, key)
		radioNowState.items[key] = radioNowEntry{title: title, at: time.Now()}
		radioNowState.mu.Unlock()

		if title != "" && a.windowReady && a.window != nil {
			a.window.Update(func() {})
			a.window.Invalidate()
		}
	}()
	return entry.title
}

// fetchICYTitle reads the first ICY metadata block ffmpeg reports for a stream.
func fetchICYTitle(raw string) string {
	exe := ffmpegBinary()
	if exe == "" {
		return ""
	}
	target, headers := splitStreamURL(raw)
	ua := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36"
	var extra []string
	for k, v := range headers {
		if strings.EqualFold(k, "User-Agent") {
			ua = v
			continue
		}
		extra = append(extra, k+": "+v)
	}
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-icy", "1",
		"-rw_timeout", "6000000", "-user_agent", ua}
	if len(extra) > 0 {
		args = append(args, "-headers", strings.Join(extra, "\r\n")+"\r\n")
	}
	args = append(args, "-i", target, "-t", "5", "-f", "ffmetadata", "-")

	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "StreamTitle=") {
			continue
		}
		title := strings.TrimSpace(strings.TrimPrefix(line, "StreamTitle="))
		title = strings.ReplaceAll(title, `\=`, "=")
		return tidyNowTitle(title)
	}
	return ""
}

// tidyNowTitle drops titles that relays send in a legacy code page (they show
// up as mojibake) and trailing station adverts.
func tidyNowTitle(title string) string {
	if !utf8.ValidString(title) {
		return ""
	}
	var b strings.Builder
	for _, r := range title {
		if r < 32 || r == 0x7f {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	title = strings.Join(strings.Fields(b.String()), " ")
	if title == "" {
		return ""
	}
	lower := strings.ToLower(title)
	for _, drop := range []string{"advert", "广告", "www.", "http://", "https://"} {
		if strings.Contains(lower, drop) {
			return ""
		}
	}
	if r := []rune(title); len(r) > 64 {
		title = string(r[:64])
	}
	return title
}

// radioFrequency pulls an FM dial position out of a station name ("上海经典音乐
// 广播 FM94.7" → "FM 94.7"). Anything outside the 76–108 MHz band is a date or
// a model number, not a frequency, so it is ignored.
func radioFrequency(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			continue
		}
		j := i
		for j < len(name) && name[j] >= '0' && name[j] <= '9' {
			j++
		}
		if j >= len(name) || name[j] != '.' {
			i = j
			continue
		}
		k := j + 1
		for k < len(name) && name[k] >= '0' && name[k] <= '9' {
			k++
		}
		digits := j - i
		whole := 0
		for _, c := range name[i:j] {
			whole = whole*10 + int(c-'0')
		}
		if digits >= 2 && digits <= 3 && k > j+1 && whole >= 76 && whole <= 108 {
			return "FM " + name[i:k]
		}
		i = j
	}
	return ""
}

// radioTitle trims the dial position and the CNR catalogue prefix off a radio
// name so the card title shows the whole station ("中国之声") while the FM
// badge and the CNR-1 tile still carry the frequency and the number.
func radioTitle(name string) string {
	out := strings.Join(strings.Fields(name), " ")
	for pass := 0; pass < 3; pass++ {
		removed := false
		low := strings.ToLower(out)
		for i := 0; i+1 < len(low); i++ {
			am := false
			if low[i] == 'f' && low[i+1] == 'm' {
			} else if low[i] == 'a' && low[i+1] == 'm' {
				am = true
			} else {
				continue
			}
			if i > 0 && isASCIILetter(out[i-1]) {
				continue
			}
			j := i + 2
			for j < len(out) && (out[j] == ' ' || out[j] == '\t') {
				j++
			}
			k := j
			for k < len(out) && out[k] >= '0' && out[k] <= '9' {
				k++
			}
			if k == j {
				continue
			}
			whole := atoiDigits(out[j:k])
			if am {
				if whole < 500 || whole > 1700 {
					continue
				}
			} else {
				if k >= len(out) || out[k] != '.' {
					continue
				}
				m := k + 1
				for m < len(out) && out[m] >= '0' && out[m] <= '9' {
					m++
				}
				if m == k+1 || whole < 76 || whole > 108 {
					continue
				}
				k = m
			}
			left := strings.TrimRight(out[:i], " \t·•-—–/|_，,、:：")
			right := strings.TrimLeft(out[k:], " \t·•-—–/|_，,、:：")
			switch {
			case left == "":
				out = right
			case right == "":
				out = left
			default:
				out = left + " " + right
			}
			removed = true
			break
		}
		if !removed {
			break
		}
	}
	// CNR catalogue prefix: "CNR-1 中国之声" → "中国之声".
	if len(out) >= 3 && strings.EqualFold(out[:3], "CNR") {
		i := 3
		for i < len(out) && (out[i] == '-' || out[i] == '_' || out[i] == ' ' || out[i] == '#') {
			i++
		}
		j := i
		for j < len(out) && out[j] >= '0' && out[j] <= '9' {
			j++
		}
		if j > i {
			if rest := strings.TrimLeft(out[j:], " \t·•-—–/|_，,、:："); rest != "" {
				out = rest
			}
		}
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		return strings.TrimSpace(name)
	}
	return out
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func atoiDigits(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// cnrNumber identifies the 央广 (CNR) family so those stations can open the
// radio page in their official order, 中国之声 first.
func cnrNumber(name string) (int, bool) {
	up := strings.ToUpper(name)
	if i := strings.Index(up, "CNR"); i >= 0 {
		rest := strings.TrimLeft(up[i+3:], "-_ ")
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		if j > 0 {
			if n, err := strconv.Atoi(rest[:j]); err == nil && n > 0 && n < 30 {
				return n, true
			}
		}
	}
	brands := []struct {
		match string
		no    int
	}{
		{"中国之声", 1},
		{"經濟之聲", 2},
		{"经济之声", 2},
		{"音乐之声", 3},
		{"音樂之聲", 3},
		{"经典音乐广播", 4},
		{"經典音樂廣播", 4},
		{"中国交通广播", 15},
		{"中国乡村之声", 16},
	}
	// Only the station's own name counts: "广东音乐之声" is a local station that
	// happens to share CNR-3's brand, not cnr3 itself.
	clean := strings.NewReplacer(" ", "", "　", "").Replace(radioTitle(name))
	for _, b := range brands {
		if clean == b.match ||
			strings.HasSuffix(clean, "台"+b.match) ||
			strings.HasSuffix(clean, "電台"+b.match) {
			return b.no, true
		}
	}
	return 0, false
}

// radioDedupeName collapses the several feeds one station publishes (mp3, HLS,
// no suffix) onto a single card. Frequency tags and bracketed codecs are noise.
func radioDedupeName(name string) string {
	// The 央广 family is one station per number no matter how the feed spells it
	// ("CNR-1 中国之声" / "中国之声" / "中央人民广播电台中国之声").
	if n, ok := cnrNumber(name); ok {
		return "cnr" + strconv.Itoa(n)
	}
	s := strings.NewReplacer(" ", "", "　", "").Replace(name)
	for {
		start := strings.IndexAny(s, "(（")
		if start < 0 {
			break
		}
		rest := s[start:]
		endIdx, endLen := -1, 1
		if i := strings.Index(rest, ")"); i >= 0 {
			endIdx = i
		}
		// Full-width brackets are three bytes, so the cut has to respect runes.
		if i := strings.Index(rest, "）"); i >= 0 && (endIdx < 0 || i < endIdx) {
			endIdx, endLen = i, len("）")
		}
		if endIdx < 0 {
			break
		}
		s = s[:start] + rest[endIdx+endLen:]
	}
	cjk := false
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			cjk = true
			break
		}
	}
	if cjk {
		var b strings.Builder
		for i := 0; i < len(s); {
			if (s[i] == 'F' || s[i] == 'f') && i+1 < len(s) && (s[i+1] == 'M' || s[i+1] == 'm') {
				k := i + 2
				for k < len(s) && (s[k] >= '0' && s[k] <= '9' || s[k] == '.') {
					k++
				}
				if k > i+2 {
					i = k
					continue
				}
			}
			b.WriteByte(s[i])
			i++
		}
		s = b.String()
	}
	return strings.ToLower(s)
}

// radioMark is the short mark painted on a radio tile: the dial position when
// the name carries one, otherwise the station's call sign or its first words.
func radioMark(name string) string {
	if n, ok := cnrNumber(name); ok {
		return "CNR-" + strconv.Itoa(n)
	}
	if f := radioFrequency(name); f != "" {
		return strings.TrimPrefix(f, "FM ")
	}
	for _, token := range strings.Fields(name) {
		if len(token) < 2 || len(token) > 8 {
			continue
		}
		ascii := true
		for i := 0; i < len(token); i++ {
			c := token[i]
			if c >= 128 {
				ascii = false
				break
			}
		}
		if ascii {
			return token
		}
	}
	if r := []rune(name); len(r) > 2 {
		return string(r[:2])
	}
	return name
}

// radioGroupRank sorts groups 01 国内 → 02 港台 → 03 国际 → 04 音乐.
func radioGroupRank(group string) int {
	g := strings.TrimSpace(group)
	i := 0
	for i < len(g) && g[i] >= '0' && g[i] <= '9' {
		i++
	}
	if i == 0 {
		return 4
	}
	switch strings.TrimLeft(g[:i], "0") {
	case "1":
		return 0
	case "2":
		return 1
	case "3":
		return 2
	case "4":
		return 3
	}
	return 4
}

// radioGroupLabel turns "01 电台·国内" into "国内" for card meta lines.
func radioGroupLabel(group string) string {
	group = strings.TrimSpace(group)
	for len(group) > 0 && group[0] >= '0' && group[0] <= '9' {
		group = group[1:]
	}
	group = strings.TrimSpace(group)
	group = strings.TrimPrefix(group, "电台·")
	return strings.TrimSpace(group)
}
