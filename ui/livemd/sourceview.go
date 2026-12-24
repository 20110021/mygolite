package livemd

import (
	"math"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An editor may show the source of its document as it is written, all in one
// size and weight (Options.SourceFunc). The document is Markdown all the same:
// the keys, the commands and the count do what they do.

// sourceLine returns how a line that reads as info shows as source. It knows
// its marks still, for them to come and go as they do at the caret.
func sourceLine(info *lineInfo) *lineInfo {
	out := &lineInfo{raw: true, text: info.text, runes: info.runes, start: info.start, body: info.body, indent: info.indent}
	for _, s := range info.segments {
		s.look, s.group = 0, 0
		switch s.role {
		case opening, closing, prefix, entering, leaving, faint, lead:
			s.role = written
		}
		if n := len(out.segments); n > 0 && out.segments[n-1].role == s.role {
			out.segments[n-1].end = s.end
			continue
		}
		out.segments = append(out.segments, s)
	}
	return out
}

// setSource shows the source, or the document as it reads. The caret's line
// stays where it is, or, with the caret out of view, the top of the view.
func (ed *editor) setSource(on bool) {
	if on == ed.source {
		return
	}
	ed.sync()
	defer ed.makeWay(math.MaxFloat32)() // a picture that goes brings lines from afar
	top, above, shown := ed.top()
	held := !ed.quiet && ed.width > 0 && ed.caretHeld(ed.caretPara())
	ed.source = on
	for _, lv := range ed.views {
		lv.version = 0 // to be read again
	}
	ed.refresh()
	if shown && !held {
		ed.showFrom(top, above)
	}
}

// drawWas paints a line as it was, seen as much as a, in its row r, as high as
// it was.
func (ed *editor) drawWas(p *ui.Painter, i int, lv *lineView, r ui.Rect, a float32) {
	if a <= 0 {
		return
	}
	r.H = lv.h
	if lv.info.code != noCode {
		ed.drawCode(p, lv, r, a)
	}
	if lv.key.pic != nil {
		ed.drawPicture(p, lv, false, r, a)
	}
	open := lv.opened()
	if lv.key.grid != nil && open < 1 {
		ed.drawGrid(p, i, lv, paintKey{}, r, a*(1-open))
	}
	if a *= open; a > 0 {
		lv.t.each(func(l *text.Layout, x, y float32, r0 int) {
			p.TextColored(l, r.X+lv.left+x, r.Y+lv.above+y, ed.look.Text, func(c int) (style.Color, bool) {
				return ed.colorOf(lv.runAt(r0 + c)).Alpha(a), true
			})
			ed.drawLines(p, l, r.X+lv.left+x, r.Y+lv.above+y, r0, lv.runs, ed.look.styleOf(lv.info).Size, func(_ int, rn *run) linePiece {
				return linePiece{rn.end, 0, a, ed.colorOf(rn).Alpha(a)}
			})
		})
	}
}
