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

// A fenced code block shows as a block of its own: its lines in the font of
// code over one background, its fences only while the caret is in it. One
// without its closing fence is still being typed, and reads as text, for
// the rest of the document not to turn to code for a moment.

// codeLine is what a line is to the code block it is in.
type codeLine uint8

const (
	noCode codeLine = iota
	codeOpening
	codeBody
	codeClosing
)

// fence reports whether the line is a fence.
func (c codeLine) fence() bool { return c == codeOpening || c == codeClosing }

const (
	// codeRadius rounds the corners of a code block.
	codeRadius = 8
	// codeLineHeight is that of its lines, in ems of its own size.
	codeLineHeight = 1.64
	// The room beside the code and above and below it within the block,
	// and above and below the block, in ems of the text's.
	codePadX, codePadY, codeGap = 1, 0.75, 0.375
	// codeIndent is what Tab types in code.
	codeIndent = "    "
)

// readCode notes what the line is to a code block with both its fences.
func (r *lineReader) readCode() {
	if len(r.levels) > 0 {
		return
	}
	i := sort.Search(r.md.Len(), func(i int) bool { return r.md.Block(i).Start >= max(r.end, r.start+1) }) - 1
	if i <= 0 {
		return
	}
	b := r.md.Block(i)
	if b.Kind != parser.CodeBlock || !b.Fenced || b.Open || b.Parent != 0 || b.End <= r.start {
		return
	}
	r.block = span{b.Start, b.End}
	switch {
	case b.Start >= r.start:
		r.code = codeOpening
	case b.End <= r.end:
		r.code = codeClosing
	default:
		r.code = codeBody
	}
}

// styleOf returns the text style of a line that reads as info.
func (lk *look) styleOf(info *lineInfo) text.Style {
	s := lk.lineStyle(info.heading)
	if info.code != noCode || info.table != noTable || info.image {
		s.Family, s.Size, s.LineHeight = lk.CodeFont, s.Size*lk.CodeSize, codeLineHeight
	}
	return s
}

// folded reports whether the line is a fence that does not show at all.
func (lv *lineView) folded() bool {
	return lv.info != nil && lv.info.code.fence() && lv.opened() == 0
}

// drawCode paints the part of a code block's background that is in the row r
// of one of its lines, seen as much as a.
func (ed *editor) drawCode(p *ui.Painter, lv *lineView, r ui.Rect, a float32) {
	gap := ed.look.size * codeGap
	row := ui.Rect{X: r.X + ed.margin(r.W), Y: r.Y, W: ed.column(r.W), H: r.H}
	box := row
	switch lv.info.code {
	case codeOpening:
		row.Y += lv.key.space + gap
		row.H -= lv.key.space + gap
		box = row
		box.H += 2 * codeRadius // whose lower corners are cut
	case codeClosing:
		row.H -= gap
		box = row
		box.Y -= 2 * codeRadius
		box.H += 2 * codeRadius
	default:
		p.Fill(box, ed.look.CodeBlock.Alpha(a), 0)
		return
	}
	p.Clip(row, 0, func() { p.Fill(box, ed.look.CodeBlock.Alpha(a), codeRadius) })
}

// code returns how line p reads, and what it is to a code block.
func (ed *editor) codeAt(p int) *lineInfo {
	s, at := ed.text.line(p)
	return ed.doc.read(s, at)
}

// openFence returns the fence, with the spaces before it, that a line starting
// a code block is, or "".
func openFence(s string) string {
	t := strings.TrimLeft(s, " ")
	in := s[:len(s)-len(t)]
	if len(in) > 3 || t == "" || t[0] != '`' && t[0] != '~' {
		return ""
	}
	fence := t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
	if len(fence) < 3 || t[0] == '`' && strings.Contains(t[len(fence):], "`") {
		return ""
	}
	return in + fence
}

// closeCode is what Enter does at the end of a fence that opens a code
// block without a closing one: it puts that in, with an empty line before it
// for the caret. It reports whether it did.
func (ed *editor) closeCode() bool {
	a, z := ed.selection()
	p := ed.text.paraAt(a)
	s, at := ed.text.line(p)
	fence := openFence(s)
	if ed.doc.plain || a != z || a != ed.text.paraStart(p)+ed.text.paraLen(p) || fence == "" {
		return false
	}
	md := ed.doc.parsed()
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start >= at+len(s) }) - 1
	if i <= 0 || md.Block(i).Start < at {
		return false
	}
	b := md.Block(i)
	if b.Kind != parser.CodeBlock || !b.Fenced || b.Parent != 0 {
		return false
	}
	if !b.Open {
		// Or it took the fence of a block after it, which then lacks one.
		last := md.Block(md.Len() - 1)
		took := last.Kind == parser.CodeBlock && last.Fenced && last.Open
		for k := range md.LineCount(i) {
			line, _ := md.Line(i, k)
			f := openFence(line)
			took = took || f != "" && strings.TrimSpace(line) != strings.TrimSpace(f)
		}
		if !took {
			return false
		}
	}
	ed.edit(func() {
		d := ed.doc
		d.replace(a, a, "\n\n"+fence, false)
		d.anchor, d.caret = a+1, a+1
		d.undo[len(d.undo)-1].selAfter = [2]int{a + 1, a + 1}
	})
	return true
}

// codeNewline is what Enter does in the lines of a code block: the next one
// starts with the spaces this one does. It reports whether it is in one.
func (ed *editor) codeNewline() bool {
	a, z := ed.selection()
	p := ed.text.paraAt(a)
	info := ed.codeAt(p)
	if info.code != codeBody {
		return false
	}
	before := info.text[:runeOffset(info.text, a-ed.text.paraStart(p))]
	ed.replace(a, z, "\n"+before[:len(before)-len(strings.TrimLeft(before, " \t"))], false)
	return true
}

// codeTab is what Tab does in a code block: it types spaces, or moves the
// lines selected in, or out. It reports whether it is in one.
func (ed *editor) codeTab(out bool) bool {
	a, z := ed.selection()
	from, to := ed.text.paraAt(a), ed.text.paraAt(z)
	if to > from && z == ed.text.paraStart(to) {
		to--
	}
	if ed.opts.ReadOnly || ed.codeAt(from).code != codeBody || ed.codeAt(to).code != codeBody {
		return false
	}
	if from == to && !out {
		ed.replace(a, z, codeIndent, false)
		return true
	}
	var edits []edit
	for p := from; p <= to; p++ {
		s, at := ed.text.line(p)
		switch {
		case out && strings.HasPrefix(s, "\t"):
			edits = append(edits, edit{at, at + 1, ""})
		case out:
			if n := min(len(s)-len(strings.TrimLeft(s, " ")), len(codeIndent)); n > 0 {
				edits = append(edits, edit{at, at + n, ""})
			}
		case !isBlank(s):
			edits = append(edits, edit{at, at, codeIndent})
		}
	}
	if len(edits) > 0 {
		ed.apply(edits, false)
		ed.affinity, ed.hasDesired, ed.reveal = text.Downstream, false, true
		ed.refresh()
		ed.changed()
	}
	return true
}

// leaveCode is what Down does on the last line of a code block: it goes to
// the line after the block, over its fence, and makes one where there is
// none. It reports whether it did.
func (ed *editor) leaveCode() bool {
	p := ed.caretPara()
	n := ed.text.ParagraphCount()
	info := ed.codeAt(p)
	next := p + 1
	switch {
	case ed.anchor != ed.caret || ed.source:
		return false // the fence is a line as others
	case info.code == codeClosing:
	case info.code == codeBody && next < n && ed.codeAt(next).code == codeClosing:
		next++
	default:
		return false
	}
	lv := ed.view(p, ed.layWidth())
	x, _, _ := ed.caretIn(p, lv)
	pos := text.CaretPosition{Index: lv.display(ed.caret - ed.text.paraStart(p)), Affinity: ed.affinity}
	if _, _, y, h := lv.t.line(pos); y+h+1 < lv.textH {
		return false // more of the line is below
	}
	if next >= n {
		if ed.opts.ReadOnly {
			return false
		}
		ed.replace(ed.text.Len(), ed.text.Len(), "\n", false)
		return true
	}
	if ed.hasDesired {
		x = ed.desiredX
	}
	to := ed.view(next, ed.layWidth())
	at := to.t.positionAt(x, 0)
	ed.moveTo(ed.pastIndent(next, ed.text.paraStart(next)+to.undisplay(at.Index)), at.Affinity, false)
	ed.desiredX, ed.hasDesired = x, true
	return true
}

// codeRuns colors the runs of a line of a code block.
func (ed *editor) codeRuns(lv *lineView) {
	c := ed.look.Code
	if lv.info.code.fence() {
		c = ed.look.Mark
	}
	lv.runs = []run{{end: utf8.RuneCountInString(lv.info.text) + utf8.RuneCountInString(lv.key.compose), color: c}}
}

var defaultCodeBlock = style.Palette.Text.Alpha(0.045)
