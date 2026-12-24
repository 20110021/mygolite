package livemd

import (
	"slices"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// pointer handles the pointer pressing, dragging and releasing on the
// editor.
func (ed *editor) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		ed.press(ev)
	case ui.PointerMove:
		ed.drag(ev)
	case ui.PointerRelease, ui.PointerCancel:
		ed.release(ev)
	}
}

// at returns where ev is in the box the layout gave the editor, from the
// window's top left: where the editor finds its rows and the text in
// them, whatever pose a parent shows it with (ev.Window is where the
// pose shows the pointer).
func (ed *editor) at(ev ui.PointerEvent) ui.Point {
	b := ed.el.LayoutBounds()
	return ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y}
}

// press puts the caret where the pointer pressed, or selects the word or
// the line there for a double or triple press.
func (ed *editor) press(ev ui.PointerEvent) {
	if ev.Button != 0 {
		return
	}
	ed.sync()
	ed.commitCompose()
	p := ed.at(ev)
	if ev.Mods == 0 && ed.pressBox(p) || ev.Mods == ui.Cmd && ed.pressLink(p) {
		return
	}
	i, aff := ed.hit(p)
	ed.dragging = true
	ed.dragAt = p
	ed.hasDesired = false
	ed.dragUnit = min(max(ev.Clicks, 1), 3)
	switch ed.dragUnit {
	case 1:
		if ev.Mods&ui.Shift == 0 {
			i = ed.pastIndent(ed.text.paraAt(i), i)
		}
		ed.moveTo(i, aff, ev.Mods&ui.Shift != 0)
	case 2:
		a, z := ed.wordAt(i)
		ed.setSel(a, z, text.Downstream)
	default:
		a, z := ed.text.ParagraphRange(i)
		ed.setSel(a, min(z+1, ed.text.Len()), text.Downstream)
	}
	ed.dragStart = [2]int{ed.anchor, ed.caret}
}

// menuPress puts the caret where a right-click opening the context menu
// is, at p in the window, unless it is in the selection, as in a
// TextArea, so that the menu acts there; the editor takes the focus.
func (ed *editor) menuPress(p ui.Point) {
	ed.sync()
	if x, y, ok := ed.el.WindowToLocal(p.X, p.Y); ok {
		b := ed.el.LayoutBounds()
		p = ui.Point{X: b.X + x, Y: b.Y + y}
	}
	if !ed.el.Focused() {
		ed.el.Focus()
	}
	ed.onMenu = ""
	if l, ok := ed.linkAt(p); ok {
		ed.onMenu = l.dest
	}
	// Not on the scroll bar, right of the rows.
	for _, lv := range ed.rows {
		if lv.el.Valid() {
			if b := lv.el.LayoutBounds(); p.X >= b.X+b.W {
				return
			}
			break
		}
	}
	i, aff := ed.hit(p)
	if a, z := ed.selection(); a == z || i < a || i > z {
		ed.commitCompose()
		ed.hasDesired = false
		ed.pointing = true
		ed.moveTo(i, aff, false)
		ed.pointing = false
	}
}

// drag extends the selection as the pointer moves pressed, and scrolls
// the text while it is past the editor's top or bottom.
func (ed *editor) drag(ev ui.PointerEvent) {
	if !ed.dragging {
		return
	}
	ed.dragAt = ed.at(ev)
	ed.dragTo(ed.dragAt)
	ed.dragScroll()
}

// dragTo extends the selection of a drag to the text at p, in the window.
func (ed *editor) dragTo(p ui.Point) {
	i, aff := ed.hit(p)
	switch ed.dragUnit {
	case 2:
		s, e := ed.wordAt(i)
		if i < ed.dragStart[0] {
			ed.setSel(ed.dragStart[1], s, text.Downstream)
		} else {
			ed.setSel(ed.dragStart[0], max(e, ed.dragStart[1]), text.Downstream)
		}
	case 3:
		a, z := ed.text.ParagraphRange(i)
		if i < ed.dragStart[0] {
			ed.setSel(ed.dragStart[1], a, text.Downstream)
		} else {
			ed.setSel(ed.dragStart[0], min(z+1, ed.text.Len()), text.Downstream)
		}
	default:
		ed.setSel(ed.anchor, i, aff)
	}
}

// release ends a drag: the marks at the caret show.
func (ed *editor) release(ev ui.PointerEvent) {
	if to := ed.pressed; to != "" {
		ed.pressed = ""
		if l, ok := ed.linkAt(ed.at(ev)); ok && l.dest == to && ev.Kind == ui.PointerRelease {
			ed.opts.OnLink(to)
		}
	}
	if ed.dragging {
		ed.stopDrag()
		ed.reveal = true
		ed.refresh()
	}
}

// runesOf returns the runes of line p.
func (ed *editor) runesOf(p int) []rune {
	s, _ := ed.text.line(p)
	return []rune(s)
}

// runeAt returns rune i of the text shown.
func (ed *editor) runeAt(i int) rune {
	r, _ := rope.TextOf(ed.text.text).RuneAt(rope.ByteOfRune(ed.text.text, i))
	return r
}

// nextWord returns the end of the word after i; prevWord the start of the
// word before it. The marks of links that do not show are not among them.
func (ed *editor) nextWord(i int) int {
	n, word, prev := ed.text.Len(), false, rune(0)
	for {
		i = ed.pastLink(i, 1)
		at := ed.intoLink(i, 1)
		if at >= n {
			return i
		}
		r := ed.runeAt(at)
		if word && text.WordBoundary(prev, r) {
			return i
		}
		word, prev, i = word || text.IsWordRune(r), r, at+1
	}
}

func (ed *editor) prevWord(i int) int {
	word, next := false, rune(0)
	for {
		i = ed.pastLink(i, -1)
		at := ed.intoLink(i, -1)
		if at <= 0 {
			return i
		}
		r := ed.runeAt(at - 1)
		if word && text.WordBoundary(r, next) {
			return i
		}
		word, next, i = word || text.IsWordRune(r), r, at-1
	}
}

// wordAt returns the word, or the run of other runes, around i, within its
// line.
func (ed *editor) wordAt(i int) (int, int) {
	n := ed.text.Len()
	if n == 0 {
		return 0, 0
	}
	i = max(0, min(i, n-1))
	at := ed.runeAt(i)
	if at == '\n' {
		return i, i
	}
	a, z := i, i
	for next := at; a > 0; a-- {
		r := ed.runeAt(a - 1)
		if r == '\n' || text.WordBoundary(r, next) {
			break
		}
		next = r
	}
	for prev := at; z < n; z++ {
		r := ed.runeAt(z)
		if r == '\n' || z > i && text.WordBoundary(prev, r) {
			break
		}
		prev = r
	}
	return a, z
}

// visual returns the caret one grapheme left (dir < 0) or right on
// screen, and to the next line at the edge of one.
func (ed *editor) visual(dir int) (int, text.Affinity) {
	if in := ed.intoLink(ed.caret, dir); in != ed.caret {
		return in, ed.affinity // into the link beside it, which then opens
	}
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	lv := ed.view(i, ed.layWidth())
	pos := text.CaretPosition{Index: lv.display(ed.caret - ps), Affinity: ed.affinity}
	next := lv.t.moveCaret(pos, dir)
	if next == pos {
		if dir < 0 {
			return max(ps-1, 0), text.Downstream
		}
		return min(ps+ed.text.paraLen(i)+1, ed.text.Len()), text.Downstream
	}
	if dir < 0 && lv.info.box > 0 && ed.caret == ps+lv.info.box {
		return ed.caret - 1, text.Downstream // into the box, whose marks then show
	}
	if dir < 0 {
		// Past the marks at the place it comes to, which then show, for
		// the next to go through them.
		if i := ps + lv.undisplayLast(next.Index); i < ed.caret {
			return i, next.Affinity
		}
	}
	return ps + lv.undisplay(next.Index), next.Affinity
}

// layWidth returns the width the rows are laid out at.
func (ed *editor) layWidth() float32 {
	if ed.width > 0 {
		return ed.width
	}
	return 600
}

// lineEdges returns the start and end of the visual line the caret is
// on.
func (ed *editor) lineEdges() (int, int) {
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	lv := ed.view(i, ed.layWidth())
	s, e, _, _ := lv.t.line(text.CaretPosition{Index: lv.display(ed.caret - ps), Affinity: ed.affinity})
	if n := lv.display(max(lv.info.lead(), ed.typedRunes(lv.info))); s == 0 && lv.display(ed.caret-ps) > n {
		s = n // and then before the marks, or the indentation
	}
	s, e = lv.undisplay(s), lv.undisplay(e)
	n := ed.text.paraLen(i)
	if e < n && e > s {
		// Before the space a wrapped line ends with.
		if r := ed.runeAt(ps + e - 1); r == ' ' || r == '\t' {
			e--
		}
	}
	return ps + s, ps + min(e, n)
}

// vertical moves the caret up (lines < 0) or down lines, keeping its x,
// across lines.
func (ed *editor) vertical(lines int, extend bool) {
	if !extend {
		if a, z := ed.selection(); a != z {
			edge := z
			if lines < 0 {
				edge = a
			}
			aff := text.Downstream
			if edge == ed.caret {
				aff = ed.affinity
			}
			ed.moveTo(edge, aff, false)
			ed.hasDesired = false
		}
	}
	w := ed.layWidth()
	i := ed.caretPara()
	ps := ed.text.paraStart(i)
	lv := ed.view(i, w)
	x, _, _ := ed.caretIn(i, lv)
	if !ed.hasDesired {
		ed.desiredX, ed.hasDesired = x, true
	}
	pos := text.CaretPosition{Index: lv.display(ed.caret - ps), Affinity: ed.affinity}
	count := ed.text.ParagraphCount()
	walk := func(steps int) {
		for ; steps > 0; steps-- {
			_, _, ly, lh := lv.t.line(pos)
			try := ly + lh + 1
			if lines < 0 {
				try = ly - 1
			}
			if _, th := lv.t.size(); try >= 0 && try < th {
				np := lv.t.positionAt(ed.desiredX, try)
				if _, _, ny, _ := lv.t.line(np); ny != ly {
					pos = np
					continue
				}
			}
			switch {
			case lines < 0 && i > 0:
				i--
				lv = ed.view(i, w)
				layAll(lv.t)
				_, th := lv.t.size()
				pos = lv.t.positionAt(ed.desiredX, max(th-1, 0))
			case lines < 0:
				pos = text.CaretPosition{}
				return
			case i+1 < count:
				i++
				lv = ed.view(i, w)
				pos = lv.t.positionAt(ed.desiredX, 0)
			default:
				pos = text.CaretPosition{Index: lv.displayLen()}
				return
			}
		}
	}
	_, _, was, _ := lv.t.line(pos)
	walk(abs(lines))
	if _, _, ly, lh := lv.t.line(pos); lines > 0 && ed.text.paraStart(i) == ps && ly > was {
		// The link the caret leaves closes, and what is after that moves
		// up: it goes to the line that is then there, or on from the last.
		open := lv
		if lv = ed.closed(i, open, ps+open.undisplay(pos.Index), w); lv != open {
			y := ly + lh/2
			_, th := lv.t.size()
			if y >= th {
				layAll(lv.t)
				_, th = lv.t.size()
			}
			if y < th {
				pos = lv.t.positionAt(ed.desiredX, y)
			} else {
				pos = text.CaretPosition{Index: lv.displayLen()}
				walk(min(int((y-th)/lh)+1, lines))
			}
		}
	}
	at := ed.text.paraStart(i) + lv.undisplay(pos.Index)
	if !extend {
		at = ed.pastIndent(i, at)
	}
	desired := ed.desiredX
	ed.moveTo(at, pos.Affinity, extend)
	ed.desiredX, ed.hasDesired = desired, true
}

// closed returns line p, which lv shows, as it is with the caret at rune at,
// when that closes a link before it, or lv.
func (ed *editor) closed(p int, lv *lineView, at int, width float32) *lineView {
	b := ed.text.byteOf(at)
	if !slices.ContainsFunc(lv.key.revealed[:], func(g int) bool {
		return g >= 0 && lv.info.groups[g].link && lv.info.groups[g].end <= b
	}) {
		return lv
	}
	was, wrote := ed.revealAt, ed.revealWrote
	ed.revealAt, ed.revealWrote = b, false
	out := &lineView{id: lv.id}
	ed.layout(out, p, width)
	ed.revealAt, ed.revealWrote = was, wrote
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// emacsKeys are the Control keys of macOS text views that act as other
// keys.
var emacsKeys = map[ui.Key]ui.Key{ui.KeyB: ui.KeyLeft, ui.KeyF: ui.KeyRight, ui.KeyP: ui.KeyUp, ui.KeyN: ui.KeyDown, ui.KeyH: ui.KeyBackspace, ui.KeyD: ui.KeyDelete}

// key handles a key pressed while the editor has the focus, and reports
// whether it took it.
func (ed *editor) key(k ui.KeyEvent) bool {
	if !ed.el.Focused() {
		return false
	}
	if ed.opts.OnKey != nil && ed.opts.OnKey(k.Key, k.Mods) {
		return true
	}
	ed.sync()
	took := ed.keyDown(k.Key, k.Mods)
	ed.sync()
	if took {
		ed.act()
	}
	return took
}

func (ed *editor) keyDown(key ui.Key, mods ui.Modifiers) bool {
	mac := platform.MacKeys
	shift := mods&ui.Shift != 0
	m := mods &^ ui.Shift
	if mac && m == ui.Ctrl {
		if to, ok := emacsKeys[key]; ok {
			key, m = to, 0
		} else {
			ps, pe := ed.text.ParagraphRange(ed.caret)
			switch key {
			case ui.KeyA:
				ed.moveTo(ps, text.Downstream, shift)
				return true
			case ui.KeyE:
				ed.moveTo(pe, text.Downstream, shift)
				return true
			case ui.KeyK:
				if ed.readOnly {
					return true
				}
				if pe == ed.caret && pe < ed.text.Len() {
					pe++
				}
				ed.deleteRange(ed.caret, pe, false)
				return true
			}
		}
	}
	word := (!mac && m == ui.Ctrl) || (mac && m == ui.Alt)
	if key == ui.KeyV && shift && (m == ui.Cmd || m == ui.Cmd|ui.Alt) {
		return ed.editCommand("paste")
	}
	a, z := ed.selection()
	n := ed.text.Len()
	if key != ui.KeyUp && key != ui.KeyDown && key != ui.KeyPageUp && key != ui.KeyPageDown {
		defer func() { ed.hasDesired = false }()
	}
	if ed.readOnly && ed.readKey(key, mods) {
		return true
	}
	switch key {
	case ui.KeyLeft, ui.KeyRight:
		left := key == ui.KeyLeft
		ed.commitCompose()
		switch {
		case m == ui.Alt && !mac:
			return false // back and forward
		case mac && m == ui.Super:
			s, e := ed.lineEdges()
			if left {
				ed.moveTo(s, text.Downstream, shift)
			} else {
				ed.moveTo(e, text.Upstream, shift)
			}
		case word && left:
			ed.moveTo(ed.prevWord(ed.caret), text.Downstream, shift)
		case word:
			ed.moveTo(ed.nextWord(ed.caret), text.Downstream, shift)
		case m != 0:
			return false
		case a != z && !shift && left:
			ed.moveTo(a, text.Downstream, false)
		case a != z && !shift:
			ed.moveTo(z, text.Downstream, false)
		case left:
			i, aff := ed.visual(-1)
			if p := ed.text.paraAt(i); !shift && i < ed.pastIndent(p, i) {
				// To the line before, over what indents this one.
				i, aff = max(ed.text.paraStart(p)-1, 0), text.Downstream
				i = ed.pastIndent(ed.text.paraAt(i), i)
			}
			ed.moveTo(i, aff, shift)
		default:
			i, aff := ed.visual(1)
			if !shift {
				i = ed.pastIndent(ed.text.paraAt(i), i)
			}
			ed.moveTo(i, aff, shift)
		}
		return true
	case ui.KeyUp, ui.KeyDown:
		ed.commitCompose()
		if mac && m == ui.Super {
			if key == ui.KeyUp {
				ed.moveTo(0, text.Downstream, shift)
			} else {
				ed.moveTo(n, text.Downstream, shift)
			}
			return true
		}
		if mac && m == ui.Alt || !mac && m == ui.Ctrl {
			// By lines.
			a, z := ed.text.ParagraphRange(ed.caret)
			switch {
			case key == ui.KeyUp && ed.caret == a && a > 0:
				a, _ = ed.text.ParagraphRange(a - 1)
				ed.moveTo(a, text.Downstream, shift)
			case key == ui.KeyUp:
				ed.moveTo(a, text.Downstream, shift)
			case mac && ed.caret == z && z < n:
				_, z = ed.text.ParagraphRange(z + 1)
				ed.moveTo(z, text.Upstream, shift)
			case mac:
				ed.moveTo(z, text.Upstream, shift)
			default:
				ed.moveTo(min(z+1, n), text.Downstream, shift)
			}
			ed.hasDesired = false
			return true
		}
		if m != 0 {
			return false
		}
		d := 1
		if key == ui.KeyUp {
			d = -1
		}
		if d > 0 && !shift && ed.leaveCode() {
			return true
		}
		ed.vertical(d, shift)
		return true
	case ui.KeyPageUp, ui.KeyPageDown:
		if m != 0 {
			return false
		}
		ed.commitCompose()
		view := ed.el.LayoutBounds().H
		lines := max(int(view/(ed.look.size*1.3))-1, 1)
		if key == ui.KeyPageUp {
			lines = -lines
		}
		ed.vertical(lines, shift)
		return true
	case ui.KeyHome, ui.KeyEnd:
		ed.commitCompose()
		if m == ui.Ctrl || mac && m == ui.Super {
			if key == ui.KeyHome {
				ed.moveTo(0, text.Downstream, shift)
			} else {
				ed.moveTo(n, text.Downstream, shift)
			}
			return true
		}
		if m != 0 {
			return false
		}
		s, e := ed.lineEdges()
		if key == ui.KeyHome {
			ed.moveTo(s, text.Downstream, shift)
		} else {
			ed.moveTo(e, text.Upstream, shift)
		}
		return true
	case ui.KeyA:
		if m == ui.Cmd {
			return ed.editCommand("selectAll")
		}
	case ui.KeyB, ui.KeyI:
		if m != ui.Cmd || shift {
			break
		}
		if key == ui.KeyB {
			return ed.editCommand("bold")
		}
		return ed.editCommand("italic")
	case ui.KeyC, ui.KeyX, ui.KeyV, ui.KeyZ, ui.KeyY:
		if m != ui.Cmd {
			break
		}
		switch key {
		case ui.KeyC:
			return ed.editCommand("copy")
		case ui.KeyX:
			return ed.editCommand("cut")
		case ui.KeyV:
			return ed.editCommand("paste")
		case ui.KeyZ:
			if shift {
				return ed.editCommand("redo")
			}
			return ed.editCommand("undo")
		case ui.KeyY:
			if !mac {
				return ed.editCommand("redo")
			}
		}
	}
	if ed.readOnly {
		return false
	}
	ps := ed.text.paraStart(ed.caretPara())
	switch key {
	case ui.KeyBackspace:
		ed.commitCompose()
		a, z = ed.selection()
		switch {
		case a != z:
			ed.deleteRange(a, z, false)
		case mac && m == ui.Super:
			s, _ := ed.lineEdges()
			ed.deleteTo(s, false)
		case word:
			ed.deleteTo(ed.prevWord(ed.caret), false)
		case m != 0:
			return false
		case ed.unbox() || ed.unmark() || ed.unindent():
		case ed.caret > ps && text.IsCombiningMark(ed.runeAt(ed.intoLink(ed.caret, -1)-1)):
			ed.deleteTo(ed.intoLink(ed.caret, -1)-1, true)
		case ed.caret > 0:
			at := ed.intoLink(ed.caret, -1)
			to, _ := ed.visualFrom(at, -1)
			ed.deleteTo(min(to, at-1), true)
		}
		return true
	case ui.KeyDelete:
		ed.commitCompose()
		a, z = ed.selection()
		switch {
		case a != z:
			ed.deleteRange(a, z, false)
		case word:
			ed.deleteTo(ed.nextWord(ed.caret), false)
		case m != 0:
			return false
		case ed.joinNext():
		case ed.caret < n:
			at := ed.intoLink(ed.caret, 1)
			to, _ := ed.visualFrom(at, 1)
			ed.deleteTo(max(to, at+1), false)
		}
		return true
	case ui.KeyEnter:
		if m != 0 {
			return false
		}
		ed.commitCompose()
		if a, z := ed.selection(); a == z {
			// Emphasis that ends, or starts, here stays in its line.
			i := ed.doc.runeAfterMarks(a)
			if i == a {
				i = ed.doc.runeBeforeMarks(a)
			}
			if i != a {
				ed.setSel(i, i, text.Downstream)
			}
		}
		if shift {
			ed.insert("\n")
		} else {
			ed.newline()
		}
		ed.types()
		return true
	case ui.KeyTab:
		if m != 0 {
			return false
		}
		ed.commitCompose()
		if ed.codeTab(shift) || ed.indent(shift) || ed.indentParagraphs(shift) {
			return true
		}
		if shift {
			return false
		}
		ed.insert("\t")
		return true
	}
	return false
}

// visualFrom returns the grapheme's edge after i (dir > 0) or before it
// in logical order: one grapheme, a newline one.
func (ed *editor) visualFrom(i, dir int) (int, bool) {
	p := ed.text.paraAt(i)
	ps := ed.text.paraStart(p)
	pe := ps + ed.text.paraLen(p)
	if dir < 0 && i == ps {
		return max(i-1, 0), true
	}
	if dir > 0 && i >= pe {
		return min(i+1, ed.text.Len()), true
	}
	runes := ed.runesOf(p)
	var b text.Boundaries
	b.Reset(runes)
	if dir < 0 {
		return ps + b.PrevGrapheme(i-ps), true
	}
	return ps + b.NextGrapheme(i-ps), true
}

// menu builds the editor's context menu.
func (ed *editor) menu(m *ui.Menu) {
	a, z := ed.selection()
	ro := ed.readOnly
	if to := ed.onMenu; to != "" && ed.opts.LinkMenu != nil {
		ed.onMenu = ""
		ed.opts.LinkMenu(m, to)
		m.Separator()
	}
	m.Item(l10n.Cut()).Shortcut(ui.Cmd, ui.KeyX).Disabled(ro || a == z).OnClick(func() { ed.editCommand("cut") })
	m.Item(l10n.Copy()).Shortcut(ui.Cmd, ui.KeyC).Disabled(a == z).OnClick(func() { ed.editCommand("copy") })
	m.Item(l10n.Paste()).Shortcut(ui.Cmd, ui.KeyV).Disabled(ro).OnClick(func() { ed.editCommand("paste") })
	m.Separator()
	m.Item(l10n.SelectAll()).Shortcut(ui.Cmd, ui.KeyA).OnClick(func() { ed.editCommand("selectAll") })
}
