package livemd

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// Count is how long a text is, as Chinese texts are measured: by its
// characters. A Chinese character or a mark of Chinese punctuation is one,
// and so is a run of letters and digits, as an English word or a number.
// Spaces, ASCII punctuation on its own, and what is Markdown's or HTML's
// rather than the text's, as marks and the addresses of links, are none.
type Count struct {
	Characters int
	// Punctuation is how many of them are punctuation and other symbols.
	Punctuation int
	// Paragraphs is how many lines have any.
	Paragraphs int
}

// countKey is what a Count is of.
type countKey struct {
	version    uint64
	start, end int
}

// Count returns how long the text between the runes start and end is.
func (d *Document) Count(start, end int) Count {
	d.track()
	n := d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	k := countKey{d.version, start, end}
	if d.countedOf != k {
		a, z := d.text.byteOf(start), d.text.byteOf(end)
		if d.plain {
			d.counted = countPlain(d.text, a, z)
		} else {
			d.counted = countRange(d.parsed(), a, z)
		}
		d.countedOf = k
	}
	return d.counted
}

// countRange counts what md shows of its source from byte start to end.
func countRange(md *parser.Document, start, end int) Count {
	c := counter{src: md.Source(), start: start, end: end}
	for i := range md.Len() {
		b := md.Block(i)
		if b.Start >= end {
			break
		}
		if b.Kind == parser.TableCell {
			c.word = false // in the line of the cell before
		} else {
			c.endLine()
		}
		if b.End <= start {
			continue
		}
		switch b.Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
			c.at = -1
			for in := range md.InlinesIn(i, start, end) {
				c.inlines(in)
			}
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock:
			tags := tagBlanker{}
			for k := range md.LineCount(i) {
				s, at := md.Line(i, k)
				// The spaces that indent it may be of a tab of the source.
				s = strings.TrimLeft(s, " ")
				at += len(c.src[at:]) - len(strings.TrimLeft(c.src[at:], " "))
				if b.Kind == parser.HTMLBlock {
					s = tags.blank(s)
				}
				c.leaf(s, at, at+len(s))
				c.endLine()
			}
		}
	}
	c.endLine()
	return c.Count
}

// counter counts a text, line by line.
type counter struct {
	Count
	src        string
	start, end int // the bytes of src that count
	// word says that letters and digits which go on are of a run counted
	// already, and line is how many characters were before the line.
	word bool
	line int
	at   int // where the text before ends in the block, or -1
}

func (c *counter) endLine() {
	if c.Characters > c.line {
		c.Paragraphs++
	}
	c.line, c.word = c.Characters, false
}

func (c *counter) inlines(in []parser.Inline) {
	for i := 0; i < len(in); i++ {
		x := &in[i]
		if c.at < 0 {
			c.at = x.Start
		}
		switch x.Kind {
		case parser.Image:
			i = x.Next - 1 // its description does not show
		case parser.Text, parser.Code, parser.Math, parser.Mention, parser.Reference:
			// Lines end within links and tags too.
			if strings.Contains(c.src[min(c.at, x.Start):x.Start], "\n") {
				c.endLine()
			}
			c.at = x.End
			if x.Kind == parser.Text || !strings.Contains(c.src[x.Start:x.End], "\n") {
				c.leaf(x.Text, x.Start, x.End)
				continue
			}
			for start := x.Start; ; c.endLine() {
				line, _, more := strings.Cut(c.src[start:x.End], "\n")
				c.leaf(line, start, start+len(line))
				if start += len(line) + 1; !more {
					break
				}
			}
		}
	}
}

// leaf counts s, which the source has from byte start to end, written as it
// is there or, as an entity, otherwise.
func (c *counter) leaf(s string, start, end int) {
	if start < c.start || end > c.end {
		a, z := max(start, c.start), min(end, c.end)
		if a >= z {
			return
		}
		if len(s) == end-start {
			s = s[a-start : z-start]
		} else {
			s = html.UnescapeString(c.src[a:z])
		}
	}
	c.count(s)
}

func (c *counter) count(s string) {
	for i, r := range s {
		switch {
		case r < utf8.RuneSelf:
			if r <= ' ' {
				c.word = false
			} else if 'a' <= r|0x20 && r|0x20 <= 'z' || '0' <= r && r <= '9' {
				c.letter()
			}
		case 0x4E00 <= r && r <= 0x9FFF: // the most of them
			c.Characters++
			c.word = false
		case r <= 0x2026 && r >= 0x2018 && r != '’', 0x3001 <= r && r <= 0x3002, r == 0xFF0C: // and of the marks
			c.mark()
		case isIdeograph(r):
			c.Characters++
			c.word = false
		case unicode.IsSpace(r):
			c.word = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			c.letter()
		case unicode.In(r, unicode.M, unicode.C):
			// It is of the character before it.
		case r == '’' && c.word && startsWord(s[i+len("’"):]):
			// An apostrophe.
		default:
			c.mark()
		}
	}
}

func (c *counter) mark() {
	c.Characters++
	c.Punctuation++
	c.word = false
}

func (c *counter) letter() {
	if !c.word {
		c.Characters++
		c.word = true
	}
}

func startsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) && !isIdeograph(r)
}

// isIdeograph reports whether r counts on its own though it is a letter or a
// number: Chinese characters, kana, and numbers as ③.
func isIdeograph(r rune) bool {
	return 0x4E00 <= r && r <= 0x9FFF || r == 'ー' ||
		unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo, unicode.No, unicode.Nl)
}

// tagBlanker makes the tags and the comments of HTML, line by line, spaces.
type tagBlanker struct{ until string } // what ends the one it is in

func (t *tagBlanker) blank(s string) string {
	if t.until == "" && strings.IndexByte(s, '<') < 0 {
		return s
	}
	out := []byte(s)
	for at := 0; at < len(s); {
		if t.until == "" {
			i := strings.IndexByte(s[at:], '<')
			if i < 0 {
				break
			}
			at += i
			if t.until = ">"; strings.HasPrefix(s[at:], "<!--") {
				t.until = "-->"
			}
		}
		end := len(s)
		if i := strings.Index(s[at:], t.until); i >= 0 {
			end = at + i + len(t.until)
			t.until = ""
		}
		for ; at < end; at++ {
			out[at] = ' '
		}
	}
	return string(out)
}
