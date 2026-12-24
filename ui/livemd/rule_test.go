package livemd

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A thematic break is a line across the text, as high as its source, which
// shows at the caret, and the one turns into the other.
func TestRule(t *testing.T) {
	tt, ed := newTester(t, "灯灭了\n\n---\n天亮以后\n\n> ***", Options{FontSize: 16, LineHeight: 1.8, MaxWidth: 400})
	defer tt.Close()
	tt.SetScale(2)
	settle(tt)
	row := func(i int) *lineView { return ed.rows[ed.ids[i]] }
	middle := func(i int) int {
		b := row(i).el.LayoutBounds()
		return inkIn(tt.Image(), ui.Rect{X: 0, Y: b.Y + b.H/2 - 2, W: 598, H: 4}, 2)
	}
	if got := shown(ed, 2); got != "" {
		t.Fatalf("it shows %q", got)
	}
	if n := middle(2); n < 2*2*395 || n > 2*2*405 {
		t.Errorf("the rule has %d pixels", n)
	}
	h, below := row(2).h, row(3).el.LayoutBounds().Y
	if h != row(3).h {
		t.Errorf("it is %v high, and text %v", h, row(3).h)
	}
	// In a quote it starts at the text.
	if n := middle(5); n < 2*2*370 || n > 2*2*392 {
		t.Errorf("the rule in a quote has %d pixels", n)
	}
	// A click has the caret after its source.
	b := row(2).el.LayoutBounds()
	tt.ClickAt(ui.Point{X: 300, Y: b.Y + b.H/2})
	tt.Frame()
	if ed.caret != 8 || shown(ed, 2) != "---" {
		t.Errorf("clicked, the caret is at %d and it shows %q", ed.caret, shown(ed, 2))
	}
	if row(2).turn == nil || row(2).turn.rule.x <= 0.5 {
		t.Error("the rule does not fade")
	}
	settle(tt)
	if y := row(3).el.LayoutBounds().Y; row(2).h != h || y != below {
		t.Errorf("the text below moved from %v to %v", below, y)
	}
	// Back and forth it goes on from where it was.
	tt.Key(0, ui.KeyDown)
	tt.Advance(3 * frame)
	was := row(2).ruled() + row(2).turn.rule.x
	tt.Key(0, ui.KeyUp)
	if tr := row(2).turn; tr == nil || tr.rule.x <= 0 || tr.rule.x > 1 || was < 0 {
		t.Error("it jumps on its way")
	}
	settle(tt)
	// Backspace at its end takes a mark of it, and nothing hidden.
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyBackspace)
	if got := ed.doc.Text(); got != "灯灭了\n\n--\n天亮以后\n\n> ***" {
		t.Errorf("it is %q", got)
	}
	// Going through it with the arrows is as with any line.
	ed.doc.SetText("一\n\n---\n二")
	ed.doc.SetSelection(2, 2)
	tt.Frame()
	for _, want := range []int{3, 4, 5, 6, 7} {
		if tt.Key(0, ui.KeyRight); ed.caret != want {
			t.Errorf("the caret is at %d, want %d", ed.caret, want)
		}
	}
	for _, want := range []int{6, 5, 4, 3, 2} {
		if tt.Key(0, ui.KeyLeft); ed.caret != want {
			t.Errorf("back, the caret is at %d, want %d", ed.caret, want)
		}
	}
}
