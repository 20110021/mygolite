package livemd

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// looks are how a piece of a line reads.
type looks uint8

const (
	strong looks = 1 << iota
	emphasis
	code
	struck
	linked
)

// role is what a piece of a line is to Markdown.
type role uint8

const (
	content role = iota
	// opening and closing marks show only while the caret touches what
	// they mark, and prefix, as a heading's "# ", while it is on its line.
	opening
	closing
	prefix
	// entering and leaving marks are those a link starts and ends with.
	// They show only while the caret is within it (link.go).
	entering
	leaving
	// faint marks always show, as the line under a setext heading.
	faint
	// lead marks start a line of a quote or a list (lead.go).
	lead
	// never is what no one is to see: a stray carriage return.
	never
	// written marks show as the text does, in the source (sourceview.go).
	written
)

// segment is a piece of a line that reads one way, from the end of the one
// before to end, in runes of the line.
type segment struct {
	end  int
	look looks
	role role
	// group is the construct a mark belongs to, in lineInfo.groups.
	group int
}

// span is a range of bytes of the source.
type span struct{ start, end int }

// group is where a construct with marks is, and whether it is a link.
type group struct {
	span
	link bool
}

func (s span) touches(at int) bool { return at >= s.start && at <= s.end }

// lineInfo is how a line of the source reads.
type lineInfo struct {
	text  string
	runes int
	// heading is the level of the heading the line is of, or 0.
	heading  int
	segments []segment
	// groups are where the constructs with marks in the line are. Marks
	// of constructs in one another are of the outermost's, so that they
	// show together, but for a link's.
	groups []group
	// levels are the quotes and the items the line is in, from the
	// outermost, and start the byte of the source it starts at.
	levels []level
	start  int
	// body says it is a line of the document's text, or an empty one
	// between them, and indent is how many runes indent it.
	body   bool
	indent int
	// raw says it is the source that shows (sourceview.go).
	raw bool
	// links are those with text in the line.
	links []link
	// task is the check box of the item whose marker the line starts with,
	// and box where its runes end, after the lead's (task.go).
	task parser.Task
	box  int
	// rule says it is a line across the text: a thematic break (rule.go).
	rule bool
	// image says an image is all there is on the line, and dest is its
	// address.
	image bool
	dest  string
	// code is what the line is to a code block, table to a table, whose
	// cells it has, and block where that is; last says it is its last line.
	code  codeLine
	table tableLine
	last  bool
	cells []tableCell
	block span
}

// same reports whether the line reads as o, wherever in the source it is.
func (l *lineInfo) same(o *lineInfo) bool {
	return l.heading == o.heading && l.rule == o.rule && l.task == o.task && l.box == o.box && l.body == o.body && l.indent == o.indent && l.image == o.image && l.code == o.code && l.table == o.table && l.last == o.last && len(l.cells) == len(o.cells) && l.dest == o.dest && l.text == o.text && len(l.groups) == len(o.groups) && slices.Equal(l.segments, o.segments) && slices.Equal(l.links, o.links) &&
		slices.EqualFunc(l.levels, o.levels, level.sameAs)
}

// readLine returns how a line of md reads: text, which starts at byte start.
func readLine(md *parser.Document, text string, start int) *lineInfo {
	r := lineReader{md: md, end: start + len(text), lineInfo: &lineInfo{text: text, start: start}}
	r.readLevels()
	if r.readTable() {
		r.runes = r.lastEnd()
		return r.lineInfo
	}
	r.readTask()
	// The last block that starts at or before the line is the deepest one
	// that may hold its start; those after it start within the line.
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start > start }) - 1
	i = max(i, 0)
	if b := md.Block(i); b.Kind == parser.Heading && underlines(text, md.Source()[min(b.End, start):start]) {
		r.put(r.end, 0, faint, 0)
	}
	for ; i < md.Len(); i++ {
		b := md.Block(i)
		if b.Start > start && b.Start >= r.end {
			break
		}
		if b.End < start || b.End == start && b.Start < start {
			continue
		}
		switch b.Kind {
		case parser.Heading:
			r.readHeading(i, b)
		case parser.ThematicBreak:
			if b.Start >= r.start && strings.Trim(r.text[b.Start-r.start:], "*-_ \t\r") == "" {
				r.rule = true
				r.put(b.Start, 0, content, 0)
				r.put(r.end, 0, opening, r.addGroup(r.start, r.end))
			}
		case parser.Paragraph, parser.TableCell:
			for in := range md.InlinesIn(i, r.start, r.end) {
				if b.Kind == parser.Paragraph && len(r.levels) == 0 {
					r.readImage(in)
				}
				if !r.image {
					r.readInlines(in, 0, -1)
				}
			}
		}
	}
	r.put(r.end, 0, content, 0)
	r.runes = r.lastEnd()
	r.readParagraph()
	r.readCode()
	return r.lineInfo
}

// readImage finds the image that is all there is on the line but spaces,
// among the inlines of its paragraph.
func (r *lineReader) readImage(in []parser.Inline) {
	for i := 0; i < len(in) && in[i].Start < r.end; i = in[i].Next {
		if x := &in[i]; x.Kind == parser.Image && x.Start >= r.start && x.End <= r.end {
			if strings.TrimSpace(r.text[:x.Start-r.start]) == "" && strings.TrimSpace(r.text[x.End-r.start:]) == "" {
				r.image, r.dest = true, x.Dest
				r.putImage(x.Start, x.End)
			}
			return
		}
	}
}

// putImage has the marks of an image from start to end be faint, around
// what the user writes in it.
func (r *lineReader) putImage(start, end int) {
	s := r.text[start-r.start : end-r.start]
	r.put(start, 0, content, 0)
	n := strings.LastIndex(s, "](")
	if n < 0 || !strings.HasSuffix(s, ")") {
		return // of an address elsewhere
	}
	r.put(start+2, 0, faint, 0)
	r.put(start+n, 0, content, 0)
	r.put(start+n+2, 0, faint, 0)
	r.put(end-1, 0, content, 0)
	r.put(end, 0, faint, 0)
}

// underlines reports whether text is the line of = or - under a setext
// heading, between is what is between them: the block of the heading ends
// with its text.
func underlines(text, between string) bool {
	text = strings.TrimSpace(text)
	return text != "" && (strings.Trim(text, "=") == "" || strings.Trim(text, "-") == "") &&
		strings.TrimSpace(between) == "" && strings.Count(between, "\n") == 1
}

// atxPrefix returns the length of the #s, and the spaces after them, that
// make a line starting with s a heading of level, or 0.
func atxPrefix(s string, level int) int {
	rest := strings.TrimLeft(s, "#")
	if len(s)-len(rest) != level || rest != "" && !strings.ContainsAny(rest[:1], " \t\r") {
		return 0
	}
	return len(s) - len(strings.TrimLeft(rest, " \t"))
}

// lineReader cuts a line in segments, in order.
type lineReader struct {
	*lineInfo
	md  *parser.Document
	end int // the line's bytes in the source are from start to it
	at  int // the bytes of the line in segments so far
}

func (l *lineInfo) lastEnd() int {
	if n := len(l.segments); n > 0 {
		return l.segments[n-1].end
	}
	return 0
}

// put makes what is left of the line before byte end of the source a
// segment.
func (r *lineReader) put(end int, look looks, ro role, group int) {
	end = min(end, r.end) - r.start
	if end <= r.at {
		return
	}
	s := r.text[r.at:end]
	if ro != never && strings.Contains(s, "\r") {
		// A carriage return a file with mixed line endings leaves.
		for s != "" {
			line, _, cut := strings.Cut(s, "\r")
			r.put(r.start+r.at+len(line), look, ro, group)
			if !cut {
				return
			}
			r.put(r.start+r.at+1, look, never, 0)
			s = s[len(line)+1:]
		}
		return
	}
	r.at = end
	seg := segment{end: r.lastEnd() + utf8.RuneCountInString(s), look: look, role: ro, group: group}
	if n := len(r.segments); n > 0 {
		if last := &r.segments[n-1]; last.look == look && last.role == ro && last.group == group {
			last.end = seg.end
			return
		}
	}
	r.segments = append(r.segments, seg)
}

// mark makes the bytes from start to end marks, when they are all of
// chars: a construct whose place is not what it should be keeps its marks
// in sight rather than hide the user's text.
func (r *lineReader) mark(start, end int, chars string, look, outer looks, ro role, group int) {
	r.put(start, look, content, 0)
	a, z := max(start, r.start), min(end, r.end)
	if a >= z {
		return
	}
	if strings.Trim(r.text[a-r.start:z-r.start], chars) != "" {
		r.put(end, look, content, 0)
		return
	}
	if ro == closing {
		look = outer
	}
	r.put(end, look, ro, group)
}

func (r *lineReader) addGroup(start, end int) int {
	r.groups = append(r.groups, group{span: span{start, end}})
	return len(r.groups) - 1
}

func (r *lineReader) readHeading(i int, b *parser.Block) {
	r.heading = b.Level
	in := r.md.Inlines(i)
	n := 0
	if b.Start >= r.start {
		n = atxPrefix(r.text[b.Start-r.start:], b.Level)
	}
	if n == 0 {
		// A setext heading, over a line of = or -.
		r.readInlines(in, 0, -1)
		return
	}
	r.put(b.Start, 0, content, 0)
	g := r.addGroup(r.start, r.end)
	r.put(b.Start+n, 0, prefix, g)
	r.readInlines(in, 0, -1)
	if len(in) == 0 {
		return
	}
	// The #s that may close it.
	last := min(max(in[len(in)-1].End, r.start+r.at), r.end)
	if tail := r.text[last-r.start:]; strings.Contains(tail, "#") && strings.Trim(tail, "# \t") == "" {
		r.put(last, 0, content, 0)
		r.put(r.end, 0, closing, g)
	}
}

// readInlines cuts the line by inlines, which read as look, their marks
// group's, or, for the outermost, of a group of their own.
func (r *lineReader) readInlines(in []parser.Inline, look looks, group int) {
	r.readRange(in, 0, len(in), look, group)
}

func (r *lineReader) readRange(in []parser.Inline, from, to int, look looks, group int) {
	for i := from; i < to; i = in[i].Next {
		x := &in[i]
		if x.End <= r.start {
			continue
		}
		if x.Start >= r.end {
			return
		}
		var inner looks
		var chars string
		n := 1
		switch x.Kind {
		case parser.Strong:
			inner, chars, n = strong, "*_", 2
		case parser.Emphasis:
			inner, chars = emphasis, "*_"
		case parser.Strikethrough:
			inner, chars, n = struck, "~", 2
		case parser.Code:
			inner, chars = code, "`"
			if x.Start >= r.start {
				s := r.text[x.Start-r.start:]
				n = len(s) - len(strings.TrimLeft(s, "`"))
			} else if e := x.End - r.start; e <= len(r.text) {
				n = e - len(strings.TrimRight(r.text[:e], "`"))
			}
		default:
			if r.readLink(in, i, look, group) {
				continue
			}
			r.put(x.Start, look, content, 0)
			r.readRange(in, i+1, x.Next, look, group)
			r.put(x.End, look, content, 0)
			continue
		}
		g := group
		if g < 0 {
			g = r.addGroup(x.Start, x.End)
		}
		r.put(x.Start, look, content, 0)
		r.mark(x.Start, x.Start+n, chars, look|inner, look, opening, g)
		r.readRange(in, i+1, x.Next, look|inner, g)
		r.mark(x.End-n, x.End, chars, look|inner, look, closing, g)
	}
}

// revealed is which groups of a line show their marks: the caret is at the
// edge of two at most, and on a heading's line.
type revealed [3]int

// reveal returns the groups touched by the caret, at byte at of the source,
// and the links it is within; wrote says that the user has just typed what is
// before it.
func (l *lineInfo) reveal(at int, wrote bool) revealed {
	out := revealed{-1, -1, -1}
	n := 0
	for i, g := range l.groups {
		if n < len(out) && g.touches(at) && (!g.link || at > g.start && (at < g.end || wrote)) {
			out[n] = i
			n++
		}
	}
	return out
}

func (r revealed) has(group int) bool { return r[0] == group || r[1] == group || r[2] == group }

// hides reports whether s does not show, with the marks of shown showing.
func (s segment) hides(shown revealed) bool {
	switch s.role {
	case opening, closing, prefix, entering, leaving:
		return !shown.has(s.group)
	}
	return s.role == never
}

// typing returns the segment of the line whose look text put at rune i
// takes: that before it, or what is around a construct it ends.
func (l *lineInfo) typing(i int) looks {
	if i == 0 && len(l.segments) > 0 && l.segments[0].role == entering {
		return 0
	}
	for _, s := range l.segments {
		if i <= s.end {
			return s.look // a closing mark's is that around it
		}
	}
	return 0
}
