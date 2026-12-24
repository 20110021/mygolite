package livemd

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// Bold and Italic write ** and * around what is selected, or take them away
// from it. With a caret they change how what is typed next reads, and write
// nothing until it is.

// unit is what emphasis has whole or not at all: a character, an escape, a
// code span.
type unit struct {
	start, end int // in the source
	line       int
	blank      bool
	code       bool
}

// node is an inline that holds others: those of units from a to z.
type node struct {
	kind       parser.InlineKind
	start, end int // in the source, with its marks
	mark       int // the length of those, for emphasis
	a, z       int
}

// markOf returns what marks a kind of emphasis.
func markOf(kind parser.InlineKind) string {
	switch kind {
	case parser.Strong:
		return "**"
	case parser.Emphasis:
		return "*"
	case parser.Strikethrough:
		return "~~"
	}
	return ""
}

// splits reports whether emphasis that begins in an inline of a kind and ends
// after it is written in two parts, one in it and one after it.
func splits(kind parser.InlineKind) bool {
	return markOf(kind) == "" || kind == parser.Strikethrough
}

// blockAt returns the last block that starts at or before byte i of the
// source: the one with the text there, if any has.
func blockAt(md *parser.Document, i int) int {
	return max(sort.Search(md.Len(), func(k int) bool { return md.Block(k).Start > i })-1, 0)
}

// passage is a block's text around a range of it.
type passage struct {
	block    int
	from, to int // the lines read, in the source
	units    []unit
	nodes    []node
	// picked are the units to change.
	picked []bool
}

// passageOf reads the lines of block i that the bytes from start to end of
// the source are in, with all that is emphasized partly in them.
func passageOf(md *parser.Document, i, start, end int) *passage {
	in, src := md.Inlines(i), md.Source()
	if len(in) == 0 {
		return nil
	}
	p := &passage{block: i, from: start, to: end}
	for lo, hi := -1, -1; lo != p.from || hi != p.to; {
		p.from = strings.LastIndexByte(src[:p.from], '\n') + 1
		if n := strings.IndexByte(src[p.to:], '\n'); n >= 0 {
			p.to += n
		} else {
			p.to = len(src)
		}
		lo, hi = p.from, p.to
		for k := range in {
			if x := &in[k]; x.Next > k+1 && x.Start < hi && x.End > lo {
				p.from, p.to = min(p.from, x.Start), max(p.to, x.End)
			}
		}
		if p.from == lo && p.to == hi {
			break
		}
	}
	p.read(src, in, 0, len(in))
	p.picked = make([]bool, len(p.units))
	for k, u := range p.units {
		if u.start < end && u.end > start && !(u.code && start >= u.start && end <= u.end) {
			p.picked[k] = true
		}
	}
	p.trim(p.picked)
	return p
}

func (p *passage) read(src string, in []parser.Inline, k, end int) {
	for ; k < end; k = in[k].Next {
		x := &in[k]
		if x.End <= p.from || x.Start >= p.to {
			continue
		}
		switch {
		case x.Kind == parser.Text:
			for at := x.Start; at < x.End; {
				r, n := utf8.DecodeRuneInString(src[at:x.End])
				switch rest := src[at:x.End]; {
				case r == '\\' && len(rest) > 1 && strings.IndexByte(asciiPunctuation, rest[1]) >= 0:
					n = 2
				case r == '&':
					if i := strings.IndexByte(rest, ';'); i > 1 && strings.Trim(rest[1:i], entityChars) == "" {
						n = i + 1
					}
				}
				p.add(src, unit{start: at, end: at + n, blank: unicode.IsSpace(r)})
				at += n
			}
		case x.Kind == parser.SoftBreak || x.Kind == parser.LineBreak || x.Kind == parser.HTML:
		case x.Next == k+1 || x.Kind == parser.Image || x.Auto:
			p.add(src, unit{start: x.Start, end: x.End, code: x.Kind == parser.Code})
		default:
			at := len(p.nodes)
			p.nodes = append(p.nodes, node{kind: x.Kind, start: x.Start, end: x.End, mark: len(markOf(x.Kind)), a: len(p.units)})
			p.read(src, in, k+1, x.Next)
			p.nodes[at].z = len(p.units)
		}
	}
}

const (
	asciiPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"
	entityChars      = "#0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

func (p *passage) add(src string, u unit) {
	if n := len(p.units); n > 0 {
		last := p.units[n-1]
		u.line = last.line
		if strings.Contains(src[last.end:u.start], "\n") {
			u.line++
		}
	}
	p.units = append(p.units, u)
}

// runs calls fn with each run of units of set in a line, blanks at its ends
// left out.
func (p *passage) runs(set []bool, fn func(a, z int)) {
	for a := 0; a < len(set); {
		if !set[a] || p.units[a].blank {
			a++
			continue
		}
		z, last := a, a
		for ; z < len(set) && set[z] && p.units[z].line == p.units[a].line; z++ {
			if !p.units[z].blank {
				last = z
			}
		}
		fn(a, last+1)
		a = z
	}
}

// trim takes the blanks at the ends of its runs out of set.
func (p *passage) trim(set []bool) {
	was := slices.Clone(set)
	clear(set)
	p.runs(was, func(a, z int) {
		for i := a; i < z; i++ {
			set[i] = true
		}
	})
}

// all reports whether there are units picked, and whether all of them are of
// a kind.
func (p *passage) all(kind parser.InlineKind) (some, all bool) {
	all = true
	for i, on := range p.picked {
		if !on || p.units[i].blank {
			continue
		}
		some = true
		if !slices.ContainsFunc(p.nodes, func(n node) bool { return n.kind == kind && n.a <= i && i < n.z }) {
			return true, false
		}
	}
	return some, all
}

// joins reports whether n has units picked, or, for what is to be of its kind
// too, is right beside some.
func (p *passage) joins(n node, on bool) bool {
	if slices.Contains(p.picked[n.a:n.z], true) {
		return true
	}
	if !on || n.a == n.z {
		return false
	}
	beside := func(i, d int) bool {
		line := p.units[i].line
		for i += d; i >= 0 && i < len(p.units) && p.units[i].line == line; i += d {
			if !p.units[i].blank {
				return p.picked[i]
			}
		}
		return false
	}
	return beside(n.a, -1) || beside(n.z-1, 1)
}

// emphasize returns the edits that make the units picked be of a kind, or no
// longer be, and which units then are.
//
// Emphasis cannot begin in another and end after it: one that would takes
// all of the other.
func (p *passage) emphasize(src string, kind parser.InlineKind, on bool) ([]edit, []bool) {
	mark := markOf(kind)
	var set []bool
	for grown := true; grown; {
		grown = false
		set = make([]bool, len(p.units))
		for _, n := range p.nodes {
			if n.kind == kind && p.joins(n, on) {
				for i := n.a; i < n.z; i++ {
					set[i] = true
				}
			}
		}
		for i, picked := range p.picked {
			if picked {
				set[i] = on
			}
		}
		if on {
			p.fill(set)
		}
		p.runs(set, func(a, z int) {
			for _, n := range p.nodes {
				if splits(n.kind) || n.kind == kind || !crosses(a, z, n) {
					continue
				}
				for i := n.a; i < n.z; i++ {
					if !p.picked[i] {
						p.picked[i], grown = true, true
					}
				}
			}
		})
	}
	var edits []edit
	for _, n := range p.nodes {
		if n.kind == kind && p.joins(n, on) {
			edits = append(edits, edit{n.start, n.start + n.mark, ""}, edit{n.end - n.mark, n.end, ""})
		}
	}
	put := func(at int) {
		// Where the mark is already, it stays.
		if i := slices.IndexFunc(edits, func(e edit) bool {
			return e.s == "" && (e.start == at || e.end == at) && src[e.start:e.end] == mark
		}); i >= 0 {
			edits = slices.Delete(edits, i, i+1)
			return
		}
		edits = append(edits, edit{at, at, mark})
	}
	p.runs(set, func(a, z int) {
		// A link has what is emphasized in it and what is after it apart, and
		// so has what is struck through.
		cuts := []int{a, z}
		for _, n := range p.nodes {
			if splits(n.kind) && n.kind != kind && crosses(a, z, n) {
				cuts = append(cuts, max(a, n.a), min(z, n.z))
			}
		}
		slices.Sort(cuts)
		cuts = slices.Compact(cuts)
		for k := range cuts[1:] {
			part := make([]bool, len(set))
			copy(part[cuts[k]:cuts[k+1]], set[cuts[k]:cuts[k+1]])
			p.runs(part, func(a, z int) {
				start, end := p.around(a, z, kind)
				put(start)
				put(end)
			})
		}
	})
	slices.SortStableFunc(edits, func(a, b edit) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})
	for _, n := range p.nodes {
		if n.kind == kind && !p.joins(n, on) {
			for i := n.a; i < n.z; i++ {
				set[i] = true
			}
		}
	}
	return edits, set
}

// fill has the blanks between units of set in it too.
func (p *passage) fill(set []bool) {
	last := -1
	for i, u := range p.units {
		if u.blank {
			continue
		}
		if set[i] {
			if last >= 0 && set[last] && p.units[last].line == u.line {
				for k := last + 1; k < i; k++ {
					set[k] = true
				}
			}
		}
		last = i
	}
}

func crosses(a, z int, n node) bool {
	return a < n.z && n.a < z && (a < n.a && z < n.z || n.a < a && n.z < z)
}

// around returns where the marks of units a to z go: outside of what is all
// in them, but for what holds the same.
func (p *passage) around(a, z int, kind parser.InlineKind) (start, end int) {
	start, end = p.units[a].start, p.units[z-1].end
	for _, n := range p.nodes {
		if n.kind == kind || n.a == n.z || n.a < a || n.z > z || n.a == a && n.z == z {
			continue
		}
		if n.a == a {
			start = min(start, n.start)
		}
		if n.z == z {
			end = max(end, n.end)
		}
	}
	return start, end
}

// emphasisEdits returns the edits that emphasize the bytes from start to end
// of md's source, on a true want, or no longer; without want, whichever
// changes them. There are none for what cannot be, as code.
func emphasisEdits(md *parser.Document, start, end int, kind parser.InlineKind, want *bool) []edit {
	var ps []*passage
	on := false
	for i := blockAt(md, start); i < md.Len() && md.Block(i).Start < end; i++ {
		b := md.Block(i)
		if b.End <= start {
			continue
		}
		p := passageOf(md, i, max(start, b.Start), min(end, b.End))
		if p == nil {
			continue
		}
		if some, all := p.all(kind); some {
			ps = append(ps, p)
			on = on || !all
		}
	}
	if want != nil {
		on = *want
	}
	// Marks beside others may not read as meant, which Markdown has no way
	// to write: then all they touch changes, or nothing.
	for range 2 {
		var edits []edit
		sets := make([][]bool, len(ps))
		for i, p := range ps {
			var es []edit
			es, sets[i] = p.emphasize(md.Source(), kind, on)
			edits = append(edits, es...)
		}
		if len(edits) == 0 || reads(md, ps, sets, kind, edits) {
			return edits
		}
		for _, p := range ps {
			p.pickWhole()
		}
	}
	return nil
}

// pickWhole picks all of the emphasis with units picked, or beside some.
func (p *passage) pickWhole() {
	var touched []node
	for _, n := range p.nodes {
		if n.mark > 0 && p.joins(n, true) {
			touched = append(touched, n)
		}
	}
	for _, n := range touched {
		for i := n.a; i < n.z; i++ {
			p.picked[i] = true
		}
	}
}

// edited returns src with edits made.
func edited(src string, edits []edit) string {
	var b strings.Builder
	at := 0
	for _, e := range edits {
		b.WriteString(src[at:e.start])
		b.WriteString(e.s)
		at = e.end
	}
	b.WriteString(src[at:])
	return b.String()
}

// reads reports whether md with edits made reads as it did, but for the units
// of sets, which are what is of a kind.
func reads(md *parser.Document, ps []*passage, sets [][]bool, kind parser.InlineKind, edits []edit) bool {
	now := parser.New(md.Extensions())
	now.Set(edited(md.Source(), edits))
	if now.Len() != md.Len() {
		return false
	}
	grown := func(at int) int {
		out := at
		for _, e := range edits {
			if e.end <= at {
				out += len(e.s) - (e.end - e.start)
			}
		}
		return out
	}
	for i, p := range ps {
		q := &passage{from: grown(p.from-1) + 1, to: grown(p.to)}
		in := now.Inlines(p.block)
		q.read(now.Source(), in, 0, len(in))
		if len(q.units) != len(p.units) {
			return false
		}
		of := func(p *passage, i int, kind parser.InlineKind) bool {
			return slices.ContainsFunc(p.nodes, func(n node) bool { return n.kind == kind && n.a <= i && i < n.z })
		}
		for k, u := range p.units {
			v := q.units[k]
			if md.Source()[u.start:u.end] != now.Source()[v.start:v.end] {
				return false
			}
			if u.blank {
				continue
			}
			for _, e := range emphases {
				want := of(p, k, e.kind)
				if e.kind == kind {
					want = sets[i][k]
				}
				if of(q, k, e.kind) != want {
					return false
				}
			}
		}
	}
	return true
}

// restyle makes edits of marks, a step of undo, or part of the last one. The
// selection stays on the text it is on, within the marks put around it.
func (d *Document) restyle(edits []edit, join bool) {
	if len(edits) == 0 {
		return
	}
	src := d.written()
	from, to := edits[0].start, edits[len(edits)-1].end
	var b strings.Builder
	at := from
	for _, e := range edits {
		b.WriteString(src[at:e.start])
		b.WriteString(e.s)
		at = max(at, e.end)
	}
	moved := func(i int, after bool) int {
		out := i
		for _, e := range edits {
			switch {
			case e.end < i || e.end == i && (after || e.start < i):
				out += len(e.s) - (e.end - e.start)
			case e.start < i:
				out -= i - e.start
			}
		}
		return out
	}
	a, z := d.text.byteOf(min(d.anchor, d.caret)), d.text.byteOf(max(d.anchor, d.caret))
	a, z = moved(a, a != z), moved(z, false)
	back := d.caret < d.anchor
	d.join = join
	d.replace(d.text.runeAtByte(from), d.text.runeAtByte(to), b.String(), false)
	d.anchor, d.caret = d.text.runeAtByte(a), d.text.runeAtByte(z)
	if back {
		d.anchor, d.caret = d.caret, d.anchor
	}
	d.undo[len(d.undo)-1].selAfter = [2]int{d.anchor, d.caret}
}

// emphases are the kinds of emphasis, by their looks.
var emphases = []struct {
	look looks
	kind parser.InlineKind
}{{strong, parser.Strong}, {emphasis, parser.Emphasis}, {struck, parser.Strikethrough}}

// typed is how what is typed next is to read, while the caret and the text
// stay as they are.
type typed struct {
	look    looks
	version uint64
	caret   int
}

// asked returns how the user asked for what is typed next to read, and
// whether they did.
func (ed *editor) asked() (looks, bool) {
	d := ed.doc
	t := ed.typed
	return t.look, t.version != 0 && t.version == d.version && t.caret == d.caret && d.anchor == d.caret
}

// typing returns how what is typed at the caret reads by the text around it.
func (ed *editor) typing() looks {
	d := ed.doc
	p := d.text.paraAt(d.caret)
	s, at := d.text.line(p)
	return d.read(s, at).typing(d.caret - d.text.paraStart(p))
}

// typeAs has what is typed at the caret next read as l.
func (ed *editor) typeAs(l looks) { ed.typed = typed{l, ed.doc.version, ed.doc.caret} }

// toggle is what Bold and Italic do.
func (ed *editor) toggle(l looks, kind parser.InlineKind) {
	d := ed.doc
	md := d.parsed()
	a, z := ed.selection()
	at, end := d.text.byteOf(a), d.text.byteOf(z)
	if a != z {
		if edits := emphasisEdits(md, at, end, kind, nil); len(edits) > 0 {
			ed.edit(func() { d.restyle(edits, false) })
		}
		return
	}
	look, asked := ed.asked()
	if !asked {
		look = ed.typing()
	}
	s, line := d.text.line(d.text.paraAt(a))
	if look&code != 0 || isCode(md, line, line+len(s)) {
		return
	}
	if !asked {
		// Within it, all of it changes.
		if p := passageOf(md, blockAt(md, at), at, at); p != nil {
			for _, n := range p.nodes {
				if n.kind != kind || n.a == n.z || p.units[n.a].end > at || p.units[n.z-1].start < at {
					continue
				}
				off := false
				edits := emphasisEdits(md, n.start, n.end, kind, &off)
				ed.edit(func() { d.restyle(edits, false) })
				return
			}
		}
	}
	ed.typeAs(look ^ l)
	ed.refresh()
}

// write puts s, typed, in place of the runes from a to z, reading as the user
// asked.
func (ed *editor) write(a, z int, s string, typing bool) {
	d := ed.doc
	blank := strings.TrimSpace(s) == ""
	look, asked := looks(0), false
	if a == z && a == d.caret && s != "" && !strings.Contains(s, "\n") {
		look, asked = ed.asked()
		if blank && !asked {
			// Marks close only right after a text: the space goes after
			// them, and what comes next within them again.
			if out := d.runeAfterMarks(a); out != a {
				look, asked = ed.typing(), true
				a, z = out, out
			}
		}
	}
	if !asked {
		ed.replace(a, z, s, typing)
		return
	}
	ed.edit(func() {
		d.replace(a, z, s, typing)
		if blank {
			return
		}
		at, end := d.text.byteOf(a), d.text.byteOf(d.caret)
		for _, e := range emphases {
			on := look&e.look != 0
			edits := emphasisEdits(d.parsed(), at, end, e.kind, &on)
			d.restyle(edits, true)
			end = d.text.byteOf(d.caret)
			at = end - len(s)
		}
		d.coalesce = typing
	})
	if blank {
		ed.typeAs(look)
	}
}

// runeAfterMarks returns the place after the marks that close emphasis at
// rune i, or i.
func (d *Document) runeAfterMarks(i int) int {
	if d.plain {
		return i
	}
	md := d.parsed()
	at := d.text.byteOf(i)
	out := at
	for in := range md.InlinesIn(blockAt(md, at), at, at) {
		for k := len(in) - 1; k >= 0; k-- {
			if n := len(markOf(in[k].Kind)); n > 0 && in[k].End-n == out {
				out = in[k].End
			}
		}
	}
	if out == at {
		return i
	}
	return d.text.runeAtByte(out)
}

// runeBeforeMarks returns the place before the marks that open emphasis at
// rune i, or i.
func (d *Document) runeBeforeMarks(i int) int {
	if d.plain {
		return i
	}
	md := d.parsed()
	at := d.text.byteOf(i)
	out := at
	for in := range md.InlinesIn(blockAt(md, at), at, at) {
		for k := len(in) - 1; k >= 0; k-- {
			if n := len(markOf(in[k].Kind)); n > 0 && in[k].Start+n == out {
				out = in[k].Start
			}
		}
	}
	if out == at {
		return i
	}
	return d.text.runeAtByte(out)
}

// withMarks returns the runes from a to z, with the marks of the emphasis
// that is left without text once they are deleted, and whether there is any.
func (d *Document) withMarks(a, z int) (int, int, bool) {
	if d.plain {
		return a, z, false
	}
	md := d.parsed()
	at, end := d.text.byteOf(a), d.text.byteOf(z)
	from, to := at, end
	for i := blockAt(md, at); i < md.Len() && md.Block(i).Start < end; i++ {
		for in := range md.InlinesIn(i, at, end) {
			for k := len(in) - 1; k >= 0; k-- {
				x := &in[k]
				if n := len(markOf(x.Kind)); n > 0 && from <= x.Start+n && to >= x.End-n {
					from, to = min(from, x.Start), max(to, x.End)
				}
			}
		}
	}
	if from == at && to == end {
		return a, z, false
	}
	return d.text.runeAtByte(from), d.text.runeAtByte(to), true
}
