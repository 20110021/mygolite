package livemd

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// cover is what floats over the editor's top right corner, w by h, and the
// space the text leaves above its first line to show what is under it: the
// start of a document scrolls no further down.
type cover struct {
	w, h float32
	// space is what there is, on its way to want, v how fast.
	space, want, v float32
	loop           *ui.FrameLoop
	fresh          bool // no frame of its way yet
}

// coverGap is the room between what covers the text and the match shown
// below it.
const coverGap = 8

func (ed *editor) setCover(w, h float32) {
	c := &ed.cover
	c.w, c.h = w, h
	if h <= 0 {
		ed.makeRoom(0)
		return
	}
	if s := ed.searching(); s != nil && s.at() >= 0 {
		ed.reveal = true
		ed.refresh()
	}
}

// uncover leaves the space above the first line that the match in line i,
// near the start of the document, needs to show clear of what covers it.
func (ed *editor) uncover(i int, lv *lineView) {
	c := &ed.cover
	if c.h <= 0 {
		return
	}
	// Where the match is with the document scrolled to its start.
	y := ed.opts.PaddingY - ed.cover.space + lv.above
	for j := range i {
		if y += ed.view(j, ed.width).h; y > c.h+coverGap {
			return
		}
	}
	for _, m := range ed.found(i, lv) {
		if !m.current {
			continue
		}
		for _, r := range lv.t.selection(m.start, m.end) {
			if lv.left+r.X+r.W > ed.width-c.w-coverGap && y+r.Y < c.h+coverGap {
				ed.makeRoom(max(c.want, c.h+coverGap-y-r.Y))
			}
		}
	}
}

// makeRoom has the space above the first line go to want.
func (ed *editor) makeRoom(want float32) {
	c := &ed.cover
	if want == c.want {
		return
	}
	c.want = want
	if ed.still {
		c.v = 0
		ed.setSpace(want)
		return
	}
	c.fresh = true
	c.loop.Start()
}

// coverStep is a frame of the space on its way, and reports whether another
// follows.
func (ed *editor) coverStep(f ui.Frame) bool {
	c, d := &ed.cover, f.Delta
	if c.fresh {
		c.fresh, d = false, time.Duration(motionStep)
	}
	s := spring{c.space - c.want, c.v}.after(d, ed.motion().Settle)
	if s.rests() {
		s = spring{}
	}
	c.v = s.v
	ed.setSpace(c.want + s.x)
	return s != spring{}
}

func (ed *editor) setSpace(space float32) {
	d := space - ed.cover.space
	if d == 0 {
		return
	}
	ed.cover.space = space
	if len(ed.ids) > 0 && ed.slide.id == ed.ids[0] {
		ed.slide.cy += d // the caret goes with its line
	}
	ed.refresh()
}
