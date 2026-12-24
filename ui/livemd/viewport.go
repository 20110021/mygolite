package livemd

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// Viewport is the part of a document an editor given it (Options.Viewport)
// shows, by the text at its top: an app that keeps it opens the document
// there again, however wide and large the text is then.
type Viewport struct {
	ed *editor
	// top and above are where the editor opens, and then what Top told last.
	top   int
	above float32
}

// NewViewport returns a viewport that opens where Top told, with 0, 0 at the
// document's start.
func NewViewport(top int, above float32) *Viewport { return &Viewport{top: top, above: above} }

// Top returns the rune the line at the top of the view starts at, as lines
// wrap, and how much of the line is above the view, 1 being all of it. Of
// what shows in place of its source, as a picture, it is the start. Once the
// editor is gone it is what it was when last asked.
func (v *Viewport) Top() (top int, above float32) {
	v.top, v.above = v.now()
	return v.top, v.above
}

// now returns where the view is, or where it was last known to be.
func (v *Viewport) now() (top int, above float32) {
	if v.ed == nil || !v.ed.el.Valid() {
		return v.top, v.above
	}
	v.ed.sync()
	if top, above, ok := v.ed.top(); ok {
		return top, above
	}
	return v.top, v.above
}

// top returns where the view is, as Viewport.Top does, and false before the
// first frame.
func (ed *editor) top() (top int, above float32, ok bool) {
	if ed.stats.painted == 0 || !ed.el.Valid() {
		return 0, 0, false
	}
	at := ed.el.LayoutBounds().Y + ed.opts.PaddingY
	var lv *lineView
	var box ui.Rect
	for _, r := range ed.rows {
		if !r.el.Valid() || r.t == nil {
			continue
		}
		// The last row that starts at the top of the view or above it.
		if b := r.el.LayoutBounds(); b.H > 0 && b.Y <= at+0.5 && (lv == nil || b.Y > box.Y) {
			lv, box = r, b
		}
	}
	if lv == nil {
		return 0, 0, true
	}
	p, ok := ed.index(lv.id)
	if !ok {
		return 0, 0, false
	}
	ps := ed.text.paraStart(p)
	if lv.key.folds && !lv.key.source {
		return ps, (at - box.Y) / box.H, true
	}
	y := at - box.Y - lv.above
	start, _, ly, lh := lv.t.line(lv.t.positionAt(0, max(y, 0)))
	if lh <= 0 {
		return ps, 0, true
	}
	if start > 0 {
		ps += lv.undisplay(start) // else before the marks it starts with
	}
	return ps, (y - ly) / lh, true
}

// openAt has the editor show from its viewport on, as wide as it now is: until
// its first frame, as the user may scroll from then on.
func (ed *editor) openAt() {
	if v := ed.opts.Viewport; v != nil && ed.stats.painted == 0 {
		ed.showFrom(v.top, v.above)
	}
}

// showFrom scrolls at once to where top would return the same.
func (ed *editor) showFrom(top int, above float32) {
	defer ed.pass()()
	ed.gliding = false
	ed.setLook()
	at := max(0, min(top, ed.text.Len()))
	p := ed.text.paraAt(at)
	lv := ed.view(p, ed.width)
	y := above * lv.h
	if !lv.key.folds || lv.key.source {
		_, _, ly, lh := lv.t.line(text.CaretPosition{Index: lv.display(at - ed.text.paraStart(p))})
		y = lv.above + ly + above*lh
		if ct := chunksOf(lv.t); ct != nil && ct.rest != nil {
			// A view and more below, whose height is a guess until
			// then: the list goes no further than its end.
			ct.layDown(ly + max(ed.el.LayoutBounds().H*1.5, 2000))
		}
	}
	ed.list.ShowFrom(p, max(y, 0))
}
