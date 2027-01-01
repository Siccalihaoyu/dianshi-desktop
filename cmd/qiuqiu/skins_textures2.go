package main

import "github.com/egoist/mygo/ui"

// textureSkins2 is the second batch of photographic 图片壁纸: same rule as the
// first twelve — one material or light event filling the frame, no subject,
// no faces, no scenery — so the interface always stays the thing in front.
// Ten are night fields; 青釉 and 宣纸 are daylight surfaces and carry Light.
var textureSkins2 = []skinSpec{
	{
		ID: "aurora", Name: "极光幕", Tag: "翠绿光帘，紫罗兰夜", From: "极光帷幔",
		Art: "aurora", Veil: ui.RGBA(3, 10, 8, 0.52),
		BG:  ui.Hex("#030A08"), BG2: ui.Hex("#0B2018"),
		FG: ui.Hex("#EFFFF6"), Muted: ui.Hex("#A9DCC6"),
		Accent: ui.Hex("#45E0A0"), Accent2: ui.Hex("#9B7BFF"), OnAccent: ui.Hex("#042016"),
		Radius: 18,
	},
	{
		ID: "star", Name: "星轨", Tag: "同心星弧，靛蓝夜空", From: "长曝光星轨",
		Art: "star", Veil: ui.RGBA(5, 8, 19, 0.50),
		BG:  ui.Hex("#050813"), BG2: ui.Hex("#131B36"),
		FG: ui.Hex("#EDF1FF"), Muted: ui.Hex("#B3BFE0"),
		Accent: ui.Hex("#7C93FF"), Accent2: ui.Hex("#C9B8FF"), OnAccent: ui.Hex("#070B1E"),
		Radius: 16,
	},
	{
		ID: "glacier", Name: "冰川蓝", Tag: "冰裂微光，宝石切面", From: "冰芯特写",
		Art: "glacier", Veil: ui.RGBA(4, 12, 20, 0.48),
		BG:  ui.Hex("#04121C"), BG2: ui.Hex("#0A2C42"),
		FG: ui.Hex("#EAFAFF"), Muted: ui.Hex("#A7CEE0"),
		Accent: ui.Hex("#49B7F0"), Accent2: ui.Hex("#9BE7FF"), OnAccent: ui.Hex("#031420"),
		Radius: 14,
	},
	{
		ID: "silk", Name: "丝绒浪", Tag: "墨绿绸缎，铜金褶浪", From: "真丝织面",
		Art: "silk", Veil: ui.RGBA(8, 10, 7, 0.50),
		BG:  ui.Hex("#080A07"), BG2: ui.Hex("#16241C"),
		FG: ui.Hex("#F6F2E6"), Muted: ui.Hex("#D6C6A6"),
		Accent: ui.Hex("#D9A45B"), Accent2: ui.Hex("#7FD3B0"), OnAccent: ui.Hex("#14100A"),
		Radius: 20,
	},
	{
		ID: "goldleaf", Name: "金箔雨", Tag: "黑底金箔，散景光斑", From: "金箔微距",
		Art: "goldleaf", Veil: ui.RGBA(8, 6, 3, 0.50),
		BG:  ui.Hex("#080603"), BG2: ui.Hex("#1C1408"),
		FG: ui.Hex("#FFF6E0"), Muted: ui.Hex("#E3C891"),
		Accent: ui.Hex("#FFC24B"), Accent2: ui.Hex("#FFE3A3"), OnAccent: ui.Hex("#1A1204"),
		Radius: 14,
	},
	{
		ID: "glaze", Name: "青釉", Tag: "天青开片，湖蓝釉光", From: "青瓷釉面",
		Art: "glaze", Veil: ui.RGBA(232, 244, 246, 0.62), Light: true,
		BG:  ui.Hex("#DCEAEE"), BG2: ui.Hex("#F8FCFD"),
		FG: ui.Hex("#102228"), Muted: ui.Hex("#4A6470"),
		Card: ui.RGBA(255, 255, 255, 0.88), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(20, 50, 60, 0.16),
		Accent: ui.Hex("#2A7C96"), Accent2: ui.Hex("#86B9C8"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 16,
	},
	{
		ID: "rust", Name: "锈铁", Tag: "铁锈橙红，锻铁灰蓝", From: "锈蚀钢板",
		Art: "rust", Veil: ui.RGBA(10, 7, 5, 0.50),
		BG:  ui.Hex("#0A0705"), BG2: ui.Hex("#241610"),
		FG: ui.Hex("#FBEFE4"), Muted: ui.Hex("#D3B39C"),
		Accent: ui.Hex("#E2762F"), Accent2: ui.Hex("#7C93A8"), OnAccent: ui.Hex("#1A0C04"),
		Radius: 12,
	},
	{
		ID: "oil", Name: "油膜虹彩", Tag: "油膜流转，粉紫青绿", From: "水面油膜",
		Art: "oil", Veil: ui.RGBA(6, 5, 8, 0.50),
		BG:  ui.Hex("#060508"), BG2: ui.Hex("#1A1226"),
		FG: ui.Hex("#F8F2FF"), Muted: ui.Hex("#CDBBE2"),
		Accent: ui.Hex("#C08BFF"), Accent2: ui.Hex("#6EE0D0"), OnAccent: ui.Hex("#150A24"),
		Radius: 20,
	},
	{
		ID: "coral", Name: "珊瑚粉", Tag: "珊瑚微孔，粉橘肌理", From: "珊瑚表面",
		Art: "coral", Veil: ui.RGBA(14, 7, 6, 0.50),
		BG:  ui.Hex("#0E0706"), BG2: ui.Hex("#2A1512"),
		FG: ui.Hex("#FFF1EA"), Muted: ui.Hex("#EAC3B4"),
		Accent: ui.Hex("#FF8E6E"), Accent2: ui.Hex("#FFC7A8"), OnAccent: ui.Hex("#1F0C07"),
		Radius: 18,
	},
	{
		ID: "plasma", Name: "电浆", Tag: "蓝白电弧，紫色光晕", From: "等离子放电",
		Art: "plasma", Veil: ui.RGBA(3, 4, 10, 0.50),
		BG:  ui.Hex("#03040A"), BG2: ui.Hex("#0E1230"),
		FG: ui.Hex("#EEF3FF"), Muted: ui.Hex("#A8B6E8"),
		Accent: ui.Hex("#5D8CFF"), Accent2: ui.Hex("#B07BFF"), OnAccent: ui.Hex("#050822"),
		Radius: 14,
	},
	{
		ID: "paper", Name: "宣纸", Tag: "米白纤维，窗光斜扫", From: "手工宣纸",
		Art: "paper", Veil: ui.RGBA(248, 244, 236, 0.64), Light: true,
		BG:  ui.Hex("#E9E2D4"), BG2: ui.Hex("#FCFAF4"),
		FG: ui.Hex("#221C14"), Muted: ui.Hex("#6A5F50"),
		Card: ui.RGBA(255, 255, 255, 0.88), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(60, 45, 25, 0.18),
		Accent: ui.Hex("#8A5A2B"), Accent2: ui.Hex("#C8A877"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 8,
	},
	{
		ID: "moss", Name: "苔藓", Tag: "青苔绒面，湿润石光", From: "苔藓微距",
		Art: "moss", Veil: ui.RGBA(6, 10, 5, 0.50),
		BG:  ui.Hex("#060A05"), BG2: ui.Hex("#15230F"),
		FG: ui.Hex("#F0F8E8"), Muted: ui.Hex("#B7CFA2"),
		Accent: ui.Hex("#79C24A"), Accent2: ui.Hex("#C8E28C"), OnAccent: ui.Hex("#08170A"),
		Radius: 18,
	},
}

// init fills the plumbing each literal leaves out and joins the second batch
// to the appearance list.
func init() {
	for i := range textureSkins2 {
		s := &textureSkins2[i]
		if s.Card.A == 0 {
			s.Card = s.BG2.Alpha(0.60)
			s.CardHover = s.BG2.Alpha(0.74)
		}
		if s.Border.A == 0 {
			s.Border = s.Accent.Alpha(0.22)
		}
		s.Wall = skinGrad(180, s.BG2, 0, s.BG, float32(0.58), s.BG, float32(1))
	}
	appSkins = append(appSkins, textureSkins2...)
}
