package parser

import (
	"sort"
	"strings"
	"unsafe"
)

// ownFrom is the size of a source from which what blocks keep of it is
// copied: a slice of it would hold all of it in memory, and as edits make
// a source each, a block edited long ago one of its own.
const ownFrom = 32 << 10

// own returns s, a slice of the source, for a block to keep.
func (d *Document) own(s string) string {
	if d.recycle || len(d.src) >= ownFrom {
		return strings.Clone(s)
	}
	return s
}

// Recycle has changes write the source over the memory of those before, so
// that an edit of a large document allocates none for it. The strings
// Source and Line returned are valid only until the document changes; those
// of blocks and inlines stay. Call it before the document has text.
func (d *Document) Recycle() { d.recycle = true }

// splice returns the source with [from, to) replaced by text.
func (d *Document) splice(from, to int, text string) string {
	old := d.src
	if !d.recycle {
		return old[:from] + text + old[to:]
	}
	// buf holds the old source, or nothing when that is the string Set was
	// given.
	n := len(old) - (to - from) + len(text)
	b := d.buf
	if cap(b) < max(n, len(old)) || cap(b) > 4*n+1<<16 {
		b = make([]byte, 0, n+n/16+512)
		b = append(append(append(b, old[:from]...), text...), old[to:]...)
	} else {
		text = strings.Clone(text) // which may be a slice of the source
		b = b[:max(n, len(old))]
		copy(b[from+len(text):], b[to:len(old)])
		copy(b[from:], text)
		b = b[:n]
	}
	if poison {
		b = append(make([]byte, 0, cap(b)), b...)
		for i := range d.buf {
			d.buf[i] = '!'
		}
	}
	d.buf = b
	return unsafe.String(unsafe.SliceData(b), n)
}

// poison has a document that recycles move its source at each change and
// overwrite the one before, for tests to find what still reads it.
var poison bool

// topOf returns the top-level block holding block i.
func (d *Document) topOf(i int) int {
	for d.blocks[i].Parent > 0 {
		i = d.blocks[i].Parent
	}
	return i
}

// topAt returns the last top-level block whose first line starts at off or
// before, or 0.
func (d *Document) topAt(off int) int {
	n := len(d.blocks)
	i := d.topOf(sort.Search(n-1, func(i int) bool { return d.blocks[i+1].Start > off }))
	// A block starts on its first line or, after definitions, below it.
	for j := max(i, 1); j < n && int(d.blocks[j].parse.firstLine) <= off; j = d.blocks[j].Next {
		i = j
	}
	return i
}
