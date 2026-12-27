package livemd

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// What a line in a quote or a list starts with, its lead, is laid out
// apart from the rest of it, the body: a column for each quote and item
// the line is in, one beside the other, and the body after them, so that
// its lines align under one another, and with those of the other lines of
// the item, however the source indents them. The runes of the lead have
// their places in the columns, where the caret goes through them, but only
// the numbers of an ordered list paint as they are: a bar is what a quote's
// marks show as, and a dot a bullet, until the caret is in the lead. As
// nothing moves then, it is paint alone.

// level is a quote or an item a line is in, and the line's part of the lead
// that is its, from the end of the level's before to end. The lead is
// ASCII: its bytes are its runes.
type level struct {
	quote, ordered bool
	// starts says the line has the item's marker, or the quote's mark,
	// which is at byte mark of the line.
	starts    bool
	mark, end int
	task      parser.Task
	// at is where the item or the quote starts in the source, and whole
	// where the item's list does, or the quote.
	at, whole int
}

// sameAs reports whether l is as o, wherever in the source it is.
func (l level) sameAs(o level) bool {
	l.at, l.whole, o.at, o.whole = 0, 0, 0, 0
	return l == o
}

// maxLevels is how many quotes and items in one another show as such.
const maxLevels = 16

// lead returns how many runes the line's lead has.
func (l *lineInfo) lead() int {
	if n := len(l.levels); n > 0 {
		return l.levels[n-1].end
	}
	return 0
}

// inLead reports whether byte at of the source is in the lead, or the check
// box after it, before the start of the text.
func (l *lineInfo) inLead(at int) bool { return at >= l.start && at < l.start+max(l.lead(), l.box) }

func isBlank(s string) bool { return strings.Trim(s, " \t\r") == "" }

// columnOf returns the column byte i of a line is at, tabs to every fourth.
func columnOf(s string, i int) int {
	col := 0
	for _, c := range []byte(s[:i]) {
		if c == '\t' {
			col += 4 - col%4
		} else {
			col++
		}
	}
	return col
}

// spaces returns the end of the spaces and tabs from byte i of s on that
// take up to n columns.
func spaces(s string, i, n int) int {
	from := columnOf(s, i)
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') && columnOf(s, i)-from < n {
		i++
	}
	return i
}

// markerLen returns the length of the marker of an item s starts with, or 0.
func markerLen(s string) int {
	if s == "" {
		return 0
	}
	if strings.IndexByte("-*+", s[0]) >= 0 {
		return 1
	}
	n := len(s) - len(strings.TrimLeft(s, "0123456789"))
	if n == 0 || n == len(s) || s[n] != '.' && s[n] != ')' {
		return 0
	}
	return n + 1
}

// readLevels reads the lead of the line.
func (r *lineReader) readLevels() {
	// The last block that starts before the line's end is in all those
	// the line is in.
	i := sort.Search(r.md.Len(), func(i int) bool { return r.md.Block(i).Start >= r.end }) - 1
	var in []*parser.Block
	for ; i > 0; i = r.md.Block(i).Parent {
		b := r.md.Block(i)
		if b.End <= r.start {
			continue
		}
		switch b.Kind {
		case parser.Quote, parser.Item:
			in = append(in, b)
		case parser.FootnoteDefinition:
			in = in[:0] // its label is before them
		}
	}
	at, lazy := 0, false
levels:
	for k := len(in) - 1; k >= 0 && len(r.levels) < maxLevels; k-- {
		b := in[k]
		l := level{quote: b.Kind == parser.Quote, ordered: b.Ordered, at: b.Start, whole: b.Start}
		if !l.quote {
			l.whole = r.md.Block(b.Parent).Start
		}
		m := b.Start - r.start
		here := m >= 0
		if here && (m < at || strings.Trim(r.text[at:m], " \t") != "") {
			break levels
		}
		switch {
		case lazy && !here:
			// A line that goes on with the paragraph before without its
			// marks.
		case l.quote:
			if !here {
				if m = spaces(r.text, at, 3); m >= len(r.text) || r.text[m] != '>' {
					lazy = true
					break
				}
			}
			l.starts, l.mark = true, m
			at = spaces(r.text, m+1, 1)
		case here:
			n := markerLen(r.text[m:])
			if n == 0 {
				break levels
			}
			if j := len(r.levels) - 1; j >= 0 && !r.levels[j].starts {
				// All of the indentation is the item's around it.
				r.levels[j].end, at = m, m
			}
			l.starts, l.mark, l.task = true, m, b.Task
			at = m + n
			if e := spaces(r.text, at, 5); isBlank(r.text[at:]) || columnOf(r.text, e)-columnOf(r.text, at) >= 5 {
				at = spaces(r.text, at, 1)
			} else {
				at = e
			}
		default:
			e := spaces(r.text, at, b.Indent())
			if columnOf(r.text, e)-columnOf(r.text, at) < b.Indent() {
				if isBlank(r.text[at:]) {
					// A line between the item's blocks.
					break levels
				}
				lazy = true
			}
			at = e
		}
		l.end = at
		r.levels = append(r.levels, l)
	}
	r.put(r.start+at, 0, lead, 0)
	if n := len(r.levels); n > 0 {
		r.levels[n-1].end = r.at
	}
}

// hungText is a line with a lead: its columns, and its body beside them.
type hungText struct {
	cols []column
	n    int     // the lead's display runes
	x    float32 // the body's
	body lineText
}

// column is a level of a lead laid out: its runes from r0 on, n of them, at
// (tx, ty), their places scale times as far apart, and its left side x.
type column struct {
	level
	l       *text.Layout // nil without runes
	r0, n   int
	x       float32
	tx, ty  float32
	scale   float32
	markAt  int // the mark's display rune in l
	markLen int
}

// The widths of the columns, in ems of the text: a quote's, an item's, and
// the room between a marker and the text, or a quote's bar and its mark.
const (
	quoteColumn = 1.25
	itemColumn  = 1.75
	leadGap     = 0.3
)

// hang lays out the lead of a line of info, composed at rune at of it, -1
// for none, beside a body it does not know yet.
func (ed *editor) hang(info *lineInfo, compose string, at int) *hungText {
	lk := &ed.look
	em := lk.size
	t := &hungText{}
	from := 0
	for _, l := range info.levels {
		s := strings.ReplaceAll(info.text[from:l.end], "\t", " ")
		c := column{level: l, r0: t.n, x: t.x, tx: t.x, scale: 1, markAt: l.mark - from}
		if l.starts {
			c.markLen = 1
			if !l.quote {
				c.markLen = markerLen(info.text[l.mark:l.end])
			}
		}
		composed := at >= from && at < l.end
		if composed {
			cut := at - from
			s = s[:cut] + compose + s[cut:]
			if c.markAt >= cut {
				c.markAt += utf8.RuneCountInString(compose)
			}
		}
		c.n = utf8.RuneCountInString(s)
		w := float32(0)
		if s != "" {
			c.l = ed.ts.Layout(text.Params{Text: s, Style: lk.lineStyle(info.heading), KeepSpaces: true})
			w, _, _ = c.l.CaretAt(caretBefore(c.n))
		}
		wide := em * itemColumn
		switch {
		case l.quote:
			wide = em * quoteColumn
			c.tx += em * leadGap
			wide = max(wide, em*leadGap+w)
		case l.starts:
			// A long number takes some of the room before the text, for
			// it to stay in line with the others'.
			gap := min(em*leadGap, max(wide-w, em*leadGap/3))
			wide = max(wide, w+gap)
			c.tx += wide - gap - w
		case composed:
			wide = max(wide, w)
		case w > wide:
			c.scale = wide / w
		}
		t.x += wide
		t.n += c.n
		t.cols = append(t.cols, c)
		from = l.end
	}
	return t
}

// beside gives the lead its body, on whose first line it stands.
func (t *hungText) beside(body lineText) {
	t.body = body
	base := float32(-1)
	body.each(func(l *text.Layout, _, y float32, r0 int) {
		if base < 0 && len(l.Lines) > 0 {
			base = y + l.Lines[0].Baseline
		}
	})
	for i := range t.cols {
		if c := &t.cols[i]; base >= 0 && c.l != nil && len(c.l.Lines) > 0 {
			c.ty = base - c.l.Lines[0].Baseline
		}
	}
}

func (t *hungText) size() (float32, float32) {
	w, h := t.body.size()
	if h <= 0 {
		for _, c := range t.cols {
			if c.l != nil {
				h = max(h, c.l.Height)
			}
		}
	}
	return t.x + w, h
}

// xAt returns where display rune i of the lead is, its end the body's.
func (t *hungText) xAt(i int) float32 {
	for _, c := range t.cols {
		if i < c.r0+c.n {
			x, _, _ := c.l.CaretAt(caretBefore(max(i-c.r0, 0)))
			return c.tx + x*c.scale
		}
	}
	return t.x
}

func (t *hungText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	if p.Index < t.n {
		_, y, h := t.body.caretAt(caretBefore(0))
		return t.xAt(p.Index), y, h
	}
	p.Index -= t.n
	x, y, h := t.body.caretAt(p)
	return t.x + x, y, h
}

func (t *hungText) positionAt(x, y float32) text.CaretPosition {
	if _, _, top, h := t.body.line(caretBefore(0)); t.n > 0 && x < t.x-0.5 && y < top+h {
		// The nearest place at a mark: the indentation has none.
		best, far := t.n, t.x-x
		for _, c := range t.cols {
			if !c.starts {
				continue
			}
			for i := c.r0; i < c.r0+c.n; i++ {
				if d := abs32(t.xAt(i) - x); d < far {
					best, far = i, d
				}
			}
		}
		return caretBefore(best)
	}
	p := t.body.positionAt(x-t.x, y)
	p.Index += t.n
	return p
}

func (t *hungText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	if p.Index < t.n {
		return caretBefore(max(p.Index+dir, 0))
	}
	q := p
	q.Index -= t.n
	to := t.body.moveCaret(q, dir)
	if to == q && dir < 0 && q.Index == 0 && t.n > 0 {
		return caretBefore(t.n - 1)
	}
	to.Index += t.n
	return to
}

func (t *hungText) selection(a, b int) []text.Rect {
	var out []text.Rect
	if a < t.n && a < b {
		_, _, y, h := t.body.line(caretBefore(0))
		x := t.xAt(a)
		out = append(out, text.Rect{X: x, Y: y, W: t.xAt(b) - x, H: h})
	}
	if b > t.n {
		for _, r := range t.body.selection(max(a-t.n, 0), b-t.n) {
			r.X += t.x
			out = append(out, r)
		}
	}
	return out
}

func (t *hungText) line(p text.CaretPosition) (int, int, float32, float32) {
	if p.Index < t.n {
		p = caretBefore(t.n)
	}
	p.Index -= t.n
	s, e, y, h := t.body.line(p)
	if s > 0 {
		s += t.n
	}
	return s, e + t.n, y, h
}

// each is of the body's layouts: draw paints the lead.
func (t *hungText) each(fn func(l *text.Layout, x, y float32, r0 int)) {
	t.body.each(func(l *text.Layout, x, y float32, r0 int) { fn(l, t.x+x, y, t.n+r0) })
}

// bodyOf returns the text of a line after its lead, and the lead's runes.
func bodyOf(t lineText) (lineText, int) {
	if h, ok := t.(*hungText); ok {
		return h.body, h.n
	}
	return t, 0
}

// chunksOf returns the chunks of a long line, or nil.
func chunksOf(t lineText) *chunkText {
	t, _ = bodyOf(t)
	ct, _ := t.(*chunkText)
	return ct
}

// textOf returns the runes a line shows, unless it is a long one.
func textOf(t lineText) (string, bool) {
	body, _ := bodyOf(t)
	pl, ok := body.(plainText)
	if !ok {
		return "", false
	}
	s := pl.l.Params.Text
	if h, ok := t.(*hungText); ok {
		var b strings.Builder
		for _, c := range h.cols {
			if c.l != nil {
				b.WriteString(c.l.Params.Text)
			}
		}
		s = b.String() + s
	}
	return s, true
}

// drawBars paints the bars of the quotes a line of box r is in, its text
// at x.
func (ed *editor) drawBars(p *ui.Painter, t *hungText, r ui.Rect, x float32) {
	for _, c := range t.cols {
		if c.quote {
			p.Fill(ui.Rect{X: x + c.x, Y: r.Y, W: quoteBar, H: r.H}, ed.look.QuoteBar, 0)
		}
	}
}

// quoteBar is how wide the bar of a quote is.
const quoteBar = 2

// drawLead paints the marks of a lead at (x, y), shown of them, from 0 to
// 1, as the source has them, and the last of them in from its place. The
// last is a check box as far as box says, ticked as far as tick does. Unless
// g is nil, they grow with the text.
func (ed *editor) drawLead(p *ui.Painter, t *hungText, g *grown, shown, in, box, tick, x, y float32) {
	lk := &ed.look
	for i, c := range t.cols {
		if i == len(t.cols)-1 && !c.quote {
			x += in
		}
		if c.l == nil {
			continue
		}
		mark := lk.Mark.Alpha(shown)
		if c.starts && !c.quote {
			if c.ordered {
				mark = lk.Muted
			} else if shown < 1 && len(c.l.Lines) > 0 {
				dot := 1 - shown
				if i == len(t.cols)-1 && box > 0 {
					dot *= 1 - box
					r, _ := ed.boxRect(t)
					r.X, r.Y = r.X+x, r.Y+y
					ed.drawBox(p, r, box*(1-shown), tick)
				}
				a, _, _ := c.l.CaretAt(caretBefore(c.markAt))
				b, _, _ := c.l.CaretAt(caretBefore(c.markAt + c.markLen))
				d := lk.size * 0.3
				mid := y + c.ty + c.l.Lines[0].Baseline - lk.size*0.33
				p.Fill(ui.Rect{X: x + c.tx + (a+b-d)/2, Y: mid - d/2, W: d, H: d}, lk.Muted.Alpha(dot), d/2)
			}
		}
		from, z := c.markAt, c.markAt+c.markLen
		if g != nil && len(c.l.Lines) > 0 {
			g.drawMark(p, &c, i, x+c.tx, y+c.ty, func(r int) style.Color {
				if c.starts && r >= from && r < z {
					return mark
				}
				return lk.Text
			})
			continue
		}
		p.TextColored(c.l, x+c.tx, y+c.ty, lk.Text, func(r int) (style.Color, bool) {
			if c.starts && r >= from && r < z {
				return mark, true
			}
			return lk.Text, true // what is composed
		})
	}
}
