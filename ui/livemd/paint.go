package livemd

import (
	"math"
	"slices"
	"sort"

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
	defer ed.pass()()
	lv := ed.view(i, r.W)
	if ct := chunksOf(lv.t); ct != nil && ct.rest != nil {
		v := p.Visible()
		ct.layDown(v.Y + v.H - r.Y - lv.above)
	}
	ed.stats.painted++
	ed.still = p.ReduceMotion()
	k := ed.paintKeyOf(i, lv)
	lv.shown, lv.asked = k, false
	lk := &ed.look
	x, y := r.X+lv.left, r.Y+lv.above
	if ed.gap >= 0 {
		defer ed.drawGap(p, i, lv, r)
	}
	open, out := lv.opened(), float32(0) // out: how far from its place its text is
	// How far the line is on its way from its last layout, if it is.
	tr, togo := lv.turn, float32(0)
	var parts []part
	edge := float32(0) // where the lines below show
	if tr != nil {
		if tr.since.IsZero() {
			tr.since = p.Now().Add(-motionStep)
			tr.from.turn = nil // which its start took over
		}
		settle, d := ed.motion().Settle, p.Now().Sub(tr.since)
		if togo = (spring{x: 1}).after(d, settle).x; d > 2*settle || p.ReduceMotion() {
			tr, lv.turn = nil, nil
		} else {
			edge = ed.rollEdge(lv, tr.from.h, togo)
			for _, q := range tr.parts {
				if q = q.after(d, settle); q.roll != 0 {
					q.gap.x = 1 - q.come(edge)
				}
				parts = append(parts, q)
			}
			p.AnimationFrame()
		}
	}
	// selection returns where display runes a to b are by now.
	selection, size := lv.t.selection, lk.styleOf(lv.info).Size
	var grow *grown
	if tr != nil && tr.grow != nil {
		grow = ed.grownBy(lv, p.Now().Sub(tr.since))
		selection, size = grow.selection, size*grow.k
	}
	come := float32(1) // how much of it is seen
	if tr != nil && tr.was > 0 {
		come = 1 - tr.was*togo
		ed.drawWas(p, i, tr.from, r, tr.was*togo*togo)
	}
	if ed.roleOf(i, lv) != noCode {
		if ed.codeOnWay(p.Now()) {
			ed.drawCodeWhole(p, i, lv, r)
			var seen float32
			out, seen = ed.comesWith(i, lv, p.Now())
			y += out
			come *= seen
			p.AnimationFrame()
		} else if lv.info.code != noCode {
			ed.drawCode(p, lv, r)
		}
	}
	if lv.key.pic != nil {
		ed.drawPicture(p, lv, k.pic, r, come)
	}
	if lv.key.grid != nil && open < 1 {
		ed.drawGrid(p, i, lv, k, r, come*(1-open))
	}
	if open == 0 {
		return
	}
	hung, _ := lv.t.(*hungText)
	if hung != nil {
		ed.drawBars(p, hung, ui.Rect{X: r.X, Y: r.Y + lv.key.space, W: r.W, H: r.H - lv.key.space}, x)
	}
	rule := lv.ruled()
	if tr != nil {
		rule += tr.rule.after(p.Now().Sub(tr.since), ed.motion().Settle).x
	}
	if rule > 0 {
		in := float32(0)
		if hung != nil {
			in = hung.x
		}
		ed.drawRule(p, lv, x+in, y, x+ed.column(r.W), rule*come*open)
	}
	// What is behind code.
	if tr != nil && tr.was == 0 {
		ed.drawBacks(p, tr, parts, x, y)
	}
	start := 0
	for _, rn := range lv.runs {
		if rn.bg.IsSet() {
			if grow != nil && grow.other {
				rn.bg = rn.bg.Alpha(1 - grow.seen)
			}
			for from := start; from < rn.end; {
				// With the text over it, which goes by visual lines.
				end, dx, wider, a := rn.end, float32(0), float32(0), float32(1)
				if tr != nil && len(parts) > 0 {
					q := partAt(parts, from)
					if dx = q.dx.x; q.crossed {
						end, a = min(end, q.end), clamp01(1-q.gap.x)
					} else if k := slices.IndexFunc(parts, func(q part) bool { return q.end > from && q.crossed }); k > 0 {
						end = min(end, parts[k-1].end)
					}
					if !q.crossed {
						a = 1 - q.lacks(dressBack)
						wider = partAt(parts, end-1).dx.x - dx
					}
				}
				boxes := selection(from, end)
				for i, s := range boxes {
					w := s.W
					if i == len(boxes)-1 {
						w += wider
					}
					ed.drawBack(p, &rn, x+s.X+dx, y+s.Y, w, s.H, a)
				}
				from = end
			}
		}
		start = rn.end
	}
	found, current := ed.found(i, lv), match{}
	for _, m := range found {
		c := lk.Match
		if m.current {
			c, current = lk.MatchCurrent, m
		}
		for _, s := range selection(m.start, m.end) {
			h := min(s.H, size*1.45)
			p.Fill(ui.Rect{X: x + s.X - 1, Y: y + s.Y + (s.H-h)/2, W: s.W + 2, H: h}, c, 3)
		}
	}
	// colorAt returns the color of display rune i, of run rn or nil.
	colorAt := func(i int, rn *run) style.Color {
		if a := open * come; a < 1 {
			return ed.colorOf(rn).Alpha(a)
		}
		if i >= current.start && i < current.end {
			return lk.MatchText
		}
		return ed.colorOf(rn)
	}
	if (k.selA < k.selB || k.nl) && !current.current {
		sel := lk.Selection
		if k.dim {
			sel = style.Palette.Text.Alpha(0.12)
		}
		boxes := selection(k.selA, k.selB)
		for i, s := range boxes {
			// With the text on its way at both ends.
			if len(parts) > 0 && k.selA < k.selB {
				if i == 0 {
					dx := partAt(parts, k.selA).dx.x
					s.X, s.W = s.X+dx, s.W-dx
				}
				if i == len(boxes)-1 {
					s.W += partAt(parts, k.selB-1).dx.x
				}
			}
			c := sel
			if tr != nil && tr.came[0] < tr.came[1] && k.selA >= tr.came[0] && k.selB <= tr.came[1] {
				in := part{gap: spring{x: togo}, roll: rolls, y: s.Y, h: s.H}
				c = c.Alpha(in.come(edge))
			}
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y, W: max(s.W, 0), H: s.H}, c, 0)
		}
		if k.nl && laid(lv.t, lv.displayLen()-1) {
			// The newline selected, as a space after the line.
			cx, cy, ch := ed.caretAt(lv, lv.displayLen(), text.Upstream)
			p.Fill(ui.Rect{X: x + cx, Y: y + cy, W: lk.size * 0.35, H: ch}, sel, 0)
		}
	}
	if hung != nil {
		marks, in, box, tick := float32(0), float32(0), lv.boxed(), lv.ticked()
		if lv.key.lead {
			marks = 1
		}
		if tr != nil && tr.lead {
			marks = abs32(marks - max(0, min(togo, 1)))
		}
		if tr != nil {
			since, settle := p.Now().Sub(tr.since), ed.motion().Settle
			in = tr.in.after(since, settle).x
			box = clamp01(box + tr.box.after(since, settle).x)
			tick = clamp01(tick + tr.tick.after(since, settle).x)
		}
		down := float32(0)
		if grow != nil {
			down = grow.below(0)
		}
		ed.drawLead(p, hung, grow, marks, in, box, tick, x, y+down)
	}
	if grow != nil {
		ed.drawGrown(p, grow, x, y, colorAt)
	} else if tr != nil && tr.was == 0 {
		ed.drawStrips(p, tr, x, y, edge)
		ed.drawGhosts(p, tr, x, y)
		ed.drawTurn(p, lv, tr, parts, togo, x, y, colorAt)
	} else {
		lv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
			p.TextColored(l, x+lx, y+ly, lk.Text, func(c int) (style.Color, bool) {
				return colorAt(r0+c, lv.runAt(r0+c)), true
			})
			ed.drawLines(p, l, x+lx, y+ly, r0, lv.runs, lk.styleOf(lv.info).Size, func(i int, rn *run) linePiece {
				end := rn.end
				for _, cut := range [...]int{current.start, current.end} {
					if i < cut {
						end = min(end, cut)
					}
				}
				return linePiece{end, 0, open * come, colorAt(i, rn)}
			})
		})
	}
	if ed.text.Len() == 0 && ed.compose == "" && ed.opts.Placeholder != "" {
		pl := ed.ts.Layout(text.Params{Text: ed.opts.Placeholder, Style: lk.lineStyle(0), Width: max(r.W-2*lv.left, 1), Indent: ed.firstIndent(lv.info)})
		p.Text(pl, x, y, lk.Muted)
	}
	// What an input method composes, underlined.
	if at, n := lv.composed(); n > 0 {
		for _, s := range selection(at, at+n) {
			p.Fill(ui.Rect{X: x + s.X, Y: y + s.Y + s.H - 2, W: s.W, H: 1}, lk.Text, 0)
		}
	}
	ed.drawLeft(id, p, r)
	if k.caret >= 0 && laid(lv.t, lv.display(k.caret)) {
		cx, cy, h := ed.shownCaret(i, lv)
		dx, dy, moving := ed.slideTo(p, id, cx, cy)
		if grow != nil {
			h *= grow.k
		}
		ed.slide.h = h
		c := lk.Caret
		if a := ed.arriving(p.Now()); a > 0 && !p.ReduceMotion() {
			c, moving = c.Alpha(1-a), true
		}
		if moving {
			p.AnimationFrame()
		}
		if tr != nil && tr.came[0] < tr.came[1] {
			c = c.Alpha(roomFor(cy-lv.above, h, edge)) // with the text it is in
		}
		// A wide one is centered on the line between the letters.
		w, radius := lk.caretShape()
		p.Caret(ui.Rect{X: r.X + cx + dx - (w-1)/2, Y: r.Y + cy + dy + out, W: w, H: h}, c, radius, ed.blinkSince, breath)
	}
}

// paintKeyOf returns what line i paints of the selection, the caret and
// the focus.
func (ed *editor) paintKeyOf(i int, lv *lineView) paintKey {
	k := paintKey{caret: -1}
	if s := ed.searching(); s != nil {
		k.found = s.gen.Peek() + 1
	}
	a, z := ed.selection()
	ps := ed.text.paraStart(i)
	pe := ps + lv.info.runes
	if a != z && a <= pe && z >= ps {
		k.selA, k.selB = lv.display(max(a, ps)-ps), lv.display(min(z, pe)-ps)
		k.nl = z > pe && i < ed.text.ParagraphCount()-1
		// Without the focus the selection shows in gray.
		k.dim = !ed.focused
		k.pic = lv.key.pic != nil && a <= ps && z >= pe
	}
	// Where the source is folded away as the document opens there is no place
	// for the caret.
	if away := ed.quiet && lv.key.folds; !away && ed.focused && !ed.readOnly && a == z && ed.caret >= ps && ed.caret <= pe && ed.blinkOn && (ed.active == nil || ed.active.Peek()) {
		k.caret = ed.caret - ps
	}
	return k
}

// drawTurn paints the text of a line on its way, togo of it left: the marks
// that hide where they were, and then the text, each rune as far from its
// place as its part is.
func (ed *editor) drawTurn(p *ui.Painter, lv *lineView, tr *turn, parts []part, togo, x, y float32, colorAt func(i int, rn *run) style.Color) {
	if len(tr.out) > 0 {
		from, a := tr.from, togo*togo // gone before the text is over them
		from.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
			p.TextMoved(l, x+lx, y+ly, func(c int) (float32, style.Color) {
				for _, o := range tr.out {
					if i := r0 + c; i >= o[0] && i < o[1] {
						return 0, ed.colorOf(from.runAt(i)).Alpha(a)
					}
				}
				return 0, style.Color{}
			})
		})
	}
	ed.drawLayers(p, tr, parts, x, y, true)
	defer ed.drawLayers(p, tr, parts, x, y, false)
	// The part and the run of the last rune painted, mostly the next's.
	k, r := 0, 0
	lv.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		p.TextMoved(l, x+lx, y+ly, func(c int) (float32, style.Color) {
			i := r0 + c
			k = seek(k, len(parts), i, func(k int) int { return parts[k].end })
			r = seek(r, len(lv.runs), i, func(r int) int { return lv.runs[r].end })
			var at part
			if k < len(parts) {
				at = parts[k]
			}
			var rn *run
			if r < len(lv.runs) {
				rn = &lv.runs[r]
			}
			col := colorAt(i, rn)
			if a := clamp01(1-at.gap.x) * clamp01(at.letters().x); a < 1 {
				col = col.Alpha(a)
			}
			return at.dx.x, col
		})
		ed.drawLines(p, l, x+lx, y+ly, r0, lv.runs, ed.look.styleOf(lv.info).Size, func(i int, rn *run) linePiece {
			at, a := part{end: rn.end}, float32(1)
			if k := sort.Search(len(parts), func(k int) bool { return parts[k].end > i }); k < len(parts) {
				at = parts[k]
				a = max(0, min(1-at.gap.x, 1))
			}
			c := colorAt(i, rn)
			if a := a * (1 - at.lacks(dressStrike)); a < 1 {
				c = c.Alpha(a)
			}
			return linePiece{at.end, at.dx.x, a * (1 - at.lacks(dressUnder)), c}
		})
	})
}

// drawGhosts draws what was deleted, as far as nothing closed over it.
func (ed *editor) drawGhosts(p *ui.Painter, tr *turn, x, y float32) {
	settle, d := ed.motion().Settle, p.Now().Sub(tr.since)
	edge := float32(math.MaxFloat32)
	for _, g := range slices.Backward(tr.ghosts) {
		g = g.after(d, settle)
		edge = min(edge, g.x+g.edge.x)
		a := max(0, min(g.seen.x, 1))
		left := g.left + g.dx.x - g.h/4 // room for what leans out of its place
		if a == 0 || edge <= left {
			continue
		}
		p.Clip(ui.Rect{X: x + left, Y: y + g.y, W: edge - left, H: g.h}, 0, func() {
			p.TextMoved(g.l, x+g.lx, y+g.ly, func(c int) (float32, style.Color) {
				i := g.r0 + c
				if i < g.start || i >= g.end {
					return 0, style.Color{}
				}
				return g.dx.x, ed.colorOf(runAt(g.runs, i)).Alpha(a)
			})
			ed.drawLines(p, g.l, x+g.lx, y+g.ly, g.r0, g.runs, g.l.Params.Style.Size, func(i int, rn *run) linePiece {
				switch {
				case i < g.start:
					return linePiece{end: g.start}
				case i >= g.end:
					return linePiece{end: rn.end}
				}
				return linePiece{g.end, g.dx.x, a, ed.colorOf(rn).Alpha(a)}
			})
		})
	}
}

// seek returns the first of n pieces that ends after i, end giving where
// each does, or n; it starts from k, near it.
func seek(k, n, i int, end func(k int) int) int {
	for k > 0 && end(k-1) > i {
		k--
	}
	for k < n && end(k) <= i {
		k++
	}
	return k
}

// colorOf returns the color of a run, or the text's for nil.
func (ed *editor) colorOf(rn *run) style.Color {
	if rn != nil {
		return rn.color
	}
	return ed.look.Text
}
