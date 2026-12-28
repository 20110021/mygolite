package livemd

import (
	"math"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What an edit takes to another visual line of its paragraph. Each visual line
// goes as a strip does: what comes to it comes in beside the text that was on
// it, as far from its place as that is, and fades in; what leaves it goes on
// with that text, past the edge of the line, and fades out. So no letter is
// ever over another. Where much text came the strip would go far, over what
// came: there it fades out where it was, and in where it is.

// crossed is display runes start to end of a line as it was, which went to
// another visual line, still showing on the one at y.
type crossed struct {
	start, end int
	y          float32
	// to is how far from where they were the text beside them goes, or 0 with
	// none beside them, and dx how far from there they are.
	to float32
	dx spring
	// seen is how much of their color they have.
	seen spring
	// alone says that no text goes with them.
	alone bool
	// goes, unless 0, is how fast it goes with the lines below, by what power
	// of seen, and h how high its visual line is; taken says that the edit took
	// it, and picked that it was selected then (roll.go).
	goes          uint8
	h             float32
	taken, picked bool
}

func (c crossed) after(d, settle time.Duration) crossed {
	c.dx, c.seen = c.dx.after(d, settle), c.seen.after(d, settle)
	return c
}

// strip is what crossed of the text of a layout, in order, where that was.
type strip struct {
	l      *text.Layout
	runs   []run
	r0     int // l's first display rune, in the line it was in
	lx, ly float32
	at     []crossed
}

// maxPush is how far, in ems, the text goes to make room for what came before
// it: further, it does not go but fades.
const maxPush = 12

// maxStrips is how many layouts' runes cross at once, as a key repeats.
const maxStrips = 8

// moved is display runes from d on, all on a visual line and those that were
// on one, from o on: where both start, and where they still were then.
type moved struct {
	d, e, o        int
	x0, y0, x1, y1 float32
	was            part
	crosses        bool // to another visual line, or too far on theirs
	part           int  // theirs in the turn
}

// cross completes tr, the way from old to lv, whose text slideParts went
// through: what went to another visual line goes with the text beside it.
func (ed *editor) cross(tr *turn, old, lv *lineView) {
	ms, most := ed.moves, ed.maxPush(lv)
	var out []crossed
	for i := range ms {
		m := &ms[i]
		if !m.crosses {
			continue
		}
		up := m.y1 < m.y0
		// goes on with the runes before, from the same line to the same.
		goes := i > 0 && ms[i-1].crosses && ms[i-1].e == m.d && ms[i-1].y0 == m.y0 && ms[i-1].y1 == m.y1
		// How far from its place it comes in.
		p := &tr.parts[m.part]
		before := func(t lineText, i int, y float32) (float32, bool) {
			x, at, _ := t.caretAt(text.CaretPosition{Index: i, Affinity: text.Upstream})
			return x, i > 0 && ed.sameLine(lv, at, y)
		}
		if up {
			if goes {
				p.dx = tr.parts[ms[i-1].part].dx
			} else if x, ok := before(old.t, m.o, m.y1); ok {
				// After the text that ended the line.
				if w := old.turn; w != nil {
					p.dx = w.part(m.o-1).after(old.into(ed), ed.motion().Settle).dx
				}
				p.dx.x += x - m.x1
			} else if k := beside(ms, i, -1, func(q *moved) bool { return q.y1 == m.y1 }); k >= 0 {
				p.dx = tr.parts[ms[k].part].dx
			}
		} else if k := beside(ms, i, 1, func(q *moved) bool { return q.y1 == m.y1 }); k >= 0 {
			if p.dx = tr.parts[ms[k].part].dx; p.dx.x < -most {
				p.dx = spring{}
			}
		}
		// And how far it goes on.
		c := crossed{start: m.o, end: m.o + m.e - m.d, y: m.y0, alone: true}
		if up {
			if k := beside(ms, i, 1, func(q *moved) bool { return q.y0 == m.y0 }); k >= 0 {
				c.to, c.alone = ms[k].x1-ms[k].x0, false
			}
		} else if goes && len(out) > 0 {
			c.to, c.alone = out[len(out)-1].to, out[len(out)-1].alone
		} else if x, ok := before(lv.t, m.d, m.y0); ok && x-m.x0 <= most {
			c.to, c.alone = x-m.x0, false
		}
		c.dx = spring{m.was.dx.x - c.to, m.was.dx.v}
		c.seen = spring{1 - m.was.gap.x, -m.was.gap.v}
		if n := len(out); n > 0 {
			// What hides within a segment has it end short of there.
			c.start = max(c.start, out[n-1].end)
		}
		if c.start < c.end && c.seen.x > 0.02 {
			out = append(out, c)
		}
	}
	// What crossed before goes on, with the text of its line now.
	if w := old.turn; w != nil {
		into, settle := old.into(ed), ed.motion().Settle
		for _, s := range w.strips {
			at := make([]crossed, 0, len(s.at))
			for _, c := range s.at {
				if c = c.after(into, settle); c.seen.x <= 0.02 {
					continue
				}
				if by, ok := ed.shiftOf(lv, c.y, c.to >= 0); ok && !c.taken {
					c.to += by
					c.dx.x -= by
				}
				at = append(at, c)
			}
			if s.at = at; len(at) > 0 {
				tr.strips = append(tr.strips, s)
			}
		}
	}
	if len(out) > 0 {
		old.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
			end := r0 + utf8.RuneCountInString(l.Params.Text)
			n := sort.Search(len(out), func(k int) bool { return out[k].start >= end })
			if n > 0 {
				tr.strips = append(tr.strips, strip{l: l, runs: old.runs, r0: r0, lx: lx, ly: ly, at: out[:n:n]})
				out = out[n:]
			}
		})
	}
	tr.strips = tr.strips[max(0, len(tr.strips)-maxStrips):]
}

// maxPush returns how far the text of lv goes to make room at most.
func (ed *editor) maxPush(lv *lineView) float32 { return maxPush * ed.look.styleOf(lv.info).Size }

// sameLine reports whether y0 and y1 are the top of the same visual line of lv,
// and of it as it was: a letter of another font makes a line a little higher.
func (ed *editor) sameLine(lv *lineView, y0, y1 float32) bool {
	return abs32(y0-y1) < ed.look.styleOf(lv.info).Size/2
}

// into returns how long the line has been on its way.
func (lv *lineView) into(ed *editor) time.Duration {
	if lv.turn == nil || lv.turn.since.IsZero() {
		return 0
	}
	return max(ed.c.Now().Sub(lv.turn.since), 0)
}

// beside returns the runes nearest to ms[i], by steps of by, that stay on a
// visual line, the one is tells, or -1.
func beside(ms []moved, i, by int, is func(q *moved) bool) int {
	for k := i + by; k >= 0 && k < len(ms) && is(&ms[k]); k += by {
		if !ms[k].crosses {
			return k
		}
	}
	return -1
}

// shiftOf returns how far the text that stays on the visual line of lv at y
// goes, at its end or its start.
func (ed *editor) shiftOf(lv *lineView, y float32, end bool) (by float32, ok bool) {
	ms := ed.moves
	k := sort.Search(len(ms), func(k int) bool { return ms[k].y0 >= y || ed.sameLine(lv, ms[k].y0, y) })
	for ; k < len(ms) && ed.sameLine(lv, ms[k].y0, y); k++ {
		if m := &ms[k]; !m.crosses {
			by, ok = m.x1-m.x0, true
			if !end {
				break
			}
		}
	}
	return by, ok
}

// drawStrips paints what crossed to other visual lines where it was.
// The lines below show at edge.
func (ed *editor) drawStrips(p *ui.Painter, tr *turn, x, y, edge float32) {
	settle, d := ed.motion().Settle, p.Now().Sub(tr.since)
	for _, s := range tr.strips {
		at := make([]crossed, len(s.at))
		for k, c := range s.at {
			at[k] = c.after(d, settle)
		}
		// piece returns the runes i is one of, or none, and how much of their
		// color they have.
		k := 0
		piece := func(i int) (*crossed, float32) {
			k = seek(k, len(at), i, func(k int) int { return at[k].end })
			if k == len(at) || i < at[k].start {
				return nil, 0
			}
			c := &at[k]
			a := clamp01(c.seen.x)
			switch {
			case c.goes > 0:
				a = float32(math.Pow(float64(a), float64(c.goes))) * roomFor(c.y, c.h, edge)
			case c.alone:
				a *= a // gone before what takes their place is there
			}
			return c, a
		}
		for _, c := range at {
			if !c.picked {
				continue
			}
			a := clamp01(c.seen.x) * roomFor(c.y, c.h, edge)
			for _, b := range s.l.Selection(c.start-s.r0, c.end-s.r0) {
				p.Fill(ui.Rect{X: x + s.lx + b.X, Y: y + s.ly + b.Y, W: b.W, H: b.H}, ed.look.Selection.Alpha(a), 0)
			}
		}
		p.TextMoved(s.l, x+s.lx, y+s.ly, func(r int) (float32, style.Color) {
			c, a := piece(s.r0 + r)
			if c == nil {
				return 0, style.Color{}
			}
			return c.to + c.dx.x, ed.colorOf(runAt(s.runs, s.r0+r)).Alpha(a)
		})
		ed.drawLines(p, s.l, x+s.lx, y+s.ly, s.r0, s.runs, s.l.Params.Style.Size, func(i int, rn *run) linePiece {
			c, a := piece(i)
			if c == nil {
				end := rn.end
				if k < len(at) {
					end = min(end, at[k].start)
				}
				return linePiece{end: end}
			}
			return linePiece{c.end, c.to + c.dx.x, a, ed.colorOf(rn).Alpha(a)}
		})
	}
}
