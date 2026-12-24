package livemd

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// A thematic break shows as a line across the text, and as it is written while
// the caret is on it. It is as high as any line either way, so that nothing
// below it moves.

// ruled returns how much of a rule the line shows as once at rest: 1 for one
// whose source is hidden.
func (lv *lineView) ruled() float32 {
	if lv.info != nil && lv.info.rule && len(lv.hidden) > 0 {
		return 1
	}
	return 0
}

// goesOn returns how far something that is at to now is from there, as the
// line's last layout had it at from, on its way or not, was of it left.
func (ed *editor) goesOn(old *lineView, was func(t *turn) spring, from, to float32) spring {
	s := spring{}
	if t := old.turn; t != nil {
		into := time.Duration(0)
		if !t.since.IsZero() {
			into = max(ed.c.Now().Sub(t.since), 0)
		}
		s = was(t).after(into, ed.motion().Settle)
	}
	if s.x += from - to; abs32(s.x) < 0.004 && abs32(s.v) < 0.1 {
		return spring{}
	}
	return s
}

// drawRule paints the rule a line whose text is at (x, y) is, as much as a, up
// to x1.
func (ed *editor) drawRule(p *ui.Painter, lv *lineView, x, y, x1, a float32) {
	if a <= 0 || x1 <= x {
		return
	}
	s := p.Scale()
	y = float32(math.Round(float64((y+lv.textH/2)*s))) / s
	p.Fill(ui.Rect{X: x, Y: y, W: x1 - x, H: 1}, ed.look.Rule.Alpha(min(a, 1)), 0)
}
