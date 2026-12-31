package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// deepAuditBgs is the surface list the guard guards against, assembled from the
// palette as painted (glass tints, panes, cards, pills).
func deepAuditBgs(p appPalette) []ui.Color {
	return withPillFills(&p, surfaceSet(&p))
}

func hexOf(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x/%02x", c.R, c.G, c.B, c.A)
}

// TestSkinContrastDeepAudit prints the worst-case contrast every text token
// reaches across each skin's real surfaces, plus the colour the guard left it
// with, so a low ratio and a washed-out skin are both visible at a glance.
func TestSkinContrastDeepAudit(t *testing.T) {
	fmt.Printf("%-14s %6s %6s %6s %6s %6s   %-11s %-11s %-11s\n",
		"skin", "text", "muted", "faint", "accLt", "chip", "text", "muted", "faint")
	worst := 99.0
	for _, s := range appSkins {
		old := activeSkin
		setActiveSkin(s.ID)
		p := paletteForPrefs(ui.Preferences{})
		activeSkin = old
		bgs := surfaceSet(&p)
		pills := withPillFills(&p, bgs)
		cards := []ui.Color{p.paneBg, p.surface.Over(p.paneBg), p.cardPlaceholder}
		r := []float64{
			worstOn(p.text, bgs),
			worstOn(p.textMuted, bgs),
			worstOn(p.textFaint, bgs),
			worstOn(p.accentLightText, pills),
			worstOn(p.chipSelectedText, pills),
		}
		for _, v := range r {
			if v < worst {
				worst = v
			}
		}
		if g := worstOn(p.gold, cards); g < worst {
			worst = g
		}
		for _, c := range []struct {
			name string
			got  float64
			want float64
		}{{"text", r[0], contrastText}, {"muted", r[1], contrastBody}, {"faint", r[2], contrastLarge},
			{"accentLightText", r[3], contrastText}, {"chipSelectedText", r[4], contrastText}} {
			if c.got < c.want {
				t.Errorf("[%s] %s worst contrast %.2f < %.2f", s.ID, c.name, c.got, c.want)
			}
		}
		name := s.ID
		if name == "" {
			name = "(极光)"
		}
		fmt.Printf("%-14s %6.2f %6.2f %6.2f %6.2f %6.2f   %-11s %-11s %-11s\n",
			name, r[0], r[1], r[2], r[3], r[4], hexOf(p.text), hexOf(p.textMuted), hexOf(p.textFaint))
	}
	fmt.Printf("worst text-token ratio across all skins = %.2f (floors: body %.1f / muted %.1f / faint %.1f)\n",
		worst, contrastText, contrastBody, contrastLarge)
}
