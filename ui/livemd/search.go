package livemd

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/reactive"
)

// Search finds a text in a document, whatever its case, and replaces it. An
// editor given it (Options.Search) marks what it found while it shows. The
// match it is at is selected in the document.
//
// It finds the source as it is: a word with marks inside it is not found.
type Search struct {
	doc   *Document
	query string
	shown bool

	// starts are the runes the matches of found start at, in version of the
	// document, and size how many runes each has.
	starts  []int
	size    int
	found   string
	version uint64

	// gen counts what changed but the document.
	gen *reactive.Signal[uint64]
}

// NewSearch returns a search of doc, which finds nothing until SetQuery.
func NewSearch(doc *Document) *Search {
	return &Search{doc: doc, gen: reactive.NewSignal(uint64(0)).OwnedWrite()}
}

func (s *Search) changed() { s.gen.Set(s.gen.Peek() + 1) }

func (s *Search) track() {
	s.doc.track()
	s.gen.Get()
}

// Shown reports whether editors mark the matches.
func (s *Search) Shown() bool { s.track(); return s.shown }

// SetShown sets whether editors mark the matches.
func (s *Search) SetShown(on bool) {
	if s.shown != on {
		s.shown = on
		s.changed()
	}
}

// Query returns the text searched for.
func (s *Search) Query() string { s.track(); return s.query }

// SetQuery searches for a text, and goes to the first match from the
// selection on, or from the start of the document.
func (s *Search) SetQuery(q string) {
	if q == s.query {
		return
	}
	s.query = q
	s.changed()
	if i := s.nearest(); i >= 0 {
		s.goTo(i)
	} else if a, z := s.doc.anchor, s.doc.caret; a != z {
		s.doc.SetSelection(min(a, z), min(a, z)) // no match
	}
}

// UseSelection searches for the text selected, if it is of one line, and
// reports whether it does.
func (s *Search) UseSelection() bool {
	d := s.doc
	a, z := min(d.anchor, d.caret), max(d.anchor, d.caret)
	if a == z || z-a > 200 {
		return false
	}
	q := d.text.sliceString(a, z)
	if strings.Contains(q, "\n") {
		return false
	}
	if q != s.query {
		s.query = q
		s.changed()
	}
	return true
}

// Count returns how many matches there are.
func (s *Search) Count() int {
	s.track()
	return len(s.matches())
}

// Position returns which match the search is at, from 1, or that after the
// selection when it is at none, and 0 without any.
func (s *Search) Position() int {
	s.track()
	return s.nearest() + 1
}

// Step goes on by d matches, round the ends of the document.
func (s *Search) Step(d int) {
	n := len(s.matches())
	if n == 0 {
		return
	}
	i := s.at()
	if i < 0 {
		if i = s.nearest(); d > 0 {
			d-- // it is the next one
		}
	}
	s.goTo(((i+d)%n + n) % n)
}

// Replace replaces the match the search is at with a text, a step of undo,
// and goes to the next. At none, it only goes there. It reports whether it
// replaced one.
func (s *Search) Replace(with string) bool {
	i := s.at()
	if i >= 0 {
		start := s.starts[i]
		s.doc.Replace(start, start+s.size, with)
	}
	if n := s.nearest(); n >= 0 {
		s.goTo(n)
	}
	return i >= 0
}

// ReplaceAll replaces every match with a text, all one step of undo, and
// returns how many there were. The caret stays by the text it was at.
func (s *Search) ReplaceAll(with string) int {
	at := s.matches()
	if len(at) == 0 {
		return 0
	}
	d := s.doc
	with = normalizeNewlines(with)
	start, end := at[0], at[len(at)-1]+s.size
	rest := d.text.sliceString(start, end)
	var b strings.Builder
	last := start
	for _, i := range at {
		n := runeOffset(rest, i-last)
		b.WriteString(rest[:n])
		b.WriteString(with)
		rest = rest[n:]
		rest = rest[runeOffset(rest, s.size):]
		last = i + s.size
	}
	// A place after n matches moved by what they grew; one in a match goes
	// to its start.
	grew := utf8.RuneCountInString(with) - s.size
	move := func(p int) int {
		n := sort.Search(len(at), func(k int) bool { return at[k]+s.size > p })
		if n < len(at) && p > at[n] {
			p = at[n]
		}
		return p + n*grew
	}
	caret := move(min(d.anchor, d.caret))
	d.lock()
	defer d.unlock()
	d.replace(start, end, b.String(), false)
	if len(d.undo) > 0 {
		d.anchor, d.caret = caret, caret
		d.undo[len(d.undo)-1].selAfter = [2]int{caret, caret}
	}
	return len(at)
}

// goTo selects match i.
func (s *Search) goTo(i int) {
	start := s.starts[i]
	s.doc.SetSelection(start, start+s.size)
}

// matches returns where the matches start in the document as it is.
func (s *Search) matches() []int {
	if s.found == s.query {
		if s.version == s.doc.version {
			return s.starts
		}
		if s.size > 0 && utf8.ValidString(s.query) {
			if c, ok := s.doc.since(s.version); ok && s.updateMatches(c) {
				s.version = s.doc.version
				return s.starts
			}
		}
	}
	s.version, s.found = s.doc.version, s.query
	s.starts = nil
	s.size = utf8.RuneCountInString(s.query)
	if s.size > 0 {
		s.starts = s.find(s.doc.text.String(), 0)
	}
	return s.starts
}

// updateMatches keeps whole matches before and after the edit. Matches are
// greedy and non-overlapping: an edit in "aaaaa" can change every "aa"
// that follows. Fall back to a full search if the two runs overlap.
func (s *Search) updateMatches(c change) bool {
	from := max(0, c.start-s.size+1)
	i := sort.SearchInts(s.starts, from)
	if i > 0 {
		from = max(from, s.starts[i-1]+s.size)
	}
	j := sort.SearchInts(s.starts, c.oldEnd)
	delta := c.newEnd - c.oldEnd
	// A match crossing the old end may have hidden another starting
	// just beyond the edit. Reconsider starts up to its end too.
	until := c.newEnd
	if j > i {
		until = max(until, s.starts[j-1]+s.size+delta)
	}
	fresh := s.find(s.doc.text.sliceString(from, until+s.size-1), from)
	if len(fresh) > 0 && j < len(s.starts) && fresh[len(fresh)-1]+s.size > s.starts[j]+delta {
		return false
	}
	s.starts = slices.Replace(s.starts, i, j, fresh...)
	// Do not retain a dense index after most matches have gone.
	if len(s.starts) == 0 {
		s.starts = nil
	} else if cap(s.starts) > 1024 && len(s.starts) < cap(s.starts)/4 {
		s.starts = slices.Clone(s.starts)
	}
	if delta != 0 {
		for k := i + len(fresh); k < len(s.starts); k++ {
			s.starts[k] += delta
		}
	}
	return true
}

// find returns match positions in src, which starts at rune at.
func (s *Search) find(src string, at int) []int {
	var starts []int
	q := s.query
	if strings.ContainsFunc(q, func(r rune) bool { return unicode.ToLower(r) != r || unicode.ToUpper(r) != r }) {
		// Rune by rune, so that each stays where it is.
		q, src = strings.Map(unicode.ToLower, q), strings.Map(unicode.ToLower, src)
	}
	for {
		i := strings.Index(src, q)
		if i < 0 {
			return starts
		}
		at += utf8.RuneCountInString(src[:i])
		starts = append(starts, at)
		at += s.size
		src = src[i+len(q):]
	}
}

// at returns the match selected, or -1.
func (s *Search) at() int {
	a, z := min(s.doc.anchor, s.doc.caret), max(s.doc.anchor, s.doc.caret)
	m := s.matches()
	if i := sort.SearchInts(m, a); i < len(m) && m[i] == a && z-a == s.size {
		return i
	}
	return -1
}

// nearest returns the first match from the selection on, or of the document,
// or -1.
func (s *Search) nearest() int {
	m := s.matches()
	if len(m) == 0 {
		return -1
	}
	return sort.SearchInts(m, min(s.doc.anchor, s.doc.caret)) % len(m)
}

// match is a match in a line, in the runes it shows.
type match struct {
	start, end int
	current    bool
}

// searching returns the editor's search while it shows, or nil.
func (ed *editor) searching() *Search {
	if s := ed.opts.Search; s != nil && s.shown && s.doc == ed.doc && s.doc.version == ed.version {
		return s
	}
	return nil
}

// found returns the matches in line i.
func (ed *editor) found(i int, lv *lineView) []match {
	s := ed.searching()
	if s == nil {
		return nil
	}
	ps := ed.text.paraStart(i)
	pe := ps + lv.info.runes
	all, cur := s.matches(), s.at()
	var ms []match
	for k := sort.SearchInts(all, ps); k < len(all) && all[k] < pe; k++ {
		if a, z := lv.display(all[k]-ps), lv.display(all[k]+s.size-ps); a < z {
			ms = append(ms, match{a, z, k == cur})
		}
	}
	return ms
}

// matchHidden returns where the search is in the source when what it is at
// does not show, as a link's address, and whether it does not.
func (ed *editor) matchHidden() (int, bool) {
	s := ed.searching()
	if s == nil || s.at() < 0 || ed.source {
		return 0, false
	}
	a := min(ed.doc.anchor, ed.doc.caret)
	p := ed.text.paraAt(a)
	line, start := ed.text.line(p)
	in := a - ed.text.paraStart(p)
	from := 0
	info := ed.doc.read(line, start)
	if info.image && ed.opts.ImageDirFunc != nil || info.code.fence() || info.table != noTable {
		return ed.text.byteOf(a), true
	}
	for _, g := range info.segments {
		if g.hides(revealed{-1, -1, -1}) && from < in+s.size && g.end > in {
			if g.role == entering {
				return ed.text.byteOf(a-in+from) + 1, true // within the link
			}
			return ed.text.byteOf(a), true
		}
		from = g.end
	}
	return 0, false
}
