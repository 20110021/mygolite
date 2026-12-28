package livemd

import (
	"slices"
	"sort"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Text that reads otherwise as its marks are complete, or no longer are, goes
// from one look to the other where it is: the letters it had fade as those it
// has come, both going along with the text around them. Of a bold letter and
// a plain one, or a dark one and a gray one, the lesser stays under the
// other, for the text never to be paler than both. Lines through and under
// it, and what is behind code, fade on their own.

// Of what a run has besides its letters.
const (
	dressStrike = 1 << iota
	dressUnder
	dressBack
)

func (rn *run) dress() uint8 {
	d := uint8(0)
	if rn.strike {
		d |= dressStrike
	}
	if rn.under {
		d |= dressUnder
	}
	if rn.bg.IsSet() {
		d |= dressBack
	}
	return d
}

// face returns what the letters of the run are drawn from.
func (rn *run) face() looks { return rn.look & (strong | emphasis | code) }

// restyled is display runes start to end of a line as it was, which are, from
// at on, runes of it as it is, drawn as they were: off from there on, and as
// far from that as the part of what they are is.
type restyled struct {
	start, end, at int
	off            float32
	// seen is how much of their color they have.
	seen spring
	// letters says that they show, not just what else they had, and under
	// that they are under those they are now, and stay till those are over
	// them.
	letters, under bool
	dress          uint8 // what they had that they no longer have
}

// layer is what restyled of the text of a layout, in order, where that was.
type layer struct {
	l      *text.Layout
	runs   []run
	r0     int // l's first display rune, in the line it was in
	lx, ly float32
	of     []restyled
}

// maxLayers is how many looks of a line fade at once.
const maxLayers = 8

// restyle notes that display runes o on of old, now d to e, all of one run of
// each, have another look, if they do, and has their part p say so; off is
// how far they went.
func (ed *editor) restyle(p *part, a, b *run, o, d, e int, off float32) {
	if a == nil || b == nil || a.look == b.look && a.mark == b.mark {
		return
	}
	r := restyled{start: o, end: o + e - d, at: d, off: off, seen: p.letters(), dress: a.dress() &^ b.dress()}
	if r.letters = a.face() != b.face() || a.mark != b.mark; r.letters {
		same := (a.look^b.look)&(emphasis|code) == 0
		// Whether the letters it had, or has, have all of the other's.
		less := a.look&strong <= b.look&strong && (a.mark || !b.mark)
		more := a.look&strong >= b.look&strong && (!a.mark || b.mark)
		r.under = same && less
		p.look, p.under = spring{x: 1}, same && more
	}
	if r.letters || r.dress != 0 {
		if n := len(ed.restyles); n > 0 {
			q := &ed.restyles[n-1]
			if was := *q; was.end == r.start && was.at+was.end-was.start == r.at && abs32(was.off-r.off) < 0.01 {
				was.start, was.end, was.at, was.off = r.start, r.end, r.at, r.off
				if was == r {
					q.end = r.end
					goto noted
				}
			}
		}
		ed.restyles = inOrder(ed.restyles, r)
	}
noted:
	if more := b.dress() &^ a.dress(); more != 0 {
		p.new, p.dress = p.new|more, spring{x: 1}
	}
}

// restyled completes tr, the way from old to a line, with the looks the text
// that slideParts went through had, and those it had before, still fading.
func (ed *editor) restyled(tr *turn, old *lineView) {
	if w := old.turn; w != nil {
		into, settle := old.into(ed), ed.motion().Settle
		for _, s := range w.layers {
			of := make([]restyled, 0, len(s.of))
			for _, r := range s.of {
				if r.seen = r.seen.after(into, settle); r.seen.x > 0.02 {
					of = ed.follow(of, r)
				}
			}
			if s.of = of; len(of) > 0 {
				tr.layers = append(tr.layers, s)
			}
		}
	}
	if out := slices.Clone(ed.restyles); len(out) > 0 {
		old.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
			end := r0 + utf8.RuneCountInString(l.Params.Text)
			n := sort.Search(len(out), func(k int) bool { return out[k].start >= end })
			if n > 0 {
				tr.layers = append(tr.layers, layer{l: l, runs: old.runs, r0: r0, lx: lx, ly: ly, of: out[:n:n]})
				out = out[n:]
			}
		})
	}
	tr.layers = tr.layers[max(0, len(tr.layers)-maxLayers):]
}

// follow appends r, whose runes were at r.at in the line as it was, as where
// they are now, but for those that went to another visual line.
func (ed *editor) follow(of []restyled, r restyled) []restyled {
	ms := ed.moves
	end := r.at + r.end - r.start
	for k := sort.Search(len(ms), func(k int) bool { return ms[k].o+ms[k].e-ms[k].d > r.at }); k < len(ms) && ms[k].o < end; k++ {
		m := &ms[k]
		a, z := max(r.at, m.o), min(end, m.o+m.e-m.d)
		if m.crosses || a >= z {
			continue
		}
		q := r
		q.start += a - r.at
		q.end = q.start + z - a
		q.at = m.d + a - m.o
		q.off += m.x1 - m.x0
		of = inOrder(of, q)
	}
	return of
}

// inOrder appends r to of but for runes of the line as it was that are in it:
// what hides within a segment has the ones after it come twice.
func inOrder(of []restyled, r restyled) []restyled {
	if n := len(of); n > 0 {
		if by := of[n-1].end - r.start; by > 0 {
			r.start, r.at = r.start+by, r.at+by
		}
	}
	if r.start < r.end {
		of = append(of, r)
	}
	return of
}

// underSeen returns how much letters show that are under others of which seen
// is left to come, or to go: most till the end, and nothing of a step there.
func underSeen(left float32) float32 {
	t := 1 - clamp01(left)
	t *= t
	t *= t
	return 1 - t*t
}

// letters returns how much of their color the letters of p have.
func (p *part) letters() spring {
	if p.under && p.look != (spring{}) {
		return spring{x: underSeen(1 - p.look.x)}
	}
	return spring{1 - p.look.x, -p.look.v}
}

// lacks returns how much of its color what the runes of p have by d lacks.
func (p *part) lacks(d uint8) float32 {
	if p.new&d == 0 {
		return 0
	}
	return clamp01(p.dress.x)
}

// drawLayers paints the letters text had, those that stay under the ones it
// has or the others, and the lines it had, over the others. parts are those of
// the turn by now.
func (ed *editor) drawLayers(p *ui.Painter, tr *turn, parts []part, x, y float32, under bool) {
	settle, d := ed.motion().Settle, p.Now().Sub(tr.since)
	for _, s := range tr.layers {
		if !slices.ContainsFunc(s.of, func(r restyled) bool { return r.letters && r.under == under || !under && r.dress != 0 }) {
			continue
		}
		seen := make([]float32, len(s.of))
		for k := range s.of {
			seen[k] = clamp01(s.of[k].seen.after(d, settle).x)
		}
		k, q := 0, 0
		// piece returns which of s.of rune i is of, or nil, and its part.
		piece := func(i int) (*restyled, *part) {
			k = seek(k, len(s.of), i, func(k int) int { return s.of[k].end })
			if k == len(s.of) || i < s.of[k].start {
				return nil, nil
			}
			r := &s.of[k]
			at := r.at + i - r.start
			q = seek(q, len(parts), at, func(q int) int { return parts[q].end })
			if q == len(parts) {
				return nil, nil
			}
			return r, &parts[q]
		}
		p.TextMoved(s.l, x+s.lx, y+s.ly, func(c int) (float32, style.Color) {
			r, at := piece(s.r0 + c)
			if r == nil || !r.letters || r.under != under {
				return 0, style.Color{}
			}
			a := clamp01(1 - at.gap.x)
			if r.under {
				a *= underSeen(seen[k])
			} else {
				a *= seen[k]
			}
			return r.off + at.dx.x, ed.colorOf(runAt(s.runs, s.r0+c)).Alpha(a)
		})
		if under {
			continue
		}
		ed.drawLines(p, s.l, x+s.lx, y+s.ly, s.r0, s.runs, s.l.Params.Style.Size, func(i int, rn *run) linePiece {
			r, at := piece(i)
			if r == nil {
				end := rn.end
				if k < len(s.of) && s.of[k].start > i {
					end = min(end, s.of[k].start)
				}
				return linePiece{end: end}
			}
			a := clamp01(1-at.gap.x) * seen[k]
			line := linePiece{end: min(r.end, r.start+at.end-r.at), dx: r.off + at.dx.x}
			if r.dress&dressStrike != 0 {
				line.c = ed.colorOf(rn).Alpha(a)
			}
			if r.dress&dressUnder != 0 {
				line.a = a
			}
			return line
		})
	}
}

// drawBacks paints what was behind text that is code no longer.
func (ed *editor) drawBacks(p *ui.Painter, tr *turn, parts []part, x, y float32) {
	settle, d := ed.motion().Settle, p.Now().Sub(tr.since)
	for _, s := range tr.layers {
		for k := 0; k < len(s.of); k++ {
			r := &s.of[k]
			if r.dress&dressBack == 0 {
				continue
			}
			// All of them that follow each other.
			z := k
			for z+1 < len(s.of) && s.of[z+1].dress&dressBack != 0 && s.of[z+1].start == s.of[z].end {
				z++
			}
			last, rn := &s.of[z], runAt(s.runs, r.start)
			k = z
			if rn == nil {
				continue
			}
			from, to := partAt(parts, r.at), partAt(parts, last.at+last.end-last.start-1)
			a := clamp01(r.seen.after(d, settle).x) * clamp01(1-from.gap.x)
			boxes := s.l.Selection(r.start-s.r0, last.end-s.r0)
			for i, b := range boxes {
				left, right := r.off+from.dx.x, last.off+to.dx.x
				if len(boxes) > 1 && i < len(boxes)-1 {
					right = left
				}
				ed.drawBack(p, rn, x+s.lx+b.X+left, y+s.ly+b.Y, b.W+right-left, b.H, a)
			}
		}
	}
}

// drawBack paints what is behind code of run rn, whose text is in the box given,
// seen as much as a.
func (ed *editor) drawBack(p *ui.Painter, rn *run, x, y, w, h, a float32) {
	bh := min(h, ed.look.size*1.45)
	c := rn.bg
	if a < 1 {
		c = c.Alpha(a)
	}
	p.Fill(ui.Rect{X: x - 1, Y: y + (h-bh)/2, W: max(w, 0) + 2, H: bh}, c, rn.radius)
}
