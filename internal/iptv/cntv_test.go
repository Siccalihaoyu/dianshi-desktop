package iptv

import (
	"testing"
)

func TestCNTVChannelCodeMapsChannelNames(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"CCTV-1 综合", "cctv1", true},
		{"CCTV-3 综艺", "cctv3", true},
		{"CCTV-5 体育", "cctv5", true},
		{"CCTV-5+ 体育赛事", "cctv5plus", true},
		{"CCTV5+", "cctv5plus", true},
		{"CCTV-6 电影", "cctv6", true},
		{"CCTV-13 新闻", "cctv13", true},
		{"CCTV-17 农业农村", "cctv17", true},
		{"CCTV-4K 超高清", "cctv4k", true},
		{"CCTV-8K", "cctv8k", true},
		{"CCTV-9 纪录", "", false},
		{"CCTV-14 少儿", "", false},
		{"CCTV-4 欧洲", "cctv4", true},
		{"湖南卫视", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := CNTVChannelCode(c.name)
		if ok != c.ok || got != c.want {
			t.Fatalf("CNTVChannelCode(%q) = %q,%v; want %q,%v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestSupportsReplayAndDays(t *testing.T) {
	cctv := Channel{Name: "CCTV-13 新闻"}
	if !SupportsReplay(cctv) {
		t.Fatal("CCTV channel should support replay through the web schedule")
	}
	if days := ReplayDays(cctv); days != CNTVReplayDays {
		t.Fatalf("ReplayDays(cctv) = %d; want %d", days, CNTVReplayDays)
	}
	declared := Channel{
		Name:          "湖南卫视",
		Streams:       []Stream{{URL: "http://example.com/live.m3u8"}},
		CatchupDays:   3,
		Catchup:       "append",
		CatchupSource: "?playseek=${(b)yyyyMMddHHmmss}-${(e)yyyyMMddHHmmss}",
	}
	if !SupportsReplay(declared) {
		t.Fatal("playlist-declared catchup should still count as replay")
	}
	if days := ReplayDays(declared); days != 3 {
		t.Fatalf("ReplayDays(declared) = %d; want 3", days)
	}
	plain := Channel{Name: "湖南卫视"}
	if SupportsReplay(plain) {
		t.Fatal("a channel with neither catchup nor a web schedule cannot replay")
	}
	if days := ReplayDays(plain); days != 0 {
		t.Fatalf("ReplayDays(plain) = %d; want 0", days)
	}
}
