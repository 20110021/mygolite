package livemd

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// draw paints line id in r, its row's box: the selection, its text, the
// composition and the caret.
func (ed *editor) draw(id uint64, p *ui.Painter, r ui.Rect) {
	i, ok := ed.index(id)
	if !ok {
		return
	}
	lv := ed.view(i, r.W)
	ed.stats.painted++
	k := ed.paintKeyOf(i, lv)
	lv.shown = k
	lk := &ed.look
	x, y := r.X+lv.left, r.Y+lv.above
	// What is behind code.
	start := 0
	for _, rn := range lv.runs {
		if rn.bg.IsSet() {
			for _, s := range lv.t.selection(start, rn.end) {
				h := min(s.H, lk.size*1.45)
				p.Fill(ui.Rect{X: x + s.X - 1, Y: y + s.Y + (s.H-h)/2, W: s.W + 2, H: h}, rn.bg, rn.radius)
			}
		}
		start = rn.end
	}
	if k.selA < k.selB || k.nl {
		sel := lk.Selection
		if k.dim {
			sel = style.Palette.Text.Alpha(0.12)
		}
		for _, s := range lv.t.selection(k.selA, k.selB) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y, W: s.W, H: s.H}, sel, 0)
		}
		if k.nl {
			// The newline selected, as a space after the line.
			cx, cy, ch := ed.caretAt(lv, lv.displayLen(), text.Upstream)
			p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: lk.size * 0.35, H: ch}, sel, 0)
		}
	}
	lv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		p.TextColored(l, x+lx, y+ly, lk.Text, func(c int) (style.Color, bool) {
			if rn := lv.runAt(r0 + c); rn != nil {
				return rn.color, true
			}
			return style.Color{}, false
		})
	})
	if ed.text.Len() == 0 && ed.compose == "" && ed.opts.Placeholder != "" {
		pl := ed.ts.Layout(text.Params{Text: ed.opts.Placeholder, Style: lk.lineStyle(0), Width: max(r.W-2*lv.left, 1)})
		p.Text(pl, x, y, lk.Muted)
	}
	// What an input method composes, underlined.
	if at, n := lv.composed(); n > 0 {
		for _, s := range lv.t.selection(at, at+n) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y + s.H - 2, W: s.W, H: 1}, lk.Text, 0)
		}
	}
	if k.caret >= 0 {
		cx, cy, ch := ed.caretIn(i, lv)
		// As high as the text, not as its line.
		h := min(ch, lk.lineStyle(lv.info.heading).Size*1.3)
		p.Caret(ui.Rect{X: x + cx, Y: y + cy + (ch-h)/2, W: max(1/p.Scale(), 1), H: h}, lk.Caret, 0, ed.blinkSince, breath)
	}
}

// paintKeyOf returns what line i paints of the selection, the caret and
// the focus.
func (ed *editor) paintKeyOf(i int, lv *lineView) paintKey {
	k := paintKey{caret: -1}
	a, z := ed.selection()
	ps := ed.text.paraStart(i)
	pe := ps + lv.info.runes
	if a != z && a <= pe && z >= ps {
		k.selA, k.selB = lv.display(max(a, ps)-ps), lv.display(min(z, pe)-ps)
		k.nl = z > pe && i < ed.text.ParagraphCount()-1
		// Without the focus the selection shows in gray.
		k.dim = !ed.focused
	}
	if ed.focused && !ed.opts.ReadOnly && a == z && ed.caret >= ps && ed.caret <= pe && ed.blinkOn && (ed.active == nil || ed.active.Peek()) {
		k.caret = ed.caret - ps
	}
	return k
}
