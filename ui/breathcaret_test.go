package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The frames show the caret until it rested, then the system does; a move,
// a change and what covers it bring it back into the frames.
func TestBreathingCaret(t *testing.T) {
	b := Breath{Rest: 500 * time.Millisecond, Lit: 300 * time.Millisecond, Fade: 200 * time.Millisecond, Dark: 200 * time.Millisecond, Cycles: 3}
	x, since, shown, cover := float32(10), time.Time{}, true, NewSignal(false)
	var el Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Children(func() {
			el = Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
				if shown {
					p.Caret(Rect{X: r.X + x, Y: r.Y + 20, W: 1, H: 20}, style.Hex("#000"), 0.5, since, b)
				}
			})
			Show(cover.Get, func() {
				Box().Style(style.Position(style.Absolute), style.Width(100), style.Height(100), style.Background(style.Hex("#fff")))
			})
		})
	}, 200, 100)
	tt.h.plat.breathes = true
	x = 11
	el.Repaint()
	tt.Frame()
	drawn := func() bool {
		for _, op := range tt.e.prev.Ops {
			if op.Caret {
				return op.Color.A > 0
			}
		}
		return false
	}
	check := func(when string, frame, system bool) {
		t.Helper()
		if d, s := drawn(), tt.h.plat.caretPlaced != nil; d != frame || s != system {
			t.Errorf("%s: drawn in the frame %v, by the system %v, want %v, %v", when, d, s, frame, system)
		}
	}
	rest := func() { tt.Advance(500 * time.Millisecond); tt.Advance(caretOverlap) }
	check("moved", true, false)
	tt.Advance(500 * time.Millisecond)
	check("rested", true, true)
	tt.Advance(caretOverlap)
	check("breathing", false, true)
	p := *tt.h.plat.caretPlaced
	if p.Frame.X != 11 || p.Frame.Y != 20 || p.Frame.W != 1 || p.Frame.H != 20 || p.Clip != p.Frame || p.Radius != 0.5 {
		t.Errorf("placed at %+v", p)
	}
	frames := tt.Stats().Frames
	tt.Advance(10 * time.Second)
	if n := tt.Stats().Frames - frames; n != 0 {
		t.Errorf("breathing took %d frames", n)
	}
	x = 30
	el.Repaint()
	tt.Frame()
	check("moved again", true, false)
	rest()
	check("breathing again", false, true)
	if tt.h.plat.caretPlaced.Serial == p.Serial {
		t.Error("the breath did not start anew")
	}
	since = time.Unix(1, 0)
	el.Repaint()
	tt.Frame()
	check("typed in place", true, false)
	rest()
	cover.Set(true)
	tt.Frame()
	tt.Frame()
	check("covered", true, false)
	cover.Set(false)
	tt.Frame()
	rest()
	check("uncovered", false, true)
	shown = false
	el.Repaint()
	tt.Frame()
	check("gone", false, false)
}
