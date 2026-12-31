package main

import "github.com/egoist/mygo/ui"

// textureSkins extends 图片壁纸 with eight more pictures of the same kind as the
// first four: a single light event on a dark field, a material you can almost
// touch, and no subject at all — no faces, no logos, no scenery to compete with
// the interface. Each photograph is an abstract material; the palette is pulled
// from its own hue, so panels and chips still read as one designed surface.
//
// Two of them are daylight surfaces (sand, sunlit concrete) and carry Light, so
// the 图片壁纸 row now spans dark and light instead of being all midnight.
var textureSkins = []skinSpec{
	{
		ID: "abyss", Name: "深海光斑", Tag: "焦散光带，深青海水", From: "水下仰拍",
		Art: "abyss", Veil: ui.RGBA(3, 9, 12, 0.56),
		BG:  ui.Hex("#03090C"), BG2: ui.Hex("#08222A"),
		FG: ui.Hex("#EAFBFB"), Muted: ui.Hex("#A9D6D4"),
		Accent: ui.Hex("#33D6D0"), Accent2: ui.Hex("#7FE3FF"), OnAccent: ui.Hex("#04201F"),
		Radius: 18,
	},
	{
		ID: "ember", Name: "熔金裂纹", Tag: "黑岩裂缝，琥珀余烬", From: "火山岩微距",
		Art: "ember", Veil: ui.RGBA(11, 6, 4, 0.50),
		BG:  ui.Hex("#0B0604"), BG2: ui.Hex("#241008"),
		FG: ui.Hex("#FFF1E4"), Muted: ui.Hex("#E0BFA6"),
		Accent: ui.Hex("#FF7A2A"), Accent2: ui.Hex("#FFC96B"), OnAccent: ui.Hex("#1A0A03"),
		Radius: 14,
	},
	{
		ID: "dune", Name: "沙丘呼吸", Tag: "暖沙脊线，黄昏留白", From: "沙丘黄昏",
		Art: "dune", Veil: ui.RGBA(255, 246, 234, 0.66), Light: true,
		BG:  ui.Hex("#E4D7C3"), BG2: ui.Hex("#FFFDF8"),
		FG: ui.Hex("#241A10"), Muted: ui.Hex("#6A5742"),
		Card: ui.RGBA(255, 255, 255, 0.88), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(60, 40, 20, 0.20),
		Accent: ui.Hex("#A85C24"), Accent2: ui.Hex("#C99A5B"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 20,
	},
	{
		ID: "raineon", Name: "雨窗散景", Tag: "洋红青霓，水珠光斑", From: "雨夜玻璃",
		Art: "raineon", Veil: ui.RGBA(7, 6, 12, 0.46),
		BG:  ui.Hex("#07060C"), BG2: ui.Hex("#1A0A22"),
		FG: ui.Hex("#FCEFF7"), Muted: ui.Hex("#D3B4C8"),
		Accent: ui.Hex("#FF4FA8"), Accent2: ui.Hex("#56E0C0"), OnAccent: ui.Hex("#18040F"),
		Radius: 16,
	},
	{
		ID: "ink", Name: "墨烟", Tag: "羽状墨羽，纯黑银边", From: "墨水入水",
		Art: "ink", Veil: ui.RGBA(5, 5, 6, 0.50),
		BG:  ui.Hex("#050506"), BG2: ui.Hex("#141518"),
		FG: ui.Hex("#F2F4F7"), Muted: ui.Hex("#B4BAC4"),
		Accent: ui.Hex("#C8CDD6"), Accent2: ui.Hex("#8A93A3"), OnAccent: ui.Hex("#0A0B0C"),
		Radius: 12,
	},
	{
		ID: "concrete", Name: "混凝土光", Tag: "斜阳扫墙，浮尘微光", From: "素混凝土",
		Art: "concrete", Veil: ui.RGBA(246, 247, 249, 0.58), Light: true,
		BG:  ui.Hex("#E6E8EA"), BG2: ui.Hex("#FDFDFE"),
		FG: ui.Hex("#16171A"), Muted: ui.Hex("#5A6068"),
		Card: ui.RGBA(255, 255, 255, 0.86), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(20, 24, 28, 0.14),
		Accent: ui.Hex("#2E6F8E"), Accent2: ui.Hex("#B08A3C"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 10,
	},
	{
		ID: "fiber", Name: "光纤束", Tag: "青绿丝线，科技光轨", From: "光纤微距",
		Art: "fiber", Veil: ui.RGBA(4, 7, 10, 0.50),
		BG:  ui.Hex("#04070A"), BG2: ui.Hex("#0A1D26"),
		FG: ui.Hex("#EAFBF7"), Muted: ui.Hex("#A6CFC8"),
		Accent: ui.Hex("#3FE0B0"), Accent2: ui.Hex("#7AA8FF"), OnAccent: ui.Hex("#04201A"),
		Radius: 16,
	},
	{
		ID: "blossom", Name: "樱雾", Tag: "梅紫雾气，粉色花瓣", From: "花瓣散景",
		Art: "blossom", Veil: ui.RGBA(11, 5, 8, 0.50),
		BG:  ui.Hex("#0B0508"), BG2: ui.Hex("#24101A"),
		FG: ui.Hex("#FFF0F4"), Muted: ui.Hex("#DDB4C2"),
		Accent: ui.Hex("#FF8FB1"), Accent2: ui.Hex("#FFD9E4"), OnAccent: ui.Hex("#1C0710"),
		Radius: 20,
	},
}

// init fills the plumbing each literal leaves out — cards, border, the gradient
// under the picture — and joins the pack to the appearance list.
func init() {
	for i := range textureSkins {
		s := &textureSkins[i]
		if s.Card.A == 0 {
			s.Card = s.BG2.Alpha(0.60)
			s.CardHover = s.BG2.Alpha(0.74)
		}
		if s.Border.A == 0 {
			s.Border = s.Accent.Alpha(0.22)
		}
		s.Wall = skinGrad(180, s.BG2, 0, s.BG, float32(0.58), s.BG, float32(1))
	}
	appSkins = append(appSkins, textureSkins...)
}
