package livemd

import (
	"math"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// growth is the text of a line on its way from the look of one heading, of the
// body or of code, to that of another: its letters grow or shrink to their size,
// slide to their places, and fill in or thin out to their weight. A visual
// line that starts with another letter than before fades out as it was, and in
// as it is.
//
// Its offsets are runes of the line's body, without the lead (lead.go), and
// its places are from the line's text box.
type growth struct {
	// size is how much larger than they are to be the letters were, as a
	// part of that.
	size spring
	// lines are how far below its place the baseline of each visual line
	// was.
	lines []spring
	runes []grownRune
	// from is the line in the look it had, which its letters still have as
	// much as seen: over those they are to be, or under them if light.
	from  *lineView
	seen  spring
	light bool
	other bool // in another font: the letters of one fade over the other's
	gone  []goneRunes
	// bare says the line had no text, or has none now, and down is how far
	// below its place a caret at its start was.
	bare bool
	down float32
}

// grownRune is a rune: the one it was of growth.from, or -1, how far from its
// place it was, and what it lacked of its color.
type grownRune struct {
	was     int
	dx, gap spring
}

// goneRunes are runes of growth.from from start on, of one visual line, that
// fade where they were: each at its x, on the baseline y.
type goneRunes struct {
	start int
	x     []float32
	y     float32
	seen  spring
}

// maxGrown is how long a line may be, in runes, to grow: each frame has its
// letters at another size.
const maxGrown = 100

// pace is how far springs that settle alike are, some time on.
type pace struct{ x, v spring }

func paceAfter(d, settle time.Duration) pace {
	return pace{spring{x: 1}.after(d, settle), spring{v: 1}.after(d, settle)}
}

func (p pace) of(s spring) spring {
	return spring{s.x*p.x.x + s.v*p.v.x, s.x*p.x.v + s.v*p.v.v}
}

// bodyLayout returns the body of a line that is one layout, its first display
// rune, and how far right it is.
func bodyLayout(t lineText) (l *text.Layout, n int, x float32) {
	if h, ok := t.(*hungText); ok {
		n, x = h.n, h.x
	}
	body, _ := bodyOf(t)
	if pl, ok := body.(plainText); ok && len(pl.l.Lines) > 0 {
		l = pl.l
	}
	return l, n, x
}

// runeX returns where rune i of l starts.
func runeX(l *text.Layout, i int) float32 {
	x, _, _ := l.CaretAt(caretBefore(i))
	return x
}

// newGrowth returns the way from old to lv where the look of the line, as a
// heading or as code, changed, or was still changing, or nil.
func (ed *editor) newGrowth(old, lv *lineView) *growth {
	if old.t == nil || ed.still || ed.motion().HardText || old.key.width != lv.key.width || old.key.gen != lv.key.gen ||
		old.info.raw != lv.info.raw || old.info.table != lv.info.table {
		return nil
	}
	coded := old.coded() != lv.coded()
	if !coded && (old.info.code != lv.info.code || old.key.folds || lv.key.folds) {
		return nil
	}
	if coded && (old.key.pic != nil || old.key.grid != nil || lv.key.pic != nil || lv.key.grid != nil || old.opened() < 1 || lv.opened() < 1) {
		return nil
	}
	var on *growth
	var at pace
	if t := old.turn; t != nil {
		into := time.Duration(0)
		if !t.since.IsZero() {
			into = max(ed.c.Now().Sub(t.since), 0)
		}
		on, at = t.grow, paceAfter(into, ed.motion().Settle)
	}
	turned := old.info.heading != lv.info.heading || coded
	if !turned && on == nil {
		return nil
	}
	a, an, ax := bodyLayout(old.t)
	b, _, bx := bodyLayout(lv.t)
	ax += old.left - lv.left
	if a == nil || b == nil {
		return nil
	}
	n0, n1 := utf8.RuneCountInString(a.Params.Text), utf8.RuneCountInString(b.Params.Text)
	if max(n0, n1) > maxGrown {
		return nil
	}

	// The line as it showed: its size, beside that of a, and its baselines.
	was := spring{x: 1}
	base := func(j int) spring { return spring{x: old.above + a.Lines[j].Baseline} }
	if on != nil {
		size := at.of(on.size)
		was = spring{1 + size.x, size.v}
		base = func(j int) spring {
			s := at.of(on.lines[j])
			s.x += old.above + a.Lines[j].Baseline
			return s
		}
	}
	s0, s1 := a.Params.Style, b.Params.Style
	ratio := s0.Size / s1.Size
	size := spring{was.x * ratio, was.v * ratio}
	g := &growth{size: spring{size.x - 1, size.v}, bare: n0 == 0 || n1 == 0, down: ed.caretTop(old) - ed.caretTop(lv)}
	for j, ln := range b.Lines {
		var s spring
		if j < len(a.Lines) {
			s = base(j)
			s.x -= lv.above + ln.Baseline
		} else { // as far below the first as its size has it
			s = g.lines[0]
			down := ln.Baseline - b.Lines[0].Baseline
			s.x += down * g.size.x
			s.v += down * g.size.v
		}
		g.lines = append(g.lines, s)
	}

	// Where rune o showed, and what it lacked of its color.
	place := func(o int) (x, gap spring) {
		x0 := runeX(a, o)
		x = spring{ax + x0*was.x, x0 * was.v}
		var q part
		switch {
		case on != nil:
			q = part{dx: at.of(on.runes[o].dx), gap: at.of(on.runes[o].gap)}
		case old.turn != nil:
			q = old.turn.part(an + o)
			q.dx, q.gap = at.of(q.dx), at.of(q.gap)
		}
		return spring{x.x + q.dx.x, x.v + q.dx.v}, q.gap
	}
	if turned {
		w := *old
		w.turn = nil
		g.from, g.seen, g.light, g.other = &w, spring{x: 1}, s0.Weight < s1.Weight, s0.Family != s1.Family
		if g.other && on != nil && on.other && ed.look.styleOf(on.from.info).Family == s1.Family {
			// Back to the font it still showed some of.
			was := at.of(on.seen)
			g.seen = spring{1 - was.x, -was.v}
		}
	} else {
		g.from, g.seen, g.light, g.other = on.from, at.of(on.seen), on.light, on.other
		for _, q := range on.gone {
			if q.seen = at.of(q.seen); q.seen.x > 0.02 {
				g.gone = append(g.gone, q)
			}
		}
	}
	// from returns which rune of g.from rune o was.
	from := func(o int) int {
		if turned {
			return o
		}
		return on.runes[o].was
	}
	pre, suf := common(a.Params.Text, b.Params.Text)
	// goesOn reports whether rune o goes on as rune i: on its visual line,
	// which, as the look changes, has to start as it did.
	goesOn := func(o, i int) bool {
		j := b.CaretLine(caretBefore(i))
		if a.CaretLine(caretBefore(o)) != j {
			return false
		}
		return !turned || j == 0 || a.Lines[j].Start-o == b.Lines[j].Start-i
	}
	stays := make([]bool, n0)
	last := spring{}
	for i := range n1 {
		o := -1
		switch {
		case i < pre:
			o = i
		case i >= n1-suf:
			o = i - n1 + n0
		}
		r := grownRune{was: -1}
		switch {
		case o < 0:
			r.dx, r.gap.x = last, typedGap // beside the one before it
		case !goesOn(o, i):
			r.gap.x = 1
		default:
			stays[o] = true
			r.was = from(o)
			r.dx, r.gap = place(o)
			x1 := runeX(b, i)
			r.dx.x -= bx + x1*size.x
			r.dx.v -= x1 * size.v
			last = r.dx
		}
		g.runes = append(g.runes, r)
	}
	// Those that do not go on from where they were fade there.
	f, _, _ := bodyLayout(g.from.t)
	for o, stay := range stays {
		w := from(o)
		if stay || w < 0 || n1 == 0 && !ed.deleted {
			continue // or the text went to another line
		}
		x, gap := place(o)
		y := base(a.CaretLine(caretBefore(o))).x
		if n := len(g.gone); n > 0 {
			q := &g.gone[n-1]
			if w == q.start+len(q.x) && q.y == y && f.CaretLine(caretBefore(w)) == f.CaretLine(caretBefore(q.start)) {
				q.x = append(q.x, x.x)
				continue
			}
		}
		g.gone = append(g.gone, goneRunes{start: w, x: []float32{x.x}, y: y, seen: spring{x: 1 - gap.x}})
	}
	return g
}

// caretTop returns where a caret at the start of the text of lv is, in its row.
func (ed *editor) caretTop(lv *lineView) float32 {
	_, y, ch := lv.t.caretAt(caretBefore(0))
	return lv.above + y + (ch-min(ch, ed.look.styleOf(lv.info).Size*1.3))/2
}

// keeps reports whether the text at display rune d of lv, before which the
// caret is, goes on along the visual line it was on.
func (g *growth) keeps(lv *lineView, d int) bool {
	l, n, _ := bodyLayout(lv.t)
	if l == nil {
		return false
	}
	d = max(d-n, 0)
	j := max(0, min(l.CaretLine(caretBefore(d)), len(l.Lines)-1))
	if j == 0 && g.bare {
		return true
	}
	ln := &l.Lines[j]
	for i := min(d, len(g.runes)) - 1; i >= ln.Start; i-- {
		if g.runes[i].was >= 0 {
			return true
		}
	}
	for i := d; i < min(ln.End, len(g.runes)); i++ {
		if g.runes[i].was >= 0 {
			return true
		}
	}
	return false
}

// grown is a growth in one frame.
type grown struct {
	*growth
	lv   *lineView
	l    *text.Layout
	n    int
	x    float32
	at   pace
	k    float32 // how large the letters are, beside what they are to be
	seen float32
}

// grownBy returns the growth of lv d into its turn.
func (ed *editor) grownBy(lv *lineView, d time.Duration) *grown {
	g := &grown{growth: lv.turn.grow, lv: lv, at: paceAfter(d, ed.motion().Settle)}
	g.l, g.n, g.x = bodyLayout(lv.t)
	g.k = 1 + g.at.of(g.size).x
	g.seen = clamp01(g.at.of(g.growth.seen).x)
	return g
}

// below returns how far below its place visual line j is.
func (g *grown) below(j int) float32 { return g.at.of(g.lines[j]).x }

// dx returns how far from where its size puts it rune i is.
func (g *grown) dx(i int) float32 { return g.at.of(g.runes[i].dx).x }

// selection is lineText.selection as the text is now.
func (g *grown) selection(a, b int) []text.Rect {
	var out []text.Rect
	if a < g.n {
		out = g.lv.t.selection(a, min(b, g.n))
		for i := range out {
			out[i].Y += g.below(0)
		}
	}
	g.pieces(a-g.n, b-g.n, func(r text.Rect, _ float32) { out = append(out, r) })
	return out
}

// pieces calls fn with the boxes of runes a to b, and the baseline of each.
func (g *grown) pieces(a, b int, fn func(r text.Rect, base float32)) {
	for j, ln := range g.l.Lines {
		from, to := max(a, ln.Start), min(b, ln.End)
		if from >= to {
			continue
		}
		left, right := g.dx(from), g.dx(to-1)
		if to < ln.End {
			right = g.dx(to)
		}
		base := ln.Baseline + g.below(j)
		for _, r := range g.l.Selection(from, to) {
			if r.Y+r.H <= ln.Y || r.Y >= ln.Y+ln.Height {
				continue
			}
			x := g.x + r.X*g.k + left
			fn(text.Rect{X: x, Y: base + (r.Y-ln.Baseline)*g.k, W: max(g.x+(r.X+r.W)*g.k+right-x, 0), H: r.H * g.k}, base)
		}
	}
}

// drawLineAt paints visual line j of l, k times as large, its baseline at y from
// x on, each rune where and in the color at gives it: from x, and none for a
// rune that is not to show.
func drawLineAt(p *ui.Painter, l *text.Layout, j int, k, x, y float32, at func(i int) (float32, style.Color)) {
	ln := &l.Lines[j]
	p.Transform(ui.Matrix{A: k, D: k, X: x, Y: y}, func() {
		p.TextMoved(l, 0, -ln.Baseline, func(i int) (float32, style.Color) {
			if i < ln.Start || i >= ln.End {
				return 0, style.Color{}
			}
			to, c := at(i)
			return to / k, c
		})
	})
}

// drawGrown paints the text of a line as large, and where, it is by now, its
// text box at (x, y).
func (ed *editor) drawGrown(p *ui.Painter, g *grown, x, y float32, colorAt func(i int, rn *run) style.Color) {
	f, fn, _ := bodyLayout(g.from.t)
	fk := g.k * g.l.Params.Style.Size / f.Params.Style.Size
	is := make([]int, len(g.runes)) // which of the line's runes one of f is
	of := make(map[int]int, len(g.runes))
	for i, r := range g.runes {
		is[i] = -1
		if r.was >= 0 {
			of[r.was] = i
			is[i] = r.was
		}
	}
	// recolored says a letter changes its color on its way.
	recolored := func(o, i int) bool {
		return ed.colorOf(g.from.runAt(fn+o)) != ed.colorOf(g.lv.runAt(g.n+i))
	}
	now := func(j int, solid bool) {
		drawLineAt(p, g.l, j, g.k, x+g.x, y+g.l.Lines[j].Baseline+g.below(j), func(i int) (float32, style.Color) {
			if i >= len(g.runes) {
				return 0, style.Color{}
			}
			a := clamp01(1 - g.at.of(g.runes[i].gap).x)
			if o := is[i]; o >= 0 && (!solid || recolored(o, i)) {
				a *= 1 - g.seen
			}
			return g.dx(i), colorAt(g.n+i, g.lv.runAt(g.n+i)).Alpha(a)
		})
	}
	was := func(j int, solid bool) {
		if g.seen < 0.01 {
			return
		}
		ln := &g.l.Lines[j]
		for q := range f.Lines {
			any := false
			for o := f.Lines[q].Start; o < f.Lines[q].End && !any; o++ {
				i, ok := of[o]
				any = ok && i >= ln.Start && i < ln.End
			}
			if !any {
				continue
			}
			drawLineAt(p, f, q, fk, x+g.x, y+ln.Baseline+g.below(j), func(o int) (float32, style.Color) {
				i, ok := of[o]
				if !ok || i < ln.Start || i >= ln.End {
					return 0, style.Color{}
				}
				a := g.seen
				if solid && !recolored(o, i) {
					a = 1
				}
				a *= clamp01(1 - g.at.of(g.runes[i].gap).x)
				return runeX(g.l, i)*g.k + g.dx(i) - runeX(f, o)*fk, ed.colorOf(g.from.runAt(fn + o)).Alpha(a)
			})
		}
	}
	for _, q := range g.gone {
		a := clamp01(g.at.of(q.seen).x)
		a *= a // gone before the text is over them
		if a < 0.01 {
			continue
		}
		j := f.CaretLine(caretBefore(q.start))
		drawLineAt(p, f, j, fk, x, y-g.lv.above+q.y, func(o int) (float32, style.Color) {
			if o < q.start || o >= q.start+len(q.x) {
				return 0, style.Color{}
			}
			return q.x[o-q.start] - runeX(f, o)*fk, ed.colorOf(g.from.runAt(fn + o)).Alpha(a)
		})
	}
	for j := range g.l.Lines {
		if g.other {
			now(j, false)
			was(j, false)
		} else if g.light {
			was(j, true)
			now(j, false)
		} else {
			now(j, true)
			was(j, false)
		}
	}
	ed.drawGrownLines(p, g, x, y, colorAt)
}

// drawGrownLines paints the lines through and under the text (lines.go).
func (ed *editor) drawGrownLines(p *ui.Painter, g *grown, x, y float32, colorAt func(i int, rn *run) style.Color) {
	if !lined(g.lv.runs) {
		return
	}
	s := p.Scale()
	round := func(v float32) float32 { return float32(math.Round(float64(v*s))) / s }
	size := g.l.Params.Style.Size * g.k
	thick := max(1/s, round(size*lineThick))
	start := 0
	for k := range g.lv.runs {
		rn := &g.lv.runs[k]
		from, to := max(start-g.n, 0), min(rn.end-g.n, len(g.runes))
		start = rn.end
		for (rn.strike || rn.under) && from < to {
			// Those that lack as much of their color.
			gap, end := g.runes[from].gap, from+1
			for end < to && g.runes[end].gap == gap {
				end++
			}
			a := clamp01(1 - g.at.of(gap).x)
			g.pieces(from, end, func(r text.Rect, base float32) {
				fill := func(at float32, c style.Color) {
					p.Fill(ui.Rect{X: x + r.X, Y: round(y + at - thick/2), W: r.W, H: thick}, c, 0)
				}
				if rn.strike {
					fill(base-size*strikeUp, colorAt(g.n+from, rn).Alpha(a))
				}
				if rn.under {
					fill(base+size*underDown, ed.look.LinkLine.Alpha(a))
				}
			})
			from = end
		}
	}
}

// drawMark paints the text of column i of a lead, whose baseline is at y and
// the end of whose text stays where it is, as large as it is by now.
func (g *grown) drawMark(p *ui.Painter, c *column, i int, x, y float32, colorAt func(r int) style.Color) {
	end, ln := runeX(c.l, c.n), &c.l.Lines[0]
	draw := func(l *text.Layout, k, a float32) {
		w := runeX(l, c.n)
		drawLineAt(p, l, 0, k, x+end-w*k, y+ln.Baseline, func(r int) (float32, style.Color) {
			return 0, colorAt(r).Alpha(a)
		})
	}
	f, _ := g.from.t.(*hungText)
	if f == nil || i >= len(f.cols) || f.cols[i].l == nil || f.cols[i].l.Params.Text != c.l.Params.Text {
		draw(c.l, g.k, 1)
		return
	}
	was := f.cols[i].l
	fk := g.k * c.l.Params.Style.Size / was.Params.Style.Size
	if g.light {
		draw(was, fk, 1)
		draw(c.l, g.k, 1-g.seen)
	} else {
		draw(c.l, g.k, 1)
		draw(was, fk, g.seen)
	}
}
