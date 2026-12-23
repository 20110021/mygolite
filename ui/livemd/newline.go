package livemd

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Enter in a quote or a list goes on with it: the line it makes starts with
// the marks of the one it ends, a list with its next item. On an item or a
// line of a quote without text it leaves the innermost of them instead, as
// Backspace does right after an item's marker.

// runeAtByte returns the rune that starts at byte i of the source.
func (t source) runeAtByte(i int) int { return rope.Prefix(t.text, i).Runes }

// leadBefore returns the part of the lead before level k of a line, which reads
// as info.
func (l *lineInfo) leadBefore(k int) string {
	if k == 0 {
		return ""
	}
	return l.text[:l.levels[k-1].end]
}

// nextMarker returns level k of a line, an item's that starts on it, for
// the item after it, and its number.
func (l *lineInfo) nextMarker(k int) (string, int) {
	from := len(l.leadBefore(k))
	v := l.levels[k]
	n := markerLen(l.text[v.mark:v.end])
	marker, room := l.text[v.mark:v.mark+n], l.text[v.mark+n:v.end]
	if room == "" {
		room = " "
	}
	num := 0
	if v.ordered {
		num, _ = strconv.Atoi(marker[:n-1])
		num = min(num+1, 999999999)
		marker = strconv.Itoa(num) + marker[n-1:]
	}
	return l.text[from:v.mark] + marker + room, num
}

// taskBox returns the length of the check box an item's text starts with,
// or 0.
func taskBox(s string) int {
	if len(s) >= 4 && s[0] == '[' && strings.IndexByte(" xX", s[1]) >= 0 && s[2] == ']' && s[3] == ' ' {
		return 4
	}
	return 0
}

// isCode reports whether a line of the source from byte start to end is
// one whose text Markdown takes as it is.
func isCode(md *parser.Document, start, end int) bool {
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start >= max(end, start+1) }) - 1
	if i <= 0 || md.Block(i).End <= start {
		return false
	}
	switch md.Block(i).Kind {
	case parser.CodeBlock, parser.HTMLBlock, parser.MathBlock, parser.Frontmatter:
		return true
	}
	return false
}

// newline is what Enter does.
func (ed *editor) newline() {
	if ed.opts.ReadOnly {
		return
	}
	a, z := ed.selection()
	p := ed.text.paraAt(a)
	s, at := ed.text.line(p)
	ps := ed.text.paraStart(p)
	md := ed.doc.parsed()
	info := readLine(md, s, at)
	n := info.lead()
	if len(info.levels) == 0 || a-ps < n {
		ed.insert("\n")
		return
	}
	k := len(info.levels) - 1
	last := info.levels[k]
	plain := isCode(md, at, at+len(s))
	next := last.starts && !last.quote && !plain // an item to go on from
	box := 0
	if next {
		box = taskBox(s[n:])
	}
	if a == z && last.starts && !plain && isBlank(s[n+box:]) {
		lead, num, from := ed.leave(info, p)
		ed.renumber(from, num)
		ed.replace(ps, ps+ed.text.paraLen(p), lead, false)
		return
	}
	var b strings.Builder
	b.WriteByte('\n')
	num := 0
	for i, l := range info.levels {
		part := s[len(info.leadBefore(i)):l.end]
		switch {
		case i == k && next:
			part, num = info.nextMarker(i)
		case l.starts && !l.quote:
			if m := markerLen(s[l.mark:l.end]); l.mark+m == l.end {
				part += " "
			}
			part = strings.Repeat(" ", len(part))
		}
		b.WriteString(part)
	}
	if box > 0 && a-ps >= n+box {
		b.WriteString("[ ] ")
	}
	if !plain {
		// The text after it starts the line.
		for end := ed.text.Len(); z < end && ed.runeAt(z) == ' '; {
			z++
		}
	}
	if last.ordered && next {
		ed.renumber(last.at, num)
	}
	ed.replace(a, z, b.String(), false)
}

// leave returns the lead of line p, which reads as info, once out of its
// innermost quote or item: as the next item of the list around it, or
// after a line that ends what it leaves, which would go on without. For an
// item of an ordered list it returns its number, and the item it is after.
func (ed *editor) leave(info *lineInfo, p int) (lead string, num, from int) {
	k := len(info.levels) - 1
	last := info.levels[k]
	if k > 0 && !last.quote {
		if up := info.levels[k-1]; !up.quote && !up.starts {
			q := ed.text.paraAt(ed.text.runeAtByte(up.at))
			s, at := ed.text.line(q)
			if it := readLine(ed.doc.parsed(), s, at); k <= len(it.levels) && it.levels[k-1].starts && !it.levels[k-1].quote {
				m, num := it.nextMarker(k - 1)
				return info.leadBefore(k-1) + m, num, up.at
			}
		}
	}
	lead = info.leadBefore(k)
	if last.whole < info.start && p > 0 {
		s, at := ed.text.line(p - 1)
		if before := readLine(ed.doc.parsed(), s, at); !isBlank(s[before.lead():]) {
			lead = strings.TrimRight(lead, " \t") + "\n" + lead
		}
	}
	return lead, 0, 0
}

// renumber makes room for number num after the item that starts at byte at
// of the source, in the step of undo of the edit that comes next: the
// items after it, as long as their numbers go on from its, each take the
// next. An item of many lines whose marker would grow keeps its own, as
// those lines would leave it.
func (ed *editor) renumber(at, num int) {
	if num == 0 {
		return
	}
	md := ed.doc.parsed()
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start >= at })
	for i < md.Len() && md.Block(i).Start == at && md.Block(i).Kind != parser.Item {
		i++
	}
	if i >= md.Len() || md.Block(i).Start != at {
		return
	}
	src := md.Source()
	list := md.Block(i).Parent
	var b strings.Builder
	start, end := -1, 0
	for i = md.Block(i).Next; i < md.Len() && md.Block(i).Parent == list; i = md.Block(i).Next {
		it := md.Block(i)
		digits := markerLen(src[it.Start:]) - 1
		if digits <= 0 || it.Number != num || num >= 999999999 {
			break
		}
		num++
		s := strconv.Itoa(num)
		if len(s) > digits && strings.Contains(strings.TrimRight(src[it.Start:max(it.End, it.Start)], " \t\r\n"), "\n") {
			break
		}
		if start < 0 {
			start = it.Start
		} else {
			b.WriteString(src[end:it.Start])
		}
		b.WriteString(s)
		end = it.Start + digits
	}
	if start < 0 {
		return
	}
	d := ed.doc
	d.lock()
	anchor, caret := d.anchor, d.caret
	d.replace(ed.text.runeAtByte(start), ed.text.runeAtByte(end), b.String(), false)
	d.anchor, d.caret = anchor, caret
	d.join = true
	d.unlock()
	ed.sync()
}

// unmark is what Backspace does at the start of a line's text, after its
// lead: it takes an item or a quote that starts there out of its list, and
// joins a line that goes on with one to that before. It reports whether it
// did.
func (ed *editor) unmark() bool {
	p := ed.caretPara()
	s, at := ed.text.line(p)
	ps := ed.text.paraStart(p)
	info := readLine(ed.doc.parsed(), s, at)
	n := info.lead()
	if n == 0 || ed.caret != ps+n {
		return false
	}
	last := info.levels[len(info.levels)-1]
	switch {
	case last.at >= at:
		lead, num, from := ed.leave(info, p)
		ed.renumber(from, num)
		ed.replace(ps, ps+n, lead, false)
	case p > 0:
		ed.replace(ps-1, ps+n, "", false)
	default:
		return false
	}
	return true
}
