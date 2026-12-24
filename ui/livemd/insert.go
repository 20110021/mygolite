package livemd

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Images are images the user pasted or dropped, for the app to keep
// somewhere and put into the text with Document.InsertImages.
type Images struct {
	// Files are those of the files that look like images, whether or not
	// they can be shown, or PNG is an image without a file.
	Files []string
	PNG   []byte
	// Place is where they go.
	Place Place
}

// Place is where images go in a document, which stays there as the text
// around it changes: on lines of their own after a line, or in it if it
// is empty, or before a line.
type Place struct {
	version uint64
	at      int
	before  bool
}

// CaretPlace returns the place of images inserted at the caret: its line,
// if that is empty, or after it.
func (d *Document) CaretPlace() Place { return Place{version: d.version, at: d.caret} }

// now returns where p is in the document as it is.
func (d *Document) now(p Place) Place {
	if p.version == d.version {
		return p
	}
	if _, ok := d.since(p.version); !ok {
		return d.CaretPlace()
	}
	for _, c := range d.log {
		switch {
		case c.version <= p.version:
		case p.at >= c.oldEnd:
			p.at += c.newEnd - c.oldEnd
		case p.at > c.start:
			p.at = min(p.at, c.newEnd)
		}
	}
	p.version = d.version
	return p
}

// InsertImages puts images of the addresses given, each on a line of its
// own, at a place, as a step of undo, and the caret on the line after them.
// Plain text takes none.
func (d *Document) InsertImages(at Place, addresses ...string) {
	if len(addresses) == 0 || d.plain {
		return
	}
	lines := make([]string, len(addresses))
	for i, a := range addresses {
		lines[i] = "![](" + imageAddress(a) + ")"
	}
	s := strings.Join(lines, "\n")
	at = d.now(at)
	p := d.text.paraAt(max(0, min(at.at, d.text.Len())))
	start := d.text.paraStart(p)
	end := start + d.text.paraLen(p)
	line, _ := d.text.line(p)
	indent := line[:len(line)-len(strings.TrimLeft(line, "　"))]
	first, before := p, "" // the line the images start on
	switch {
	case at.before:
		end = start
		s += "\n"
	case strings.TrimSpace(line) != "":
		start, before = end, "\n"
		first++
	}
	if end == d.text.Len() && !at.before {
		s += "\n" + indent // to go on from
	}
	if !d.showsImage(start, end, before+s, first) && d.showsImage(start, end, before+"\n"+s, first+1) {
		// The line before would take it, as a list's or a table's.
		before += "\n"
		first++
	}
	d.lock()
	defer d.unlock()
	d.replace(start, end, before+s, false)
	next := min(first+len(lines), d.text.ParagraphCount()-1)
	line, _ = d.text.line(next)
	caret := d.text.paraStart(next) + utf8.RuneCountInString(line[:len(line)-len(strings.TrimLeft(line, "　"))])
	d.setSelection(caret, caret)
	d.undo[len(d.undo)-1].selAfter = [2]int{caret, caret}
}

// showsImage reports whether line p is an image once s is in place of the
// runes from start to end.
func (d *Document) showsImage(start, end int, s string, p int) bool {
	t := d.text.replace(start, end, s)
	md := parser.New(d.extensions())
	md.Set(t.String())
	line, at := t.line(p)
	return readLine(md, line, at).image
}

// imageAddress writes the path or address s as Markdown's.
func imageAddress(s string) string {
	var b strings.Builder
	angle := false
	for i, r := range s {
		switch r {
		case '%':
			if i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
				b.WriteString("%25") // not an escape
				continue
			}
		case '#', '?', '\n', '\r', '\t':
			// These end a path elsewhere, or the line.
			b.WriteString(map[rune]string{'#': "%23", '?': "%3F", '\n': "%0A", '\r': "%0D", '\t': "%09"}[r])
			continue
		case '\\', '<', '>', '&':
			b.WriteByte('\\')
		case ' ', '(', ')':
			angle = true
		}
		b.WriteRune(r)
	}
	if angle || s == "" {
		return "<" + b.String() + ">"
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// imageFiles returns those of files that are images by their names.
func imageFiles(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !isImageFile(f) })
}

func isImageFile(file string) bool {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".png", ".jpg", ".jpeg", ".jpe", ".jfif", ".gif", ".webp", ".heic", ".heif", ".avif", ".tif", ".tiff", ".bmp", ".svg", ".ico", ".jxl":
		return true
	}
	return false
}

// pasteImages gives the app the images on the clipboard, and reports
// whether there are any: files, or an image without text.
func (ed *editor) pasteImages() bool {
	if ed.opts.OnImages == nil || ed.doc.plain {
		return false
	}
	cb := ed.c.Clipboard()
	formats := cb.Formats()
	in := Images{Place: ed.doc.CaretPlace()}
	switch {
	case slices.Contains(formats, transfer.FileList):
		// With their names as text.
		files, err := cb.Data(transfer.FileList).Files()
		if err != nil {
			return false
		}
		in.Files = imageFiles(files)
	case slices.Contains(formats, transfer.PNG) && !slices.Contains(formats, transfer.Text):
		in.PNG, _ = cb.Data(transfer.PNG).Read(transfer.PNG)
	}
	if len(in.Files) == 0 && len(in.PNG) == 0 {
		return false
	}
	ed.opts.OnImages(in)
	return true
}

// takeImages has the editor take images dragged from other apps, a line
// showing between which lines they would go, but for plain text and where
// nothing may change. Other files go to the elements around the editor.
func (ed *editor) takeImages(el ui.Element) {
	el.TakesFiles(isImageFile)
	el.OnFileDragMove(func(at ui.Point) { ed.setGap(ed.gapAt(at)) })
	el.OnFileDragOver(func(over bool) {
		if !over {
			ed.dropped = ed.gap // where a drop, which comes next, goes
			ed.setGap(-1)
		}
	})
	drop := func(files []string) {
		if ed.dropped < 0 {
			return
		}
		ed.commitCompose()
		p := Place{version: ed.doc.version, at: ed.text.Len()}
		if ed.dropped < ed.text.ParagraphCount() {
			p.at, p.before = ed.text.paraStart(ed.dropped), true
		}
		el.Focus()
		ed.opts.OnImages(Images{Files: files, Place: p})
	}
	take := func(none bool) {
		if none {
			el.OnFileDrop(nil)
		} else {
			el.OnFileDrop(drop)
		}
	}
	none := func() bool { return ed.doc.Plain() || ed.opts.ReadOnlyFunc() }
	take(ui.Untrack(none))
	ui.Watch(none, func(on, _ bool) { take(on) })
}

// gapAt returns the line that what is dropped at p goes before, or how many
// there are for the end.
func (ed *editor) gapAt(p ui.Point) int {
	gap, far := -1, float32(0)
	for id, lv := range ed.rows {
		i, ok := ed.index(id)
		if !ok || !lv.el.Valid() {
			continue
		}
		b := lv.el.LayoutBounds()
		for k, y := range [...]float32{b.Y, b.Y + b.H} {
			if d := abs32(p.Y - y); gap < 0 || d < far || d == far && i+k > gap {
				gap, far = i+k, d
			}
		}
	}
	return gap
}

func (ed *editor) setGap(gap int) {
	if gap == ed.gap {
		return
	}
	was := ed.gap
	ed.gap = gap
	n := len(ed.ids)
	for _, g := range [...]int{was, gap} {
		if g < 0 || n == 0 {
			continue
		}
		if lv := ed.rows[ed.ids[min(g, n-1)]]; lv != nil && lv.el.Valid() {
			lv.el.Repaint()
		}
	}
}

// drawGap paints the line where images dragged go, in line i's row r.
func (ed *editor) drawGap(p *ui.Painter, i int, lv *lineView, r ui.Rect) {
	const h = 2
	y := r.Y + lv.key.space
	if ed.gap != i {
		if ed.gap != i+1 || i+1 != len(ed.ids) {
			return
		}
		y = r.Y + r.H - h
	}
	p.Fill(ui.Rect{X: r.X + lv.left, Y: y, W: ed.column(r.W), H: h}, ed.look.Caret, h/2)
}
