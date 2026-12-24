package livemd

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

// A document that is plain text has no Markdown: its lines read as they are
// written, and the keys write what they do in any text. It is never parsed.

// Plain reports whether the document is plain text rather than Markdown.
func (d *Document) Plain() bool {
	d.track()
	return d.plain
}

// SetPlain sets whether the document is plain text, as a .txt file's, rather
// than Markdown. The text stays as it is, and so does its history of undo.
func (d *Document) SetPlain(on bool) {
	if d.plain == on {
		return
	}
	d.lock()
	defer d.unlock()
	d.plain, d.md = on, nil
	d.changed(0, 0, 0) // it reads otherwise
}

// read returns how a line of the document reads: s, which starts at byte at.
func (d *Document) read(s string, at int) *lineInfo {
	if d.plain {
		return plainLine(s, at)
	}
	return readLine(d.parsed(), s, at)
}

// plainLine returns how a line of plain text reads.
func plainLine(s string, at int) *lineInfo {
	r := lineReader{end: at + len(s), lineInfo: &lineInfo{text: s, start: at, body: true, indent: indentOf(s)}}
	r.put(r.end, 0, content, 0)
	r.runes = r.lastEnd()
	return r.lineInfo
}

// indentOf returns how many runes indent a line of text.
func indentOf(s string) int {
	return utf8.RuneCountInString(s) - utf8.RuneCountInString(strings.TrimLeft(s, " \t\u3000"))
}

// written returns the source as one string, for edits to take from.
func (d *Document) written() string {
	if d.plain {
		return d.text.String()
	}
	return d.parsed().Source()
}

// countPlain counts the bytes from start to end of a plain text.
func countPlain(t source, start, end int) Count {
	r := rope.TextOf(t.text)
	var c counter
	r.EachLine(r.LineOf(start), r.LineOf(end)+1, func(_, at int, s string) bool {
		c.count(s[max(start-at, 0):min(end-at, len(s))])
		c.endLine()
		return true
	})
	return c.Count
}
