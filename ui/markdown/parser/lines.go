package parser

import (
	"iter"
	"slices"
	"sort"
	"strings"
)

// A paragraph may be as long as the document: prose written without empty
// lines is one. InlinesIn parses it in pieces of whole lines, each on its
// own, and an edit parses again only those it touches. What a piece leaves
// open, as an unmatched *, is noted with what would close it, and a piece
// that has that is parsed with those since the one that needs it, so that
// the pieces read as the paragraph does.

// minPieceLines is the number of lines from which a paragraph is parsed in
// pieces.
const minPieceLines = 16

// lineInlines are the pieces of a paragraph.
type lineInlines struct {
	base int // the offset the pieces' are from
	ps   []piece
	// ok says that they cover the paragraph; an edit leaves gaps.
	ok bool
	// whole says that the paragraph can't be parsed in pieces.
	whole bool
}

// piece is some lines of a paragraph, parsed on their own.
type piece struct {
	start, end int   // where the lines start, and the next does or the text ends
	at         int   // the start in the source that the offsets of in are for
	line, n    int32 // its first line, and how many
	needs, has syntax
	open       syntax // what this piece and those before it need
	last       bool   // it ends the paragraph
	in         []Inline
	labels     []string
}

// syntax is a set of what may go on over lines.
type syntax uint32

const (
	star        syntax = 1 << iota // a * that opens emphasis, and one that would close it
	underscore                     // the same of _
	tilde                          // and of ~
	bracketed                      // a [, and a ] without one
	oneTick                        // a run of one `
	twoTicks                       // of two
	threeTicks                     // of three
	moreTicks                      // of more
	dollars                        // $$
	parenMath                      // \( and \)
	bracketMath                    // \[ and \]
	angle                          // < and >
	paren                          // the ( of a link and any )
	linkLabel                      // the [ of a link's label and any ]
	autolink                       // a [, in which no address is a link
	element                        // HTML in which @ and # mean nothing
)

func syntaxOf(c byte) syntax {
	switch c {
	case '*':
		return star
	case '_':
		return underscore
	}
	return tilde
}

func ticks(n int) syntax { return oneTick << (min(n, 4) - 1) }

// InlinesIn returns the inlines of block i around the bytes from from to to
// of the source, in order, in runs, none empty, each as Inlines returns them:
// Next is an index in the run. Constructs are never cut, so that a run may
// start before from and end after to.
func (d *Document) InlinesIn(i, from, to int) iter.Seq[[]Inline] {
	return func(yield func([]Inline) bool) {
		l := d.linesOf(i)
		if l == nil {
			if in := d.Inlines(i); len(in) > 0 {
				yield(in)
			}
			return
		}
		k := sort.Search(len(l.ps), func(k int) bool { return l.base+l.ps[k].end >= from })
		for ; k < len(l.ps) && l.base+l.ps[k].start <= to; k++ {
			p := &l.ps[k]
			if by := l.base + p.start - p.at; by != 0 {
				for x := range p.in {
					p.in[x].Start += by
					p.in[x].End += by
				}
				p.at += by
			}
			if len(p.in) > 0 && !yield(p.in) {
				return
			}
		}
	}
}

// inPieces reports whether block i may be parsed in pieces.
func (d *Document) inPieces(i int) bool {
	b := &d.blocks[i]
	return b.Kind == Paragraph && b.Parent == 0 && b.segB-b.segA >= minPieceLines && !d.streaming && d.ext&ExtDollarMath == 0
}

// linesOf returns the pieces of block i, or nil when it is parsed whole.
func (d *Document) linesOf(i int) *lineInlines {
	if !d.inPieces(i) {
		return nil
	}
	b := &d.blocks[i]
	if b.lines == nil {
		b.lines = &lineInlines{}
	}
	l := b.lines
	if !l.ok && !l.whole {
		d.parsePieces(l, d.segsOf(b))
	}
	if l.whole {
		return nil
	}
	return l
}

// parsePieces fills the gaps between the pieces of l, whose lines are segs.
func (d *Document) parsePieces(l *lineInlines, segs []seg) {
	for _, s := range segs {
		if s.pad != 0 || s.cell {
			*l = lineInlines{whole: true}
			return
		}
	}
	old, base := l.ps, l.base
	l.base = int(segs[0].start)
	out := slices.Grow(d.pieces[:0], len(old)+1)
	for k, o := 0, 0; k < len(segs); {
		for o < len(old) && base+old[o].start < int(segs[k].start) {
			o++
		}
		var p piece
		if o < len(old) && old[o].fits(base, segs, k) {
			p = old[o]
			p.start, p.end, p.line = base+p.start-l.base, base+p.end-l.base, int32(k)
			o++
		} else {
			p = d.parsePiece(l, segs, k, k+1)
		}
		var open syntax
		for len(out) > 0 {
			open = out[len(out)-1].open
			has := p.closes(d.src, l.base, open)
			if has == 0 {
				break
			}
			i := len(out) - 1
			for out[i].needs&has == 0 {
				i--
			}
			// Twice the lines at least each time, for the work to stay
			// near linear.
			first, end := p.line, int(p.line+p.n)
			if p.n > 1 {
				first -= p.n
			}
			for i > 0 && out[i].line > first {
				i--
			}
			if q := &out[i]; q.n > 1 {
				end = min(max(end, int(q.line+2*q.n)), len(segs))
			}
			p = d.parsePiece(l, segs, int(out[i].line), end)
			clear(out[i:])
			out = out[:i]
			open = 0
		}
		p.open = open | p.needs
		out = append(out, p)
		k = int(p.line + p.n)
	}
	l.ps, l.ok = out, true
	clear(old)
	d.pieces = old[:0]
}

// fits reports whether p, whose offsets are from base, is the lines of segs
// from line k on.
func (p *piece) fits(base int, segs []seg, k int) bool {
	z := k + int(p.n)
	switch {
	case base+p.start != int(segs[k].start) || z > len(segs) || p.last != (z == len(segs)):
		return false
	case p.last:
		return base+p.end == int(segs[z-1].end)
	}
	return base+p.end == int(segs[z].start)
}

// closes returns what of open the lines of p have.
func (p *piece) closes(src string, base int, open syntax) syntax {
	if open == 0 {
		return 0
	}
	has := p.has
	s := src[base+p.start : base+p.end]
	for _, c := range [...]struct {
		syntax syntax
		s      string
	}{{dollars, "$$"}, {parenMath, `\)`}, {bracketMath, `\]`}, {angle, ">"}, {paren, ")"}, {linkLabel, "]"}, {autolink, "www."}, {autolink, "://"}} {
		if open&c.syntax != 0 && strings.Contains(s, c.s) {
			has |= c.syntax
		}
	}
	if open&(oneTick|twoTicks|threeTicks|moreTicks) != 0 {
		for i := strings.IndexByte(s, '`'); i >= 0 && i < len(s); {
			n := len(s[i:]) - len(strings.TrimLeft(s[i:], "`"))
			has |= ticks(n)
			j := strings.IndexByte(s[i+n:], '`')
			if j < 0 {
				break
			}
			i += n + j
		}
	}
	if open&element != 0 && strings.ContainsAny(s, "@#-") {
		has |= element
	}
	return has & open
}

// parsePiece parses the lines from from to to of segs, which are those of l.
func (d *Document) parsePiece(l *lineInlines, segs []seg, from, to int) piece {
	p := piece{start: int(segs[from].start), line: int32(from), n: int32(to - from), last: to == len(segs)}
	size := 0
	for _, s := range segs[from:to] {
		size += int(s.end-s.start) + 1
	}
	var sb strings.Builder
	sb.Grow(size)
	marks := d.marks[:0]
	for _, s := range segs[from:to] {
		marks = append(marks, sb.Len())
		sb.WriteString(d.src[s.start:s.end])
		sb.WriteByte('\n')
	}
	text := sb.String()
	if p.last {
		p.end = int(segs[to-1].end)
		text = strings.TrimRight(text, " \t\n")
	} else {
		p.end = int(segs[to].start)
		marks = append(marks, sb.Len())
		segs = segs[:to+1]
	}
	d.marks = marks
	n := len(text)
	text = strings.TrimLeft(text, " \t\n")
	ip := &d.inp
	ip.d, ip.ext, ip.labels, ip.hide = d, d.ext, nil, -1
	ip.run(text)
	p.needs, p.has = ip.needs, ip.has
	for _, o := range ip.leftover {
		p.needs |= syntaxOf(o.c)
	}
	if ip.lastB >= 0 {
		p.needs |= bracketed | autolink
	}
	for k := range ip.nodes {
		if nd := &ip.nodes[k]; nd.kind == HTML && skipElement(nd.text) > 0 {
			p.needs |= element
		}
	}
	if ip.nodes[0].first >= 0 {
		m := sourceMap{d: d, marks: marks, segs: segs[from:]}
		p.in = ip.flattenOwn(d, &m, n-len(text), len(text))
	}
	p.labels, ip.labels = ip.labels, nil
	p.at = p.start
	p.start -= l.base
	p.end -= l.base
	return p
}

// keepPieces has the paragraphs among the blocks from at to end take over
// the pieces of those before an edit, which replaced the bytes from from to
// to and moved those after it by delta.
func (d *Document) keepPieces(from, to, delta, at, end int) {
	if len(d.oldLines) == 0 {
		return
	}
	for _, l := range d.oldLines {
		l.ok = false
		l.ps = slices.DeleteFunc(l.ps, func(p piece) bool {
			return l.base+p.end >= from && l.base+p.start <= to
		})
		for k := range l.ps {
			p := &l.ps[k]
			p.start += l.base
			p.end += l.base
			if p.start > to {
				p.start += delta
				p.end += delta
			}
		}
		l.base = 0
	}
	old := d.oldLines
	for i := at; i < end && len(old) > 0; i = d.blocks[i].Next {
		if !d.inPieces(i) {
			continue
		}
		b := &d.blocks[i]
		segs := d.segsOf(b)
		a, z := int(segs[0].start), int(segs[len(segs)-1].end)
		for len(old) > 0 && (len(old[0].ps) == 0 || old[0].ps[len(old[0].ps)-1].start < a) {
			old = old[1:]
		}
		for _, l := range old {
			lo := sort.Search(len(l.ps), func(k int) bool { return l.ps[k].start >= a })
			hi := sort.Search(len(l.ps), func(k int) bool { return l.ps[k].start > z })
			switch {
			case lo == hi:
			case b.lines == nil && lo == 0 && hi == len(l.ps):
				b.lines = l
			case b.lines == nil:
				b.lines = &lineInlines{ps: slices.Clone(l.ps[lo:hi])}
			default:
				b.lines.ps = append(b.lines.ps, l.ps[lo:hi]...)
			}
			if hi < len(l.ps) {
				break
			}
		}
	}
	clear(d.oldLines)
	d.oldLines = d.oldLines[:0]
}

// dropPieces drops the pieces that looked up one of labels.
func (l *lineInlines) dropPieces(labels []string) {
	l.ps = slices.DeleteFunc(l.ps, func(p piece) bool {
		return slices.ContainsFunc(p.labels, func(s string) bool { return containsString(labels, s) })
	})
	l.ok = false
}
