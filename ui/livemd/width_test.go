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

// The lines take another width or font size at once, and are laid out as an editor made
// with it lays them out.
func TestSizeFuncs(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "%d %s\n\n- %s\n\n", i, strings.Repeat("字", 30+i*7%90), strings.Repeat("项", 50))
	}
	b.WriteString(longLine(rand.New(rand.NewPCG(3, 4)), 4000))
	src := b.String()
	chars, font := ui.NewSignal(20), ui.NewSignal(float32(16))
	tt, ed := newTester(t, src, Options{LineHeight: 1.8, PaddingX: 32, FontSizeFunc: font.Get, LineCharsFunc: chars.Get})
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
	for _, c := range []struct {
		chars int
		font  float32
	}{{32, 16}, {10, 16}, {10, 24}, {0, 24}, {0, 12}, {15, 32}, {30, 16}} {
		was := caretY()
		chars.Set(c.chars)
		font.Set(c.font)
		tt.Frame()
		if ed.slide.x != (spring{}) || ed.slide.y != (spring{}) {
			t.Errorf("at %v the caret slides", c)
		}
		if now := caretY(); abs32(now-was) > 1 {
			t.Errorf("at %v the caret's line went from %v to %v", c, was, now)
		}
		_, other := newTester(t, src, Options{FontSize: c.font, LineHeight: 1.8, PaddingX: 32, LineCharsFunc: func() int { return c.chars }})
		for id, lv := range ed.rows {
			p, _ := ed.index(id)
			want := other.view(p, ed.width)
			if lv.left != want.left || lv.h != want.h {
				t.Errorf("at %v line %d is %v high from %v, want %v from %v", c, p, lv.h, lv.left, want.h, want.left)
			}
			if lv.turn != nil {
				t.Errorf("at %v line %d moves", c, p)
			}
		}
	}
	if ed.doc.CanUndo() || ed.doc.Text() != src {
		t.Error("the text changed")
	}
}

// A line has as many characters at every size, and paragraphs are indented
// by two of them, typed or not.
func TestLineChars(t *testing.T) {
	line := strings.Repeat("字", 300)
	tt, ed := newTester(t, typedIndent+line+"\n"+line+"\n"+strings.Repeat("远处的灯火，一点点亮起来。", 20))
	tt.Resize(2000, 600)
	tt.Frame()
	for _, size := range []float32{12, 13, 14, 15, 16, 17, 18, 20, 22, 24, 28, 32, 40} {
		for _, n := range []int{20, 32, 40, 50} {
			ed.doc.SetIndent(IndentTyped)
			ed.setSize(size, n)
			tt.Frame()
			for p, want := range []int{n, n, n} {
				if _, end, _, _ := ed.view(p, ed.width).t.line(text.CaretPosition{}); end != want {
					t.Errorf("at %v line %d has %d characters, want %d", size, p, end, want)
				}
			}
			if t.Failed() {
				logAdvances(t, ed, 2, n)
				t.FailNow()
			}
			typed := startOf(ed, 0)
			ed.doc.SetIndent(IndentAuto)
			tt.Frame()
			if auto := startOf(ed, 1); abs32(auto-typed) > 0.1 || abs32(startOf(ed, 0)-typed) > 0.1 {
				t.Errorf("at %v paragraphs are indented by %v and %v, want %v", size, startOf(ed, 0), auto, typed)
			}
		}
	}
}

// logAdvances logs how wide the first n characters of line p are.
func logAdvances(t *testing.T, ed *editor, p, n int) {
	t.Logf("a character is %v wide, the line %v, its room %v at each side", ed.charWidth(), ed.column(ed.width), ed.margin(ed.width))
	ed.view(p, ed.width).t.each(func(l *text.Layout, x, _ float32, _ int) {
		r := []rune(l.Params.Text)
		for _, g := range l.Lines[0].Glyphs[:min(n+1, len(l.Lines[0].Glyphs))] {
			t.Logf("%q at %v is %v wide", string(r[g.Cluster]), x+g.X, g.Advance)
		}
	})
}
