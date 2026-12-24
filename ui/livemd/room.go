package livemd

import "github.com/egoist/mygo/ui"

// The caret keeps some lines of room from the edges of the view (Options.RoomAbove
// and RoomBelow), for the user not to write at the very bottom of the window:
// as they type, or move it with the keys, the text goes up softly before the
// caret is there. It is not to be kept in the middle, and stays where a click
// puts it, for the text not to move under the pointer: the room comes as the
// user types there. The end of the text scrolls up as far.

// roomPart is the most of the view's height that the room takes at an edge,
// as in a low window.
const roomPart = 0.25

// withRoom returns the part of the view that is to show for the caret's line, y
// down from its row's top and h high, with the room around it if it is to
// have any, less what is there at the edges, by inset.
func (ed *editor) withRoom(y, h, inset float32) (float32, float32) {
	if !ed.roomy || ed.readOnly {
		return y, h
	}
	line, view := ed.look.rowHeight(), ed.el.LayoutBounds().H
	most := max(0, min(view*roomPart, view-h)) // a picture may take all of it
	below := min(ed.opts.RoomBelow*line, most)
	above := min(ed.opts.RoomAbove*line, most, max(0, view-h-below))
	above, below = max(0, above-inset), max(0, below-inset)
	return y - above, h + above + below
}

// tailID is the id of the row after the last line's, which no line has: it is
// empty, and with the padding as high as the room below the caret, for the
// last line to scroll as far up from the view's bottom.
const tailID = 0

// rowIDs returns the rows of the list, for the lines ids.
func (ed *editor) rowIDs(ids []uint64) []uint64 {
	if ed.opts.RoomBelow <= 0 {
		return ids
	}
	return append(ids, tailID)
}

// mountTail makes the empty row.
func (ed *editor) mountTail(el ui.Element) {
	ed.tail = el
	el.Measure(func(maxW, _ float32) (float32, float32) {
		ed.setLook()
		return maxW, max(0, ed.opts.RoomBelow*ed.look.rowHeight()-ed.opts.PaddingY)
	})
}

// mostWay returns how far an edit may have the lines go: some lines, and what
// the caret lacks of its room, as after a click near the view's bottom.
func (ed *editor) mostWay() float32 {
	most := wayLines*ed.look.rowHeight() + 1
	if ed.opts.RoomAbove == 0 && ed.opts.RoomBelow == 0 || ed.width <= 0 || !ed.focused || ed.caret > ed.text.Len() {
		return most
	}
	i := ed.caretPara()
	lv := ed.rows[ed.ids[i]]
	if lv == nil || !lv.el.Valid() || lv.t == nil {
		return most
	}
	was := ed.roomy
	ed.roomy = true
	y, h := ed.caretPart(i, lv, false)
	y, h = ed.withRoom(y, h, 0)
	need, _ := ed.outOfView(i, y, h)
	ed.roomy = was
	return most + abs32(need)
}
