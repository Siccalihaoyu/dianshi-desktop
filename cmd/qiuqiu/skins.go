package main

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// skinSpec is one appearance in 外观中心. Only tokens are stored here — colors,
// wallpaper, corner radius — so layout, spacing and every interaction stay
// exactly as they are while the whole set changes mood.
type skinSpec struct {
	ID   string
	Name string
	Tag  string // one short line under the name
	From string // the product or mood the skin answers to

	Light bool

	// Art names one of the embedded photographic wallpapers ("neon", "velvet",
	// "frost", "gold"). When set, the skin paints the photo full-bleed and lays
	// Veil plus a vertical shade over it, so panels and text keep their floors.
	Art  string
	Veil ui.Color

	BG, BG2   ui.Color
	FG, Muted ui.Color
	Card      ui.Color
	CardHover ui.Color
	Border    ui.Color
	Accent    ui.Color
	Accent2   ui.Color
	OnAccent  ui.Color
	Radius    float32

	Wall ui.LinearGradient
}

// skinGrad builds a wallpaper gradient from (color, stop) pairs written in the
// same order as the CSS the skin pack used.
func skinGrad(angle float32, stops ...any) ui.LinearGradient {
	g := ui.LinearGradient{Angle: angle}
	for i := 0; i+1 < len(stops); i += 2 {
		col, _ := stops[i].(ui.Color)
		at := float32(0)
		switch v := stops[i+1].(type) {
		case float32:
			at = v
		case float64:
			at = float32(v)
		case int:
			at = float32(v)
		}
		g.Stops = append(g.Stops, ui.GradientStop{Color: col, At: at})
	}
	return g
}

// appSkins is 外观中心's catalogue: the app's own 暗金 look, the four moods that
// survived the cut, and one skin per product the player is measured against.
// The empty ID is 暗金 itself, kept as the way back home.
var appSkins = []skinSpec{
	{
		ID: "", Name: "电视 · 极光", Tag: "电紫青光，2026 潮流样貌", From: "电视",
		BG: ui.Hex("#05060b"), BG2: ui.Hex("#100b1c"),
		FG: ui.Hex("#f7f6fc"), Muted: ui.RGBA(211, 208, 228, 0.80),
		Card: ui.RGBA(17, 16, 26, 0.56), CardHover: ui.RGBA(27, 24, 40, 0.70),
		Border: ui.RGBA(255, 255, 255, 0.085),
		Accent: brandAccentDark, Accent2: brandAccentAlt, OnAccent: ui.RGB(10, 7, 22),
		Radius: 14,
		Wall:   darkBackdrop,
	},
	{
		ID: "apple", Name: "苹果风 · 高级感", Tag: "冷灰玻璃，克制留白", From: "Apple 系统",
		BG: ui.Hex("#0B0B0C"), BG2: ui.Hex("#17171A"),
		FG: ui.Hex("#F5F5F7"), Muted: ui.Hex("#98989D"),
		Card: ui.RGBA(255, 255, 255, 0.06), CardHover: ui.RGBA(255, 255, 255, 0.12),
		Border: ui.RGBA(255, 255, 255, 0.10),
		Accent: ui.Hex("#0A84FF"), Accent2: ui.Hex("#5E5CE6"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 20,
		Wall:   skinGrad(180, ui.Hex("#1C1C1F"), 0, ui.Hex("#0B0B0C"), 1),
	},
	{
		ID: "ocean", Name: "大海", Tag: "青绿深水，暖橙撞色", From: "海洋",
		BG: ui.Hex("#04263A"), BG2: ui.Hex("#06364D"),
		FG: ui.Hex("#EAF7FF"), Muted: ui.Hex("#7FA8BE"),
		Card: ui.RGBA(8, 70, 96, 0.45), CardHover: ui.RGBA(12, 96, 124, 0.55),
		Border: ui.RGBA(120, 220, 235, 0.25),
		Accent: ui.Hex("#20C6C6"), Accent2: ui.Hex("#FF8A5B"), OnAccent: ui.Hex("#022B33"),
		Radius: 18,
		Wall:   skinGrad(180, ui.Hex("#0A4E6E"), 0, ui.Hex("#04263A"), 0.55, ui.Hex("#021A28"), 1),
	},
	{
		ID: "grassland", Name: "草原", Tag: "黄昏草地，暖金日光", From: "草原",
		BG: ui.Hex("#10261A"), BG2: ui.Hex("#1B3A24"),
		FG: ui.Hex("#F2F7EC"), Muted: ui.Hex("#9FB4A1"),
		Card: ui.RGBA(30, 70, 45, 0.55), CardHover: ui.RGBA(42, 94, 58, 0.65),
		Border: ui.RGBA(200, 220, 150, 0.22),
		Accent: ui.Hex("#C9A227"), Accent2: ui.Hex("#7FC24A"), OnAccent: ui.Hex("#1A1206"),
		Radius: 20,
		Wall:   skinGrad(180, ui.Hex("#C9C57A"), 0, ui.Hex("#2C5433"), 0.55, ui.Hex("#10261A"), 1),
	},
	{
		ID: "sky", Name: "蓝天白云", Tag: "通透浅色，清爽日间", From: "天空",
		Light: true,
		BG:    ui.Hex("#EAF4FF"), BG2: ui.Hex("#F7FBFF"),
		FG: ui.Hex("#12314F"), Muted: ui.Hex("#6B8AA6"),
		Card: ui.RGBA(255, 255, 255, 0.85), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(20, 80, 140, 0.12),
		Accent: ui.Hex("#2E90E8"), Accent2: ui.Hex("#79C7F5"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 20,
		Wall:   skinGrad(180, ui.Hex("#BFE4FF"), 0, ui.Hex("#EAF4FF"), 0.6, ui.Hex("#FFFFFF"), 1),
	},
	{
		ID: "xp", Name: "复古 XP", Tag: "蓝天绿野，经典银窗", From: "Windows XP",
		Light: true,
		BG:    ui.Hex("#3A6EA5"), BG2: ui.Hex("#ECE9D8"),
		FG: ui.Hex("#1A1A1A"), Muted: ui.Hex("#5A6B7A"),
		Card: ui.Hex("#FFFFFF"), CardHover: ui.Hex("#F5F7FF"),
		Border: ui.Hex("#7F9DB9"),
		Accent: ui.Hex("#316AC5"), Accent2: ui.Hex("#3FA33F"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 3,
		Wall:   skinGrad(180, ui.Hex("#4A9BE8"), 0, ui.Hex("#A8D8F5"), 0.45, ui.Hex("#4E8B3A"), 1),
	},

	// ---- ten products the player is measured against ----
	{
		ID: "spotify", Name: "Spotify", Tag: "纯黑字号先行，一抹荧光绿", From: "Spotify",
		BG: ui.Hex("#000000"), BG2: ui.Hex("#121212"),
		FG: ui.Hex("#FFFFFF"), Muted: ui.Hex("#A7A7A7"),
		Card: ui.RGBA(255, 255, 255, 0.07), CardHover: ui.RGBA(255, 255, 255, 0.14),
		Border: ui.RGBA(255, 255, 255, 0.10),
		Accent: ui.Hex("#1DB954"), Accent2: ui.Hex("#1ED760"), OnAccent: ui.Hex("#04150A"),
		Radius: 8,
		Wall:   skinGrad(180, ui.Hex("#121212"), 0, ui.Hex("#000000"), 1),
	},
	{
		ID: "applemusic", Name: "Apple Music", Tag: "纯白纸面，品红一点点", From: "Apple Music",
		Light: true,
		BG:    ui.Hex("#F5F5F7"), BG2: ui.Hex("#FFFFFF"),
		FG: ui.Hex("#1D1D1F"), Muted: ui.Hex("#6E6E73"),
		Card: ui.Hex("#FFFFFF"), CardHover: ui.Hex("#F0F0F2"),
		Border: ui.RGBA(0, 0, 0, 0.08),
		Accent: ui.Hex("#FA2D48"), Accent2: ui.Hex("#FB5C74"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 14,
		Wall:   skinGrad(180, ui.Hex("#FFFFFF"), 0, ui.Hex("#F5F5F7"), 1),
	},
	{
		ID: "netflix", Name: "Netflix", Tag: "黑场剧照，字幕红", From: "Netflix",
		BG: ui.Hex("#000000"), BG2: ui.Hex("#141414"),
		FG: ui.Hex("#FFFFFF"), Muted: ui.Hex("#B3B3B3"),
		Card: ui.RGBA(255, 255, 255, 0.08), CardHover: ui.RGBA(255, 255, 255, 0.16),
		Border: ui.RGBA(255, 255, 255, 0.12),
		Accent: ui.Hex("#E50914"), Accent2: ui.Hex("#F6121D"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 4,
		Wall:   skinGrad(180, ui.Hex("#1A1A1A"), 0, ui.Hex("#000000"), 1),
	},
	{
		ID: "youtube", Name: "YouTube", Tag: "深灰画布，红色播放键", From: "YouTube",
		BG: ui.Hex("#0F0F0F"), BG2: ui.Hex("#212121"),
		FG: ui.Hex("#F1F1F1"), Muted: ui.Hex("#AAAAAA"),
		Card: ui.RGBA(255, 255, 255, 0.08), CardHover: ui.RGBA(255, 255, 255, 0.15),
		Border: ui.RGBA(255, 255, 255, 0.12),
		Accent: ui.Hex("#FF0033"), Accent2: ui.Hex("#FF4E45"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 10,
		Wall:   skinGrad(180, ui.Hex("#212121"), 0, ui.Hex("#0F0F0F"), 1),
	},
	{
		ID: "disney", Name: "Disney+", Tag: "深海军蓝，魔法青", From: "Disney+",
		BG: ui.Hex("#040814"), BG2: ui.Hex("#0E1B3D"),
		FG: ui.Hex("#F5F7FA"), Muted: ui.Hex("#93A5C4"),
		Card: ui.RGBA(20, 40, 86, 0.65), CardHover: ui.RGBA(28, 56, 116, 0.75),
		Border: ui.RGBA(0, 168, 225, 0.30),
		Accent: ui.Hex("#00A8E1"), Accent2: ui.Hex("#1F80E0"), OnAccent: ui.Hex("#04121F"),
		Radius: 12,
		Wall:   skinGrad(160, ui.Hex("#0E1B3D"), 0, ui.Hex("#040814"), 1),
	},
	{
		ID: "bilibili", Name: "哔哩哔哩", Tag: "白底粉线，二级蓝", From: "哔哩哔哩",
		Light: true,
		BG:    ui.Hex("#F6F7F8"), BG2: ui.Hex("#FFFFFF"),
		FG: ui.Hex("#18191C"), Muted: ui.Hex("#61666D"),
		Card: ui.Hex("#FFFFFF"), CardHover: ui.Hex("#F1F2F3"),
		Border: ui.RGBA(0, 0, 0, 0.06),
		Accent: ui.Hex("#FB7299"), Accent2: ui.Hex("#23ADE5"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 10,
		Wall:   skinGrad(180, ui.Hex("#FFFFFF"), 0, ui.Hex("#F6F7F8"), 1),
	},
	{
		ID: "netease", Name: "网易云音乐", Tag: "黑胶黑场，封面红", From: "网易云音乐",
		BG: ui.Hex("#0D0D0D"), BG2: ui.Hex("#1A1A1A"),
		FG: ui.Hex("#F2F2F2"), Muted: ui.Hex("#9A9A9A"),
		Card: ui.RGBA(255, 255, 255, 0.06), CardHover: ui.RGBA(255, 255, 255, 0.12),
		Border: ui.RGBA(255, 255, 255, 0.10),
		Accent: ui.Hex("#EC4141"), Accent2: ui.Hex("#C20C0C"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 8,
		Wall:   skinGrad(180, ui.Hex("#1A1A1A"), 0, ui.Hex("#0D0D0D"), 1),
	},
	{
		ID: "qqmusic", Name: "QQ 音乐", Tag: "暗场青绿，轻盈圆角", From: "QQ 音乐",
		BG: ui.Hex("#0B0B0F"), BG2: ui.Hex("#16161C"),
		FG: ui.Hex("#F5F5F7"), Muted: ui.Hex("#9A9AA5"),
		Card: ui.RGBA(255, 255, 255, 0.06), CardHover: ui.RGBA(255, 255, 255, 0.12),
		Border: ui.RGBA(255, 255, 255, 0.10),
		Accent: ui.Hex("#31C27C"), Accent2: ui.Hex("#7BE0B0"), OnAccent: ui.Hex("#04170E"),
		Radius: 12,
		Wall:   skinGrad(180, ui.Hex("#16161C"), 0, ui.Hex("#0B0B0F"), 1),
	},
	{
		ID: "steam", Name: "Steam", Tag: "钢蓝机库，青色高亮", From: "Steam",
		BG: ui.Hex("#171A21"), BG2: ui.Hex("#1B2838"),
		FG: ui.Hex("#C7D5E0"), Muted: ui.Hex("#8F98A0"),
		Card: ui.RGBA(42, 71, 94, 0.55), CardHover: ui.RGBA(52, 88, 116, 0.65),
		Border: ui.RGBA(102, 192, 244, 0.25),
		Accent: ui.Hex("#66C0F4"), Accent2: ui.Hex("#1A9FFF"), OnAccent: ui.Hex("#06131C"),
		Radius: 6,
		Wall:   skinGrad(160, ui.Hex("#1B2838"), 0, ui.Hex("#171A21"), 1),
	},
	{
		ID: "ps5", Name: "PlayStation 5", Tag: "白机身，系统蓝", From: "PlayStation 5",
		Light: true,
		BG:    ui.Hex("#F2F3F5"), BG2: ui.Hex("#FFFFFF"),
		FG: ui.Hex("#1B1B1F"), Muted: ui.Hex("#5F6368"),
		Card: ui.Hex("#FFFFFF"), CardHover: ui.Hex("#EDEEF2"),
		Border: ui.RGBA(0, 0, 0, 0.10),
		Accent: ui.Hex("#0072CE"), Accent2: ui.Hex("#2E6BE6"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 16,
		Wall:   skinGrad(180, ui.Hex("#FFFFFF"), 0, ui.Hex("#EDEEF2"), 1),
	},

	// ---- photographic wallpapers: a real picture under glass ----
	// These are the only skins whose background is an image the user can see
	// grain and light in. Each keeps its palette locked to the photo's own hue,
	// so cards, chips and text still read as one designed surface rather than a
	// screenshot with a UI pasted on top.
	{
		ID: "neon", Name: "午夜霓虹", Tag: "星轨夜空，电紫薄荷", From: "城市夜景",
		Art: "neon", Veil: ui.RGBA(7, 5, 16, 0.58),
		BG:  ui.Hex("#070510"), BG2: ui.Hex("#130C26"),
		FG: ui.Hex("#F5F1FF"), Muted: ui.RGBA(209, 199, 238, 0.82),
		Card: ui.RGBA(15, 11, 30, 0.58), CardHover: ui.RGBA(26, 18, 48, 0.70),
		Border: ui.RGBA(168, 148, 255, 0.20),
		Accent: ui.Hex("#B48CFF"), Accent2: ui.Hex("#54F0CD"), OnAccent: ui.Hex("#0B0618"),
		Radius: 18,
		Wall:   skinGrad(180, ui.Hex("#2B1248"), 0, ui.Hex("#0C0619"), 0.58, ui.Hex("#05030C"), 1),
	},
	{
		ID: "velvet", Name: "丝绒幕", Tag: "剧院暗红，暖金光尘", From: "剧场幕布",
		Art: "velvet", Veil: ui.RGBA(14, 3, 6, 0.56),
		BG:  ui.Hex("#140507"), BG2: ui.Hex("#2B0A11"),
		FG: ui.Hex("#FBEFE9"), Muted: ui.RGBA(233, 197, 181, 0.82),
		Card: ui.RGBA(44, 9, 15, 0.56), CardHover: ui.RGBA(68, 15, 23, 0.68),
		Border: ui.RGBA(255, 168, 128, 0.20),
		Accent: ui.Hex("#E8B25A"), Accent2: ui.Hex("#FF7A62"), OnAccent: ui.Hex("#1A0505"),
		Radius: 16,
		Wall:   skinGrad(180, ui.Hex("#5B1018"), 0, ui.Hex("#22070C"), 0.58, ui.Hex("#100305"), 1),
	},
	{
		ID: "frost", Name: "极昼雪原", Tag: "冷雾雪光，通透浅色", From: "雪原日光",
		Art: "frost", Veil: ui.RGBA(244, 250, 255, 0.66), Light: true,
		BG:  ui.Hex("#EAF2FA"), BG2: ui.Hex("#FFFFFF"),
		FG: ui.Hex("#10202F"), Muted: ui.Hex("#57697B"),
		Card: ui.RGBA(255, 255, 255, 0.80), CardHover: ui.Hex("#FFFFFF"),
		Border: ui.RGBA(28, 72, 112, 0.16),
		Accent: ui.Hex("#2C6FB5"), Accent2: ui.Hex("#6FA8D8"), OnAccent: ui.Hex("#FFFFFF"),
		Radius: 18,
		Wall:   skinGrad(180, ui.Hex("#CFE3F5"), 0, ui.Hex("#EDF5FC"), 0.6, ui.Hex("#FFFFFF"), 1),
	},
	{
		ID: "goldmist", Name: "流金雾", Tag: "香槟流体，深夜奢华", From: "长曝光光带",
		Art: "gold", Veil: ui.RGBA(11, 8, 4, 0.58),
		BG:  ui.Hex("#0C0904"), BG2: ui.Hex("#1F1708"),
		FG: ui.Hex("#FBF4E4"), Muted: ui.RGBA(229, 210, 172, 0.82),
		Card: ui.RGBA(34, 25, 10, 0.56), CardHover: ui.RGBA(52, 38, 14, 0.68),
		Border: ui.RGBA(240, 205, 128, 0.22),
		Accent: ui.Hex("#E8C069"), Accent2: ui.Hex("#FFF1C9"), OnAccent: ui.Hex("#171003"),
		Radius: 20,
		Wall:   skinGrad(180, ui.Hex("#3B2B0D"), 0, ui.Hex("#171004"), 0.58, ui.Hex("#080502"), 1),
	},
}

// activeSkin is the appearance in force. It lives next to paletteFor because
// palettes are built deep inside every view with no app handle; one process
// shows one skin, so a package-level switch is the honest model here.
var activeSkin *skinSpec

func skinByID(id string) *skinSpec {
	for i := range appSkins {
		if appSkins[i].ID == id {
			return &appSkins[i]
		}
	}
	return nil
}

func setActiveSkin(id string) {
	activeSkin = skinByID(id)
}

// applySkin repaints the palette with one skin's tokens: surfaces, text,
// accents, glass tints, corner radius and the wallpaper behind every page.
func applySkin(p *appPalette, s *skinSpec) {
	if s == nil || s.ID == "" {
		// 暗金 is the palette paletteFor already built, untouched except the
		// contrast guard so the base theme is held to the same floors.
		guardSkinContrast(p, false)
		return
	}
	p.skinID = s.ID
	p.radius = s.Radius
	// Copy the stops: the contrast guard below darkens or lightens them, and the
	// skin catalogue in appSkins must stay exactly as authored.
	p.backdrop = ui.LinearGradient{Angle: s.Wall.Angle, Stops: append([]ui.GradientStop(nil), s.Wall.Stops...)}
	p.paneBg = s.BG2

	if s.Art != "" {
		// The photo sits full-bleed; the veil plus shade keep the composite close
		// to the gradient the contrast guard measured, so tokens stay valid.
		// A tile preview paints its own small cut, so it skips the decode.
		if !previewPalette {
			p.wallArt = wallArt(s.Art)
		}
		p.wallVeil = s.Veil
		p.wallShade = ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: s.BG.Alpha(0.06), At: 0},
			{Color: s.BG.Alpha(0.30), At: 0.54},
			{Color: s.BG.Alpha(0.58), At: 1},
		}}
	}

	p.sidebarBg = s.BG2.Alpha(0.55)
	p.sidebarBorder = s.Border
	p.surface = s.Card
	p.surfaceCardHover = s.CardHover
	p.surfaceInner = s.CardHover.Alpha(0.55)
	p.controlBg = s.Card
	p.controlHover = s.CardHover
	p.surfaceSubtle = s.Card
	p.surfaceHover = s.CardHover
	p.surfaceSelected = s.CardHover
	p.cardPlaceholder = s.BG2

	p.border = s.Border
	p.borderControl = s.Border.Mix(s.Accent, 0.35)
	p.divider = s.Border

	p.text = s.FG
	p.textMuted = s.Muted
	p.textFaint = s.Muted.Alpha(0.62)

	p.accent = s.Accent
	p.accentHover = s.Accent.Mix(s.FG, 0.18)
	p.accentText = s.OnAccent
	p.accentSoft = s.Accent.Alpha(0.16)
	p.accentBorder = s.Accent.Alpha(0.48)
	p.accentPillBg = s.Accent.Alpha(0.13)
	p.accentPillBorder = s.Accent.Alpha(0.26)
	p.accentBar = s.Accent
	p.accentLightText = s.Accent.Mix(s.FG, 0.55)

	p.gold = s.Accent2
	p.goldSoft = s.Accent2.Alpha(0.14)
	p.goldBorder = s.Accent2.Alpha(0.42)

	p.chipSelectedBg = s.Accent.Alpha(0.16)
	p.chipSelectedText = s.Accent.Mix(s.FG, 0.55)

	p.dialogScrim = s.BG.Alpha(0.72)

	if s.Light {
		// Light skins paint opaque panels. A frosted pale pane over a pale
		// wallpaper reads as flat grey, and the glass tone drifts toward the
		// window's own dark backdrop on Windows.
		p.surfaceMat = glass.Glass{Style: glass.Clear, Tint: s.Card.Alpha(1)}
		p.surfaceHoverMat = glass.Glass{Style: glass.Clear, Tint: s.CardHover.Alpha(1)}
		p.searchMat = glass.Glass{Style: glass.Clear, Tint: s.CardHover.Alpha(1)}
		p.paneMat = glass.Glass{Style: glass.Clear, Tint: s.BG2.Alpha(1)}
		p.dialogMat = glass.Glass{Style: glass.Clear, Tint: s.BG2.Alpha(1)}
		p.controlMat = glass.Glass{Style: glass.Clear, Interactive: true, Tint: s.Card.Alpha(1)}
	} else {
		p.surfaceMat = glass.Glass{Style: glass.Clear, Tint: s.BG2.Alpha(0.58)}
		p.surfaceHoverMat = glass.Glass{Style: glass.Clear, Tint: s.CardHover.Alpha(0.72)}
		p.searchMat = glass.Glass{Style: glass.Clear, Tint: s.BG2.Alpha(0.64)}
		p.paneMat = glass.Glass{Style: glass.Clear, Tint: s.BG2.Alpha(0.86)}
		p.dialogMat = glass.Glass{Style: glass.Clear, Tint: s.BG.Alpha(0.92)}
		p.controlMat = glass.Glass{Style: glass.Clear, Interactive: true}
	}
	p.primaryMat = glass.Glass{Tint: p.accent.Alpha(0.94), Interactive: true}

	if p.reduceTransparency {
		p.sidebarBg = s.BG2
		p.surface = s.BG2
		p.surfaceCardHover = s.CardHover.Over(s.BG2)
		p.surfaceInner = s.CardHover.Over(s.BG2)
		p.controlBg = s.CardHover.Over(s.BG2)
		p.controlHover = s.CardHover.Over(s.BG).Mix(s.FG, 0.06)
		p.surfaceSubtle = s.Card.Over(s.BG2)
		p.surfaceHover = s.CardHover.Over(s.BG2)
		p.surfaceSelected = s.CardHover.Over(s.BG2).Mix(s.FG, 0.08)
		p.cardPlaceholder = s.BG2
	}

	// Every token and material above is now final, so the guard runs last: it
	// measures the colours each token actually lands on — wallpaper, glass
	// tints, solid panes, pill fills — instead of a smaller set it would have
	// seen halfway through applySkin.
	guardSkinContrast(p, s.Light)
	p.primaryMat = glass.Glass{Tint: p.accent.Alpha(0.94), Interactive: true}
}
