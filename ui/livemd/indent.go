package livemd

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Tab puts an item under the one before it, and Shift+Tab beside the one it
// is under, with all it holds. An item that joins a list takes its marker
// and its next number, and those after it, where it left and where it came,
// go on from theirs. Only the indentation and the markers of the source
// change.

// edit replaces the bytes of the source from start to end with s.
type edit struct {
	start, end int
	s          string
}

// itemAt returns the item that starts at byte at of the source, or 0.
func itemAt(md *parser.Document, at int) int {
	i := sort.Search(md.Len(), func(i int) bool { return md.Block(i).Start >= at })
	for ; i < md.Len() && md.Block(i).Start == at; i++ {
		if md.Block(i).Kind == parser.Item {
			return i
		}
	}
	return 0
}

// place is where an item is on the line it starts on: the item is level k
// of info, and columns count from byte base, after the marks of the quotes
// it is in.
type place struct {
	info *lineInfo
	p    int // the line
	k    int
	base int
	col  int // the marker's column
	text int // the column of the item's text
}

// marker returns the item's marker.
func (at *place) marker() string {
	l := at.info.levels[at.k]
	return at.info.text[l.mark : l.mark+markerLen(at.info.text[l.mark:l.end])]
}

// before returns what the item's line has before the marker.
func (at *place) before() string { return at.info.text[at.base:at.info.levels[at.k].mark] }

// indentation returns what indents an item to the column of at.
func (at *place) indentation() string {
	if s := at.before(); isBlank(s) {
		return s
	}
	return strings.Repeat(" ", at.col)
}

// placeOf returns where item i is, or nil where it does not show as one.
func (ed *editor) placeOf(md *parser.Document, i int) *place {
	start := md.Block(i).Start
	p := ed.text.paraAt(ed.text.runeAtByte(start))
	s, at := ed.text.line(p)
	pl := &place{info: readLine(md, s, at), p: p, k: -1}
	for k, l := range pl.info.levels {
		if l.quote {
			pl.base = l.end
		} else if l.at == start {
			pl.k = k
			from := columnOf(s, pl.base)
			pl.col = columnOf(s, l.mark) - from
			pl.text = columnOf(s, l.end) - from
			if l.mark+markerLen(s[l.mark:l.end]) == l.end {
				pl.text++
			}
			return pl
		}
	}
	return nil
}

// siblings returns the items of a list from i on.
func siblings(md *parser.Document, i, list int) []int {
	var out []int
	for ; i < md.Len() && md.Block(i).Parent == list; i = md.Block(i).Next {
		out = append(out, i)
	}
	return out
}

// lastList returns the list that block i ends with, or 0.
func lastList(md *parser.Document, i int) int {
	last := 0
	for c := range md.Children(i) {
		last = c
	}
	if last > 0 && md.Block(last).Kind == parser.List {
		return last
	}
	return 0
}

// numbered returns marker with number n, for an ordered list's.
func numbered(marker string, n int) string {
	if len(marker) < 2 {
		return marker
	}
	return strconv.Itoa(min(max(n, 0), 999999999)) + marker[len(marker)-1:]
}

// moveItem adds to edits those that put item i, which is at from, behind
// indentation, col columns wide, with marker, and all it holds as far from
// its text as it was. It returns the column its text comes to.
func (ed *editor) moveItem(md *parser.Document, edits []edit, i int, from *place, indentation string, col int, marker string) ([]edit, int) {
	l := from.info.levels[from.k]
	old := from.marker()
	s := from.info.text
	room := s[l.mark+len(old) : l.end]
	if strings.Contains(room, "\t") {
		room = " "
	}
	to := col + len(marker) + max(len(room), 1)
	start := from.info.start
	if at := from.before(); at != indentation || old != marker || len(room) != l.end-l.mark-len(old) {
		edits = append(edits, edit{start + from.base, start + l.end, indentation + marker + room})
	}
	return ed.shiftLines(md, edits, from.p+1, md.Block(i).End, from, to), to
}

// shiftLines adds to edits those that indent the lines from p to byte end
// of the source, which the item at from holds, for its text at column to.
func (ed *editor) shiftLines(md *parser.Document, edits []edit, p, end int, from *place, to int) []edit {
	if to == from.text {
		return edits
	}
	quotes := 0
	for _, l := range from.info.levels[:from.k] {
		if l.quote {
			quotes++
		}
	}
	for ; p < ed.text.ParagraphCount(); p++ {
		s, at := ed.text.line(p)
		if at >= end {
			break
		}
		base, n := 0, 0
		if quotes > 0 {
			for _, l := range readLine(md, s, at).levels {
				if l.quote && l.starts && n < quotes {
					base = l.end
					n++
				}
			}
		}
		in := spaces(s, base, from.text)
		has := columnOf(s, in) - columnOf(s, base)
		if n < quotes || has < from.text || isBlank(s[in:]) {
			continue // it goes on with a paragraph without its indentation
		}
		edits = append(edits, edit{at + base, at + in, strings.Repeat(" ", has+to-from.text)})
	}
	return edits
}

// shiftNumbers adds to edits those that change by d the numbers of the
// items of list from i on, as long as they go on one by one from num.
func (ed *editor) shiftNumbers(md *parser.Document, edits []edit, i, list, num, d int) []edit {
	if !md.Block(list).Ordered || d == 0 {
		return edits
	}
	for _, i := range siblings(md, i, list) {
		if md.Block(i).Number != num || num+d > 999999999 {
			break
		}
		at := ed.placeOf(md, i)
		if at == nil {
			break
		}
		edits, _ = ed.moveItem(md, edits, i, at, at.before(), at.col, numbered(at.marker(), num+d))
		num++
	}
	return edits
}

// nest returns the edits that put items, one after the other in a list,
// under the one before them, or none.
func (ed *editor) nest(md *parser.Document, items []int) []edit {
	list := md.Block(items[0]).Parent
	under := 0
	for _, i := range siblings(md, list+1, list) {
		if i == items[0] {
			break
		}
		under = i
	}
	if under == 0 {
		return nil
	}
	to := ed.placeOf(md, under)
	if to == nil {
		return nil
	}
	col, indentation, marker, num := to.text, to.indentation()+strings.Repeat(" ", to.text-to.col), "", 1
	if in := lastList(md, under); in > 0 {
		all := siblings(md, in+1, in)
		last := all[len(all)-1]
		at := ed.placeOf(md, last)
		if at == nil {
			return nil
		}
		col, indentation, marker, num = at.col, at.indentation(), at.marker(), md.Block(last).Number+1
	}
	var edits []edit
	for k, i := range items {
		at := ed.placeOf(md, i)
		if at == nil {
			return nil
		}
		m := marker
		if m == "" {
			m = at.marker()
		}
		edits, _ = ed.moveItem(md, edits, i, at, indentation, col, numbered(m, num+k))
	}
	last := md.Block(items[len(items)-1])
	return ed.shiftNumbers(md, edits, last.Next, list, last.Number+1, -len(items))
}

// unnest returns the edits that put items, one after the other in a list,
// after the item that holds them, or none. Those after them in the list
// come under the last one, as what the item holds after the list.
func (ed *editor) unnest(md *parser.Document, items []int) []edit {
	list := md.Block(items[0]).Parent
	out := md.Block(list).Parent
	if md.Block(out).Kind != parser.Item {
		return nil
	}
	to := ed.placeOf(md, out)
	if to == nil {
		return nil
	}
	num := md.Block(out).Number
	var edits []edit
	var at *place
	text := 0
	for k, i := range items {
		if at = ed.placeOf(md, i); at == nil || at.p == to.p {
			return nil
		}
		edits, text = ed.moveItem(md, edits, i, at, to.indentation(), to.col, numbered(to.marker(), num+1+k))
	}
	last := items[len(items)-1]
	next, first, col := md.Block(last).Number+1, 1, -1
	if in := lastList(md, last); in > 0 && md.Block(in).Marker == md.Block(list).Marker {
		all := siblings(md, in+1, in)
		if end := ed.placeOf(md, all[len(all)-1]); end != nil {
			col, first = end.col+text-at.text, md.Block(all[len(all)-1]).Number+1
		}
	}
	for k, i := range siblings(md, md.Block(last).Next, list) {
		at := ed.placeOf(md, i)
		if at == nil {
			return nil
		}
		c, indentation := col, at.before()
		if c < 0 {
			if c = at.col; c < text || c > text+3 {
				c = text
			}
		}
		if c != at.col {
			indentation = strings.Repeat(" ", c)
		}
		m := at.marker()
		if k == 0 || md.Block(i).Number == next+k {
			m = numbered(m, first+k)
		}
		edits, _ = ed.moveItem(md, edits, i, at, indentation, c, m)
	}
	if after := md.Block(list).Next; after < md.Block(out).Next {
		// What the item held after the list is the last one's now.
		p := ed.text.paraAt(ed.text.runeAtByte(md.Block(after).Start))
		edits = ed.shiftLines(md, edits, p, md.Block(out).End, to, text)
	}
	list = md.Block(out).Parent
	return ed.shiftNumbers(md, edits, md.Block(out).Next, list, num+1, len(items))
}

// apply makes edits, in order in the source, a step of undo, or part of the
// last one; the selection stays with its text.
func (ed *editor) apply(edits []edit, join bool) {
	src := ed.doc.written()
	start, end := edits[0].start, edits[len(edits)-1].end
	var b strings.Builder
	at := start
	for _, e := range edits {
		b.WriteString(src[at:e.start])
		b.WriteString(e.s)
		at = e.end
	}
	moved := func(i int) int {
		d := 0
		for _, e := range edits {
			if i < e.end {
				if i > e.start || i == e.start && ed.anchor == ed.caret {
					// As far before the text as it was.
					return e.start + d + max(len(e.s)-(e.end-i), 0)
				}
				break
			}
			d += len(e.s) - (e.end - e.start)
		}
		return i + d
	}
	d := ed.doc
	anchor, caret := moved(ed.text.byteOf(ed.anchor)), moved(ed.text.byteOf(ed.caret))
	d.lock()
	d.join = join
	d.replace(ed.text.runeAtByte(start), ed.text.runeAtByte(end), b.String(), false)
	d.anchor, d.caret = d.text.runeAtByte(anchor), d.text.runeAtByte(caret)
	d.undo[len(d.undo)-1].selAfter = [2]int{d.anchor, d.caret}
	d.unlock()
	ed.sync()
}

// indent moves the items the selection is in a level in, or out, and
// reports whether it is in any: one that has nowhere to go stays.
func (ed *editor) indent(out bool) bool {
	if ed.opts.ReadOnly || ed.doc.plain {
		return false
	}
	md := ed.doc.parsed()
	a, z := ed.selection()
	from, to := ed.text.paraAt(a), ed.text.paraAt(z)
	if z > a && to > from && z == ed.text.paraStart(to) {
		to--
	}
	// The items that start on the lines, or that the first line is in, but
	// for those in one another.
	var starts []int
	last := 0
	for p := from; p <= to; p++ {
		s, at := ed.text.line(p)
		item := -1
		for _, l := range readLine(md, s, at).levels {
			if l.quote {
				continue
			}
			if l.starts {
				item = l.at
				break
			}
			if p == from {
				item = l.at
			}
		}
		if item < 0 || item < at && isCode(md, at, at+len(s)) {
			continue
		}
		if i := itemAt(md, item); i > 0 && i >= last {
			starts, last = append(starts, item), md.Block(i).Next
		}
	}
	if len(starts) == 0 {
		return false
	}
	// From the last list to the first, whose places the others leave.
	before := ed.doc.version
	for n := len(starts); n > 0; {
		md = ed.doc.parsed()
		items := []int{itemAt(md, starts[n-1])}
		for n--; n > 0; n-- {
			i := itemAt(md, starts[n-1])
			if b := md.Block(i); b.Parent != md.Block(items[0]).Parent || b.Next != items[0] {
				break
			}
			items = slices.Insert(items, 0, i)
		}
		if items[0] == 0 {
			continue
		}
		var edits []edit
		if out {
			edits = ed.unnest(md, items)
		} else {
			edits = ed.nest(md, items)
		}
		if len(edits) > 0 {
			ed.apply(edits, ed.doc.version != before)
		}
	}
	if ed.doc.version != before {
		ed.affinity, ed.hasDesired, ed.reveal = text.Downstream, false, true
		ed.refresh()
		ed.changed()
	}
	return true
}
