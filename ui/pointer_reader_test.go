package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Context.Pointer follows the pointer over any element, and while it presses
// one, and not what else happens.
func TestContextPointer(t *testing.T) {
	var got []Point
	tt := NewTester(func() {
		Watch(Current().Pointer().Get, func(p, _ Point) { got = append(got, p) })
		Button("一").OnPointerMove(func(_, _ float32) {})
		Column().Style(style.Grow(1))
	}, 200, 200)
	defer tt.Close()
	got = nil
	tt.Type("a")
	tt.Key(0, KeyTab)
	tt.Frame()
	if len(got) != 0 {
		t.Fatalf("moved to %v with the pointer at rest", got)
	}
	r, _ := tt.Find("一")
	over, below := r.Center(), Point{100, 150}
	tt.MoveTo(over)
	tt.MoveTo(below)
	tt.MoveTo(below)
	tt.PressButton(over, 0, 1)
	tt.MoveTo(below)
	if want := []Point{over, below, over, below}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("moved to %v, want %v", got, want)
	}
}
