//go:build windows && (amd64 || arm64)

package windows

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestCaretPixels(t *testing.T) {
	px, w, h := caretLook{w: 2.5, h: 20, radius: 1.25, color: platform.Color{A: 255}}.pixels()
	if w != 3 || h != 20 {
		t.Fatalf("%d by %d pixels, want 3 by 20", w, h)
	}
	alpha := func(x, y int) int { return int(px[y*3+x] >> 24) }
	if a, b, c := alpha(0, 10), alpha(1, 10), alpha(2, 10); a != 255 || b != 255 || c != 128 {
		t.Errorf("the middle covers %d, %d and %d of 255, want all, all and half", a, b, c)
	}
	if a, b := alpha(0, 0), alpha(1, 0); a >= b || a == 0 {
		t.Errorf("the corner covers %d and the pixel beside it %d of 255: not round", a, b)
	}
	if a, b := alpha(0, 0), alpha(0, 19); a != b {
		t.Errorf("the top corner covers %d and the bottom one %d", a, b)
	}
}

// TestBreathing follows a cycle of the caret's opacity: it shows, fades,
// stays out and comes back, with no jump.
func TestBreathing(t *testing.T) {
	ms := time.Millisecond
	p := &platform.CaretPlacement{Lit: 330 * ms, Fade: 250 * ms, Dark: 230 * ms, Cycles: 3}
	segments := breathing(p)
	at := func(d time.Duration) float64 {
		var c cubic
		for _, s := range segments {
			if s.begin <= d {
				c = s
			}
		}
		x, v := (d - c.begin).Seconds(), 0.0
		for i := 3; i >= 0; i-- {
			v = v*x + float64(c.k[i])
		}
		return v
	}
	for _, c := range []struct {
		at   time.Duration
		want float64
	}{{0, 1}, {329 * ms, 1}, {455 * ms, 0.5}, {579 * ms, 0}, {700 * ms, 0}, {935 * ms, 0.5}, {1060*ms - 1, 1}} {
		if got := at(c.at); math.Abs(got-c.want) > 0.01 {
			t.Errorf("after %v %.3f of it shows, want %.3f", c.at, got, c.want)
		}
	}
	for d := time.Duration(0); d < 1059*ms; d += ms {
		if a, b := at(d), at(d+ms); math.Abs(a-b) > 0.01 {
			t.Fatalf("it jumps from %.3f to %.3f after %v", a, b, d)
		}
	}
	if breathing(&platform.CaretPlacement{Lit: ms, Fade: ms}) != nil {
		t.Error("a caret without cycles fades")
	}
}

func TestWritesChar(t *testing.T) {
	for c, want := range map[uint16]bool{'a': true, 0x4E2D: true, '\b': true, '\r': true, 0x7F: true, 1: false, 0x1B: false} {
		if writesChar(c) != want {
			t.Errorf("character %#x writes: %v, want %v", c, !want, want)
		}
	}
}
