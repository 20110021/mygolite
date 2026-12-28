package livemd

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// What an edit does to the lines around it: they glide to where it puts
// them, the text that goes to another line with it fades in there, and so
// does the caret, while it fades where it was. It does not slide there: it
// would go over the text, and be on its way still as the next letters come.

// wayLines is how many lines' height the text glides to make room for an
// edit, or to close over one: further, it is there at once.
const wayLines = 4

// maxLeft is how many carets fade at once where they were, as Enter
// repeats.
const maxLeft = 8

// leftCaret is a caret that fades where it was: at (x, y) in the row of line
// id, h high.
type leftCaret struct {
	id      uint64
	x, y, h float32
	seen    float32   // how much of its color it had
	since   time.Time // zero before its first frame
}

// caretSpot returns the caret as the last frame showed it, in its row or,
// should that go, in the one above, and false if it did not show.
func (ed *editor) caretSpot() (at, above leftCaret, ok bool) {
	s := &ed.slide
	lv := ed.rows[s.id]
	if s.id == 0 || lv == nil || !lv.el.Valid() || !ed.blinkOn {
		return at, above, false
	}
	at = leftCaret{id: s.id, x: s.cx + s.x.x, y: s.cy + s.y.x, h: s.h, seen: ed.caretSeen()}
	if i, ok := ed.index(s.id); ok && i > 0 {
		if up := ed.rows[ed.ids[i-1]]; up != nil && up.el.Valid() {
			above = at
			above.id = up.id
			above.y += lv.el.LayoutBounds().Y - up.el.LayoutBounds().Y
		}
	}
	return at, above, true
}

// caretSeen returns how much of its color the caret shows now.
func (ed *editor) caretSeen() float32 {
	now, seen := ed.c.Now(), float32(1)
	if ed.c.BreathesCaret() {
		seen = breathSeen(now.Sub(ed.blinkSince))
	}
	return seen * (1 - ed.arriving(now))
}

// breathSeen returns how much of its color a caret shows d after it came
// to rest, as breath has it.
func breathSeen(d time.Duration) float32 {
	b := breath
	cycle := b.Lit + b.Fade + b.Dark + b.Fade
	if d -= b.Rest; d <= 0 || d >= time.Duration(b.Cycles)*cycle {
		return 1
	}
	switch d %= cycle; {
	case d < b.Lit:
		return 1
	case d < b.Lit+b.Fade:
		return 1 - float32(d-b.Lit)/float32(b.Fade)
	case d < b.Lit+b.Fade+b.Dark:
		return 0
	}
	return float32(d-b.Lit-b.Fade-b.Dark) / float32(b.Fade)
}

// arriving returns how much of its color the caret lacks at now, new on its
// line.
func (ed *editor) arriving(now time.Time) float32 {
	if ed.arrived.IsZero() {
		return 0
	}
	x := (spring{x: typedGap}).after(now.Sub(ed.arrived), ed.motion().Settle).x
	if x < 0.02 {
		ed.arrived = time.Time{}
		return 0
	}
	return x
}

// makeWay has the lines glide to where an edit, which changes the text next,
// puts them, unless one is to go further than most, and returns what to call
// after it, for the caret.
func (ed *editor) makeWay(most float32) func() {
	if !ed.focused || ed.motion().HardText {
		return func() {}
	}
	// The spring that all else moves on, as the list has it.
	w := 4.744 / ed.motion().Settle.Seconds()
	period := time.Duration(2 * math.Pi / w * float64(time.Second))
	ed.list.GlideRows(ui.Animation{Spring: ui.SpringOptions{Duration: period, Precision: 0.1}}, most)
	at, above, ok := ed.caretSpot()
	return func() {
		ed.repaintCode()
		if ok && !ed.still {
			ed.leaveCaret(at, above)
		}
	}
}

// leaveCaret has the caret fade where it was, at, or above should its row be
// gone, and fade in where it is, if it is on another line.
func (ed *editor) leaveCaret(at, above leftCaret) {
	if ed.width <= 0 || ed.anchor != ed.caret {
		return
	}
	i := ed.caretPara()
	lv := ed.view(i, ed.width)
	if _, y, _ := ed.shownCaret(i, lv); lv.id == at.id && (abs32(y-at.y) < 1 || ed.grows(lv)) {
		return
	}
	if _, ok := ed.index(at.id); !ok {
		at = above
	}
	ed.arrived = ed.c.Now().Add(-motionStep)
	row := ed.rows[at.id]
	if row == nil || !row.el.Valid() || at.seen <= 0 {
		return
	}
	for _, l := range ed.left {
		if l.since.IsZero() {
			return // an edit before, in this frame, had it leave
		}
	}
	ed.left = append(ed.left, at)
	ed.left = ed.left[max(0, len(ed.left)-maxLeft):]
	row.el.Repaint()
}

// drawLeft draws the carets that fade in the row of line id, whose box is r.
func (ed *editor) drawLeft(id uint64, p *ui.Painter, r ui.Rect) {
	if len(ed.left) == 0 {
		return
	}
	now, settle := p.Now(), ed.motion().Settle
	keep := ed.left[:0]
	for _, l := range ed.left {
		if l.id == id {
			if l.since.IsZero() {
				l.since = now.Add(-motionStep)
			}
			seen := l.seen * (spring{x: 1}).after(now.Sub(l.since), settle).x
			if seen < 0.02 || p.ReduceMotion() {
				continue
			}
			w, radius := ed.look.caretShape()
			p.CaretMark(ui.Rect{X: r.X + l.x - (w-1)/2, Y: r.Y + l.y, W: w, H: l.h}, ed.look.Caret.Alpha(seen), radius)
			p.AnimationFrame()
		}
		keep = append(keep, l)
	}
	ed.left = keep
}

// shownCaret returns where the caret is in line i's row, and how high it is: as
// the text, not as its line.
func (ed *editor) shownCaret(i int, lv *lineView) (x, y, h float32) {
	x, y, ch := ed.caretIn(i, lv)
	h = min(ch, ed.look.styleOf(lv.info).Size*1.3)
	return lv.left + x, lv.above + y + (ch-h)/2, h
}

// caretShape returns how wide the caret is, and how round its corners are.
func (lk *look) caretShape() (w, radius float32) {
	if w = lk.CaretWidth; w > 1 {
		radius = w / 2
	}
	return w, radius
}
