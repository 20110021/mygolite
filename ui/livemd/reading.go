package livemd

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// An editor that is read-only shows its document as it reads, without a caret:
// the text can be selected and copied, and nothing in the editor changes it.
// As no caret shows where they would go, the keys scroll.

// setReadOnly has the user change the document in the editor, or not.
func (ed *editor) setReadOnly(on bool) {
	if on == ed.readOnly {
		return
	}
	ed.sync()
	if on {
		ed.commitCompose() // it was typed before
		ed.stopDrag()
	}
	ed.pager.left = spring{}
	ed.readOnly = on
	ed.restartBlink()
	ed.refresh()
	ed.el.Repaint() // which has assistive technology told
	if ed.width > 0 {
		// The caret comes or goes, though nothing else does.
		if lv := ed.rows[ed.ids[ed.caretPara()]]; lv != nil && lv.el.Valid() {
			lv.el.Repaint()
		}
	}
}

// pager scrolls the view for the keys, left of the way still to go.
type pager struct {
	loop *ui.FrameLoop
	left spring
	new  bool // no frame of it yet
}

// readKey is what a key does in a read-only editor: what is selected stays so.
// It reports whether that is all it does.
func (ed *editor) readKey(key ui.Key, mods ui.Modifiers) bool {
	shift := mods == ui.Shift
	if mods != 0 && !(shift && key == ui.KeySpace) {
		return false
	}
	line := ed.look.rowHeight()
	page := max(ed.el.LayoutBounds().H-2*line, line)
	switch key {
	case ui.KeyDown:
		ed.scroll(2 * line)
	case ui.KeyUp:
		ed.scroll(-2 * line)
	case ui.KeySpace, ui.KeyPageDown, ui.KeyPageUp:
		if shift || key == ui.KeyPageUp {
			page = -page
		}
		ed.scroll(page)
	case ui.KeyHome:
		ed.pager.left = spring{}
		ed.showFrom(0, 0)
	case ui.KeyEnd:
		ed.pager.left = spring{}
		ed.showFrom(ed.text.Len(), 0)
	case ui.KeyLeft, ui.KeyRight:
	default:
		return false
	}
	return true
}

// scroll scrolls the view by dy, on from where it is on its way to.
func (ed *editor) scroll(dy float32) {
	pg := &ed.pager
	if ed.still {
		ed.list.ScrollBy(dy)
		return
	}
	if pg.left == (spring{}) {
		pg.new = true
	}
	pg.left.x += dy
	pg.loop.Start()
}

// pageStep is a frame of the way, and reports whether another follows.
func (ed *editor) pageStep(f ui.Frame) bool {
	pg := &ed.pager
	if pg.left == (spring{}) {
		return false
	}
	d := f.Delta
	if pg.new {
		pg.new, d = false, motionStep
	}
	was := pg.left.x
	pg.left = pg.left.after(min(d, 100*time.Millisecond), ed.motion().Settle)
	if pg.left.rests() {
		pg.left = spring{}
	}
	if !ed.list.ScrollBy(was - pg.left.x) {
		pg.left = spring{} // at the end
	}
	return pg.left != spring{}
}
