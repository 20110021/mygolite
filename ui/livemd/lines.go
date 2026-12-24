package livemd

import (
	"math"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The lines through what is struck, and under links, are drawn over the text
// rather than as part of it, and go along with it: where a piece of it is on
// its way, or has some of its color only, so are they.

const (
	// strikeUp is how far above the baseline a line through the text is, and
	// underDown how far below it one under the text, in ems. The first is the
	// middle of Chinese characters.
	strikeUp, underDown = 0.35, 0.25
	// lineThick is how thick they are.
	lineThick = 1.0 / 14
)

// lined reports whether any of runs has a line.
func lined(runs []run) bool {
	for i := range runs {
		if runs[i].strike || runs[i].under {
			return true
		}
	}
	return false
}

// linePiece is display runes up to end that are painted alike: dx from their
// place, in color c, of which they have a.
type linePiece struct {
	end   int
	dx, a float32
	c     style.Color
}

// drawLines paints the lines of the text of l, laid out at (x, y) with its
// first rune display rune r0, as runs has them: size is the text's, and at
// tells how the piece from display rune i on, of run rn, is painted.
func (ed *editor) drawLines(p *ui.Painter, l *text.Layout, x, y float32, r0 int, runs []run, size float32, at func(i int, rn *run) linePiece) {
	if !lined(runs) {
		return
	}
	s := p.Scale()
	round := func(v float32) float32 { return float32(math.Round(float64(v*s))) / s }
	thick := max(1/s, round(size*lineThick))
	fill := func(x0, x1, y float32, c style.Color) {
		if x1 > x0 {
			p.Fill(ui.Rect{X: x0, Y: round(y - thick/2), W: x1 - x0, H: thick}, c, 0)
		}
	}
	k := 0
	for li := range l.Lines {
		ln := &l.Lines[li]
		strike, under := y+ln.Baseline-size*strikeUp, y+ln.Baseline+size*underDown
		end := r0 + ln.End
		// The piece before, which one like it goes on from, for no seam to
		// show between them.
		var was linePiece
		var of run
		x0, x1 := float32(0), float32(0)
		flush := func() {
			if of.strike {
				fill(x0, x1, strike, was.c)
			}
			if of.under {
				fill(x0, x1, under, ed.look.LinkLine.Alpha(was.a))
			}
			x0, x1 = 0, 0
		}
		for i := r0 + ln.Start; i < end; {
			k = seek(k, len(runs), i, func(k int) int { return runs[k].end })
			if k == len(runs) {
				break
			}
			rn := &runs[k]
			if !rn.strike && !rn.under {
				i = rn.end
				continue
			}
			q := at(i, rn)
			z := min(max(q.end, i+1), rn.end, end)
			for _, r := range l.Selection(i-r0, z-r0) {
				if r.Y+r.H <= ln.Y || r.Y >= ln.Y+ln.Height {
					continue
				}
				a := x + r.X + q.dx
				if x1 <= x0 || abs32(a-x1) > 0.1 || of.strike != rn.strike || of.under != rn.under || q.c != was.c || q.a != was.a {
					flush()
					x0 = a
				}
				x1, was, of = a+r.W, q, *rn
			}
			i = z
		}
		flush()
	}
}
