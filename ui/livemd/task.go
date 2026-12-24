package livemd

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// The bullet of an item that is a task shows as its check box, which a click
// ticks, and "- [ ]" as it is written while the caret is in that. The box of an
// ordered list's item stays as written: the number is where it would be.

const (
	// How large a check box is, and the room between it and the text, in ems,
	// and how far around it a click is one on it.
	boxSize, boxGap = 0.95, 0.45
	boxReach        = 4
)

// readTask reads the check box after the lead of the line.
func (r *lineReader) readTask() {
	n := len(r.levels)
	if n == 0 {
		return
	}
	l := &r.levels[n-1]
	rest := r.text[r.at:]
	if !l.starts || l.ordered || l.task == parser.NoTask || len(rest) < 4 || rest[0] != '[' || rest[2] != ']' {
		return
	}
	end := r.at + 3
	end += len(r.text[end:]) - len(strings.TrimLeft(r.text[end:], " \t"))
	r.task, r.box = l.task, end
	r.put(r.start+end, 0, prefix, r.addGroup(r.start, r.start+end-1))
}

// boxed returns how much of a check box the line has as once at rest, and
// ticked how much of a tick.
func (lv *lineView) boxed() float32 {
	if lv.info != nil && lv.info.task != parser.NoTask {
		return 1
	}
	return 0
}

func (lv *lineView) ticked() float32 {
	if lv.info != nil && lv.info.task == parser.Checked {
		return 1
	}
	return 0
}

func clamp01(v float32) float32 { return max(0, min(v, 1)) }

// boxRect returns where the check box beside the text of t is, from the text's
// place, and whether there is room for one.
func (ed *editor) boxRect(t *hungText) (ui.Rect, bool) {
	c := &t.cols[len(t.cols)-1]
	if c.l == nil || len(c.l.Lines) == 0 {
		return ui.Rect{}, false
	}
	em := ed.look.size
	d := float32(math.Round(float64(em * boxSize)))
	mid := c.ty + c.l.Lines[0].Baseline - em*strikeUp
	return ui.Rect{X: t.x - em*boxGap - d, Y: mid - d/2, W: d, H: d}, true
}

// drawBox paints a check box in r, as much as a, ticked as much as tick.
func (ed *editor) drawBox(p *ui.Painter, r ui.Rect, a, tick float32) {
	s := p.Scale()
	round := func(v float32) float32 { return float32(math.Round(float64(v*s))) / s }
	r.X, r.Y = round(r.X), round(r.Y)
	lk := &ed.look
	radius := r.W * 0.27
	if tick < 1 {
		p.Border(r, lk.Muted.Alpha(a*(1-tick)), 1.25, radius)
	}
	if tick <= 0 {
		return
	}
	p.Fill(r, lk.Text.Alpha(a*tick), radius)
	at := func(x, y float32) [2]float32 { return [2]float32{r.X + x*r.W, r.Y + y*r.H} }
	p.StrokePolyline([][2]float32{at(0.27, 0.53), at(0.43, 0.69), at(0.74, 0.33)}, r.W*0.11, style.Palette.Background.Alpha(a*tick))
}

// boxAt returns the line whose check box is at p, in the window, or -1.
func (ed *editor) boxAt(p ui.Point) int {
	for id, lv := range ed.rows {
		if !lv.el.Valid() || lv.t == nil || lv.info == nil || lv.info.task == parser.NoTask || lv.key.lead {
			continue
		}
		b := lv.el.LayoutBounds()
		if p.Y < b.Y || p.Y >= b.Y+b.H {
			continue
		}
		t, ok := lv.t.(*hungText)
		if !ok {
			return -1
		}
		r, ok := ed.boxRect(t)
		x, y := p.X-b.X-lv.left-r.X, p.Y-b.Y-lv.above-r.Y
		if i, found := ed.index(id); found && ok && x >= -boxReach && x < r.W+boxReach && y >= -boxReach && y < r.H+boxReach {
			return i
		}
		return -1
	}
	return -1
}

// pressBox ticks the check box at p, or no longer, a step of undo, and reports
// whether there is one to. The caret stays where it is, and so does the view.
func (ed *editor) pressBox(p ui.Point) bool {
	if ed.readOnly {
		return false
	}
	i := ed.boxAt(p)
	if i < 0 {
		return false
	}
	s, at := ed.text.line(i)
	info := ed.doc.read(s, at)
	if info.task == parser.NoTask {
		return false
	}
	mark := "x"
	if info.task == parser.Checked {
		mark = " "
	}
	at += info.lead() + 1
	d := ed.doc
	d.lock()
	d.restyle([]edit{{at, at + 1, mark}}, false)
	d.unlock()
	ed.sync()
	ed.changed()
	return true
}

// unbox is what Backspace does right after a check box: it takes that away. It
// reports whether it did.
func (ed *editor) unbox() bool {
	p := ed.caretPara()
	s, at := ed.text.line(p)
	info := ed.doc.read(s, at)
	ps := ed.text.paraStart(p)
	if info.box == 0 || ed.caret != ps+info.box {
		return false
	}
	ed.replace(ps+info.lead(), ps+info.box, "", false)
	return true
}
