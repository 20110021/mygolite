package livemd

import (
	"html"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// What is copied goes on the clipboard twice: as it is written, and, where it
// reads otherwise than that, as HTML, for the apps that take formatted text. It
// is made line by line, for a line is what the user sees as one, though Markdown
// joins it with the next. It says nothing of fonts, sizes and colors, which are
// those of where it goes.

// copied returns what the runes from start to end put on the clipboard.
func (ed *editor) copied(start, end int) transfer.Data {
	s := ed.text.Slice(start, end).String()
	if !ed.source {
		if h := ed.doc.formatted(start, end); h != "" {
			return transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(h)), transfer.Bytes(transfer.Text, []byte(s))))
		}
	}
	return transfer.TextData(s)
}

// formatted returns the runes from start to end as HTML, or "" when they have
// no formatting.
func (d *Document) formatted(start, end int) string {
	d.track()
	if d.plain || start >= end {
		return ""
	}
	w := formatter{md: d.parsed(), start: d.text.byteOf(start), end: d.text.byteOf(end), indents: d.indent == IndentAuto}
	first, last := d.text.paraAt(start), d.text.paraAt(end)
	for p := first; p <= last; p++ {
		s, at := d.text.line(p)
		if p > first && at == w.end {
			break // the line before is all that is selected, with its end
		}
		w.line(s, at, first == last)
	}
	w.to(nil)
	if !w.rich {
		return ""
	}
	if n := len(w.out); w.out[n-1] == ' ' {
		w.out = append(w.out[:n-1], "&nbsp;"...)
	}
	return `<meta charset="utf-8">` + string(w.out)
}

// formatter writes lines of a document as HTML.
type formatter struct {
	md         *parser.Document
	start, end int // the bytes of the source to write
	indents    bool
	out        []byte
	rich       bool // some of it is formatted

	open []level // the quotes and items the end of out is in
	// group is the tag of the code block or the table it is in, or "", and
	// from where that starts in the source.
	group string
	from  int
	// text says it ends with the text of an item, para with a paragraph,
	// and blank how many empty lines came since. space says that a space
	// there would not show.
	text, para bool
	blank      int
	space      bool
	// margin is where more on the margins of the last paragraph goes in out.
	margin int
	// run starts the inlines whose text was written last, and next is the
	// first of them that goes on after the line before.
	run  *parser.Inline
	next int
}

func (w *formatter) put(s ...string) {
	for _, s := range s {
		w.out = append(w.out, s...)
	}
}

// room keeps the empty lines after a paragraph as room below it, where what
// comes next is none.
func (w *formatter) room() {
	if w.para && w.blank > 0 {
		w.out = slices.Insert(w.out, w.margin, []byte(";margin-bottom:1em")...)
	}
	w.para = false
}

// line writes what is selected of the line s, which starts at byte at; alone
// says that nothing is of another.
func (w *formatter) line(s string, at int, alone bool) {
	r := lineReader{md: w.md, end: at + len(s), lineInfo: &lineInfo{text: s, start: at}}
	r.readLevels()
	table := r.readTable()
	if !table {
		r.readTask()
	}
	text := at + r.at // where its text starts, after its lead
	a, z := max(w.start, at), min(w.end, r.end)
	b, i := w.blockOf(&r)
	if b != nil && b.Kind == parser.Heading {
		r.heading = b.Level
		if underlines(s, w.md.Source()[min(b.End, at):at]) {
			return
		}
	}
	if !table {
		r.readParagraph()
		r.readCode()
	}
	w.space = true
	switch {
	case r.table != noTable:
		if !alone || a <= at && z >= at+len(strings.TrimRight(s, " \t\r")) {
			w.row(&r, a, z)
		}
		return
	case r.code != noCode:
		if r.code == codeBody && !alone {
			if w.enter("pre", r.block.start) {
				w.put("\n")
			}
			w.put(html.EscapeString(strings.TrimRight(w.md.Source()[a:z], "\r")))
		}
		return
	case isBlank(s[text-at:]) && r.task == parser.NoTask && (len(r.levels) == 0 || !r.levels[len(r.levels)-1].starts || r.levels[len(r.levels)-1].quote):
		w.blank++
		return
	}
	var in []parser.Inline
	from, to := text, at+len(strings.TrimRight(s, " \t\r"))
	if b != nil {
		for run := range w.md.InlinesIn(i, at, r.end) {
			in = run // the last is the line's, after what may end where it starts
		}
		if len(in) > 0 && w.run != &in[0] {
			w.run, w.next = &in[0], 0
		}
		for w.next < len(in) && in[w.next].End <= at {
			w.next = in[w.next].Next
		}
		if lo, hi, ok := shows(in, w.next, text, r.end); ok {
			from, to = lo, hi
		}
	}
	whole := a <= from && z >= to
	if alone && (!whole || len(r.levels) == 0 && r.heading == 0 && !rules(b)) {
		w.body(&r, b, in, a, z)
		return
	}
	if a >= z && !whole {
		return // selected from its end on
	}
	apart := w.blank > 0 && len(w.out) > 0
	w.to(r.levels)
	for k := range r.levels {
		l := &r.levels[k]
		if k == len(r.levels)-1 && l.starts && l.task != parser.NoTask {
			box := "☐ "
			if l.task == parser.Checked {
				box = "☑ "
			}
			w.put(box)
		}
	}
	if rules(b) || r.heading > 0 && whole {
		w.room()
	}
	was := len(w.out)
	switch item := len(w.open) > 0 && !w.open[len(w.open)-1].quote; {
	case rules(b):
		w.put("<hr>")
		w.rich, w.text, w.para = true, false, false
	case r.heading > 0 && whole:
		tag := "h" + strconv.Itoa(r.heading)
		w.put("<", tag, ">")
		w.body(&r, b, in, a, z)
		w.put("</", tag, ">")
		w.rich, w.text, w.para = true, false, false
	case item:
		if w.text {
			w.put("<br>")
			if w.blank > 0 {
				w.put("<br>")
			}
		}
		from := len(w.out)
		w.body(&r, b, in, a, z)
		if len(w.out) == from {
			w.out = w.out[:was]
			break
		}
		w.text, w.para = true, false
	default:
		if w.para {
			for range w.blank {
				w.put(`<p style="margin:0"><br></p>`)
			}
		}
		w.put(`<p style="margin:0`)
		margin := len(w.out)
		if !w.para && apart && len(r.levels) == 0 {
			w.put(";margin-top:1em")
		}
		if w.indents && r.body && r.indent == 0 && a <= from {
			w.put(`;text-indent:2em`)
		}
		w.put(`">`)
		from := len(w.out)
		w.body(&r, b, in, a, z)
		if len(w.out) == from {
			w.out = w.out[:was]
			break // of an image without a description
		}
		w.put("</p>")
		w.text, w.para, w.margin = false, true, margin
	}
	w.blank = 0
}

// blockOf returns the block with the text of a line, and its index: nil for one
// that shows as it is written.
func (w *formatter) blockOf(r *lineReader) (*parser.Block, int) {
	i := sort.Search(w.md.Len(), func(i int) bool { return w.md.Block(i).Start >= max(r.end, r.start+1) }) - 1
	if i <= 0 {
		return nil, 0
	}
	switch b := w.md.Block(i); b.Kind {
	case parser.Heading:
		if b.End > r.start || underlines(r.text, w.md.Source()[min(b.End, r.start):r.start]) {
			return b, i
		}
	case parser.Paragraph, parser.ThematicBreak:
		if b.End > r.start {
			return b, i
		}
	}
	return nil, 0
}

// rules reports whether a line of b is a rule.
func rules(b *parser.Block) bool {
	return b != nil && b.Kind == parser.ThematicBreak
}

// to closes the quotes, the items and the group out is in, but for those of
// levels, and opens the others of them.
func (w *formatter) to(levels []level) {
	w.leave()
	n := 0
	for n < len(levels) && n < len(w.open) && w.open[n].at == levels[n].at {
		n++
	}
	if n == len(levels) && n == len(w.open) {
		return
	}
	w.room()
	next := n < len(levels) && n < len(w.open) && !levels[n].quote && w.open[n].whole == levels[n].whole
	for k := len(w.open) - 1; k >= n; k-- {
		switch l := &w.open[k]; {
		case l.quote:
			w.put("</blockquote>")
		case k == n && next:
			w.put("</li>")
		case l.ordered:
			w.put("</li></ol>")
		default:
			w.put("</li></ul>")
		}
	}
	w.open = append(w.open[:0], levels[:n]...)
	for k := n; k < len(levels); k++ {
		l := levels[k]
		w.open = append(w.open, l)
		w.rich = true
		switch {
		case l.quote:
			w.put("<blockquote>")
			continue
		case k == n && next:
		case l.ordered:
			w.put("<ol")
			s := w.md.Source()[l.at:]
			if v, err := strconv.Atoi(s[:max(markerLen(s)-1, 0)]); err == nil && v != 1 {
				w.put(` start="`, strconv.Itoa(v), `"`)
			}
			w.put(">")
		default:
			w.put("<ul>")
		}
		if l.task != parser.NoTask && !l.ordered {
			w.put(`<li style="list-style-type:none">`)
		} else {
			w.put("<li>")
		}
	}
	w.text, w.para, w.blank = false, false, 0
}

// enter opens the group of the block at byte from, and reports whether out was
// in it already.
func (w *formatter) enter(tag string, from int) bool {
	if w.group == tag && w.from == from {
		return true
	}
	w.room()
	w.to(nil)
	w.group, w.from, w.rich = tag, from, true
	if tag == "table" {
		w.put(`<table border="1" style="border-collapse:collapse">`)
	} else {
		w.put("<", tag, ">")
	}
	return false
}

// leave closes the group out is in.
func (w *formatter) leave() {
	if w.group != "" {
		w.put("</", w.group, ">")
		w.group, w.text, w.para, w.blank = "", false, false, 0
	}
}

// row writes the line r of a table.
func (w *formatter) row(r *lineReader, a, z int) {
	if r.table == tableDelimiter {
		return
	}
	i := sort.Search(w.md.Len(), func(i int) bool { return w.md.Block(i).Start >= r.end }) - 1
	if w.md.Block(i).Kind == parser.TableCell {
		i = w.md.Block(i).Parent
	}
	w.enter("table", r.block.start)
	w.put("<tr>")
	tag, align := "td", w.md.Block(w.md.Block(i).Parent).Align
	if r.table == tableHeader {
		tag = "th"
	}
	col := 0
	for k := range w.md.Children(i) {
		w.put("<", tag)
		if col < len(align) {
			if s := [...]string{parser.AlignLeft: "left", parser.AlignCenter: "center", parser.AlignRight: "right"}[align[col]]; s != "" {
				w.put(` style="text-align:`, s, `"`)
			}
		}
		w.put(">")
		w.space = true
		in := w.md.Inlines(k)
		w.inlines(in, 0, len(in), a, z)
		w.put("</", tag, ">")
		col++
	}
	w.put("</tr>")
}

// body writes the bytes from a to z of the text of the line r.
func (w *formatter) body(r *lineReader, b *parser.Block, in []parser.Inline, a, z int) {
	text := r.start + r.at
	if r.body || b == nil {
		// Markdown drops the spaces and tabs that indent it.
		s := r.text[r.at:]
		n := len(s) - len(strings.TrimLeft(s, " \t"))
		if lo, hi := max(a, text), min(text+n, z); lo < hi {
			w.write(w.md.Source()[lo:hi])
		}
		text += n
	}
	a = max(a, text)
	switch {
	case a >= z:
	case b == nil:
		w.write(w.md.Source()[a:z])
	default:
		w.inlines(in, w.next, len(in), a, z)
	}
}

// inlines writes what those of in with the indexes from from to to show between
// the bytes a and z of the source.
func (w *formatter) inlines(in []parser.Inline, from, to, a, z int) {
	src := w.md.Source()
	for i := from; i < to && in[i].Start < z; i = in[i].Next {
		x := &in[i]
		if x.End <= a {
			continue
		}
		open, end := "", ""
		switch x.Kind {
		case parser.SoftBreak, parser.LineBreak:
			continue
		case parser.Text:
			s := x.Text
			if x.Start < a || x.End > z {
				s = src[max(x.Start, a):min(x.End, z)]
				if len(x.Text) != x.End-x.Start {
					s = html.UnescapeString(s) // part of what is written otherwise
				}
			}
			w.write(s)
			continue
		case parser.Code:
			lo, hi := inside(src, x)
			if lo = max(lo, a); lo < min(hi, z) {
				w.put("<code>")
				w.write(src[lo:min(hi, z)])
				w.put("</code>")
				w.rich = true
			}
			continue
		case parser.Strong:
			open, end = "<strong>", "</strong>"
		case parser.Emphasis:
			open, end = "<em>", "</em>"
		case parser.Strikethrough:
			open, end = "<del>", "</del>"
		case parser.Image:
			// Its description.
		case parser.Link:
			if x.Dest == "" || !hasText(in, i) {
				w.write(src[max(x.Start, a):min(x.End, z)])
				continue
			}
			if to := address(x.Dest); to != "" {
				open, end = `<a href="`+html.EscapeString(to)+`">`, "</a>"
			}
		default:
			w.write(src[max(x.Start, a):min(x.End, z)])
			continue
		}
		was := len(w.out)
		w.put(open)
		inner := len(w.out)
		w.inlines(in, i+1, x.Next, a, z)
		if len(w.out) == inner {
			w.out = w.out[:was] // only its marks are selected
			continue
		}
		w.put(end)
		w.rich = w.rich || open != ""
	}
}

// inside returns where the text of the code span x is.
func inside(src string, x *parser.Inline) (start, end int) {
	s := src[x.Start:x.End]
	n := len(s) - len(strings.TrimLeft(s, "`"))
	if 2*n >= len(s) {
		return x.Start, x.End
	}
	return x.Start + n, x.End - n
}

// shows returns where what in shows, from index from on, between the bytes a
// and z starts and ends, without the marks before and after it.
func shows(in []parser.Inline, from, a, z int) (start, end int, ok bool) {
	for i := from; i < len(in); i++ {
		x := &in[i]
		if x.Start >= z {
			break
		}
		if x.End <= a || x.Kind == parser.SoftBreak || x.Kind == parser.LineBreak || x.Next > i+1 {
			continue // or what is in it does
		}
		if !ok {
			start, ok = max(x.Start, a), true
		}
		end = min(x.End, z)
	}
	return start, end, ok
}

// address returns the address of a link that leads there from anywhere, or "".
func address(dest string) string {
	u, err := url.Parse(dest)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "", "javascript", "vbscript", "data", "file":
		return ""
	}
	return dest
}

// write writes s as it reads: HTML has one space for many, and none for those
// that start a line.
func (w *formatter) write(s string) {
	for _, r := range s {
		space := r == ' '
		switch {
		case space && w.space:
			w.put("&nbsp;")
		case r == '\t':
			w.put(typedIndent)
		case r == '\r':
			continue
		case r == '&':
			w.put("&amp;")
		case r == '<':
			w.put("&lt;")
		case r == '>':
			w.put("&gt;")
		default:
			w.out = append(w.out, string(r)...)
		}
		w.space = space
	}
}
