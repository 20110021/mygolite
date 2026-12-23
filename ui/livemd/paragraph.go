package livemd

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Indent is how the paragraphs of a document start, each line of its text
// being one. Lists, quotes, headings and code are not indented.
type Indent uint8

const (
	// IndentNone leaves them as Markdown has them: a line after an empty
	// one that a tab or four spaces start is code.
	IndentNone Indent = iota
	// IndentAuto shows them indented, and changes nothing in the text.
	IndentAuto
	// IndentTyped has Tab at the start of one indent it, with two
	// ideographic spaces in the text, which Markdown takes for text, and
	// Enter start the next one as it does.
	IndentTyped
)

// With IndentAuto and IndentTyped only a fence makes code, so that the
// paragraphs of a text that tabs indent are ones too.

// indentEm is how far a paragraph is indented, in ems, and typedIndent
// what does so in the text.
const (
	indentEm    = 2
	typedIndent = "\u3000\u3000"
)

// Indent returns how the document's paragraphs start.
func (d *Document) Indent() Indent {
	d.track()
	return d.indent
}

// SetIndent sets how the document's paragraphs start. The text stays as it
// is, and so does its history of undo.
func (d *Document) SetIndent(in Indent) {
	if d.indent == in {
		return
	}
	d.lock()
	defer d.unlock()
	d.indent, d.md = in, nil
	d.changed(0, 0, 0) // it reads otherwise
}

// extensions returns what the editor reads of Markdown: an item is one from
// its marker on, before its text is typed.
func (d *Document) extensions() parser.Extensions {
	ext := parser.Default | parser.ExtFrontmatter | parser.ExtOpenItems
	if d.indent != IndentNone {
		ext |= parser.ExtNoIndentedCode
	}
	return ext
}

// readParagraph notes whether the line is one of the document's text, or an
// empty one between them, and what it is indented by.
func (r *lineReader) readParagraph() {
	if r.heading > 0 || len(r.levels) > 0 {
		return
	}
	i := sort.Search(r.md.Len(), func(i int) bool { return r.md.Block(i).Start >= max(r.end, r.start+1) }) - 1
	if isBlank(r.text) {
		r.body = !isCode(r.md, r.start, r.end)
	} else if i > 0 {
		b := r.md.Block(i)
		r.body = b.Kind == parser.Paragraph && b.Parent == 0 && b.End > r.start
	}
	if r.body {
		r.indent = utf8.RuneCountInString(r.text) - utf8.RuneCountInString(strings.TrimLeft(r.text, " \t\u3000"))
	}
}

// firstIndent returns how far the first line of a line of info is moved in.
// One that its text indents is not indented twice.
func (ed *editor) firstIndent(info *lineInfo) float32 {
	if ed.doc.indent != IndentAuto || !info.body {
		return 0
	}
	em := ed.charWidth()
	x := float32(0)
	if info.indent > 0 {
		s := info.text[:runeOffset(info.text, info.indent)]
		l := ed.ts.Layout(text.Params{Text: s, Style: ed.tabbed(ed.look.lineStyle(0), s), KeepSpaces: true})
		x, _, _ = l.CaretAt(caretBefore(info.indent))
	}
	return max(indentEm*em-x, 0)
}

// tabbed returns st for the text s, a tab in which is as wide as an indent
// is where paragraphs have one.
func (ed *editor) tabbed(st text.Style, s string) text.Style {
	if ed.doc.indent == IndentNone || !strings.Contains(s, "\t") {
		return st
	}
	ed.ts.UseTabSize()
	space := ed.ts.Layout(text.Params{Text: " ", Style: st, KeepSpaces: true})
	if w, _, _ := space.CaretAt(caretBefore(1)); w > 0 {
		st.TabSize = indentEm * ed.charWidth() / w
	}
	return st
}

// typedRunes returns how many runes indent a line of info, where they are
// typed. The caret goes past them, but as it selects.
func (ed *editor) typedRunes(info *lineInfo) int {
	if ed.doc.indent != IndentTyped || !info.body {
		return 0
	}
	return info.indent
}

// pastIndent returns i, or, where that is in what indents line p, the place
// after it.
func (ed *editor) pastIndent(p, i int) int {
	s, at := ed.text.line(p)
	return max(i, ed.text.paraStart(p)+ed.typedRunes(readLine(ed.doc.parsed(), s, at)))
}

// indents reports whether s, what a line starts with, indents it, rather
// than a stray space.
func indents(s string) bool { return strings.ContainsAny(s, "\t\u3000") || len(s) >= 4 }

// newParagraph is what Enter does in line p, which reads as info: the
// paragraph after it is indented as it is. One without text is left empty.
// It reports whether the line is indented.
func (ed *editor) newParagraph(info *lineInfo, p int) bool {
	n := ed.typedRunes(info)
	a, z := ed.selection()
	ps := ed.text.paraStart(p)
	if n == 0 || a < ps+n {
		return false
	}
	in := info.text[:runeOffset(info.text, n)]
	if !indents(in) {
		return false
	}
	if strings.Trim(in, "\u3000") != "" {
		in = typedIndent // tabs, which are code elsewhere
	}
	if a == z && info.runes == n {
		ed.replace(ps, ps+n, "\n"+in, false)
		return true
	}
	for end := ed.text.Len(); z < end && ed.runeAt(z) == ' '; {
		z++
	}
	ed.replace(a, z, "\n"+in, false)
	return true
}

// isMarker reports whether s, typed at the start of a line, makes it another
// block than a paragraph.
func isMarker(s string) bool {
	if s == "```" {
		return true
	}
	m, ok := strings.CutSuffix(s, " ")
	if !ok || m == "" {
		return false
	}
	return m == ">" || len(m) <= 6 && strings.Trim(m, "#") == "" || markerLen(m+" ") == len(m) && len(m) <= 10
}

// unindented takes what indents the caret's line away as s, typed there,
// makes it a heading, a list, a quote or code, which would be text after
// it, and reports whether it did.
func (ed *editor) unindented(s string) bool {
	a, z := ed.selection()
	if ed.doc.indent != IndentTyped || a != z || s != " " && s != "`" {
		return false
	}
	ps := ed.text.paraStart(ed.caretPara())
	if a-ps > 16 {
		return false
	}
	before := ed.text.Slice(ps, a).String()
	m := strings.TrimLeft(before, "\u3000")
	if m == before || !isMarker(m+s) {
		return false
	}
	line, at := ed.text.line(ed.caretPara())
	if !readLine(ed.doc.parsed(), line, at).body {
		return false
	}
	ed.replace(ps, a, m+s, false)
	return true
}

// unindent is what Backspace does right after what indents a line: it takes
// all of it away. It reports whether it did.
func (ed *editor) unindent() bool {
	p := ed.caretPara()
	s, at := ed.text.line(p)
	n := ed.typedRunes(readLine(ed.doc.parsed(), s, at))
	ps := ed.text.paraStart(p)
	if n == 0 || ed.caret != ps+n {
		return false
	}
	ed.replace(ps, ps+n, "", false)
	return true
}

// joinNext is what Delete does at the end of a line before one that is
// indented: it takes the indentation with the newline. It reports whether
// it did.
func (ed *editor) joinNext() bool {
	p := ed.caretPara()
	end := ed.text.paraStart(p) + ed.text.paraLen(p)
	if ed.caret != end || p+1 >= ed.text.ParagraphCount() {
		return false
	}
	s, at := ed.text.line(p + 1)
	n := ed.typedRunes(readLine(ed.doc.parsed(), s, at))
	if n == 0 {
		return false
	}
	ed.replace(end, end+1+n, "", false)
	return true
}

// indentParagraphs indents the paragraphs the selection is in, or takes
// their indentation away, and reports whether the key was for that: Tab
// within a line is a tab.
func (ed *editor) indentParagraphs(out bool) bool {
	in := ed.doc.indent
	if ed.opts.ReadOnly || in == IndentNone || in == IndentAuto && out {
		return false
	}
	md := ed.doc.parsed()
	a, z := ed.selection()
	from, to := ed.text.paraAt(a), ed.text.paraAt(z)
	if to > from && z == ed.text.paraStart(to) {
		to--
	}
	found := false
	var edits []edit
	for p := from; p <= to; p++ {
		s, at := ed.text.line(p)
		info := readLine(md, s, at)
		if !info.body {
			continue
		}
		if !out && from == to && a > ed.text.paraStart(p)+info.indent {
			return false
		}
		found = true
		n := runeOffset(s, info.indent)
		switch {
		case in == IndentAuto || from != to && isBlank(s):
		case out && n > 0:
			edits = append(edits, edit{at, at + n, ""})
		case !out && !indents(s[:n]):
			edits = append(edits, edit{at, at + n, typedIndent})
		}
	}
	if len(edits) > 0 {
		ed.apply(edits, false)
		ed.affinity, ed.hasDesired, ed.reveal = text.Downstream, false, true
		ed.refresh()
		ed.changed()
	}
	return found
}

// TidyIndents has the paragraphs that their text indents start as the
// document's do: with two ideographic spaces where indents are typed, else
// with none. Lines of nothing but spaces become empty. It does so where the
// selection is, or in all of the document if nothing is selected, as a step
// of undo. A line that would be no paragraph without its spaces, as "- " is a
// list's, stays.
//
// It returns how many paragraphs it changed, and whether it changed
// anything: lines without text are not counted.
func (d *Document) TidyIndents() (paragraphs int, changed bool) {
	d.lock()
	defer d.unlock()
	md := d.parsed()
	a, z := min(d.anchor, d.caret), max(d.anchor, d.caret)
	from, to := 0, d.text.ParagraphCount()-1
	if a < z {
		if from, to = d.text.paraAt(a), d.text.paraAt(z); to > from && z == d.text.paraStart(to) {
			to--
		}
	}
	want := ""
	if d.indent == IndentTyped {
		want = typedIndent
	}
	type tidied struct {
		edit
		blank bool
	}
	var lines []tidied
	for p := from; p <= to; p++ {
		s, at := d.text.line(p)
		if s == "" || !strings.ContainsRune(" \t\u3000", firstRune(s)) {
			continue
		}
		info := readLine(md, s, at)
		if !info.body || info.indent == 0 {
			continue
		}
		in, to := s[:runeOffset(s, info.indent)], want
		blank := strings.TrimSpace(s) == ""
		if blank && (a < z || p != d.text.paraAt(d.caret)) {
			to = "" // but where the caret is, the indent is to write after
		}
		if in != to && (blank || to != "" || staysText(s[len(in):], d.extensions())) {
			lines = append(lines, tidied{edit{at, at + len(in), to}, blank})
		}
	}
	var edits []edit
	for {
		edits = edits[:0]
		for _, l := range lines {
			edits = append(edits, l.edit)
		}
		if len(edits) == 0 {
			return 0, false
		}
		// Whether they are paragraphs still, all of them together: two
		// lines may be a table.
		after := parser.New(d.extensions())
		after.Set(edited(md.Source(), edits))
		kept, moved := lines[:0:0], 0
		for _, l := range lines {
			at := l.start + moved
			rest := after.Source()[at:]
			if n := strings.IndexByte(rest, '\n'); n >= 0 {
				rest = rest[:n]
			}
			moved += len(l.s) - (l.end - l.start)
			if l.blank || readLine(after, rest, at).body {
				kept = append(kept, l)
			}
		}
		if len(kept) == len(lines) {
			break
		}
		lines = kept
	}
	for _, l := range lines {
		if !l.blank {
			paragraphs++
		}
	}
	d.restyle(edits, false)
	if p := d.text.paraAt(d.caret); d.anchor == d.caret {
		// Not before the spaces it is to write after.
		s, _ := d.text.line(p)
		if n := utf8.RuneCountInString(want); strings.HasPrefix(s, want) && d.caret < d.text.paraStart(p)+n {
			d.anchor = d.text.paraStart(p) + n
			d.caret = d.anchor
			d.undo[len(d.undo)-1].selAfter = [2]int{d.anchor, d.caret}
		}
	}
	return paragraphs, true
}

// staysText reports whether a line that starts with s is a paragraph's,
// after another one of it and on its own.
func staysText(s string, ext parser.Extensions) bool {
	if s == "" || s[0] >= utf8.RuneSelf {
		return true // what makes a line another block is ASCII
	}
	for _, before := range []string{"", "x\n"} {
		md := parser.New(ext)
		md.Set(before + s)
		if !readLine(md, s, len(before)).body {
			return false
		}
	}
	return true
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}
