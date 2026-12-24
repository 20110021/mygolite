package livemd

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// inkIn returns how many pixels of im in r, in DIPs, are not of the paper.
func inkIn(im *image.RGBA, r ui.Rect, scale float32) int {
	n := 0
	paper := im.RGBAAt(im.Rect.Max.X-2, im.Rect.Max.Y-2)
	for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
		for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
			if im.RGBAAt(x, y) != paper {
				n++
			}
		}
	}
	return n
}

// A line goes through struck text, spaces too, and not through its marks.
func TestStruck(t *testing.T) {
	tt, ed := newTester(t, "甲~~丙　　　丁~~乙\n尾", Options{FontSize: 16, LineHeight: 1.8})
	defer tt.Close()
	tt.SetScale(2)
	at := func(i int) ui.Rect { // rune i shown of the first line
		lv := ed.rows[ed.ids[0]]
		r, b := lv.t.selection(i, i+1)[0], lv.el.LayoutBounds()
		return ui.Rect{X: b.X + lv.left + r.X + 2, Y: b.Y + lv.above + r.Y, W: r.W - 4, H: r.H}
	}
	ed.doc.SetSelection(11, 11)
	settle(tt)
	if got := shown(ed, 0); got != "甲丙　　　丁乙" {
		t.Fatalf("shows %q", got)
	}
	im := tt.Image()
	for i := 2; i < 5; i++ {
		if r := at(i); abs(inkIn(im, r, 2)-int(r.W*4)) > 4 {
			t.Errorf("space %d has %d pixels of a line", i, inkIn(im, r, 2))
		}
	}
	ed.doc.SetSelection(3, 3)
	settle(tt)
	if got := shown(ed, 0); got != "甲~~丙　　　丁~~乙" {
		t.Fatalf("at the caret it shows %q", got)
	}
	// The line slides with its text as the marks go.
	ed.doc.SetSelection(11, 11)
	tt.Frame()
	lv := ed.rows[ed.ids[0]]
	if lv.turn == nil || lv.turn.part(1).dx.x <= 0 {
		t.Fatal("the text does not slide")
	}
	if n := inkIn(tt.Image(), at(3), 2); n == 0 {
		t.Error("the line does not show on its way")
	}
}
