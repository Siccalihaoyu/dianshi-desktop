package main

import (
	"os"
	"testing"
)

// The open-web fallback talks to 咪咕, so it only runs when asked to.
func TestMusicWebStreamURL(t *testing.T) {
	if os.Getenv("DIANSHI_WEB_TEST") != "1" {
		t.Skip("set DIANSHI_WEB_TEST=1 to hit the network")
	}
	cases := []struct {
		name   string
		artist string
		secs   int
	}{
		{"左转灯", "派伟俊、mac ova seas", 197},
		{"我记得", "赵雷", 269},
	}
	for _, c := range cases {
		u := musicWebStreamURL(c.name, c.artist, c.secs)
		t.Logf("%s / %s => %q", c.name, c.artist, u)
		if u == "" {
			t.Errorf("no stream for %s / %s", c.name, c.artist)
		}
	}
}
