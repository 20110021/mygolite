package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newRoomy opens src as Crane does, in a view h high, at its start.
func newRoomy(t testing.TB, src string, h float32, more ...func(*Options)) (*ui.Tester, *editor) {
	t.Helper()
	o := Options{FontSize: 16, LineHeight: 1.8, PaddingX: 32, PaddingY: 32, RoomAbove: 2, RoomBelow: 5}
	for _, f := range more {
		f(&o)
	}
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	doc := NewDocument(src)
	tt := ui.NewTester(func() { Editor(doc, o) }, 600, h)
	if err := tt.Focus("Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return tt, ed
}

// caretRoom returns how far the caret's line is from the top and the bottom of
// the view.
func caretRoom(t testing.TB, ed *editor) (above, below float32) {
	t.Helper()
	i := ed.caretPara()
	lv := ed.rows[ed.ids[i]]
	if lv == nil || !lv.el.Valid() {
		t.Fatal("the caret is out of view")
	}
	_, y, h := ed.caretIn(i, lv)
	b, eb := lv.el.LayoutBounds(), ed.el.LayoutBounds()
	above = b.Y + lv.above + y - eb.Y
	return above, eb.H - above - h
}

func near(a, b float32) bool { return abs32(a-b) < 1 }

func TestCaretRoom(t *testing.T) {
	const line = 16 * 1.8
	src := strings.TrimSuffix(strings.Repeat("字字字\n", 60), "\n")
	tt, ed := newRoomy(t, src, 640)
	defer tt.Close()
	is := func(what string, above, below float32) {
		t.Helper()
		settle(tt)
		a, b := caretRoom(t, ed)
		if above >= 0 && !near(a, above) || below >= 0 && !near(b, below) {
			t.Errorf("%s: %v above and %v below, want %v and %v", what, a, b, above, below)
		}
	}
	for range 30 {
		tt.Key(0, ui.KeyDown)
	}
	is("down", -1, 5*line)
	// It goes up softly.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if _, b := caretRoom(t, ed); b <= 4*line || b >= 5*line-1 {
		t.Errorf("a frame after a key it has %v below", b)
	}
	for range 25 {
		tt.Key(0, ui.KeyUp)
	}
	is("up", 2*line, -1)
	tt.Key(ui.Shift, ui.KeyPageDown)
	is("a page down, selecting", -1, 5*line)
	// A click leaves the text where it is, and typing gives it its room.
	low := func() {
		t.Helper()
		b := ed.el.LayoutBounds()
		at := ui.Point{X: b.X + 60, Y: b.Y + b.H - 40}
		top := ed.rows[ed.ids[ed.caretPara()]].el.LayoutBounds().Y
		id := ed.ids[ed.caretPara()]
		tt.ClickAt(at)
		settle(tt)
		if lv := ed.rows[id]; !near(lv.el.LayoutBounds().Y, top) {
			t.Errorf("a click moves the text by %v", lv.el.LayoutBounds().Y-top)
		}
		if _, b := caretRoom(t, ed); b > 2*line {
			t.Fatalf("the click is %v from the bottom", b)
		}
	}
	low()
	row := ed.rows[ed.ids[ed.caretPara()]]
	was := row.el.Bounds().Y
	tt.Type("灯")
	tt.Frame()
	if d := was - row.el.Bounds().Y; d <= 1 || d > 3*line {
		t.Errorf("a frame after typing it is %v up", d)
	}
	is("typed", -1, 5*line)
	low()
	ed.SetMarkedText(nil, "deng", ui.TextInputRange{Start: 4, End: 4})
	is("composed", -1, 5*line)
	ed.UnmarkText()
	low()
	tt.Key(0, ui.KeyRight)
	is("moved with a key", -1, 5*line)
	// At its end the text goes up as far, and with each line.
	ed.moveTo(ed.text.Len(), 0, false)
	is("at the end", -1, 5*line)
	for range 3 {
		tt.Key(0, ui.KeyEnter)
		is("a line more", -1, 5*line)
	}
	tt.Key(0, ui.KeyBackspace)
	is("one less", -1, -1)
	ed.moveTo(0, 0, false)
	is("at the start", 32, -1)
}

// In a low view the room is a quarter of it at each edge.
func TestCaretRoomLow(t *testing.T) {
	tt, ed := newRoomy(t, strings.Repeat("字\n", 60), 280)
	defer tt.Close()
	for range 20 {
		tt.Key(0, ui.KeyDown)
	}
	settle(tt)
	if _, b := caretRoom(t, ed); !near(b, 70) {
		t.Errorf("it has %v below, want 70", b)
	}
	for range 12 {
		tt.Key(0, ui.KeyUp)
	}
	settle(tt)
	if a, _ := caretRoom(t, ed); !near(a, 2*16*1.8) {
		t.Errorf("it has %v above", a)
	}
}

// What the last line paints is as high as without the space below it, where a
// click goes to its end.
func TestRoomBelowTheLastLine(t *testing.T) {
	for _, src := range []string{"上\n\n```\nabc\n```", "上\n\n| 甲 | 乙 |\n|---|---|\n| 一 | 二 |", "> 引文", "- 一", "字"} {
		with, ed := newRoomy(t, src, 480)
		without, plain := newRoomy(t, src, 480, func(o *Options) { o.RoomAbove, o.RoomBelow = 0, 0 })
		for _, at := range []int{0, ed.text.Len()} {
			ed.moveTo(at, 0, false)
			plain.moveTo(at, 0, false)
			settle(with)
			settle(without)
			a, b := with.Image(), without.Image()
			diff := 0
			for i := range a.Pix {
				if a.Pix[i] != b.Pix[i] {
					diff++
				}
			}
			if diff > 0 {
				t.Errorf("%q with the caret at %d paints %d bytes otherwise", src, at, diff)
			}
		}
		last := ed.rows[ed.ids[len(ed.ids)-1]].el.LayoutBounds()
		ed.moveTo(0, 0, false)
		with.ClickAt(ui.Point{X: 560, Y: last.Y + last.H - 4})
		with.Advance(time.Second)
		if ed.caretPara() != len(ed.ids)-1 && !strings.Contains(src, "|") && !strings.Contains(src, "`") {
			t.Errorf("%q: a click below it goes to %d", src, ed.caret)
		}
		with.Close()
		without.Close()
	}
}
