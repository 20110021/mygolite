package livemd

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func viewed(size, chars float32, v *Viewport) Options {
	return Options{FontSize: size, LineHeight: 1.8, LineCharsFunc: func() int { return int(chars) }, PaddingX: 32, PaddingY: 32, Viewport: v}
}

// topLine returns the runes of the line at the top of the view, and how far
// below that it starts.
func topLine(ed *editor) (from, to int, y float32) {
	at, _ := ed.opts.Viewport.Top()
	p := ed.text.paraAt(at)
	lv := ed.rows[ed.ids[p]]
	if lv == nil {
		return -1, -1, 0
	}
	ps := ed.text.paraStart(p)
	pos := lv.t.positionAt(0, 0)
	pos.Index = lv.display(at - ps)
	s, e, ly, _ := lv.t.line(pos)
	from = ps
	if s > 0 {
		from += lv.undisplay(s)
	}
	return from, ps + lv.undisplay(e), lv.el.LayoutBounds().Y + lv.above + ly - ed.el.LayoutBounds().Y - ed.opts.PaddingY
}

// A document opens where it was left, in the first frame, and at the same
// text where it wraps otherwise.
func TestViewport(t *testing.T) {
	for name, src := range map[string]string{
		"book": book(60_000), "plain": strings.ReplaceAll(book(60_000), "\n\n", "\n"),
		"line": strings.ReplaceAll(book(60_000), "\n", ""),
		"list": strings.Repeat("- 他抬起头，看见远处的灯火一点点亮起来，像是有人在很慢很慢地说话。风从河面上吹过来\n  1. 带着潮湿的气味\n\n> 谁也没有再开口\n\n", 200),
	} {
		for _, far := range []float32{0, 7, 1000, 5003, 1e6} {
			t.Run(fmt.Sprintf("%s/%v", name, far), func(t *testing.T) {
				a, was := newTester(t, src, viewed(16, 30, NewViewport(0, 0)))
				for range 3 { // to the end of what is estimated
					was.list.ScrollBy(far)
					a.Frame()
				}
				settle(a)
				top, above := was.opts.Viewport.Top()
				from, to, y := topLine(was)
				if far == 0 && (top != 0 || above != 0) {
					t.Errorf("at the start the top is %d, %v", top, above)
				}
				if far > 100 && top == 0 {
					t.Error("scrolled the top is the start")
				}
				if y > 0.6 || y < -40 {
					t.Errorf("the top line is %v below the top", y)
				}
				open := func(size, chars float32) *editor {
					d := NewDocument(src)
					d.SetSelection(top/2, top/2)
					var first *editor
					madeEditor = func(e *editor) { first = e }
					tt := ui.NewTester(func() { Editor(d, viewed(size, chars, NewViewport(top, above))) }, 600, 400)
					madeEditor = nil
					if first.stats.painted == 0 {
						tt.Frame()
					}
					t.Cleanup(tt.Close)
					return first
				}
				ed := open(16, 30)
				if f, e, y2 := topLine(ed); f != from || e != to || math.Abs(float64(y2-y)) > 1 {
					t.Errorf("left at %d–%d, %v; opens at %d–%d, %v", from, to, y, f, e, y2)
				}
				if ed.caret != top/2 || ed.revealAt != -1 {
					t.Errorf("the caret is at %d, want %d, its marks at %d", ed.caret, top/2, ed.revealAt)
				}
				if far > 1e5 {
					return // the end shows more of the text, or less
				}
				for _, c := range [][2]float32{{16, 20}, {24, 20}, {12, 40}} {
					if f, e, _ := topLine(open(c[0], c[1])); top < f || top > e {
						t.Errorf("at %v, %v characters a line, %d is not in the top line, %d–%d", c[0], c[1], top, f, e)
					}
				}
			})
		}
	}
}

// The end of a very long line is opened where it was left, however much of it
// is laid out by then.
func TestViewportEndOfLine(t *testing.T) {
	src := strings.ReplaceAll(book(60_000), "\n", "")
	for _, size := range []float32{12.3, 14.1, 16, 17.7, 21.3} {
		a, was := newTester(t, src, viewed(size, 33, NewViewport(0, 0)))
		for range 3 {
			was.list.ScrollBy(1e6)
			a.Frame()
		}
		settle(a)
		from, _, y := topLine(was)
		top, above := was.opts.Viewport.Top()
		b, ed := newTester(t, src, viewed(size, 33, NewViewport(top, above)))
		settle(b)
		if f, _, y2 := topLine(ed); f != from || math.Abs(float64(y2-y)) > 1 {
			t.Errorf("at %v left at %d, %v; opens at %d, %v", size, from, y, f, y2)
		}
	}
}

// A text that is shorter now opens at its end.
func TestViewportPastTheEnd(t *testing.T) {
	tt, ed := newTester(t, book(3000), viewed(16, 30, NewViewport(1_000_000, 0.5)))
	tt.Frame()
	last := ed.rows[ed.ids[len(ed.ids)-1]]
	if last == nil || last.el.LayoutBounds().Y > ed.el.LayoutBounds().Y+ed.el.LayoutBounds().H {
		t.Error("the end is not in view")
	}
	tt, ed = newTester(t, "", viewed(16, 30, NewViewport(10, 0.5)))
	tt.Frame()
	if top, _ := ed.opts.Viewport.Top(); top != 0 {
		t.Errorf("an empty text shows from %d", top)
	}
}

// Pictures that load below the top of the view leave it there, and reading a
// document leaves the keys as they are.
func TestViewportPictures(t *testing.T) {
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "a.png"), 200, 300)
	src := strings.Repeat("一段文字。\n![](a.png)\n", 40)
	d := NewDocument(src)
	top := d.text.paraStart(40)
	o := viewed(16, 30, NewViewport(top, 0))
	o.ImageDirFunc = func() string { return dir }
	d.SetSelection(d.text.paraStart(42), d.text.paraStart(42))
	tt, ed := testerOf(t, d, o)
	settlePictures(t, tt, ed)
	settle(tt)
	if got, above := o.Viewport.Top(); got != top || above > 0.05 || above < -0.05 {
		t.Errorf("the top went from %d to %d, %v", top, got, above)
	}
	tt.Key(0, ui.KeyDown)
	if ed.quiet || ed.caretPara() == 42 {
		t.Error("the key did nothing")
	}
}
