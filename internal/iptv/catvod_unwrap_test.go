package iptv

import (
	"encoding/base64"
	"testing"
)

func TestUnwrapCatvodStreamURL(t *testing.T) {
	target := "https://iptv.catvod.com/hrtn?id=cctv5hd_3000&exp=1799234448&sign=abc"
	fx := "fx:" + base64.RawURLEncoding.EncodeToString([]byte(target))
	wrapped := "https://live.catvod.com/playlist.m3u?id=fx%3A" + base64.RawURLEncoding.EncodeToString([]byte(target)) + "&tk=2684eb5ac7032f40ef19db5dced33ea0"

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"encoded fx wrapper", wrapped, target},
		{"plain fx wrapper", "https://live.catvod.com/playlist.m3u?id=" + fx, target},
		{"direct stream untouched", target, target},
		{"relay id untouched", "https://live.catvod.com/playlist.m3u?id=L2xyL2RMUTJk&tk=x", "https://live.catvod.com/playlist.m3u?id=L2xyL2RMUTJk&tk=x"},
		{"broken payload untouched", "https://live.catvod.com/playlist.m3u?id=fx:!!!notbase64!!!", "https://live.catvod.com/playlist.m3u?id=fx:!!!notbase64!!!"},
		{"other host untouched", "https://example.com/playlist.m3u?id=" + fx, "https://example.com/playlist.m3u?id=" + fx},
		{"empty untouched", "", ""},
	}
	for _, c := range cases {
		if got := UnwrapCatvodStreamURL(c.in); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestParseStreamUnwrapsCatvodWrapper(t *testing.T) {
	target := "https://tvbox.catvod.com/aliiptv/live/cctv5.m3u8?h=abc&e=123"
	raw := "https://live.catvod.com/playlist.m3u?id=fx%3A" + base64.RawURLEncoding.EncodeToString([]byte(target)) + "&tk=t"
	if got := parseStream("", raw, nil).URL; got != target {
		t.Fatalf("parseStream did not unwrap: got %q", got)
	}
}
