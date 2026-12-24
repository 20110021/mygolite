package livemd

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// A table shows with its cells in columns, and as its source while the
// caret is in it. Each line has both: its source, laid out as any line's,
// and its cells, and is as high as the one that shows, or in between on the
// way from one to the other. What has no room for its columns, or would
// hide some of the text, stays source.

// tableLine is what a line is to the table it is in.
type tableLine uint8

const (
	noTable tableLine = iota
	tableHeader
	tableDelimiter // under the header
	tableRow
)

const (
	// The look of cells: their size, the room above and below them and
	// between columns, and the least a column that wraps is wide, in ems of
	// the text's.
	cellSize, cellPadY, cellGap, cellMin = 0.9375, 0.25, 2, 4
	cellLineHeight                       = 1.6
	// maxCells is how many a table may have to show as one.
	maxCells = 2000
)

// tableCell is a cell of a line: its text is runes from start on.
type tableCell struct {
	start    int
	text     string
	segments []segment
	links    []link // their runes the line's
}

// readTable notes what the line is to a table, and its cells, if it is in
// one, and has all of it show as it is written.
func (r *lineReader) readTable() bool {
	if len(r.levels) > 0 {
		return false
	}
	i := sort.Search(r.md.Len(), func(i int) bool { return r.md.Block(i).Start >= max(r.end, r.start+1) }) - 1
	if i <= 0 {
		return false
	}
	row := i
	if r.md.Block(row).Kind == parser.TableCell {
		row = r.md.Block(row).Parent
	}
	if r.md.Block(row).Kind != parser.TableRow {
		return false
	}
	b := r.md.Block(r.md.Block(row).Parent)
	if b.Parent != 0 || b.End <= r.start {
		return false
	}
	// The table ends with its last cell, and here with the line of that.
	end := b.End
	if n := strings.IndexByte(r.md.Source()[end:], '\n'); n >= 0 {
		end += n
	} else {
		end = len(r.md.Source())
	}
	r.block, r.last = span{b.Start, end}, end <= r.end
	switch h := r.md.Block(row); {
	case !h.Header:
		r.table = tableRow
	case h.Start >= r.start:
		r.table = tableHeader
	default:
		r.table = tableDelimiter
		r.put(r.end, 0, faint, 0)
		return true
	}
	for k := row + 1; k < r.md.Block(row).Next; k++ {
		c := r.md.Block(k)
		if c.Start < r.start || c.End > r.end {
			continue
		}
		r.put(c.Start, 0, faint, 0)
		r.cells = append(r.cells, readCell(r.md, k, utf8.RuneCountInString(r.text[:c.Start-r.start])))
		r.links = append(r.links, r.cells[len(r.cells)-1].links...)
		r.put(c.End, 0, content, 0)
	}
	if strings.Trim(r.text[r.at:], "| \t\r") != "" {
		r.put(r.end, 0, content, 0) // more than the header has columns
	}
	r.put(r.end, 0, faint, 0)
	return true
}

// readCell reads block i, a cell that starts at rune start of its line.
func readCell(md *parser.Document, i, start int) tableCell {
	b := md.Block(i)
	s := md.Source()[b.Start:b.End]
	in := lineReader{md: md, end: b.End, lineInfo: &lineInfo{text: s, start: b.Start}}
	in.readInlines(md.Inlines(i), 0, -1)
	in.put(b.End, 0, content, 0)
	for k := range in.links {
		in.links[k].start += start
		in.links[k].end += start
	}
	return tableCell{start: start, text: s, segments: in.segments, links: in.links}
}

// cellText is a cell laid out, at (x, y) in its row.
type cellText struct {
	l    *text.Layout
	x, y float32
	runs []run
	// from are the runes of the line that those it shows are, and end the
	// one after the cell.
	from []int
	end  int
}

// at returns which of the runes the cell shows is rune i of the line, or the
// next that shows.
func (c *cellText) at(i int) int { return sort.SearchInts(c.from, i) }

// layCell lays a cell out in w.
func (ed *editor) layCell(c tableCell, header bool, align text.Align, w float32) cellText {
	lk := &ed.look
	t := cellText{}
	var b strings.Builder
	var spans []text.Span
	rest, at := c.text, 0
	for _, s := range c.segments {
		n := runeOffset(rest, s.end-at)
		piece := rest[:n]
		rest = rest[n:]
		if s.role == content || s.role == faint {
			k := c.start + at
			for i, r := range piece {
				if r != '\\' || !strings.HasPrefix(piece[i:], `\|`) { // a pipe of the text's
					b.WriteRune(r)
					t.from = append(t.from, k)
				}
				k++
			}
			r, sp := lk.run(s.look, 0, false)
			r.end, sp.End = len(t.from), len(t.from)
			sp.Size *= cellSize
			t.runs, spans = append(t.runs, r), append(spans, sp)
		}
		at = s.end
	}
	t.end = c.start + at
	st := text.Style{Family: lk.family, Size: lk.size * cellSize, LineHeight: cellLineHeight}
	if header {
		st.Weight = lk.StrongWeight
	}
	p := text.Params{Text: b.String(), Style: st, Width: w, Align: align}
	if len(spans) > 0 {
		p.Spans = text.EncodeSpans(spans)
	}
	t.l = ed.ts.Layout(p)
	return t
}

// tableGrid is where the columns of a table are, in rows of a width.
type tableGrid struct {
	version uint64
	width   float32
	gen     uint32
	source  string
	// x and w are of each column, none for a table that stays source.
	x, w  []float32
	align []text.Align
}

func (g *tableGrid) total() float32 { n := len(g.x) - 1; return g.x[n] + g.w[n] }

// gridOf returns the grid of the table the line info reads as is in, or nil
// for one that stays source. While its source shows, the grid may be of
// before an edit: typing in a table does not measure all of it.
func (ed *editor) gridOf(info *lineInfo, width float32, source bool) *tableGrid {
	id := ed.ids[ed.text.paraAt(ed.text.runeAtByte(info.block.start))]
	g := ed.grids[id]
	if g == nil || g.version != ed.version && !source || g.width != width || g.gen != ed.lookGen {
		md := ed.doc.parsed()
		src := md.Source()[info.block.start:info.block.end]
		if g != nil && g.source == src && g.width == width && g.gen == ed.lookGen {
			g.version = ed.version
		} else {
			if ed.grids == nil || len(ed.grids) > 256 {
				ed.grids = map[uint64]*tableGrid{}
			}
			g = &tableGrid{version: ed.version, width: width, gen: ed.lookGen, source: strings.Clone(src)}
			ed.setColumns(g, md, info.block.start, ed.column(width))
			ed.grids[id] = g
		}
	}
	if len(g.x) == 0 {
		return nil
	}
	return g
}

// setColumns finds how wide the columns of the table at byte start are, in
// room for all of them.
func (ed *editor) setColumns(g *tableGrid, md *parser.Document, start int, room float32) {
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start >= start })
	for i < md.Len() && md.Block(i).Kind != parser.Table {
		i++
	}
	if i == md.Len() || md.Block(i).Next-i > maxCells {
		return
	}
	b := md.Block(i)
	want := make([]float32, len(b.Align))
	for row := i + 1; row < b.Next; row = md.Block(row).Next {
		r := md.Block(row)
		line, _, _ := strings.Cut(md.Source()[r.Start:], "\n")
		if strings.Trim(line[r.End-r.Start:], "| \t\r") != "" {
			return // it has cells that would not show
		}
		for k := row + 1; k < r.Next; k++ {
			if n := k - row - 1; n < len(want) {
				l := ed.layCell(readCell(md, k, 0), r.Header, text.Start, 1e6).l
				want[n] = max(want[n], float32(math.Ceil(float64(l.Width)))+1)
			}
		}
	}
	em := ed.look.size
	gap := em * cellGap
	w, ok := fitColumns(want, room-gap*float32(len(want)-1), em*cellMin)
	if !ok {
		gap /= 2
		if w, ok = fitColumns(want, room-gap*float32(len(want)-1), em*cellMin); !ok {
			return
		}
	}
	x := float32(0)
	for k, cw := range w {
		cw = max(cw, em) // an empty one
		g.x, g.w = append(g.x, x), append(g.w, cw)
		x += cw + gap
		a := text.Start
		switch b.Align[k] {
		case parser.AlignCenter:
			a = text.Center
		case parser.AlignRight:
			a = text.End
		}
		g.align = append(g.align, a)
	}
}

// fitColumns returns widths for columns that want so much, room for all of
// them: those that want less than an even share get it, and the others
// share the rest, each at least low wide. It reports whether they fit.
func fitColumns(want []float32, room, low float32) ([]float32, bool) {
	w := make([]float32, len(want))
	left := len(want)
	for left > 0 {
		share, done := room/float32(left), true
		for k, x := range want {
			if w[k] == 0 && x <= share {
				w[k] = max(x, 0.001)
				room -= x
				left--
				done = false
			}
		}
		if !done {
			continue
		}
		if share < low {
			return nil, false
		}
		// The more it wants, the more it gets, but none less than low.
		sum := float32(0)
		for k, x := range want {
			if w[k] == 0 {
				sum += x
			}
		}
		spare := room - low*float32(left)
		for k, x := range want {
			if w[k] == 0 {
				w[k] = low + spare*x/sum
			}
		}
		return w, true
	}
	return w, true
}

// layRow lays the cells of a line out in the columns of its grid.
func (ed *editor) layRow(lv *lineView) {
	lv.cells, lv.gridH = nil, 0
	g := lv.key.grid
	if g == nil {
		return
	}
	if lv.info.table == tableDelimiter {
		lv.gridH = 1 // the rule under the header
		return
	}
	pad := ed.look.size * cellPadY
	h := ed.look.size * cellSize * cellLineHeight
	for k, c := range lv.info.cells {
		if k >= len(g.x) {
			break
		}
		t := ed.layCell(c, lv.info.table == tableHeader, g.align[k], g.w[k])
		t.x, t.y = g.x[k], pad
		h = max(h, t.l.Height)
		lv.cells = append(lv.cells, t)
	}
	lv.gridH = h + 2*pad
	if lv.info.table == tableRow && !lv.info.last {
		lv.gridH++ // the rule under it
	}
}

// gridHit returns the rune of the line at (x, y) in its cells.
func (lv *lineView) gridHit(x, y float32) int {
	if len(lv.cells) == 0 {
		return lv.info.runes
	}
	g, k := lv.key.grid, 0
	for k+1 < len(lv.cells) && x >= (g.x[k]+g.w[k]+g.x[k+1])/2 {
		k++
	}
	c := &lv.cells[k]
	y = max(0, min(y-c.y, c.l.Height-1))
	if i := c.l.PositionAt(x-c.x, y).Index; i < len(c.from) {
		return c.from[i]
	}
	return c.end
}

// drawGrid paints the cells of a line whose row is r, as far as they show.
func (ed *editor) drawGrid(p *ui.Painter, i int, lv *lineView, k paintKey, r ui.Rect, shows float32) {
	lk, g := &ed.look, lv.key.grid
	x, y := r.X+lv.left, r.Y+lv.above
	rule := func(y float32, c style.Color) {
		p.Fill(ui.Rect{X: x, Y: y, W: g.total(), H: 1}, c.Alpha(shows), 0)
	}
	if lv.info.table == tableDelimiter {
		rule(y, lk.Text.Alpha(0.35))
		return
	}
	found := ed.found(i, lv)
	p.Clip(r, 0, func() {
		for n := range lv.cells {
			c := &lv.cells[n]
			cx, cy := x+c.x, y+c.y
			behind := func(a, z int, col style.Color, out, radius, high float32) {
				if a = c.at(a); a >= c.at(z) {
					return
				}
				for _, s := range c.l.Selection(a, c.at(z)) {
					h := min(s.H, high)
					p.Fill(ui.Rect{X: cx + s.X - out, Y: cy + s.Y + (s.H-h)/2, W: s.W + 2*out, H: h}, col.Alpha(shows), radius)
				}
			}
			start := 0
			for _, rn := range c.runs {
				if rn.bg.IsSet() && start < rn.end {
					for _, s := range c.l.Selection(start, rn.end) {
						h := min(s.H, lk.size*1.35)
						p.Fill(ui.Rect{X: cx + s.X - 1, Y: cy + s.Y + (s.H-h)/2, W: s.W + 2, H: h}, rn.bg.Alpha(shows), rn.radius)
					}
				}
				start = rn.end
			}
			for _, m := range found {
				behind(m.start, m.end, lk.Match, 1, 3, lk.size*1.35)
			}
			if k.selA < k.selB {
				sel := lk.Selection
				if k.dim {
					sel = style.Palette.Text.Alpha(0.12)
				}
				behind(k.selA, k.selB, sel, 0, 0, 1e6)
			}
			at := 0
			p.TextColored(c.l, cx, cy, lk.Text.Alpha(shows), func(i int) (style.Color, bool) {
				at = seek(at, len(c.runs), i, func(k int) int { return c.runs[k].end })
				if at < len(c.runs) {
					return c.runs[at].color.Alpha(shows), true
				}
				return lk.Text.Alpha(shows), true
			})
			ed.drawLines(p, c.l, cx, cy, 0, c.runs, lk.size*cellSize, func(_ int, rn *run) linePiece {
				return linePiece{rn.end, 0, shows, rn.color.Alpha(shows)}
			})
		}
	})
	if lv.info.table == tableRow && !lv.info.last {
		// At the row's end, wherever that is on its way.
		rule(r.Y+r.H-1, style.Palette.Border)
	}
}
