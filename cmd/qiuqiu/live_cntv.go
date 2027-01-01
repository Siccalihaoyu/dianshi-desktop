package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/iptv"
)

// cntvReplayCache keeps the CCTV web schedule and the replay addresses it has
// already resolved. Guides are per channel-day; a resolved replay address never
// changes for a given programme, so it is cached for the rest of the session.

type cntvReplayCache struct {
	mu        sync.RWMutex
	guides    map[string][]iptv.CNTVProgram
	inFlight  map[string]bool
	errs      map[string]string
	replays   map[string]string
	probes    map[string]bool
	probeBusy map[string]bool
	indexes   map[string]map[int64]string
	indexBusy map[string]bool
	indexErrs map[string]string
	ver       uint64
}

var cntvCache = &cntvReplayCache{
	guides:    map[string][]iptv.CNTVProgram{},
	inFlight:  map[string]bool{},
	errs:      map[string]string{},
	replays:   map[string]string{},
	probes:    map[string]bool{},
	probeBusy: map[string]bool{},
	indexes:   map[string]map[int64]string{},
	indexBusy: map[string]bool{},
	indexErrs: map[string]string{},
}

func cntvGuideKey(code string, day time.Time) string {
	return code + "|" + day.Local().Format("20060102")
}

func cntvDataKey(code string, day time.Time) string {
	return code + "|data|" + day.Local().Format("20060102")
}

func cntvReplayKey(code string, start time.Time) string {
	return code + "|" + start.UTC().Format("20060102150405")
}

func (c *cntvReplayCache) guide(key string) ([]iptv.CNTVProgram, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	progs, ok := c.guides[key]
	return progs, ok
}

func (c *cntvReplayCache) setGuide(key string, progs []iptv.CNTVProgram) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.guides[key] = progs
	delete(c.inFlight, key)
}

func (c *cntvReplayCache) startLoading(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inFlight[key] {
		return false
	}
	c.inFlight[key] = true
	delete(c.errs, key)
	return true
}

func (c *cntvReplayCache) fail(key string, msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inFlight, key)
	c.errs[key] = msg
}

func (c *cntvReplayCache) isInFlight(key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.inFlight[key]
}

func (c *cntvReplayCache) err(key string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.errs[key]
}

func (c *cntvReplayCache) replay(code string, start time.Time) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	u, ok := c.replays[cntvReplayKey(code, start)]
	return u, ok
}

func (c *cntvReplayCache) setReplay(code string, start time.Time, u string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.replays[cntvReplayKey(code, start)] = u
}

// probe reports whether this channel-day was confirmed to have at least one
// replayable programme, and ok=false while that is still unknown.
func (c *cntvReplayCache) probe(key string) (bool, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	hit, ok := c.probes[key]
	return hit, ok
}

func (c *cntvReplayCache) startProbe(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, known := c.probes[key]; known {
		return false
	}
	if c.probeBusy[key] {
		return false
	}
	c.probeBusy[key] = true
	return true
}

func (c *cntvReplayCache) setProbe(key string, hit bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.probeBusy, key)
	c.probes[key] = hit
	c.ver++
}

func (c *cntvReplayCache) dropProbe(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.probeBusy, key)
}

func (c *cntvReplayCache) index(key string) (map[int64]string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m, ok := c.indexes[key]
	return m, ok
}

func (c *cntvReplayCache) startIndex(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, known := c.indexes[key]; known {
		return false
	}
	if c.indexBusy[key] {
		return false
	}
	c.indexBusy[key] = true
	delete(c.indexErrs, key)
	return true
}

func (c *cntvReplayCache) setIndex(key string, m map[int64]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.indexBusy, key)
	c.indexes[key] = m
	c.ver++
}

func (c *cntvReplayCache) failIndex(key string, msg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.indexBusy, key)
	c.indexErrs[key] = msg
}

func (c *cntvReplayCache) indexErr(key string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.indexErrs[key]
}

func (c *cntvReplayCache) indexLoading(key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.indexBusy[key]
}

func (c *cntvReplayCache) version() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ver
}

// cntvCodeOf reports the CCTV web schedule code for a channel, if it has one.
func cntvCodeOf(ch iptv.Channel) (string, bool) {
	return iptv.CNTVChannelCode(ch.Name)
}

// ensureCNTVGuide loads one day of the CCTV schedule for a channel that the
// playlist's own EPG cannot describe, so its programme list and replay still
// work.
func (a *app) ensureCNTVGuide(ch iptv.Channel, day time.Time) {
	if a.live.cntvOff {
		return
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return
	}
	key := cntvGuideKey(code, day)
	if _, ok := cntvCache.guide(key); ok {
		return
	}
	if !cntvCache.startLoading(key) {
		return
	}
	client := a.live.epgClient
	a.run(jobCNTVReplay, "", func(ctx context.Context) (jobResult, error) {
		progs, err := iptv.FetchCNTVGuide(ctx, client, code, day)
		if err != nil {
			return jobResult{}, err
		}
		return jobResult{apply: func() { cntvCache.setGuide(key, progs) }}, nil
	}, func(err error) { cntvCache.fail(key, err.Error()) })
}

// cntvPrograms returns one day of CCTV schedule programs for a channel.
func (a *app) cntvPrograms(ch iptv.Channel, day time.Time) []iptv.Program {
	if a.live.cntvOff {
		return nil
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return nil
	}
	key := cntvGuideKey(code, day)
	guide, ok := cntvCache.guide(key)
	if !ok {
		return nil
	}
	out := make([]iptv.Program, 0, len(guide))
	for _, item := range guide {
		out = append(out, item.Program)
	}
	return out
}

// cntvGuideStatus reports why a CCTV channel's schedule is not on screen yet.
func (a *app) cntvGuideStatus(ch iptv.Channel, day time.Time) (loading bool, reason string) {
	code, ok := cntvCodeOf(ch)
	if !ok {
		return false, ""
	}
	key := cntvGuideKey(code, day)
	if progs, has := cntvCache.guide(key); has {
		if len(progs) == 0 {
			return false, "央视网暂无该频道今日节目单"
		}
		return false, ""
	}
	if cntvCache.isInFlight(key) {
		return true, ""
	}
	if msg := cntvCache.err(key); msg != "" {
		return false, "节目单加载失败：" + msg
	}
	return false, ""
}

// playCNTVReplay resolves and plays the CCTV on-demand copy of a past program.
func (a *app) playCNTVReplay(channelIndex, streamIndex int, prog iptv.Program) bool {
	if a.live.cntvOff {
		return false
	}
	if channelIndex < 0 || channelIndex >= len(a.live.channels) {
		return false
	}
	ch := a.live.channels[channelIndex]
	code, ok := cntvCodeOf(ch)
	if !ok {
		a.setNotice("该频道暂不支持回看")
		return false
	}
	if streamIndex < 0 || streamIndex >= len(ch.Streams) {
		streamIndex = 0
	}
	if u, hit := cntvCache.replay(code, prog.Start); hit {
		return a.startCatchupPlayback(channelIndex, streamIndex, prog, u, nil)
	}
	day := prog.Start
	client := a.live.epgClient
	a.setNotice("正在准备回看：" + prog.Title)
	a.run(jobCNTVReplay, "", func(ctx context.Context) (jobResult, error) {
		u, _, err := iptv.ResolveCNTVReplay(ctx, client, code, day, prog.Start)
		if err != nil {
			return jobResult{}, err
		}
		return jobResult{apply: func() {
			cntvCache.setReplay(code, prog.Start, u)
			a.startCatchupPlayback(channelIndex, streamIndex, prog, u, nil)
		}}, nil
	}, func(err error) {
		msg := err.Error()
		if strings.Contains(msg, "暂无") {
			msg = "央视网暂无该节目的回看视频"
		}
		a.setNotice("回看暂不可用：" + msg)
	})
	return true
}

// cntvWork limits how many CCTV availability checks run at once, so the wall
// never competes with playback or the thumbnails.
var cntvWork = make(chan struct{}, 3)

// replayWindowDays is the replay window to advertise for a channel: whatever
// the playlist declares, or the CCTV week once a replay has actually been
// confirmed. Zero means stay silent, which is what makes the card honest.
func replayWindowDays(ch iptv.Channel, day time.Time) int {
	if days := iptv.ReplayDays(ch); days > 0 {
		return days
	}
	if cntvReplayVerified(ch, day) {
		return iptv.CNTVReplayDays
	}
	return 0
}

// cntvReplayVerified reports whether this channel is known to have at least one
// replayable programme on the given day. Unknown counts as no, so nothing is
// marked before it has been checked.
func cntvReplayVerified(ch iptv.Channel, day time.Time) bool {
	code, ok := cntvCodeOf(ch)
	if !ok {
		return false
	}
	hit, known := cntvCache.probe(cntvDataKey(code, day))
	return known && hit
}

// ensureCNTVProbe checks once per channel-day whether replay exists at all, so a
// card is only ever marked after the platform was actually asked.
func (a *app) ensureCNTVProbe(ch iptv.Channel, day time.Time) {
	if a.live.cntvOff {
		return
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return
	}
	key := cntvDataKey(code, day)
	if _, known := cntvCache.probe(key); known {
		return
	}
	if !cntvCache.startProbe(key) {
		return
	}
	client := a.live.epgClient
	go func() {
		cntvWork <- struct{}{}
		defer func() { <-cntvWork }()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		_, hit, err := iptv.CNTVReplayProbe(ctx, client, code, day)
		if err != nil {
			cntvCache.dropProbe(key)
			return
		}
		cntvCache.setProbe(key, hit)
		if a.closed {
			return
		}
		a.repaintThumbs()
	}()
}

// ensureCNTVIndex resolves which programmes of a channel-day really exist on
// demand, so the schedule only offers the replays that will actually open.
func (a *app) ensureCNTVIndex(ch iptv.Channel, day time.Time) {
	if a.live.cntvOff {
		return
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return
	}
	key := cntvDataKey(code, day)
	if _, known := cntvCache.index(key); known {
		return
	}
	if !cntvCache.startIndex(key) {
		return
	}
	client := a.live.epgClient
	go func() {
		cntvWork <- struct{}{}
		defer func() { <-cntvWork }()
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		m, err := iptv.CNTVReplayIndex(ctx, client, code, day)
		if err != nil {
			cntvCache.failIndex(key, err.Error())
			if a.closed {
				return
			}
			a.repaintThumbs()
			return
		}
		cntvCache.setIndex(key, m)
		cntvCache.setProbe(key, len(m) > 0)
		if a.closed {
			return
		}
		a.repaintThumbs()
	}()
}

// cntvReplayURLFor returns the confirmed on-demand address for one slot.
func (a *app) cntvReplayURLFor(ch iptv.Channel, day time.Time, start time.Time) (string, bool) {
	if a.live.cntvOff {
		return "", false
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return "", false
	}
	m, known := cntvCache.index(cntvDataKey(code, day))
	if !known {
		return "", false
	}
	u, hit := m[start.Unix()]
	return u, hit
}

// cntvIndexPending reports whether a channel-day's replays are still being
// checked, so the schedule can say so instead of silently hiding the buttons.
func (a *app) cntvIndexPending(ch iptv.Channel, day time.Time) bool {
	if a.live.cntvOff {
		return false
	}
	code, ok := cntvCodeOf(ch)
	if !ok {
		return false
	}
	key := cntvDataKey(code, day)
	if _, known := cntvCache.index(key); known {
		return false
	}
	return cntvCache.indexLoading(key)
}

// prewarmCNTVReplay asks every channel on the wall whether it replays, once the
// wall first appears, so the badges and the 「可回看」 group never claim more
// than the platform can deliver.
func (a *app) prewarmCNTVReplay() {
	if a.live.cntvOff || a.cntvPrepared || len(a.live.channels) == 0 {
		return
	}
	a.cntvPrepared = true
	day := a.liveNow()
	for _, ch := range a.live.channels {
		if _, ok := cntvCodeOf(ch); ok {
			a.ensureCNTVIndex(ch, day)
		}
	}
}

// programReplay decides whether one slot can be replayed right now and, when it
// already resolved, returns the address to open without another round trip.
func (a *app) programReplay(ch iptv.Channel, day time.Time, prog iptv.Program, now time.Time) (string, bool) {
	if !prog.EndedAt(now) {
		return "", false
	}
	if iptv.SupportsCatchup(ch) {
		u, ok := iptv.CatchupURL(ch, a.live.playingStream, prog, now)
		return u, ok
	}
	return a.cntvReplayURLFor(ch, day, prog.Start)
}

// panelReplayDays is how many days the programme list can browse: the declared
// catchup window, or the CCTV week for a channel that plays from the web
// schedule.
func (a *app) panelReplayDays(ch iptv.Channel) int {
	if days := iptv.ReplayDays(ch); days > 0 {
		return days
	}
	if _, ok := cntvCodeOf(ch); ok && !a.live.cntvOff {
		return iptv.CNTVReplayDays
	}
	return 0
}
