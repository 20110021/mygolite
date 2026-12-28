package livemd

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// What moves in the editor moves as on one spring, damped so that it never
// swings past its end: it sets off gently, and settles gently. The caret
// slides to its place, the text makes room for the marks that show and
// closes over those that hide, and the view follows the caret, all in
// step; and what is asked to go elsewhere on its way, as while a key
// repeats, goes on from where it is as fast as it was. None of it waits:
// the caret is where it is for the keys at once, and the frame that shows
// a change shows the first step of the way.
//
// With the desktop asking for less motion, nothing moves.

// Motion sets how softly things move in an editor.
type Motion struct {
	// Settle is how long the caret, the text and the view take to all but
	// reach their places (95%): 0 for the default, 180 ms.
	Settle time.Duration
	// HardText shows what is typed at once, and has the text after it
	// jump, rather than fade in and slide.
	HardText bool
}

const defaultSettle = 180 * time.Millisecond

const (
	// motionStep is the time the first frame of a motion counts.
	motionStep = 16 * time.Millisecond
	// motionGap is how long after its last frame the caret still goes on
	// from there.
	motionGap = 100 * time.Millisecond
	// slideLines is how many lines away the caret still slides to its
	// place: further, the eye does not follow it.
	slideLines = 12
	// typedGap is how much a letter typed lacks of its color at first: it
	// is there at once, and then fills in.
	typedGap = 0.65
	// maxTyped is how many runes an edit may put in for them to fade in.
	maxTyped = 32
)

func (ed *editor) motion() Motion {
	var m Motion
	if ed.opts.Motion != nil {
		m = ed.opts.Motion()
	}
	if m.Settle <= 0 {
		m.Settle = defaultSettle
	}
	return m
}

// spring is something on its way: how far it is from its place, and how
// fast that changes, a second.
type spring struct{ x, v float32 }

// after returns the spring d later, one that settles in settle.
func (s spring) after(d, settle time.Duration) spring {
	w := 4.744 / settle.Seconds() // where (1+wt)·e^-wt is 0.05
	t, x, v := d.Seconds(), float64(s.x), float64(s.v)
	e, k := math.Exp(-w*t), v+w*x
	return spring{float32((x + k*t) * e), float32((v - w*k*t) * e)}
}

// rests reports whether s is all but in its place, and slow, in DIPs.
func (s spring) rests() bool { return abs32(s.x) < 0.25 && abs32(s.v) < 15 }

// slide is the caret on its way: where it is, in the row of line id, and
// how far from there it still shows.
type slide struct {
	id     uint64
	cx, cy float32
	h      float32 // how high it is
	x, y   spring
	at     time.Time
	// typed says an edit moved the caret: it slides along its line, and
	// goes to another at once, its text not swept over (flow.go).
	typed bool
}

// slideTo returns how far from (cx, cy) in line id's row the caret shows
// in this frame, and whether it is still on its way.
func (ed *editor) slideTo(p *ui.Painter, id uint64, cx, cy float32) (float32, float32, bool) {
	s, now := &ed.slide, p.Now()
	settle, d := ed.motion().Settle, now.Sub(s.at)
	s.at = now
	if s.id != id || s.cx != cx || s.cy != cy {
		// One on its way turns to its new place within this frame's step:
		// a step more would show each time a key repeats. One at rest, or
		// out of view for a while, sets off.
		if s.x == (spring{}) && s.y == (spring{}) || d > motionGap {
			s.x, s.y, d = s.x.after(d, settle), s.y.after(d, settle), motionStep
		}
		var dx, dy float32
		if from, to := ed.rows[s.id], ed.rows[id]; s.id != 0 && from != nil && to != nil && from.el.Valid() && to.el.Valid() {
			// Both as this frame has them: a scroll moves the text and the
			// caret's way with it.
			a, b := from.el.LayoutBounds(), to.el.LayoutBounds()
			dx, dy = a.X+s.cx-b.X-cx, a.Y+s.cy-b.Y-cy
		} else {
			s.x, s.y = spring{}, spring{}
			if to != nil && s.typed && ed.grows(to) && to.turn.grow.bare {
				dy = to.turn.grow.down // a selection was deleted
			}
		}
		// The same line may be off by a rounding error.
		if s.typed && abs32(dy) >= 1 && !ed.grows(ed.rows[id]) || abs32(dy) > slideLines*ed.look.rowHeight() {
			dx, dy, s.x, s.y = 0, 0, spring{}, spring{}
		}
		s.x.x += dx
		s.y.x += dy
		s.id, s.cx, s.cy = id, cx, cy
	}
	s.x, s.y = s.x.after(d, settle), s.y.after(d, settle)
	if p.ReduceMotion() || s.x.rests() && s.y.rests() {
		s.x, s.y = spring{}, spring{}
	}
	return s.x.x, s.y.x, s.x != spring{} || s.y != spring{}
}

// grows reports whether the caret, in line lv, goes along with its text, on
// the way to another look.
func (ed *editor) grows(lv *lineView) bool {
	if lv == nil || lv.turn == nil || lv.turn.grow == nil {
		return false
	}
	i, ok := ed.index(lv.id)
	return ok && lv.turn.grow.keeps(lv, lv.display(ed.caret-ed.text.paraStart(i)))
}

// glide scrolls the caret's line into view step by step, after a move of
// the caret near what shows, and reports whether it does.
func (ed *editor) glide(i int, y, h float32) bool {
	need, ok := ed.outOfView(i, y, h)
	if !ok || ed.still || abs32(need) > ed.glideReach(i) {
		return false
	}
	if need == 0 {
		ed.wholeY, _ = ed.rowTop(i)
		return true
	}
	if !ed.gliding {
		ed.gliding, ed.glideNew, ed.glideV = true, true, 0
	}
	ed.glideFrom = ed.c.Now()
	ed.glideLoop.Start()
	return true
}

// caretPart returns the part of line i to show for the caret, from its row's
// top: the caret's visual line, and, as the caret goes there, the picture of
// an image, as far as the view has room.
func (ed *editor) caretPart(i int, lv *lineView, goes bool) (y, h float32) {
	_, y, h = ed.caretIn(i, lv)
	y, h = lv.above+y, max(h, 1)
	if goes && lv.key.pic != nil {
		h = max(h, min(lv.above+lv.textH+lv.below-y, ed.el.LayoutBounds().H))
	}
	return y, h
}

// glideReach returns how far the view glides to show the caret in line i:
// further, it is there at once. To a line next to the caret's last, it is as
// far as the picture between them is high.
func (ed *editor) glideReach(i int) float32 {
	h := ed.el.LayoutBounds().H
	if j, ok := ed.index(ed.slide.id); ok && abs(i-j) <= 1 {
		return max(h, pictureHeight+2*ed.pictureGap()+4*ed.look.rowHeight())
	}
	return h / 2
}

// glideStep is a frame of a glide, and reports whether another follows.
func (ed *editor) glideStep(f ui.Frame) bool {
	ed.gliding = ed.gliding && ed.glideOn(f)
	return ed.gliding
}

func (ed *editor) glideOn(f ui.Frame) bool {
	d := f.Delta
	if ed.glideNew {
		ed.glideNew, d = false, motionStep
	}
	i := ed.caretPara()
	if !ed.focused || ed.dragging {
		return false
	}
	lv := ed.view(i, ed.width)
	y, h := ed.caretPart(i, lv, ed.whole)
	if s := ed.searching(); s == nil || s.at() < 0 {
		y, h = ed.withRoom(y, h, 0)
	}
	need, ok := ed.outOfView(i, y, h)
	at, _ := ed.rowTop(i)
	ed.wholeY = at
	if !ok || need == 0 {
		return false
	}
	settle := ed.motion().Settle
	s := spring{need, ed.glideV}.after(d, settle)
	// A glide that takes long is held up by what scrolls otherwise.
	last := s.rests() || f.Now.Sub(ed.glideFrom) > 3*settle
	if last {
		s = spring{}
	}
	ed.glideV = s.v
	ed.wholeY = at - (need - s.x)
	return ed.list.ScrollBy(need-s.x) && !last
}

// outOfView returns how far the part of line i from y down, h high, is
// below what shows, or, negative, above, and false where neither its row nor
// one next to it is laid out.
func (ed *editor) outOfView(i int, y, h float32) (float32, bool) {
	at, ok := ed.rowTop(i)
	if !ok {
		return 0, false
	}
	eb := ed.el.LayoutBounds()
	switch top := at + y - eb.Y; {
	case top < 0:
		return top, true
	case top+h > eb.H:
		return min(top+h-eb.H, top), true
	}
	return 0, true
}

// rowTop returns where the row of line i is, or is to be next to one that
// is laid out: the list has no rows far out of view, as past a picture.
func (ed *editor) rowTop(i int) (float32, bool) {
	row := func(i int) (ui.Rect, bool) {
		if i < 0 || i >= len(ed.ids) {
			return ui.Rect{}, false
		}
		lv := ed.rows[ed.ids[i]]
		if lv == nil || !lv.el.Valid() || lv.t == nil {
			return ui.Rect{}, false
		}
		b := lv.el.LayoutBounds()
		return b, b.H > 0
	}
	if b, ok := row(i); ok {
		return b.Y, true
	}
	if b, ok := row(i - 1); ok {
		return b.Y + b.H, true
	}
	if b, ok := row(i + 1); ok {
		return b.Y - ed.view(i, ed.width).h, true
	}
	return 0, false
}

// turn is a line on its way from one layout to the next as marks show or
// hide: what stays slides, what shows fades in, and what hides fades out.
type turn struct {
	// from is the line as it was, and out the marks in it that hide.
	from *lineView
	out  [][2]int
	// parts are the runes of the line as it is, in order.
	parts []part
	// was, unless 0, says that the line is another altogether, as a heading
	// that is source now: all of what it was, seen as much as that, fades
	// out while what it is fades in.
	was float32
	// grow, unless nil, is the way of the text of a line whose look as a
	// heading changes (grow.go), in place of parts, out and ghosts.
	grow *growth
	// lead says the marks of its lead come or go too.
	lead bool
	// rule is how far from there the line is on its way to be a rule, or to
	// be its source.
	rule spring
	// tint is how far from there what is behind the line, as code, is on its
	// way to show or not, and role what the line was to its block
	// (codeway.go).
	tint spring
	role codeLine
	// box and tick are how far the last marker of its lead is from being a
	// check box, or none, and that from being ticked, or not.
	box, tick spring
	// ghosts are the runes deleted that still show, the last deleted last.
	ghosts []ghost
	// strips are the runes that went to another visual line, where they were
	// (wrap.go).
	strips []strip
	// came is the text that came with the lines below, unless none (roll.go).
	came [2]int
	// layers are the looks its text had (restyle.go).
	layers []layer
	// in is how far from its place the last marker of its lead was, as
	// the text beside it.
	in spring
	// since is when the first frame showed it.
	since time.Time
}

// part is display runes up to end: dx how far from their place they were as
// the turn began, and gap what they lacked of their color.
type part struct {
	end     int
	dx, gap spring
	crossed bool // from another visual line, or from far on theirs
	// look is how much of their color the letters lack as those they were
	// fade, and dress what the new they have besides, dressStrike and such,
	// lacks of its (restyle.go).
	// Those under the ones they were have it from the start, nearly (under).
	look, dress spring
	new         uint8
	under       bool
	// roll says how it comes with the lines below, on a visual line at y, h
	// high, and from is where it starts (roll.go).
	roll roll
	y, h float32
	from int
}

// after returns the part d into the turn.
func (p part) after(d, settle time.Duration) part {
	p.dx, p.gap = p.dx.after(d, settle), p.gap.after(d, settle)
	if p.look != (spring{}) {
		p.look = p.look.after(d, settle)
	}
	if p.new != 0 {
		p.dress = p.dress.after(d, settle)
	}
	return p
}

// maxTurn is how long a line may be, in runes, to slide.
const maxTurn = 4000

// newTurn returns the way from old, the line as it was laid out, to lv, or
// nil if no mark came or went, or the two are too unlike.
func (ed *editor) newTurn(old, lv *lineView) *turn {
	tr := ed.newTextTurn(old, lv)
	if old.t == nil || old.key.gen != lv.key.gen || ed.still || ed.motion().HardText {
		return tr
	}
	if tint := ed.goesOn(old, func(t *turn) spring { return t.tint }, old.coded(), lv.coded()); tint != (spring{}) {
		if tr == nil {
			tr = &turn{from: old}
		}
		tr.tint, tr.role = tint, old.codeRole()
		ed.setOff()
	}
	return tr
}

// newTextTurn is newTurn without what is behind code.
func (ed *editor) newTextTurn(old, lv *lineView) *turn {
	grow := ed.newGrowth(old, lv)
	if grow == nil && old.t != nil {
		if old.info.raw != lv.info.raw && (old.key.folds || lv.key.folds || !alike(old, lv)) ||
			old.coded() != lv.coded() && !ed.motion().HardText {
			return ed.newFade(old, lv)
		}
	}
	var tr *turn
	if grow != nil {
		tr = &turn{from: old, grow: grow}
	} else {
		tr = ed.fadeDeleted(ed.textTurn(old, lv), old, lv)
	}
	if old.t != nil && old.key.lead != lv.key.lead && old.key.gen == lv.key.gen && old.info.lead() > 0 && lv.info.lead() > 0 {
		if tr == nil {
			tr = &turn{from: old}
		}
		tr.lead = true
	}
	if old.t != nil && old.key.gen == lv.key.gen && !ed.still {
		rule := ed.goesOn(old, func(t *turn) spring { return t.rule }, old.ruled(), lv.ruled())
		box := ed.goesOn(old, func(t *turn) spring { return t.box }, old.boxed(), lv.boxed())
		tick := ed.goesOn(old, func(t *turn) spring { return t.tick }, old.ticked(), lv.ticked())
		if rule != (spring{}) || box != (spring{}) || tick != (spring{}) {
			if tr == nil {
				tr = &turn{from: old}
			}
			tr.rule, tr.box, tr.tick = rule, box, tick
		}
	}
	a, ok1 := old.t.(*hungText)
	b, ok2 := lv.t.(*hungText)
	if tr == nil || !ok1 || !ok2 {
		return tr
	}
	if was := old.turn; was != nil && !was.since.IsZero() {
		if tr.in = was.in.after(max(ed.c.Now().Sub(was.since), 0), ed.motion().Settle); tr.in.rests() {
			tr.in = spring{}
		}
	}
	tr.in.x += a.x - b.x
	return tr
}

// textTurn is newTurn for the text, without its lead's marks.
func (ed *editor) textTurn(old, lv *lineView) *turn {
	if !alike(old, lv) {
		return nil
	}
	if old.key.compose != "" || lv.key.compose != "" {
		return ed.typedTurn(old, lv)
	}
	// The runes an edit left are those before and after what it changed.
	n0, n1 := old.info.runes, lv.info.runes
	pre, suf := n0, 0
	if old.info.text != lv.info.text {
		pre, suf = common(old.info.text, lv.info.text)
	}
	tr := &turn{from: old}
	ed.moves, ed.restyles = ed.moves[:0], ed.restyles[:0]
	marks := false
	// was returns where rune i of the line was, or -1.
	was := func(i int) int {
		switch {
		case i < pre:
			return i
		case i >= n1-suf:
			return i - n1 + n0
		}
		return -1
	}
	at := 0
	for _, s := range lv.info.segments {
		for a := at; a < s.end; {
			// Runs of the segment that are the edit's or not.
			b := s.end
			for _, cut := range [...]int{pre, n1 - suf} {
				if a < cut && cut < b {
					b = cut
				}
			}
			if !lv.hides(a) {
				d0, d1 := lv.display(a), lv.display(b)
				switch o := was(a); {
				case o < 0:
					tr.add(part{end: d1})
				case old.hides(o):
					marks = marks || s.role != content
					tr.add(part{end: d1, gap: spring{x: 1}})
				default:
					ed.slideParts(tr, old, lv, old.display(o), d0, d1)
				}
			}
			a = b
		}
		at = s.end
	}
	at = 0
	for _, s := range old.info.segments {
		if s.role != content && !old.hides(at) {
			// Where it is now, unless the edit took it.
			i := at
			if at >= pre {
				i = at - n0 + n1
			}
			if (at < pre || at >= n0-suf) && i < n1 && lv.hides(i) {
				tr.out = append(tr.out, [2]int{old.display(at), old.display(s.end)})
				marks = true
			}
		}
		at = s.end
	}
	if !marks {
		return ed.typedTurn(old, lv)
	}
	ed.cross(tr, old, lv)
	ed.rolled(tr, old, lv, old.display(pre), old.display(n0-suf), lv.display(pre), lv.display(n1-suf))
	ed.restyled(tr, old)
	return tr
}

// newFade returns the way from old to lv, which has nothing of it to move.
func (ed *editor) newFade(old, lv *lineView) *turn {
	if ed.still || old.key.width != lv.key.width || old.key.gen != lv.key.gen || old.info.runes > maxTurn || lv.info.runes > maxTurn {
		return nil
	}
	tr := &turn{from: old, was: 1}
	if t := old.turn; t != nil && t.was > 0 && !t.since.IsZero() {
		// As far as it had come.
		d := max(ed.c.Now().Sub(t.since), 0)
		tr.was = max(1-t.was*(spring{x: 1}).after(d, ed.motion().Settle).x, 0.01)
	}
	return tr
}

// alike reports whether what moves can go from old, a line as it was laid
// out, to lv.
func alike(old, lv *lineView) bool {
	if old.t == nil || old.key.width != lv.key.width || old.key.gen != lv.key.gen ||
		old.info.heading != lv.info.heading || old.info.code != lv.info.code || old.info.table != lv.info.table || old.above != lv.above || old.info.runes > maxTurn || lv.info.runes > maxTurn {
		return false
	}
	_, ok1 := textOf(old.t)
	_, ok2 := textOf(lv.t)
	return ok1 && ok2
}

// ghost is runes deleted, which fade as what closes over them does: the
// caret, or the text after them.
type ghost struct {
	l          *text.Layout
	runs       []run
	r0         int // l's first display rune, in the line it was in
	start, end int
	lx, ly     float32 // where l was in the line
	left, y, h float32 // where they were, and how high their visual line is
	// dx is how far from their place they were, and seen how much of their
	// color they have.
	dx, seen spring
	// x is where the text closes, and edge how far from there it is. They
	// show before it.
	x    float32
	edge spring
}

func (g ghost) after(d, settle time.Duration) ghost {
	g.dx, g.seen, g.edge = g.dx.after(d, settle), g.seen.after(d, settle), g.edge.after(d, settle)
	return g
}

// maxGhosts is how many deletions fade at once: more follow each other too
// fast to tell.
const maxGhosts = 16

// fadeDeleted adds to tr, the way from old to lv or nil, what was deleted
// from old: a few runes of a visual line, which nothing took the place of.
// What was deleted before goes on fading.
func (ed *editor) fadeDeleted(tr *turn, old, lv *lineView) *turn {
	if ed.motion().HardText || !alike(old, lv) || tr != nil && len(tr.out) > 0 {
		return tr
	}
	a, _ := textOf(old.t)
	b, _ := textOf(lv.t)
	pre, suf := common(a, b)
	n0, n1 := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
	if n1 > pre+suf {
		return tr // something came
	}
	settle, was := ed.motion().Settle, part{}
	var ghosts []ghost
	if t := old.turn; t != nil {
		into := time.Duration(0)
		if !t.since.IsZero() {
			into = max(ed.c.Now().Sub(t.since), 0)
		}
		was = t.part(pre).after(into, settle)
		for _, g := range t.ghosts {
			if g = g.after(into, settle); g.seen.x > 0.02 {
				ghosts = append(ghosts, g)
			}
		}
	}
	if end := n0 - suf; end > pre {
		g, ok := ed.newGhost(tr, old, lv, pre, end, suf > 0, was, ghosts)
		if !ok {
			return tr
		}
		if n := len(ghosts); n > 0 && ghosts[n-1].y != g.y {
			ghosts = nil
		}
		ghosts = append(ghosts, g)
	}
	if len(ghosts) == 0 {
		return tr
	}
	if tr == nil {
		tr = &turn{from: old}
	}
	tr.ghosts = ghosts[max(0, len(ghosts)-maxGhosts):]
	return tr
}

// newGhost returns display runes start to end of old, deleted, with text
// after them or not, and false where they go at once: many, on more than a
// visual line, or gone to another line rather than deleted.
func (ed *editor) newGhost(tr *turn, old, lv *lineView, start, end int, more bool, was part, before []ghost) (ghost, bool) {
	composed := old.key.compose != "" && lv.key.compose != ""
	if end-start > maxRolled || !ed.deleted && !composed {
		return ghost{}, false
	}
	after := caretBefore
	if !more {
		after = func(i int) text.CaretPosition { return text.CaretPosition{Index: i, Affinity: text.Upstream} }
	}
	x0, y0, h := old.t.caretAt(caretBefore(start))
	x1, y1, _ := old.t.caretAt(after(end))
	x, y, _ := lv.t.caretAt(after(start))
	if y0 != y1 || y != y0 || x1 <= x0 {
		return ghost{}, false
	}
	g := ghost{runs: old.runs, start: start, end: end, left: x0, y: y0, h: h, dx: was.dx, seen: spring{1 - was.gap.x, -was.gap.v}, x: x}
	old.t.each(func(l *text.Layout, lx, ly float32, r0 int) {
		if r0 <= start && end <= r0+utf8.RuneCountInString(l.Params.Text) {
			g.l, g.lx, g.ly, g.r0 = l, lx, ly, r0
		}
	})
	if g.l == nil {
		return ghost{}, false
	}
	switch n := len(before); {
	case more && tr != nil:
		g.edge = tr.part(start).dx // as the text after them
	case !more:
		g.edge = was.dx
		if n > 0 && abs32(before[n-1].x-x1) < 1 {
			g.edge = before[n-1].edge // as the caret, on its way
		}
		g.edge.x += x1 - x
	}
	return g, true
}

// typedTurn is newTurn for an edit, or a step of an input method's
// composition, that changed no marks: what came fades in, and the text
// after it slides.
func (ed *editor) typedTurn(old, lv *lineView) *turn {
	if ed.motion().HardText {
		return nil
	}
	a, _ := textOf(old.t)
	b, _ := textOf(lv.t)
	n0, n1 := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
	pre, suf := common(a, b)
	gap := float32(typedGap)
	// Text that marks came around, or went from, stays: from o and d on, n
	// runes of the line as it was and is.
	o, d, n := kept(a, b, pre, suf)
	long := ed.rolls(old, lv, n0-suf-pre-n, n1-suf-pre-n)
	if long {
		n = 0
	}
	if ed.joined && lv.key.compose == "" {
		gap = 1 // the text of the line that joined this one
	} else if n1-suf-pre-n > maxTyped && !long {
		return nil
	}
	tr := &turn{from: old}
	ed.moves, ed.restyles = ed.moves[:0], ed.restyles[:0]
	come := func(from, to int) {
		if to > from {
			tr.add(part{end: to, gap: spring{x: gap}})
		}
	}
	ed.slideParts(tr, old, lv, 0, 0, pre)
	if n > 0 {
		come(pre, d)
		ed.slideParts(tr, old, lv, o, d, d+n)
		come(d+n, n1-suf)
		for _, out := range [][2]int{{pre, o}, {o + n, n0 - suf}} {
			if out[1] > out[0] {
				tr.out = append(tr.out, out)
			}
		}
	} else {
		come(pre, n1-suf)
	}
	ed.slideParts(tr, old, lv, n0-suf, n1-suf, n1)
	ed.cross(tr, old, lv)
	if long {
		ed.rolled(tr, old, lv, pre, n0-suf, pre, n1-suf)
	}
	if ed.restyled(tr, old); len(tr.strips) > 0 || len(tr.layers) > 0 || len(tr.out) > 0 {
		return tr
	}
	for _, p := range tr.parts {
		if p.dx != (spring{}) || p.gap != (spring{}) || p.look != (spring{}) || p.new != 0 {
			return tr
		}
	}
	return nil
}

// slideParts adds display runes d0 to d1 of lv, which old has from o, a
// visual line at a time: those on the line they were on slide, and the others
// are for cross to complete.
func (ed *editor) slideParts(tr *turn, old, lv *lineView, o, d0, d1 int) {
	most, r0, r1 := ed.maxPush(lv), 0, 0
	for d := d0; d < d1; {
		_, end, _, _ := lv.t.line(caretBefore(d))
		_, end0, _, _ := old.t.line(caretBefore(o + d - d0))
		e := min(d1, end, end0-o+d0)
		if e <= d {
			e = d1
		}
		// Where they still were on their way, and as fast.
		q := part{}
		if was := old.turn; was != nil && !was.since.IsZero() {
			i := o + d - d0
			q = was.part(i)
			if j := q.end; j > i {
				e = min(e, j-o+d0)
			}
			q = q.after(max(ed.c.Now().Sub(was.since), 0), ed.motion().Settle)
			if q.dx.rests() {
				q.dx = spring{}
			}
			if q.gap.x < 0.02 {
				q.gap, q.roll = spring{}, 0
			}
			if q.look.x < 0.02 {
				q.look, q.under = spring{}, false
			}
			if q.dress.x < 0.02 {
				q.dress, q.new = spring{}, 0
			}
		}
		// Of one run each, or a letter where those have another width.
		r0 = seek(r0, len(old.runs), o+d-d0, func(k int) int { return old.runs[k].end })
		r1 = seek(r1, len(lv.runs), d, func(k int) int { return lv.runs[k].end })
		var a, b *run
		if r0 < len(old.runs) && r1 < len(lv.runs) {
			a, b = &old.runs[r0], &lv.runs[r1]
			if e = min(e, a.end-o+d0, b.end); a.face() != b.face() && min(a.end-o+d0, b.end)-d <= maxGrown {
				e = d + 1
			}
		}
		x1, y1, _ := lv.t.caretAt(caretBefore(d))
		x0, y0, _ := old.t.caretAt(caretBefore(o + d - d0))
		m := moved{d: d, e: e, o: o + d - d0, x0: x0, y0: y0, x1: x1, y1: y1, was: q}
		if m.crosses = !ed.sameLine(lv, y0, y1) || x1-x0 > most; m.crosses {
			if q.roll != 0 {
				m.was.gap, m.was.roll = spring{x: 1 - q.come(ed.rollEdge(old, old.h, 0))}, 0
			}
			tr.parts = append(tr.parts, part{end: e, gap: spring{x: 1}, crossed: true})
		} else {
			q.end, q.crossed, q.y = e, false, y1
			q.dx.x += x0 - x1
			ed.restyle(&q, a, b, o+d-d0, d, e, x1-x0)
			tr.add(q)
		}
		m.part = len(tr.parts) - 1
		ed.moves = append(ed.moves, m)
		d = e
	}
}

func (tr *turn) add(p part) {
	if n := len(tr.parts); n > 0 {
		if l := &tr.parts[n-1]; !l.crossed && l.gap == p.gap && l.look == p.look && l.dress == p.dress && l.new == p.new && l.under == p.under && l.roll == p.roll && (p.roll == 0 || l.y == p.y) && l.dx.v == p.dx.v && abs32(l.dx.x-p.dx.x) < 0.01 {
			l.end = p.end
			return
		}
	}
	tr.parts = append(tr.parts, p)
}

// part returns the part of display rune i.
func (tr *turn) part(i int) part { return partAt(tr.parts, i) }

func partAt(parts []part, i int) part {
	for _, p := range parts {
		if i < p.end {
			return p
		}
	}
	return part{}
}

// hides reports whether rune i of the line does not show.
func (lv *lineView) hides(i int) bool {
	for _, h := range lv.hidden {
		if i >= h.start && i < h.end {
			return true
		}
	}
	return false
}

// common returns how many runes a and b start with alike, and then end
// kept returns the runes of a, from o on, that are in b as well, from d on, of
// what differs between their first pre runes and their last suf: all of it
// that one of them has.
func kept(a, b string, pre, suf int) (o, d, n int) {
	mid := func(s string) string {
		return s[runeOffset(s, pre):runeOffset(s, utf8.RuneCountInString(s)-suf)]
	}
	was, is := mid(a), mid(b)
	if was == "" || is == "" {
		return 0, 0, 0
	}
	if i := strings.Index(is, was); i >= 0 {
		return pre, pre + utf8.RuneCountInString(is[:i]), utf8.RuneCountInString(was)
	}
	if i := strings.Index(was, is); i >= 0 {
		return pre + utf8.RuneCountInString(was[:i]), pre, utf8.RuneCountInString(is)
	}
	return 0, 0, 0
}

// with.
func common(a, b string) (pre, suf int) {
	for a != "" && b != "" {
		r, n := utf8.DecodeRuneInString(a)
		if q, m := utf8.DecodeRuneInString(b); q != r || m != n {
			break
		}
		a, b = a[n:], b[n:]
		pre++
	}
	for a != "" && b != "" {
		r, n := utf8.DecodeLastRuneInString(a)
		if q, m := utf8.DecodeLastRuneInString(b); q != r || m != n {
			break
		}
		a, b = a[:len(a)-n], b[:len(b)-n]
		suf++
	}
	return pre, suf
}
