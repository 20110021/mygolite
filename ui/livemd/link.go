package livemd

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// A link shows as its text with a line under it, and as it is written while
// the caret is within it. Beside it the caret leaves it as it is, for an address
// may be long, and what comes after it would go far as the caret comes by: only
// one whose end the user has just typed still shows, to be put right. The keys
// that delete there take what is seen, and leave the marks. A click puts the caret there, as in any text: it opens
// with Cmd held. An image in a link, as the badges of a README are, shows as
// its description. One without an address, or without text, is still being
// written, and shows as it is.

// link is runes from start to end of a line, the text of a link to dest.
type link struct {
	start, end int
	dest       string
}

// readLink reads in[i], a link, or an image in one, which reads as look and is
// of group. It reports false for what is to show as it is written.
func (r *lineReader) readLink(in []parser.Inline, i int, look looks, group int) bool {
	x := &in[i]
	image := x.Kind == parser.Image
	if image && look&linked == 0 || x.Dest == "" || !hasText(in, i) {
		return false
	}
	src := r.md.Source()
	last := i + 1
	for k := last; k < x.Next; k = in[k].Next {
		last = k
	}
	// Its text is from a to z.
	a, z := in[i+1].Start, in[last].End
	open, end := "[", "]"
	switch {
	case image:
		open = "!["
	case x.Auto && a > x.Start:
		open, end = "<", ">"
	case x.Auto:
		open, end = "", ""
	}
	if src[x.Start:a] != open || !strings.HasPrefix(src[z:x.End], end) {
		return false
	}
	g, first, final := group, opening, closing
	if !image && open != "" {
		g, first, final = r.addGroup(x.Start, x.End), entering, leaving
		r.groups[g].link = true
	}
	r.put(x.Start, look, content, 0)
	in0 := look | linked
	r.put(a, in0, first, g)
	from := r.lastEnd()
	r.readRange(in, i+1, x.Next, in0, g)
	r.put(z, in0, content, 0)
	if to := r.lastEnd(); !image && to > from {
		r.links = append(r.links, link{from, to, x.Dest})
	}
	r.put(x.End, look, final, g)
	return true
}

// hasText reports whether in[i] has text to show.
func hasText(in []parser.Inline, i int) bool {
	for k := i + 1; k < in[i].Next; k++ {
		if strings.TrimSpace(in[k].Text) != "" {
			return true
		}
	}
	return false
}

// linkAt returns the link whose text is at p, in the window.
func (ed *editor) linkAt(p ui.Point) (link, bool) {
	for _, lv := range ed.rows {
		if !lv.el.Valid() || lv.t == nil || len(lv.info.links) == 0 {
			continue
		}
		b := lv.el.LayoutBounds()
		if p.Y < b.Y || p.Y >= b.Y+b.H {
			continue
		}
		x, y := p.X-b.X-lv.left, p.Y-b.Y-lv.above
		if lv.key.grid != nil && !lv.key.source {
			for k := range lv.cells {
				c := &lv.cells[k]
				for _, l := range lv.info.cells[k].links {
					for _, r := range c.l.Selection(c.at(l.start), c.at(l.end)) {
						if inRect(x-c.x, y-c.y, r.X, r.Y, r.W, r.H) {
							return l, true
						}
					}
				}
			}
			return link{}, false
		}
		for _, l := range lv.info.links {
			for _, r := range lv.t.selection(lv.display(l.start), lv.display(l.end)) {
				if inRect(x, y, r.X, r.Y, r.W, r.H) {
					return l, true
				}
			}
		}
		return link{}, false
	}
	return link{}, false
}

// overLink returns the place past the marks of a link that do not show and that
// are next to rune i of the text, before it (dir < 0) or after it, and whether
// they are those of the end it is come into by.
func (ed *editor) overLink(i, dir int) (at int, into bool) {
	p := ed.text.paraAt(i)
	ps := ed.text.paraStart(p)
	for _, h := range ed.view(p, ed.layWidth()).hidden {
		switch {
		case !h.link:
		case dir < 0 && ps+h.end == i:
			return ps + h.start, h.role == closing || h.role == leaving
		case dir > 0 && ps+h.start == i:
			return ps + h.end, h.role == opening || h.role == entering
		}
	}
	return i, false
}

// intoLink returns the place in the text of a link that i, beside it, is at
// the edge of, going left (dir < 0) or right, or i.
func (ed *editor) intoLink(i, dir int) int {
	for {
		at, into := ed.overLink(i, dir)
		if at == i || !into {
			return i
		}
		i = at
	}
}

// pastLink returns the place beside a link that i, in it, is at the edge of,
// going left (dir < 0) or right, or i.
func (ed *editor) pastLink(i, dir int) int {
	for {
		at, into := ed.overLink(i, dir)
		if at == i || into {
			return i
		}
		i = at
	}
}

// deleteTo deletes what shows between the caret and rune to. The marks of a
// link stay while any of its text does.
func (ed *editor) deleteTo(to int, typing bool) {
	a, z := min(ed.caret, to), max(ed.caret, to)
	if ed.readOnly || a == z {
		return
	}
	from, end, closings, openings := ed.linkMarks(a, z)
	if closings+openings == "" {
		ed.deleteRange(from, end, typing)
		return
	}
	at := from + utf8.RuneCountInString(closings)
	ed.edit(func() { ed.doc.replaceAt(from, end, closings+openings, at, typing) })
}

// linkMarks returns the marks among the runes from a to z that do not show and
// are of links, or in them, that keep some of their text without those runes:
// the ones that close what starts before a, and that open what ends after z.
// It returns the runes too, with the marks around them that they leave empty.
func (ed *editor) linkMarks(a, z int) (from, end int, closings, openings string) {
	var marks []hiddenRunes // in runes of the text
	for p, last := ed.text.paraAt(a), ed.text.paraAt(z); p <= last; p++ {
		ps := ed.text.paraStart(p)
		for _, h := range ed.view(p, ed.layWidth()).hidden {
			if h.link {
				h.start, h.end = ps+h.start, ps+h.end
				marks = append(marks, h)
			}
		}
	}
	var closes, opens []hiddenRunes
	for _, h := range marks {
		if h.start < a || h.end > z {
			continue
		}
		if h.role == opening || h.role == entering {
			opens = append(opens, h)
		} else if n := len(opens); n > 0 {
			opens = opens[:n-1] // all of it goes
		} else {
			closes = append(closes, h)
		}
	}
	// What is left without text goes too, from the innermost out.
	for len(closes) > 0 {
		k := slices.IndexFunc(marks, func(h hiddenRunes) bool { return h.end == a && (h.role == opening || h.role == entering) })
		if k < 0 {
			break
		}
		a, closes = marks[k].start, closes[1:]
	}
	for n := len(opens); n > 0; n-- {
		k := slices.IndexFunc(marks, func(h hiddenRunes) bool { return h.start == z && (h.role == closing || h.role == leaving) })
		if k < 0 {
			break
		}
		z, opens = marks[k].end, opens[:n-1]
	}
	written := func(of []hiddenRunes) string {
		var b strings.Builder
		for _, h := range of {
			b.WriteString(ed.text.Slice(h.start, h.end).String())
		}
		return b.String()
	}
	return a, z, written(closes), written(opens)
}

func inRect(x, y, rx, ry, w, h float32) bool { return x >= rx && x < rx+w && y >= ry && y < ry+h }

// pressLink takes the press at p if that is on a link, to open it once let go
// of, and reports whether it is.
func (ed *editor) pressLink(p ui.Point) bool {
	if ed.opts.OnLink == nil {
		return false
	}
	l, ok := ed.linkAt(p)
	if ok {
		ed.pressed = l.dest
	}
	return ok
}

// hover has the cursor be for what the pointer is over, at (x, y) in the
// editor: a link to open, or a check box. It is asked too as the user presses
// Cmd, or lets go of it.
func (ed *editor) hover(x, y float32) {
	if ed.dragging {
		return
	}
	b := ed.el.LayoutBounds()
	p := ui.Point{X: b.X + x, Y: b.Y + y}
	over := style.CursorText
	switch ed.c.Modifiers() {
	case ui.Cmd:
		if _, ok := ed.linkAt(p); ok && ed.opts.OnLink != nil {
			over = style.CursorPointer
		}
	case 0:
		if !ed.readOnly && ed.boxAt(p) >= 0 {
			over = style.CursorDefault
		}
	}
	ed.setOver(over)
}

// setOver sets the cursor for what the pointer is over.
func (ed *editor) setOver(c style.CursorShape) {
	if c != ed.over {
		ed.over = c
		ed.el.BaseStyle(style.Of(editorStyle, style.Padding(ed.opts.PaddingY, 0), style.Cursor(c)))
	}
}
