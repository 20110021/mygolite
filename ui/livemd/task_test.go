package livemd

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTask(t *testing.T) {
	changed := 0
	tt, ed := newTester(t, "- [ ] 灯火\n- [x] 二\n- 三\n\n尾", Options{FontSize: 16, LineHeight: 1.8, OnChange: func() { changed++ }})
	defer tt.Close()
	tt.SetScale(2)
	ed.doc.SetSelection(20, 20)
	settle(tt)
	row := func(i int) *lineView { return ed.rows[ed.ids[i]] }
	box := func(i int) ui.Point {
		lv := row(i)
		b := lv.el.LayoutBounds()
		r, _ := ed.boxRect(lv.t.(*hungText))
		return ui.Point{X: b.X + lv.left + r.X + r.W/2, Y: b.Y + lv.above + r.Y + r.H/2}
	}
	ink := func(i int) int {
		p := box(i)
		return inkIn(tt.Image(), ui.Rect{X: p.X - 7, Y: p.Y - 7, W: 14, H: 14}, 2)
	}
	if a, b := shown(ed, 0), shown(ed, 1); a != "灯火" || b != "二" {
		t.Fatalf("they show %q and %q", a, b)
	}
	// The text of the three is in line.
	if a, b := row(0).t.(*hungText).x, row(2).t.(*hungText).x; a != b {
		t.Errorf("the text of a task is at %v, of an item at %v", a, b)
	}
	if a, b := ink(0), ink(1); a == 0 || b < 2*a {
		t.Errorf("a box has %d pixels, a ticked one %d", a, b)
	}
	// A click ticks it, on its way in the same frame, and is all it does.
	steps, before := len(ed.doc.undo), ed.caret
	tt.ClickAt(box(0))
	tt.Frame()
	if got := ed.doc.Text(); got != "- [x] 灯火\n- [x] 二\n- 三\n\n尾" {
		t.Fatalf("ticked, it is %q", got)
	}
	if ed.caret != before || len(ed.doc.undo) != steps+1 || changed != 1 || shown(ed, 0) != "灯火" {
		t.Errorf("the caret went to %d, %d steps, %d changes, showing %q", ed.caret, len(ed.doc.undo)-steps, changed, shown(ed, 0))
	}
	if tr := row(0).turn; tr == nil || tr.tick.x >= 0 {
		t.Error("the tick does not fade in")
	}
	// Clicked again on its way, it turns back from there.
	tt.Advance(3 * frame)
	tt.ClickAt(box(0))
	tt.Frame()
	if tr := row(0).turn; tr == nil || tr.tick.x <= 0 || tr.tick.x >= 1 {
		t.Error("the tick does not fade out from where it was")
	}
	settle(tt)
	tt.Command("undo")
	tt.Command("undo")
	if got := ed.doc.Text(); got != "- [ ] 灯火\n- [x] 二\n- 三\n\n尾" {
		t.Errorf("undone, it is %q", got)
	}
	// The caret goes into the box from the text, and it shows.
	ed.doc.SetSelection(6, 6)
	tt.Frame()
	if got := shown(ed, 0); got != "灯火" {
		t.Errorf("at its text, it shows %q", got)
	}
	tt.Key(0, ui.KeyLeft)
	if got := shown(ed, 0); ed.caret != 5 || got != "[ ] 灯火" || !row(0).key.lead {
		t.Errorf("in the box at %d, it shows %q", ed.caret, got)
	}
	tt.Key(0, ui.KeyRight)
	if got := shown(ed, 0); ed.caret != 6 || got != "灯火" {
		t.Errorf("back at %d, it shows %q", ed.caret, got)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyHome)
	if ed.caret != 6 {
		t.Errorf("Home goes to %d", ed.caret)
	}
	// A new task has its box at once.
	ed.doc.SetSelection(8, 8)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if row(1).boxed() != 1 || shown(ed, 1) != "" {
		t.Errorf("the next task shows %q", shown(ed, 1))
	}
}

func TestTaskReadOnly(t *testing.T) {
	tt, ed := newTester(t, "- [ ] 灯火", Options{FontSize: 16, ReadOnly: true})
	defer tt.Close()
	settle(tt)
	lv := ed.rows[ed.ids[0]]
	b := lv.el.LayoutBounds()
	r, _ := ed.boxRect(lv.t.(*hungText))
	tt.ClickAt(ui.Point{X: b.X + lv.left + r.X + 5, Y: b.Y + lv.above + r.Y + 5})
	if got := ed.doc.Text(); got != "- [ ] 灯火" {
		t.Errorf("read only, it is %q", got)
	}
}
