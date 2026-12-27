package livemd

import (
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// source is a version of the text, counted in runes. A paragraph of it is
// a line: what is between two newlines.
type source struct{ text *rope.Node }

func newSource(s string) source { return source{rope.Build(s)} }

func (t source) Len() int            { return rope.Sum(t.text).Runes }
func (t source) String() string      { return rope.TextOf(t.text).String() }
func (t source) ParagraphCount() int { return rope.Sum(t.text).Lines + 1 }

// byteOf returns the byte rune i starts at.
func (t source) byteOf(i int) int { return rope.ByteOfRune(t.text, i) }

// Slice returns the runes from start to end.
func (t source) Slice(start, end int) source {
	return newSource(t.sliceString(start, end))
}

// sliceString reads a rune range without building another tree.
func (t source) sliceString(start, end int) string {
	return rope.TextOf(t.text).Slice(t.byteOf(start), t.byteOf(end))
}

// replace returns the text with the runes from start to end replaced by s.
func (t source) replace(start, end int, s string) source {
	return source{rope.Replace(t.text, start, end, s)}
}

// paraAt returns the paragraph holding rune i, whose newline is its.
func (t source) paraAt(i int) int {
	return rope.TextOf(t.text).LineOf(t.byteOf(i))
}

// paraStart returns the rune paragraph p starts at.
func (t source) paraStart(p int) int { return rope.LineStartRunes(t.text, p) }

// paraLen returns how many runes paragraph p has, without its newline.
func (t source) paraLen(p int) int {
	if p+1 >= t.ParagraphCount() {
		return t.Len() - t.paraStart(p)
	}
	return t.paraStart(p+1) - 1 - t.paraStart(p)
}

// ParagraphRange returns where the paragraph holding rune i starts and
// ends, before its newline.
func (t source) ParagraphRange(i int) (start, end int) {
	p := t.paraAt(i)
	start = t.paraStart(p)
	return start, start + t.paraLen(p)
}

// line returns the text of paragraph p, and the byte it starts at.
func (t source) line(p int) (string, int) {
	r := rope.TextOf(t.text)
	a, z := r.LineRange(p)
	return r.Slice(a, z), a
}

// format is what of a file is not its text: it is set aside as the file is
// read and put back as it is written.
type format struct {
	bom  bool // a byte order mark starts it
	crlf bool // every line ends with \r\n
}

const bom = "\ufeff"

// readFormat returns the text of a file, its lines ending with \n when all
// of them end with \r\n, and what write needs to give the file back.
func readFormat(s string) (string, format) {
	var f format
	if rest, ok := strings.CutPrefix(s, bom); ok {
		s, f.bom = rest, true
	}
	if n := strings.Count(s, "\r\n"); n > 0 && n == strings.Count(s, "\n") && n == strings.Count(s, "\r") {
		s, f.crlf = strings.ReplaceAll(s, "\r\n", "\n"), true
	}
	return s, f
}

func (f format) write(s string) string {
	if f.crlf {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	if f.bom {
		s = bom + s
	}
	return s
}

var newlineReplacer = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2029", "\n")

// normalizeNewlines returns s, typed or pasted, with \n between its lines.
func normalizeNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\u2029") {
		return s
	}
	return newlineReplacer.Replace(s)
}

// runeOffset returns the byte offset of rune i of s.
func runeOffset(s string, i int) int {
	for at := range s {
		if i <= 0 {
			return at
		}
		i--
	}
	return len(s)
}
