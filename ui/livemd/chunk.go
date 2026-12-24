package livemd

import (
	"sort"

	"github.com/egoist/mygo/internal/text"
)

// A paragraph of more than chunkRunes runes, as a log pasted whole or a
// book's chapter without line breaks, is laid out in chunks: layouts of
// pieces of it, one under the other, each starting at the start of a
// line, so that its lines break as in one layout. An edit lays out again
// the chunk it is in, and those after it until their text is the same
// as before, rather than the whole paragraph, and of those only the ones
// in view and just below at once: a long paragraph edits as a short one.

// chunkRunes is the most runes a chunk lays out before it ends at the
// start of its last line, unless that is its first: few, as DirectWrite
// takes time by the square of them; a variable for tests.
var chunkRunes = 512

// chunkAhead is how many runes after a chunk must be the same for its
// layout to be kept: what follows decides whether its last line ends
// where it does.
const chunkAhead = 64

// chunk is a piece of a paragraph laid out: its layout, at y in the
// paragraph's, of its runes from r0 to r1, and the runes after it it was
// laid out before. tops are its lines' tops in the paragraph, summed as
// one layout of it sums them: y plus a line's top in the chunk rounds
// otherwise, by a hundredth of a DIP thousands of DIPs down, enough to
// put a point on the line above or below the one it is on in one
// layout. left is how many runes the paragraph had from r0 on.
type chunk struct {
	l      *text.Layout
	y      float32
	r0, r1 int
	left   int
	ahead  string
	tops   []float32
}

// chunkText is a paragraph laid out in chunks, as far as rest starts.
type chunkText struct {
	chunks []chunk
	// w and h are its size: h with the height rest is taken to have,
	// until it is laid out.
	w, h float32
	rest *rest
	// grown, when not nil, is told that h changed since layChunks.
	grown func()
	ed    *editor
}

// rest is what a chunkText did not lay out yet, below what shows: runes
// from at on, whose top is y. An edit that moves every line after it would
// otherwise take a long paragraph's time for lines nobody sees. They are
// laid out once the user pauses (editor.catchUp), or as something asks
// about them.
type rest struct {
	params text.Params
	runes  []rune
	spans  []text.Span
	at     int
	y      float32
	kept   map[string][]chunk // layouts to use again, by their first runes
}

// layChunks lays out the text of params, with its spans, in chunks,
// keeping the layouts of old's chunks whose text, and what follows it,
// are the same. It lays out at least the lines down to y and past rune at,
// and the others only where old has them.
func (ed *editor) layChunks(old lineText, params text.Params, spans []text.Span, y float32, at int) *chunkText {
	t := &chunkText{ed: ed, rest: &rest{params: params, runes: []rune(params.Text), spans: spans, kept: map[string][]chunk{}}}
	r := t.rest
	oc, _ := old.(*chunkText)
	if oc != nil && !oc.like(params) {
		oc = nil
	}
	if oc != nil {
		keep := func(c chunk) {
			key := chunkKey(c.l.Runes)
			r.kept[key] = append(r.kept[key], c)
		}
		for _, c := range oc.chunks {
			keep(c)
		}
		if oc.rest != nil {
			// What it did not lay out may be as an older one did: its
			// chunks from there on, so that they do not pile up.
			for _, cs := range oc.rest.kept {
				for _, c := range cs {
					if c.left <= len(oc.rest.runes)-oc.rest.at {
						keep(c)
					}
				}
			}
		}
	}
	for t.rest != nil {
		if t.next(r.y < y || r.at <= at) {
			continue
		}
		// The rest is as high as it was, or as what is laid out is.
		n := len(r.runes) - r.at
		h, ok := oc.heightOfLast(n)
		if !ok {
			h = r.y * float32(n) / float32(r.at)
		}
		last := t.chunks[len(t.chunks)-1].l.Lines
		t.h = r.y + max(h, last[len(last)-1].Height)
		break
	}
	return t
}

// like reports whether t was laid out as params are to be, but for the
// text.
func (t *chunkText) like(params text.Params) bool {
	p := t.chunks[0].l.Params
	return p.Width == params.Width && p.Style == params.Style && p.Align == params.Align
}

// heightOfLast returns how high the last n runes of t are, from the line
// the first of them is on, if t, which may be nil, has as many.
func (t *chunkText) heightOfLast(n int) (float32, bool) {
	if t == nil {
		return 0, false
	}
	end := t.chunks[len(t.chunks)-1].r1
	all := end
	if t.rest != nil {
		all = len(t.rest.runes)
	}
	at := all - n
	switch {
	case at < 0:
		return 0, false
	case at >= end:
		if all == end {
			return 0, true
		}
		return (t.h - t.rest.y) * float32(n) / float32(all-end), true
	}
	k := t.at(at, false)
	c := &t.chunks[k]
	i := sort.Search(len(c.l.Lines), func(i int) bool { return c.l.Lines[i].Start > at-c.r0 }) - 1
	return t.h - c.tops[max(i, 0)], true
}

// next lays out a chunk more of the rest, only one kept unless force, and
// reports whether it did.
func (t *chunkText) next(force bool) bool {
	r := t.rest
	a, n := r.at, len(r.runes)
	l, b, found := r.reuse(a)
	if !found {
		if !force {
			return false
		}
		for most := chunkRunes; ; most *= 2 {
			b = min(n, a+most)
			if l = t.ed.ts.Layout(r.slice(a, b)); b == n || len(l.Lines) > 1 || r.params.Width <= 0 {
				break
			}
		}
		if b < n && len(l.Lines) > 1 {
			// The chunk ends at the start of its last line, which the
			// next one lays out with what follows it, or, as an edit's
			// lines come back to where they were, at the first line
			// that starts a chunk kept: the chunks after it are kept.
			lines := len(l.Lines) - 1
			for i := 1; i < lines; i++ {
				if _, _, ok := r.reuse(a + l.Lines[i].Start); ok {
					lines = i
					break
				}
			}
			b = a + l.Lines[lines].Start
			l = text.Head(l, lines, r.slice(a, b))
		}
		t.ed.stats.laid++
	}
	c := chunk{l: l, y: r.y, r0: a, r1: b, left: n - a, ahead: r.ahead(b), tops: make([]float32, len(l.Lines))}
	// One layout adds its lines' heights one by one (text.Layout's
	// Height); so do the chunks, across them.
	for i, ln := range l.Lines {
		c.tops[i] = r.y
		r.y += ln.Height
	}
	t.chunks = append(t.chunks, c)
	t.w = max(t.w, l.Width)
	r.at = b
	if b == n {
		t.h, t.rest = r.y, nil
	}
	return true
}

// layTo lays out the rest until done, or to its end.
func (t *chunkText) layTo(done func(r *rest) bool) {
	if t.rest == nil || done(t.rest) {
		return
	}
	h := t.h
	for t.rest != nil && !done(t.rest) {
		t.next(true)
	}
	if t.rest != nil {
		t.h = max(t.h, t.rest.y) // what was taken for it falls short
	}
	if t.h != h && t.grown != nil {
		t.grown()
	}
}

func (r *rest) ahead(b int) string {
	return string(r.runes[b:min(b+chunkAhead, len(r.runes))])
}

// slice returns the parameters of runes a to b, laid out before those
// ahead of b, as one layout lays them out: its last line ends as wrapped,
// as with a hyphen where Pango breaks it within a word.
func (r *rest) slice(a, b int) text.Params {
	p := r.params
	p.Text = string(r.runes[a:b])
	p.After = r.ahead(b)
	p.Spans = ""
	if a > 0 {
		p.Indent = 0
	}
	if len(r.spans) > 0 {
		e := min(b+chunkAhead, len(r.runes))
		var part []text.Span
		from := sort.Search(len(r.spans), func(k int) bool { return r.spans[k].End > a })
		for _, sp := range r.spans[from:] {
			sp.End = min(sp.End, e) - a
			part = append(part, sp)
			if sp.End >= e-a {
				break
			}
		}
		p.Spans = text.EncodeSpans(part)
	}
	return p
}

// reuse returns a chunk kept that starts at a, and where it ends: the same
// runes, spans and runes after it, and so the same lines.
func (r *rest) reuse(a int) (*text.Layout, int, bool) {
	for _, c := range r.kept[chunkKey(r.runes[a:])] {
		b := a + c.r1 - c.r0
		if b > len(r.runes) || (a == 0) != (c.r0 == 0) || c.ahead != r.ahead(b) || !sameRunes(c.l.Runes, r.runes[a:b]) {
			continue
		}
		if p := r.slice(a, b); p.Spans == c.l.Params.Spans && p.Indent == c.l.Params.Indent {
			return c.l, b, true
		}
	}
	return nil, 0, false
}

// chunkKey is what chunks are found by: their first runes.
func chunkKey(r []rune) string { return string(r[:min(len(r), 32)]) }

// sameRunes reports whether a and b are the same runes.
func sameRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// layPast lays out the text past rune i.
func (t *chunkText) layPast(i int) { t.layTo(func(r *rest) bool { return r.at > i }) }

// layDown lays out the text down to y.
func (t *chunkText) layDown(y float32) { t.layTo(func(r *rest) bool { return r.y > y }) }

// layAll lays out what is left of a line.
func layAll(t lineText) {
	if ct := chunksOf(t); ct != nil {
		ct.layTo(func(*rest) bool { return false })
	}
}

// laid reports whether display rune i of a line is laid out.
func laid(t lineText, i int) bool {
	ct := chunksOf(t)
	if ct == nil || ct.rest == nil {
		return true
	}
	_, n := bodyOf(t)
	return i-n < ct.rest.at
}

func (t *chunkText) size() (float32, float32) { return t.w, t.h }

// at returns the chunk of rune i: at the edge of two, the one it starts,
// or, upstream, the one it ends.
func (t *chunkText) at(i int, upstream bool) int {
	k := sort.Search(len(t.chunks), func(k int) bool { return t.chunks[k].r1 > i }) // first that ends after i
	if k == len(t.chunks) {
		return len(t.chunks) - 1
	}
	if upstream && k > 0 && t.chunks[k].r0 == i {
		return k - 1
	}
	return k
}

// top returns the top in the paragraph of the line of chunk k whose top
// in the chunk is y.
func (t *chunkText) top(k int, y float32) float32 {
	c := &t.chunks[k]
	lines := c.l.Lines
	if i := sort.Search(len(lines), func(i int) bool { return lines[i].Y >= y }); i < len(lines) && lines[i].Y == y {
		return c.tops[i]
	}
	return c.y + y
}

// bottom returns the bottom of chunk k in the paragraph.
func (t *chunkText) bottom(k int) float32 {
	if k+1 < len(t.chunks) {
		return t.chunks[k+1].y
	}
	if t.rest != nil {
		return t.rest.y
	}
	return t.h
}

// local returns p in chunk k.
func (t *chunkText) local(p text.CaretPosition, k int) text.CaretPosition {
	return text.CaretPosition{Index: p.Index - t.chunks[k].r0, Affinity: p.Affinity}
}

func (t *chunkText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	t.layPast(p.Index)
	k := t.at(p.Index, p.Affinity == text.Upstream)
	c := &t.chunks[k]
	x, y, h := c.l.CaretAt(t.local(p, k))
	return x, t.top(k, y), h
}

func (t *chunkText) positionAt(x, y float32) text.CaretPosition {
	t.layDown(y)
	// The line is found by the tops in the paragraph, as one layout
	// finds it, and hit in the chunk at its middle.
	k := sort.Search(len(t.chunks), func(k int) bool { return t.bottom(k) > y })
	k = min(k, len(t.chunks)-1)
	c := &t.chunks[k]
	lines := c.l.Lines
	if len(lines) == 0 {
		return text.CaretPosition{Index: c.r0}
	}
	i := sort.Search(len(lines), func(i int) bool { return y < c.tops[i]+lines[i].Height })
	i = min(i, len(lines)-1)
	p := c.l.PositionAt(x, lines[i].Y+lines[i].Height/2)
	p.Index += c.r0
	return p
}

// moveCaret moves within a chunk, and into the next or the one before at
// its edge.
func (t *chunkText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	t.layPast(p.Index)
	// Moving forward goes from the chunk p starts, back from the one it
	// ends.
	k := t.at(p.Index, dir < 0)
	c := &t.chunks[k]
	n := c.l.MoveCaret(t.local(p, k), dir)
	n.Index += c.r0
	return n
}

// selection returns the boxes of runes a to b that are laid out.
func (t *chunkText) selection(a, b int) []text.Rect {
	var out []text.Rect
	for k, c := range t.chunks {
		s, e := max(a, c.r0), min(b, c.r1)
		if s >= e {
			continue
		}
		for _, r := range c.l.Selection(s-c.r0, e-c.r0) {
			r.Y = t.top(k, r.Y)
			out = append(out, r)
		}
	}
	return out
}

func (t *chunkText) line(p text.CaretPosition) (int, int, float32, float32) {
	t.layPast(p.Index)
	k := t.at(p.Index, p.Affinity == text.Upstream)
	c := &t.chunks[k]
	s, e, y, h := plainText{c.l}.line(t.local(p, k))
	return s + c.r0, e + c.r0, t.top(k, y), h
}

func (t *chunkText) each(fn func(l *text.Layout, x, y float32, r0 int)) {
	for _, c := range t.chunks {
		fn(c.l, 0, c.y, c.r0)
	}
}

// directional reports whether s has a letter written right to left or a
// control of direction. A chunk alone cannot tell the direction of the
// paragraph its lines are in, nor reorder across another, so a long
// paragraph with one is laid out whole, as before 1.0.
func directional(s string) bool {
	for _, r := range s {
		switch {
		case r < 0x0590:
		case r <= 0x08ff, // Hebrew, Arabic, Syriac, Thaana, NKo, Samaritan, Mandaic
			r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069,
			r >= 0xfb1d && r <= 0xfdff, r >= 0xfe70 && r <= 0xfeff, // presentation forms
			r >= 0x10800 && r <= 0x10fff, r >= 0x1e800 && r <= 0x1efff: // historic scripts, Adlam
			return true
		}
	}
	return false
}
