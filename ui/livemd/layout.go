package livemd

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// A line of the source is laid out on its own, as its row of the editor's
// list is measured and painted, and its layout is kept until what it was
// made of changes: how the line reads, which of its marks show, the
// composition in it, the width, or the look.
//
// Offsets in a layout are display runes: the line's runes without the
// marks that are hidden, and with what an input method composes at the
// caret. lineView.display and undisplay go from one to the other.

// lineText is a line laid out: one text layout, or a long line's chunks.
type lineText interface {
	size() (w, h float32)
	caretAt(p text.CaretPosition) (x, y, h float32)
	positionAt(x, y float32) text.CaretPosition
	moveCaret(p text.CaretPosition, dir int) text.CaretPosition
	selection(a, b int) []text.Rect
	// line returns the runes of the visual line the caret p is on, and
	// its top and height.
	line(p text.CaretPosition) (start, end int, y, h float32)
	// each calls fn with each layout and where it is, and its first rune
	// in the line.
	each(fn func(l *text.Layout, x, y float32, r0 int))
}

// plainText is a line that is one layout.
type plainText struct{ l *text.Layout }

func (t plainText) size() (float32, float32) { return t.l.Width, t.l.Height }
func (t plainText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	return t.l.CaretAt(p)
}
func (t plainText) positionAt(x, y float32) text.CaretPosition { return t.l.PositionAt(x, y) }
func (t plainText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	return t.l.MoveCaret(p, dir)
}
func (t plainText) selection(a, b int) []text.Rect { return t.l.Selection(a, b) }
func (t plainText) line(p text.CaretPosition) (int, int, float32, float32) {
	if len(t.l.Lines) == 0 {
		_, y, h := t.l.CaretAt(p)
		return 0, 0, y, h
	}
	ln := &t.l.Lines[max(0, min(t.l.CaretLine(p), len(t.l.Lines)-1))]
	return ln.Start, ln.End, ln.Y, ln.Height
}
func (t plainText) each(fn func(l *text.Layout, x, y float32, r0 int)) { fn(t.l, 0, 0, 0) }

// lineView is what the editor keeps of a line while its row shows, or
// while the keys move through it: how it reads, and its layout.
type lineView struct {
	id uint64
	el ui.Element // the row's, while it is made
	// info is how the line reads, as of version.
	info    *lineInfo
	version uint64
	// key is what the layout t was made of, and runs how it paints.
	key  layKey
	t    lineText
	runs []run
	// hidden are the runes of the line that do not show, in order.
	hidden []hiddenRunes
	// The line is h high, its text's box at (left, above).
	above, left, h float32
	// textH is how high its text is, below the room under it, and
	// open how far the text's height is from its place (picture.go).
	textH, below float32
	// cells are those of a table's line, gridH high.
	cells []cellText
	gridH float32
	open  spring
	shown paintKey
	// asks is how it was last asked to show, if it was since (refresh).
	asks  paintKey
	asked bool
	// turn is its way here from the layout before, or nil at rest.
	turn *turn
}

// hiddenRunes are runes from start to end of a line that do not show. A
// place on screen between what they are between is before them, or after
// them for those that start a line, as a heading's prefix, and those a link
// ends with.
type hiddenRunes struct {
	start, end int
	after      bool
	role       role
	link       bool // a link's, or of what is in one
}

// layKey is what a line's layout is made of.
type layKey struct {
	info      *lineInfo
	revealed  revealed
	lead      bool // its marks show
	compose   string
	composeAt int
	composeAs looks // how it reads
	width     float32
	gen       uint32
	first     bool
	indent    Indent
	space     float32 // above the first line, clear of what covers it
	// folds says the line's text is there only while source says so: that
	// of an image, whose picture is pic, of generation picGen, a fence, or a
	// table.
	pic    *picture
	picGen uint32
	folds  bool
	grid   *tableGrid // of a table, which its source folds to
	source bool
}

// paintKey is what a row painted of the selection and the caret.
type paintKey struct {
	selA, selB int
	caret      int
	nl, dim    bool
	pic        bool // the line's picture is selected
	// found is the generation of the search that shows, from 1.
	found uint64
}

// composed returns where the composition is in display runes, and its
// length, 0 without one.
func (lv *lineView) composed() (int, int) {
	if lv.key.compose == "" {
		return 0, 0
	}
	return lv.key.composeAt - lv.hiddenBefore(lv.key.composeAt), utf8.RuneCountInString(lv.key.compose)
}

// hiddenBefore returns how many of the runes before rune i do not show.
func (lv *lineView) hiddenBefore(i int) int {
	n := 0
	for _, h := range lv.hidden {
		if h.start >= i {
			break
		}
		n += min(i, h.end) - h.start
	}
	return n
}

// display returns where rune i of the line is among those that show.
func (lv *lineView) display(i int) int {
	d := i - lv.hiddenBefore(i)
	if lv.key.compose != "" && i > lv.key.composeAt {
		_, n := lv.composed()
		d += n
	}
	return d
}

// undisplay returns the rune of the line that shows at display rune d.
func (lv *lineView) undisplay(d int) int {
	if d >= lv.displayLen() {
		return lv.info.runes
	}
	if at, n := lv.composed(); n > 0 && d > at {
		if d <= at+n {
			return lv.key.composeAt
		}
		d -= n
	}
	for _, h := range lv.hidden {
		if h.start > d || h.start == d && !h.after {
			break
		}
		d += h.end - h.start
	}
	return d
}

// undisplayLast is undisplay after what is hidden at d rather than before
// it.
func (lv *lineView) undisplayLast(d int) int {
	i := lv.undisplay(d)
	for _, h := range lv.hidden {
		if h.start == i && h.role != entering {
			i = h.end
		}
	}
	return i
}

// displayLen returns how many runes the line shows.
func (lv *lineView) displayLen() int {
	_, n := lv.composed()
	return lv.info.runes - lv.hiddenBefore(lv.info.runes) + n
}

// runAt returns how display rune i paints.
func (lv *lineView) runAt(i int) *run { return runAt(lv.runs, i) }

// runAt returns the run display rune i is in, or nil.
func runAt(runs []run, i int) *run {
	k := sort.Search(len(runs), func(k int) bool { return runs[k].end > i })
	if k >= len(runs) {
		return nil
	}
	return &runs[k]
}

// view returns the view of line p of the text shown, laid out at width.
func (ed *editor) view(p int, width float32) *lineView {
	id := ed.ids[p]
	lv := ed.views[id]
	if lv == nil {
		lv = &lineView{id: id, shown: paintKey{caret: -1}}
		ed.views[id] = lv
	}
	ed.layout(lv, p, width)
	if lv.key.pic != nil {
		ed.want(lv.key.pic)
	}
	return lv
}

// read brings how line p reads up to date.
func (ed *editor) read(lv *lineView, p int) {
	if lv.info != nil && lv.version == ed.version {
		return
	}
	s, at := ed.text.line(p)
	info := ed.doc.read(s, at)
	if ed.source && !ed.doc.plain {
		info = sourceLine(info)
	}
	if lv.info != nil && lv.info.same(info) {
		// It may have moved in the source.
		lv.info.groups, lv.info.levels, lv.info.start, lv.info.block = info.groups, info.levels, info.start, info.block
	} else {
		lv.info = info
	}
	lv.version = ed.version
}

// keyOf returns what line p's layout at width is to be made of.
func (ed *editor) keyOf(lv *lineView, p int, width float32) layKey {
	ed.read(lv, p)
	k := layKey{info: lv.info, revealed: revealed{-1, -1, -1}, width: width, gen: ed.lookGen, first: p == 0, indent: ed.doc.indent}
	if p == 0 {
		k.space = ed.cover.space
	}
	if ed.revealAt >= 0 {
		k.revealed, k.lead = lv.info.reveal(ed.revealAt, ed.revealWrote), lv.info.inLead(ed.revealAt)
	}
	if k.info.image && ed.opts.ImageDirFunc != nil {
		k.pic = ed.picture(k.info.dest)
		k.picGen, k.folds = k.pic.gen, true
		k.source = ed.revealAt >= k.info.start && ed.revealAt <= k.info.start+len(k.info.text)
	}
	if k.info.code.fence() {
		k.folds, k.source = true, k.info.block.touches(ed.revealAt)
	}
	if k.info.table != noTable {
		source := k.info.block.touches(ed.revealAt)
		if k.grid = ed.gridOf(k.info, width, source); k.grid != nil {
			k.folds, k.source = true, source
		}
	}
	if ed.compose != "" && ed.caretPara() == p {
		k.compose, k.composeAt = ed.composeShown, ed.caret-ed.text.paraStart(p)
		var asked bool
		if k.composeAs, asked = ed.asked(); !asked || ed.source {
			k.composeAs = lv.info.typing(k.composeAt)
		}
	}
	return k
}

// layout lays line p out at width, unless it is as it would be.
func (ed *editor) layout(lv *lineView, p int, width float32) {
	k := ed.keyOf(lv, p, width)
	if lv.t != nil && lv.key == k {
		return
	}
	old := *lv
	old.info = lv.key.info
	lv.turn, lv.key, ed.wayKnown = nil, k, false
	lk, info := &ed.look, lv.info
	lv.left, lv.above = ed.margin(width), 0
	if info.heading > 0 && !k.first {
		lv.above = lk.size * lk.Headings[info.heading-1].Top
	}
	switch {
	case info.code == codeOpening:
		lv.above = lk.size * (codePadY + codeGap)
	case info.table == tableHeader:
		lv.above = lk.size * codeGap
	}
	lv.above += k.space
	w := max(width-2*lv.left-1, 1)
	if info.code != noCode {
		pad := lk.size * codePadX
		lv.left += pad
		w = max(ed.column(width)-2*pad, 1)
	}
	var hung *hungText
	if len(info.levels) > 0 {
		at := -1
		if k.compose != "" {
			at = k.composeAt
		}
		hung = ed.hang(info, k.compose, at)
		w = max(w-hung.x, min(w, 8*lk.size))
	}
	body, _ := bodyOf(lv.t)

	var b strings.Builder
	var spans []text.Span
	lv.runs, lv.hidden = nil, nil // old has them
	end := 0
	add := func(s string, l looks, mark bool) {
		if s == "" {
			return
		}
		b.WriteString(s)
		end += utf8.RuneCountInString(s)
		r, sp := lk.run(l, info.heading, mark)
		r.end, sp.End = end, end
		lv.runs = append(lv.runs, r)
		spans = append(spans, sp)
	}
	composeAt := -1
	if k.compose != "" {
		composeAt = k.composeAt
		if composeAt == 0 {
			add(k.compose, k.composeAs, false)
		}
	}
	rest, at := info.text, 0
	for _, s := range info.segments {
		n := runeOffset(rest, s.end-at)
		piece := rest[:n]
		rest = rest[n:]
		mark := s.role != content && s.role != written
		if s.hides(k.revealed) {
			lv.hidden = append(lv.hidden, hiddenRunes{at, s.end, s.role == prefix || s.role == leaving, s.role, s.role != never && info.groups[s.group].link})
			piece = ""
		}
		if composeAt > at && composeAt <= s.end {
			cut := runeOffset(piece, composeAt-at)
			add(piece[:cut], s.look, mark)
			add(k.compose, k.composeAs, false)
			piece = piece[cut:]
		}
		add(piece, s.look, mark)
		at = s.end
	}

	for i := len(lv.hidden) - 2; i >= 0; i-- {
		// Marks that close in a link where it ends.
		h, next := &lv.hidden[i], lv.hidden[i+1]
		if h.link && h.role == closing && h.end == next.start && next.link && next.after {
			h.after = true
		}
	}

	ts := lk.styleOf(info)
	tabs := ts
	if info.code == noCode {
		tabs = ed.tabbed(ts, b.String())
	} else {
		ed.codeRuns(lv)
		if strings.Contains(info.text, "\t") {
			ed.ts.UseTabSize()
			tabs.TabSize = 4
		}
	}
	params := text.Params{Text: b.String(), Style: tabs, Width: w, KeepSpaces: true, Indent: ed.firstIndent(info)}
	if hung != nil && hung.n > 0 {
		params.Text = params.Text[runeOffset(params.Text, hung.n):]
		end -= hung.n
		spans = slices.DeleteFunc(spans, func(s text.Span) bool { return s.End <= hung.n })
		for i := range spans {
			spans[i].End -= hung.n
		}
	}
	if len(spans) > 0 {
		params.Spans = text.EncodeSpans(spans)
	}
	if end > chunkRunes && !directional(params.Text) {
		y, at := ed.layGoal(lv, p)
		if hung != nil {
			at -= hung.n
		}
		ct := ed.layChunks(body, params, spans, y, at)
		ct.grown = func() { ed.grew(lv, ct) }
		body = ct
		if ct.rest != nil {
			ed.catchUpIn(catchUpWait)
		}
	} else {
		if pl, ok := body.(plainText); ok && pl.l.Params.Text == params.Text && pl.l.Params.Spans == params.Spans && pl.l.Params.Style == params.Style && pl.l.Params.Indent == params.Indent {
			body = plainText{ed.ts.LayoutFrom(pl.l, params)} // only its lines break again
		} else {
			body = plainText{ed.ts.Layout(params)}
		}
		ed.stats.laid++
	}
	lv.t = body
	if hung != nil {
		hung.beside(body)
		lv.t = hung
	}
	_, h := lv.t.size()
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ts)
	}
	lv.below = 0
	switch {
	case info.code == codeClosing:
		lv.below = lk.size * (codePadY + codeGap)
	case info.last:
		lv.below = lk.size * codeGap
	}
	ed.layRow(lv)
	if k.pic != nil {
		_, ph := ed.pictureSize(k.pic, ed.column(width))
		lv.below = ph + 2*ed.pictureGap()
	}
	ed.turnSource(&old, lv)
	lv.setHeight(h)
	lv.turn = ed.newTurn(&old, lv)
	if n := lv.displayLen(); old.t == nil && lv.id == ed.broke && n > 0 && n <= maxTurn && !ed.motion().HardText {
		// The text that a line break took here from the line before.
		lv.turn = &turn{from: &lineView{}, parts: []part{{end: n, gap: spring{x: 1}}}}
	}
}

// layGoal returns how far down a long line p is to be laid out at once: to
// some way below the view, and past the caret's rune if the caret is in it.
func (ed *editor) layGoal(lv *lineView, p int) (y float32, at int) {
	y, at = math.MaxFloat32, -1
	eb := ed.el.LayoutBounds()
	if ed.stats.painted == 0 {
		// A document opens at its top, and its rows come from there.
		y = max(eb.H*1.5, 2000)
	} else if lv.el.Valid() && eb.H > 0 {
		if b := lv.el.LayoutBounds(); b.H > 0 {
			y = eb.Y + eb.H*1.5 - (b.Y + lv.above)
		}
	}
	if ed.caretPara() == p {
		at = lv.display(ed.caret - ed.text.paraStart(p))
		if lv.key.compose != "" {
			at += utf8.RuneCountInString(lv.key.compose)
		}
	}
	return y, at
}

// grew takes the height of a line whose text ct got another, as more of it
// was laid out.
func (ed *editor) grew(lv *lineView, ct *chunkText) {
	if chunksOf(lv.t) != ct {
		return
	}
	lv.setHeight(ct.h)
	if ed.inPass {
		// Rows are being laid out or painted: with the next frame.
		ed.c.After(0, func() {
			if chunksOf(lv.t) == ct && lv.el.Valid() {
				lv.el.Relayout()
			}
		})
	} else if lv.el.Valid() {
		lv.el.Relayout()
	}
}

const (
	// catchUpWait is how long after the last edit the rest of the long
	// lines is laid out, longer than between the keys of fast typing, and
	// catchUpEvery how long the user has between two chunks of it, a few
	// milliseconds each.
	catchUpWait  = 200 * time.Millisecond
	catchUpEvery = 8 * time.Millisecond
)

// catchUpIn has the rest of the long lines laid out after d, and not
// before.
func (ed *editor) catchUpIn(d time.Duration) {
	ed.stopCatchUp()
	ed.catchUpCancel = ed.c.After(d, ed.catchUp)
}

func (ed *editor) stopCatchUp() {
	if ed.catchUpCancel != nil {
		ed.catchUpCancel()
		ed.catchUpCancel = nil
	}
}

// catchUp lays out one more chunk of a long line in view, and goes on
// until none has a rest.
func (ed *editor) catchUp() {
	ed.catchUpCancel = nil
	for _, lv := range ed.rows {
		if ct := chunksOf(lv.t); ct != nil && ct.rest != nil {
			at := ct.rest.at
			ct.layPast(at)
			ed.catchUpIn(catchUpEvery)
			return
		}
	}
}

// margin returns the room left and right of the text in rows of width.
func (ed *editor) margin(width float32) float32 {
	m := ed.opts.PaddingX
	most := ed.opts.MaxWidth
	if ed.lineChars > 0 {
		// Half a character more, for the caret and for punctuation and
		// emphasis, which some sizes set a little wider.
		most = (float32(ed.lineChars) + 0.5) * ed.charWidth()
	}
	if most > 0 {
		m = max(m, (width-most)/2)
	}
	return m
}

// caretBefore is the caret before display rune i.
func caretBefore(i int) text.CaretPosition {
	return text.CaretPosition{Index: i, Affinity: text.Downstream}
}
