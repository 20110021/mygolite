package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// The lines take another width at once, and are laid out as an editor made
// with it lays them out.
func TestMaxWidthFunc(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "%d %s\n\n- %s\n\n", i, strings.Repeat("字", 30+i*7%90), strings.Repeat("项", 50))
	}
	b.WriteString(longLine(rand.New(rand.NewPCG(3, 4)), 4000))
	src := b.String()
	width := ui.NewSignal(float32(320))
	tt, ed := newTester(t, src, Options{FontSize: 16, PaddingX: 32, MaxWidthFunc: width.Get})
	// Some way down.
	at := len([]rune(src[:strings.Index(src, "\n\n30 ")])) + 12
	ed.doc.SetSelection(at, at)
	tt.Advance(5 * time.Second)
	caretY := func() float32 {
		lv := ed.rows[ed.ids[ed.caretPara()]]
		if lv == nil {
			t.Fatal("the caret is out of view")
		}
		_, y, _ := ed.caretIn(ed.caretPara(), lv)
		return lv.el.LayoutBounds().Y + lv.above + y
	}
	for _, w := range []float32{512, 160, 0, 480} {
		was := caretY()
		width.Set(w)
		tt.Frame()
		if ed.slide.x != (spring{}) || ed.slide.y != (spring{}) {
			t.Errorf("at %v the caret slides", w)
		}
		if now := caretY(); abs32(now-was) > 1 {
			t.Errorf("at %v the caret's line went from %v to %v", w, was, now)
		}
		left, room := float32(32), float32(600-64)
		if w > 0 && w < room {
			left, room = (600-w)/2, w
		}
		_, other := newTester(t, src, Options{FontSize: 16, PaddingX: 32, MaxWidth: w})
		for id, lv := range ed.rows {
			p, _ := ed.index(id)
			want := other.view(p, ed.width)
			if lv.left != left || lv.h != want.h {
				t.Errorf("at %v line %d is %v high from %v, want %v from %v", w, p, lv.h, lv.left, want.h, left)
			}
			if lv.turn != nil {
				t.Errorf("at %v line %d moves", w, p)
			}
		}
		if p := ed.caretPara(); len(ed.view(p, ed.width).info.levels) == 0 {
			_, n, _, _ := ed.view(p, ed.width).t.line(text.CaretPosition{})
			if n > int(room/16)+2 {
				t.Errorf("at %v a line has %d runes", w, n)
			}
		}
	}
	if ed.doc.CanUndo() || ed.doc.Text() != src {
		t.Error("the text changed")
	}
}
