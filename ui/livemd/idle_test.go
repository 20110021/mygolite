package livemd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A selection that goes on out of view asks for no frames at rest, and shows
// on what comes into view.
func TestSelectionRests(t *testing.T) {
	for off := range 30 {
		tt, ed := newWriter(t, strings.Repeat("海风从窗外吹进来。\n", 80), 0)
		at := ui.Point{X: 100, Y: 100}
		tt.Scroll(at, 0, -float32(300+off))
		settle(tt)
		for _, all := range []bool{true, false, true} {
			if all {
				tt.Key(ui.Cmd, ui.KeyA)
			} else {
				tt.ClickAt(ui.Point{X: 200, Y: 200})
			}
			settle(tt)
			frames := tt.Stats().Frames
			tt.Advance(20 * frame)
			if n := tt.Stats().Frames - frames; n > 1 {
				t.Fatalf("%d down, all selected %v: at rest it took %d frames", off, all, n)
			}
			for _, by := range []float32{-31, 74, -43} {
				tt.Scroll(at, 0, by)
				settle(tt)
				ed.restartBlink() // for the caret to be as dark in both
				if lv := ed.rows[ed.ids[ed.caretPara()]]; lv != nil && lv.el.Valid() {
					lv.el.Repaint()
				}
				tt.Frame()
				got := tt.Image()
				for _, lv := range ed.rows {
					if lv.el.Valid() {
						lv.el.Repaint()
					}
				}
				tt.Frame()
				if !bytes.Equal(got.Pix, tt.Image().Pix) {
					t.Fatalf("%d down, all selected %v: scrolled by %v, a line shows as it was", off, all, by)
				}
			}
		}
	}
}
