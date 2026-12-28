package livemd

import (
	"math"
	"slices"
	"sort"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// A sentence or more that an edit puts in a line, or takes out of it, comes and
// goes with the lines below: as they make room for it, it shows a visual line
// at a time, and it is gone as they close over it, so that nothing is ever over
// anything else. Where text comes to where other text was, that goes first.

const (
	// maxRolled is how many runes an edit may put in, or take out, for them to
	// come and go so, and rolledLines how many lines' height those below then
	// go at most.
	maxRolled   = 200
	rolledLines = 8
)

// roll says how what a part is comes.
type roll uint8

const (
	rolls     roll = iota + 1 // as far as the lines below made room
	rollsLate                 // and after what was there
)

// come returns how much of its color p has, the lines below being at edge.
func (p *part) come(edge float32) float32 {
	if p.roll == 0 {
		return clamp01(1 - p.gap.x)
	}
	return p.shade() * roomFor(p.y, p.h, edge)
}

// shade is come with room for all of it.
func (p *part) shade() float32 {
	seen := clamp01(1 - p.gap.x)
	switch p.roll {
	case rolls:
		seen = min(seen*1.5, 1)
	case rollsLate:
		seen *= seen
	}
	return seen
}

// roomFor returns how much of a visual line at y, h high, shows with the lines
// below at edge.
func roomFor(y, h, edge float32) float32 {
	if h <= 0 {
		return 1
	}
	if a := (edge - y) / h; a < 0.99 {
		return clamp01(a)
	}
	return 1
}

// rollEdge returns where, in the text of lv, the line below it shows, or an end
// to its row that goes as that would, togo of the way from the row's height
// before being left.
func (ed *editor) rollEdge(lv *lineView, was, togo float32) float32 {
	if i, ok := ed.index(lv.id); ok && lv.el.Valid() {
		next := ed.tail
		if i+1 < len(ed.ids) {
			next = ui.Element{}
			if at := ed.madeRow(i + 1); at != nil {
				next = at.el
			}
		}
		if next.Valid() {
			if b := next.Bounds(); b.Y > lv.el.Bounds().Y {
				return b.Y - lv.el.Bounds().Y - lv.above
			}
		}
	}
	return lv.h + (was-lv.h)*togo - lv.above
}

// rolledChange reports whether c, from the text old to now, is one that rolls.
func rolledChange(old, now source, c change) bool {
	gone, came := c.oldEnd-c.start, c.newEnd-c.start
	return max(gone, came) > maxTyped && max(gone, came) <= 2*maxRolled && // with its marks
		old.paraAt(c.start) == old.paraAt(c.oldEnd) && now.paraAt(c.start) == now.paraAt(c.newEnd)
}

// extent is runes on a visual line at y: from x0 to x1.
type extent struct{ y, x0, x1 float32 }

// visualLines calls fn with display runes a to b of t, a visual line at a time.
func visualLines(t lineText, a, b int, fn func(a, b int, y, h float32, at extent)) {
	for a < b {
		_, end, y, h := t.line(caretBefore(a))
		if end = min(end, b); end <= a {
			end = b
		}
		x0, _, _ := t.caretAt(caretBefore(a))
		x1, _, _ := t.caretAt(text.CaretPosition{Index: end, Affinity: text.Upstream})
		fn(a, end, y, h, extent{y, min(x0, x1), max(x0, x1)})
		a = end
	}
}

// meets returns where any of es are on the visual line of at, and whether they
// are over it.
func (ed *editor) meets(lv *lineView, es []extent, at extent) (x0, x1 float32, ok bool) {
	x0, x1 = math.MaxFloat32, -math.MaxFloat32
	for _, e := range es {
		if ed.sameLine(lv, e.y, at.y) {
			x0, x1 = min(x0, e.x0), max(x1, e.x1)
		}
	}
	return x0, x1, min(x1, at.x1)-max(x0, at.x0) > 0.5
}

// split calls fn with runes a to b, all on a visual line of t, in up to three
// pieces: those before x0, those from there to x1, which it says, and the others.
func split(t lineText, a, b int, x0, x1 float32, fn func(a, b int, in bool)) {
	past := func(from int, x float32) int {
		return from + sort.Search(b-from, func(k int) bool {
			at, _, _ := t.caretAt(text.CaretPosition{Index: from + k + 1, Affinity: text.Upstream})
			return at > x+0.5
		})
	}
	p := past(a, x0)
	q := p
	if p < b {
		if q = past(p, x1-1); q < b {
			if at, _, _ := t.caretAt(caretBefore(q)); at < x1-0.5 {
				q++
			}
		}
	}
	for _, s := range [...]struct {
		a, b int
		in   bool
	}{{a, p, false}, {p, q, true}, {q, b, false}} {
		if s.a < s.b {
			fn(s.a, s.b, s.in)
		}
	}
}

// rolls reports whether an edit that took gone runes of old out, and put came in
// lv, has them go and come with the lines below.
func (ed *editor) rolls(old, lv *lineView, gone, came int) bool {
	n := max(gone, came)
	return n > maxTyped && n <= maxRolled && !ed.joined && old.key.compose == "" && lv.key.compose == "" && !ed.motion().HardText && !ed.still
}

// rolled has tr, the way from old to lv, take display runes o0 to o1 of old out,
// and have d0 to d1 of lv come, with the lines below, if they are many but not
// too many. What stays went through slideParts and cross.
func (ed *editor) rolled(tr *turn, old, lv *lineView, o0, o1, d0, d1 int) {
	gone, came := o1-o0, d1-d0
	if !ed.rolls(old, lv, gone, came) {
		return
	}
	if came == 0 && ed.oneLine(old, lv, o0, o1) {
		return // the text after it closes over it, or the caret (fadeDeleted)
	}
	// What comes to each visual line, and what leaves it or moves on it.
	var comes, leaves []extent
	many := came > maxTyped
	if many {
		visualLines(lv.t, d0, d1, func(_, _ int, _, _ float32, at extent) { comes = append(comes, at) })
	}
	visualLines(old.t, o0, o1, func(_, _ int, _, _ float32, at extent) { leaves = append(leaves, at) })
	for _, m := range ed.moves {
		if !m.crosses && abs32(m.x1-m.x0) < 0.5 {
			continue
		}
		e0, _, _ := old.t.caretAt(text.CaretPosition{Index: m.o + m.e - m.d, Affinity: text.Upstream})
		e1, _, _ := lv.t.caretAt(text.CaretPosition{Index: m.e, Affinity: text.Upstream})
		if m.crosses {
			leaves = append(leaves, extent{m.y0, m.x0, e0})
			comes = append(comes, extent{m.y1, m.x1, e1})
		} else {
			on := extent{m.y1, min(m.x0, m.x1), max(e0, e1)}
			leaves, comes = append(leaves, on), append(comes, on)
		}
	}
	// What comes, in order. The text the edit moved comes as one: after what
	// was there, if any of it is over any.
	how := rolls
	for _, m := range ed.moves {
		if !m.crosses {
			continue
		}
		x1, _, _ := lv.t.caretAt(text.CaretPosition{Index: m.e, Affinity: text.Upstream})
		if _, _, ok := ed.meets(lv, leaves, extent{m.y1, m.x1, x1}); ok {
			how = rollsLate
			break
		}
	}
	var ps []part
	moves := func(before bool) {
		for _, m := range ed.moves {
			if m.crosses && m.d < d0 == before {
				_, _, y, h := lv.t.line(caretBefore(m.d))
				ps = append(ps, part{from: m.d, end: m.e, gap: spring{x: 1}, roll: how, y: y, h: h, crossed: true})
			}
		}
	}
	moves(true)
	if many {
		visualLines(lv.t, d0, d1, func(a, b int, y, h float32, at extent) {
			x0, x1, ok := ed.meets(lv, leaves, at)
			if !ok {
				x0, x1 = at.x1+1, at.x1+1
			}
			split(lv.t, a, b, x0, x1, func(a, b int, in bool) {
				p := part{end: b, gap: spring{x: 1}, roll: rolls, y: y, h: h, from: a}
				if in {
					p.roll = rollsLate
				}
				ps = append(ps, p)
			})
		})
		tr.came = [2]int{d0, d1}
	}
	moves(false)
	tr.take(ps)
	// What leaves with the text that stays, and what the edit took.
	ms := ed.moves
	var ls []*text.Layout
	old.t.each(func(l *text.Layout, _, _ float32, _ int) { ls = append(ls, l) })
	for i := range tr.strips {
		s := &tr.strips[i]
		if !slices.Contains(ls, s.l) {
			continue // from a turn before
		}
		for k := range s.at {
			c := &s.at[k]
			j := sort.Search(len(ms), func(j int) bool { return ms[j].o+ms[j].e-ms[j].d > c.start })
			if j == len(ms) || !ms[j].crosses {
				continue
			}
			_, _, y, h := old.t.line(caretBefore(c.start))
			at := extent{y, ms[j].x0, ms[j].x0}
			at.x1, _, _ = old.t.caretAt(text.CaretPosition{Index: c.end, Affinity: text.Upstream})
			c.goes, c.y, c.h = 2, y, h
			if _, _, ok := ed.meets(lv, comes, at); ok {
				c.goes = 3
			}
		}
	}
	var out []crossed
	into, settle := old.into(ed), ed.motion().Settle
	picked := old.shown.selA <= o0 && old.shown.selB >= o1
	visualLines(old.t, o0, o1, func(a, b int, y, h float32, at extent) {
		x0, x1, ok := ed.meets(lv, comes, at)
		if !ok {
			x0, x1 = at.x1+1, at.x1+1
		}
		split(old.t, a, b, x0, x1, func(a, b int, in bool) {
			for a < b {
				c := crossed{start: a, end: b, y: y, h: h, seen: spring{x: 1}, goes: 1, taken: true, picked: picked}
				if in {
					c.goes = 3
				}
				if w := old.turn; w != nil {
					q := w.part(a)
					if q.end > a {
						c.end = min(b, q.end)
					}
					q = q.after(into, settle)
					c.dx = q.dx
					c.seen.x = float32(math.Pow(float64(q.shade()), 1/float64(c.goes)))
				}
				a = c.end
				out = append(out, c)
			}
		})
	})
	if came > 0 && !many {
		// Text typed over it is there at once.
		visualLines(lv.t, d0, d1, func(_, _ int, _, _ float32, at extent) { out = ed.without(out, old, lv, at) })
	}
	tr.leave(old, out)
}

// without returns what of out, runes of old, is not over at.
func (ed *editor) without(out []crossed, old, lv *lineView, at extent) []crossed {
	var keep []crossed
	for _, c := range out {
		if !ed.sameLine(lv, c.y, at.y) {
			keep = append(keep, c)
			continue
		}
		split(old.t, c.start, c.end, at.x0, at.x1, func(a, b int, in bool) {
			if !in {
				c := c
				c.start, c.end = a, b
				keep = append(keep, c)
			}
		})
	}
	return keep
}

// oneLine reports whether display runes a to b of old, deleted, were on a visual
// line that the text around them stays on (newGhost).
func (ed *editor) oneLine(old, lv *lineView, a, b int) bool {
	_, y0, _ := old.t.caretAt(caretBefore(a))
	_, y1, _ := old.t.caretAt(text.CaretPosition{Index: b, Affinity: text.Upstream})
	_, y, _ := lv.t.caretAt(text.CaretPosition{Index: a, Affinity: text.Upstream})
	for _, m := range ed.moves {
		if m.o == b && m.crosses {
			return false
		}
	}
	return y0 == y1 && y == y0
}

// take has the runes of ps, in order, be as those parts say in place of what tr
// says, but for how far from their place they are.
func (tr *turn) take(ps []part) {
	if len(ps) == 0 {
		return
	}
	var parts []part
	k, at := 0, 0
	for _, p := range tr.parts {
		for at < p.end {
			for k < len(ps) && ps[k].end <= at {
				k++
			}
			q := p
			switch {
			case k == len(ps):
			case at < ps[k].from:
				q.end = min(p.end, ps[k].from)
			default:
				q = ps[k]
				q.dx, q.crossed = p.dx, p.crossed
				q.end = min(p.end, ps[k].end)
			}
			parts = append(parts, q)
			at = q.end
		}
	}
	tr.parts = parts
}

// leave adds out, runes of old in order, to what still shows where it was.
func (tr *turn) leave(old *lineView, out []crossed) {
	if len(out) == 0 {
		return
	}
	old.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		end := r0 + utf8.RuneCountInString(l.Params.Text)
		for len(out) > 0 && out[0].end <= r0 {
			out = out[1:] // marks of its lead, which are not in the text
		}
		n := sort.Search(len(out), func(k int) bool { return out[k].start >= end })
		if n > 0 {
			out[0].start = max(out[0].start, r0)
			tr.strips = append(tr.strips, strip{l: l, runs: old.runs, r0: r0, lx: lx, ly: ly, at: out[:n:n]})
			out = out[n:]
		}
	})
}
