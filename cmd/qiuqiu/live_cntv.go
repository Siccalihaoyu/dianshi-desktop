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
	mu       sync.RWMutex
	guides   map[string][]iptv.CNTVProgram
	inFlight map[string]bool
	errs     map[string]string
	replays  map[string]string
}

var cntvCache = &cntvReplayCache{
	guides:   map[string][]iptv.CNTVProgram{},
	inFlight: map[string]bool{},
	errs:     map[string]string{},
	replays:  map[string]string{},
}

func cntvGuideKey(code string, day time.Time) string {
	return code + "|" + day.Local().Format("20060102")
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
