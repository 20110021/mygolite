package livemd

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// blinkInterval is how long the caret shows, and then hides, as it
// blinks: AppKit's, as ui's text inputs blink.
const blinkInterval = 530 * time.Millisecond

// breath is how the caret fades where the system draws it: a cycle is as
// long as a blink's two turns. It rests as long as VS Code's and Zed's do,
// shows and stays out for a moment at either end as VS Code's smooth one,
// and stops when a blink does.
var breath = ui.Breath{
	Rest: 500 * time.Millisecond,
	Lit:  330 * time.Millisecond, Fade: 250 * time.Millisecond, Dark: 230 * time.Millisecond,
	Cycles: int(blinkFor / (2 * blinkInterval)),
}

// blinkFor is how long the caret blinks after a key typed, a move of the
// caret or the focus coming, as ui's text inputs: then it stays shown, and
// the window sleeps.
const blinkFor = 30 * time.Second

// restartBlink shows the caret for a whole blink from now, as after a key
// typed or a move of the caret, and blinks it on the window's clock while
// the editor has the focus in a window drawn active: the timer sleeps
// between turns, and no frame is asked for in between, nor at all while
// the window is in the background. The caller paints the change. Where the
// system fades the caret, it takes no timer (breath).
func (ed *editor) restartBlink() {
	ed.stopBlink()
	ed.blinkOn = true
	ed.blinkSince = ed.c.Now()
	if ed.blinks() && !ed.c.BreathesCaret() {
		ed.blinkCancel = ed.c.After(blinkInterval, ed.blinkTurn)
	}
}

// blinks reports whether the caret blinks: the editor has the focus, can
// be edited, and its window is drawn active.
func (ed *editor) blinks() bool {
	return ed.focused && !ed.opts.ReadOnly && ed.active != nil && ed.active.Peek()
}

// blinkTurn shows or hides the caret, and waits for the next turn.
func (ed *editor) blinkTurn() {
	ed.blinkCancel = nil
	if !ed.blinks() {
		ed.blinkOn = true
		return
	}
	// A drag selecting shows the caret where it goes; after blinkFor it
	// stays shown, asking for no frames until a key or a move.
	done := ed.c.Now().Sub(ed.blinkSince) >= blinkFor
	on := !ed.blinkOn || ed.dragging || done
	if on != ed.blinkOn {
		ed.blinkOn = on
		if pv := ed.rows[ed.ids[ed.caretPara()]]; pv != nil && pv.el.Valid() {
			pv.el.Repaint()
		}
	}
	if !done {
		ed.blinkCancel = ed.c.After(blinkInterval, ed.blinkTurn)
	}
}

// stopBlink stops the caret's timer.
func (ed *editor) stopBlink() {
	if ed.blinkCancel != nil {
		ed.blinkCancel()
		ed.blinkCancel = nil
	}
}

// dragStepEvery is how often a drag past the editor's edge scrolls it.
const dragStepEvery = 16 * time.Millisecond

// dragScroll scrolls the text while a drag selecting holds the pointer
// above or below the editor, as NSTextView does, faster the further out
// the pointer is, extending the selection as the text moves under it.
// It steps on the window's clock and stops as the drag ends, the pointer
// comes back, or the text can go no further.
func (ed *editor) dragScroll() {
	if !ed.dragging || ed.scrollCancel != nil || ed.pastEdge() == 0 {
		return
	}
	ed.dragLast = time.Time{}
	ed.scrollCancel = ed.c.After(dragStepEvery, ed.dragStep)
}

// dragStep scrolls by one step, and extends the selection to the pointer
// over the text that came into view.
func (ed *editor) dragStep() {
	ed.scrollCancel = nil
	d := ed.pastEdge()
	if !ed.dragging || d == 0 {
		return
	}
	// DIPs a second, as far out as the pointer is, for the time since the
	// last step: a frame late scrolls as far.
	now := ed.c.Now()
	dt := float32(dragStepEvery.Seconds())
	if !ed.dragLast.IsZero() {
		dt = min(max(float32(now.Sub(ed.dragLast).Seconds()), 0), 0.1)
	}
	ed.dragLast = now
	step := min(max(abs32(d)*30, 120), 3600) * dt
	if d < 0 {
		step = -step
	}
	if !ed.list.ScrollBy(step) {
		return
	}
	ed.c.After(0, func() {
		// Once the frame laid out what came into view.
		if ed.dragging {
			ed.dragTo(ed.dragAt)
		}
	})
	ed.scrollCancel = ed.c.After(dragStepEvery, ed.dragStep)
}

// pastEdge returns how far the pointer of a drag is above the editor's
// top (negative) or below its bottom (positive), 0 within.
func (ed *editor) pastEdge() float32 {
	b := ed.el.LayoutBounds()
	switch y := ed.dragAt.Y; {
	case y < b.Y:
		return y - b.Y
	case y > b.Y+b.H:
		return y - (b.Y + b.H)
	}
	return 0
}

// stopDrag ends a drag selecting, and its scrolling.
func (ed *editor) stopDrag() {
	ed.dragging = false
	if ed.scrollCancel != nil {
		ed.scrollCancel()
		ed.scrollCancel = nil
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
