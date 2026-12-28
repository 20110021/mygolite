package livemd

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The background of a code block is in parts, one in the row of each of its
// lines. As those glide, each at its own pace, the parts would lie over each
// other, and leave gaps. Until all are at rest the first row of the block in
// view paints it whole: from where the block starts to where the line after
// it shows, so that it opens and closes with the text around it. It fades in
// as lines turn to code, and out as they turn to text.

// maxFresh is how many lines an edit made are looked past for one that was
// there before.
const maxFresh = 8

// coded returns 1 for a line of a code block, or 0.
func (lv *lineView) coded() float32 {
	if lv.info != nil && lv.info.code != noCode {
		return 1
	}
	return 0
}

// codeRole returns what the line is to the code block whose background it
// shows: the one it is in, or, as that goes, was in.
func (lv *lineView) codeRole() codeLine {
	if lv.info.code == noCode && lv.turn != nil && lv.turn.tint != (spring{}) {
		return lv.turn.role
	}
	return lv.info.code
}

// roleOf is codeRole for line i, which, new between lines of a block that
// turns to text, is of it too.
func (ed *editor) roleOf(i int, lv *lineView) codeLine {
	role := lv.codeRole()
	if role != noCode || !ed.fresh(lv) {
		return role
	}
	beside := func(by int) codeLine {
		for j := i + by; abs(j-i) <= maxFresh; j += by {
			if at := ed.madeRow(j); at == nil || !ed.fresh(at) {
				if at != nil && at.info.code == noCode {
					return at.codeRole()
				}
				break
			}
		}
		return noCode
	}
	if up := beside(-1); up == codeOpening || up == codeBody {
		if down := beside(1); down == codeBody || down == codeClosing {
			return codeBody
		}
	}
	return noCode
}

// codeSeen returns how much of the background of its block the line shows.
func (ed *editor) codeSeen(lv *lineView, now time.Time) float32 {
	a := lv.coded()
	if tr := lv.turn; tr != nil && tr.tint != (spring{}) {
		d := motionStep
		if !tr.since.IsZero() {
			d = now.Sub(tr.since)
		}
		a += tr.tint.after(d, ed.motion().Settle).x
	}
	return clamp01(a)
}

// madeRow returns the row of line i, or nil where it is not made.
func (ed *editor) madeRow(i int) *lineView {
	if i < 0 || i >= len(ed.ids) {
		return nil
	}
	if lv := ed.rows[ed.ids[i]]; lv != nil && lv.el.Valid() && lv.t != nil {
		return lv
	}
	return nil
}

// rowOff returns how far from its place the row of line i, or the one after
// the last line's, shows, and false where it is not made.
func (ed *editor) rowOff(i int) (float32, bool) {
	var el ui.Element
	if lv := ed.madeRow(i); lv != nil {
		el = lv.el
	} else if i == len(ed.ids) {
		el = ed.tail
	}
	if !el.Valid() {
		return 0, false
	}
	return el.Bounds().Y - el.LayoutBounds().Y, true
}

// fresh reports whether the line is new, with no look before this one.
func (ed *editor) fresh(lv *lineView) bool { return lv.id > ed.freshFrom }

// tinting reports whether lines in view turn to code or to text at now. One
// that did out of view, where nothing paints it, is done with it.
func (ed *editor) tinting(now time.Time) bool {
	on := false
	for _, lv := range ed.rows {
		tr := lv.turn
		if tr == nil || tr.tint == (spring{}) || !lv.el.Valid() {
			continue
		}
		if tr.since.IsZero() && !now.Before(ed.wayUntil) || !tr.since.IsZero() && now.Sub(tr.since) > 2*ed.motion().Settle {
			lv.turn = nil
			continue
		}
		on = true
	}
	return on
}

// codeOnWay reports whether the lines of code blocks in view are on their way
// in this frame, or turn to code or to text.
func (ed *editor) codeOnWay(now time.Time) bool {
	if ed.wayKnown && ed.wayAt.Equal(now) {
		return ed.wayIs
	}
	ed.wayKnown, ed.wayAt, ed.wayIs = true, now, false
	if ed.tinting(now) {
		ed.wayIs = true
		return true
	}
	if !now.Before(ed.wayUntil) {
		return false
	}
	for id, lv := range ed.rows {
		if lv.t == nil || !lv.el.Valid() || lv.codeRole() == noCode {
			continue
		}
		i, ok := ed.index(id)
		if !ok {
			continue
		}
		a, _ := ed.rowOff(i)
		if b, ok := ed.rowOff(i + 1); ok && abs32(a-b) > 0.01 {
			ed.wayIs = true
			break
		}
	}
	return ed.wayIs
}

// setOff notes that lines set off for elsewhere, or for another look.
func (ed *editor) setOff() {
	ed.wayKnown = false
	ed.wayUntil = ed.c.Now().Add(3 * ed.motion().Settle)
}

// repaintCode has the code in view painted again, as an edit may move lines
// of it that stay as they are.
func (ed *editor) repaintCode() {
	ed.setOff()
	for _, lv := range ed.rows {
		if lv.el.Valid() && lv.t != nil && lv.codeRole() != noCode {
			lv.el.Repaint()
		}
	}
}

// drawCodeWhole paints the background of the code block line i is in, if i is
// the first of its lines in view; r is the box of its row.
func (ed *editor) drawCodeWhole(p *ui.Painter, i int, lv *lineView, r ui.Rect) {
	view, own, now := ed.el.Bounds(), lv.el.Bounds(), p.Now()
	inView := func(b ui.Rect) bool { return b.H > 0 && b.Y+b.H > view.Y && b.Y < view.Y+view.H }
	if !inView(own) {
		return
	}
	gap := ed.look.size * codeGap
	box := ui.Rect{X: r.X + ed.margin(r.W), Y: r.Y, W: ed.column(r.W)}
	if ed.roleOf(i, lv) == codeOpening {
		box.Y += lv.key.space + gap
	} else if up := ed.madeRow(i - 1); up != nil && up.el.Bounds().H > 0 && up.el.Bounds().Y+up.el.Bounds().H > view.Y {
		if role := ed.roleOf(i-1, up); role != noCode && role != codeClosing {
			return
		}
		box.Y += gap // the lines before it went
	} else {
		box.Y -= 2 * codeRadius // it starts above the view
	}
	bottom := view.Y + view.H + 2*codeRadius
	seen, any := float32(0), false
	for j, at := i, lv; ; {
		if !ed.fresh(at) {
			seen, any = max(seen, ed.codeSeen(at, now)), true
		}
		next := ed.madeRow(j + 1)
		ends := ed.roleOf(j, at) == codeClosing || j+1 == len(ed.ids)
		if next != nil {
			role := ed.roleOf(j+1, next)
			ends = ends || role == noCode || role == codeOpening
		}
		if ends {
			b := at.el.Bounds()
			bottom = b.Y + b.H
			if next != nil {
				bottom = next.el.Bounds().Y
				// What a new line pushes down is still over it.
				for k := j + 1; k <= j+maxFresh && next != nil && ed.fresh(next); k++ {
					if next = ed.madeRow(k + 1); next != nil {
						bottom = min(bottom, next.el.Bounds().Y)
					}
				}
			} else if j+1 == len(ed.ids) && ed.tail.Valid() {
				bottom = ed.tail.Bounds().Y
			}
			bottom -= gap
			break
		}
		if next == nil || next.el.Bounds().Y > bottom {
			break
		}
		j, at = j+1, next
	}
	if !any {
		seen = 1
	}
	box.H = r.Y + bottom - own.Y - box.Y
	if seen < 0.004 || box.H <= 0 {
		return
	}
	p.Fill(box, ed.look.CodeBlock.Alpha(seen), min(codeRadius, box.H/2))
}

// comesWith returns, for a line an edit made in a block that turns to code, as
// Enter after a fence does, how much of its text shows, and how far from its
// place: it comes out from under the line before with what follows the block.
func (ed *editor) comesWith(i int, lv *lineView, now time.Time) (dy, seen float32) {
	if !ed.fresh(lv) || lv.info.code == noCode {
		return 0, 1
	}
	up := (*lineView)(nil)
	for j := i - 1; j >= i-maxFresh; j-- {
		at := ed.madeRow(j)
		if at == nil || at.info.code == noCode {
			return 0, 1
		}
		if !ed.fresh(at) {
			up = at
			break
		}
	}
	if up == nil {
		return 0, 1
	}
	if seen = ed.codeSeen(up, now); seen >= 1 {
		return 0, 1
	}
	own, _ := ed.rowOff(i)
	for j := i + 1; j <= i+maxFresh; j++ {
		if at := ed.madeRow(j); at != nil && ed.fresh(at) {
			continue
		}
		if off, ok := ed.rowOff(j); ok {
			dy = min(off-own, 0)
		}
		break
	}
	least := up.el.Bounds().Y + up.above - lv.el.Bounds().Y - lv.above
	return max(dy, min(least, 0)), seen
}
