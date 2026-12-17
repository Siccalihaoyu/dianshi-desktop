package main

import (
	"github.com/egoist/mygo/ui"
)

// shelfState is the scroll position of one horizontal shelf. Keeping it on the
// app lets the arrow buttons move content the frame already laid out, and lets
// the shelf remember where it was across rebuilds.
func (a *app) shelfState(key string) *ui.ScrollState {
	if a.shelves == nil {
		a.shelves = map[string]*ui.ScrollState{}
	}
	st, ok := a.shelves[key]
	if !ok {
		st = &ui.ScrollState{}
		a.shelves[key] = st
	}
	return st
}

// shelfArrows are the ‹ › pair beside a shelf header. A shelf that is wider
// than the window is never a dead end again: these page it left and right.
func (a *app) shelfArrows(c *ui.Context, p appPalette, key string, st *ui.ScrollState, step float32) {
	shelfArrow(c, p, key+"-prev", "‹", "往前看", st, -step)
	shelfArrow(c, p, key+"-next", "›", "往后看", st, step)
}

func shelfArrow(c *ui.Context, p appPalette, key, glyph, tip string, st *ui.ScrollState, delta float32) {
	btn := ui.Row(c.Key(key)).Size(24, 24).Shrink(0).Radius(7).Center().
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip)
	bg := ui.Transparent
	fg := p.textMuted
	if btn.Hovered() {
		bg = p.controlHover
		fg = p.text
	}
	btn.Background(btn.AnimateColor("shelf-arrow-bg", bg, animColor)).Border(1, p.border)
	animFg := btn.AnimateColor("shelf-arrow-fg", fg, animColor)
	applyPressPose(btn)
	btn.Children(func() {
		ui.Text(c, glyph).FontSize(15).TextColor(animFg).SingleLine().PassThrough()
	})
	if btn.Clicked() {
		next := st.X + delta
		if next < 0 {
			next = 0
		}
		if next > st.MaxX {
			next = st.MaxX
		}
		st.ScrollTo(next, 0, ui.Smooth)
	}
}
