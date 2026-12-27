package livemd

import (
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Every edit of the editor goes through its document, as one of its steps
// of undo. Typing joins the step typing made last, a moment ago; anything
// else is a step of its own.

// changed tells the app of an edit of the user's.
func (ed *editor) changed() {
	if ed.opts.OnChange != nil {
		ed.opts.OnChange()
	}
}

// types tells the app that the user types.
func (ed *editor) types() {
	if ed.opts.OnType != nil {
		ed.opts.OnType()
	}
}

// act notes that the user did something in the text: the marks at the caret
// show from then on.
func (ed *editor) act() {
	if ed.quiet {
		ed.quiet = false
		ed.refresh()
	}
}

// replace replaces the runes from start to end with s, and puts the caret
// after it.
func (ed *editor) replace(start, end int, s string, typing bool) {
	ed.edit(func() { ed.doc.replace(start, end, s, typing) })
}

// edit has fn change the document, and shows the caret where it leaves it.
func (ed *editor) edit(fn func()) {
	before := ed.doc.version
	ed.quiet = false
	ed.doc.lock()
	fn()
	ed.wrote = typed{}
	if ed.writes {
		ed.wrote = typed{version: ed.doc.version, caret: ed.doc.caret}
	}
	ed.doc.unlock()
	ed.affinity = text.Downstream
	ed.hasDesired = false
	ed.reveal, ed.roomy = true, true
	ed.sync()
	if ed.doc.version != before {
		ed.changed()
	}
}

// insert replaces the selection with s, as typing does.
func (ed *editor) insert(s string) {
	if ed.readOnly {
		return
	}
	s = normalizeNewlines(s)
	if s != "\n" {
		ed.placeCaret()
	}
	if ed.unindented(s) {
		return
	}
	a, z := ed.selection()
	one := utf8.RuneCountInString(s) == 1 && s != "\n"
	ed.writes = one
	ed.write(a, z, s, a == z && one)
	ed.writes = false
}

// deleteRange deletes the runes from a to z.
func (ed *editor) deleteRange(a, z int, typing bool) {
	if a != z && !ed.readOnly {
		ed.erase(min(a, z), max(a, z), typing)
	}
}

// erase deletes the runes from a to z, and the marks of what they leave
// empty: what is typed there next reads as they did.
func (ed *editor) erase(a, z int, typing bool) {
	from, to, marks := ed.doc.withMarks(a, z)
	if !marks {
		ed.replace(a, z, "", typing)
		return
	}
	look := ed.typing()
	ed.replace(from, to, "", typing)
	ed.typeAs(look)
}

// commitCompose puts the composition into the text, as part of the step of
// undo its start made, if it made one, and ends the input method's edit.
func (ed *editor) commitCompose() {
	if ed.compose != "" {
		s := ed.compose
		ed.setCompose("", 0)
		ed.imeReplace(ed.caret, ed.caret, s)
	}
	ed.composeSelected = ui.TextInputRange{}
	ed.imeEdit, ed.imeStep, ed.imeCut = false, false, 0
}

// endCompose drops the composition.
func (ed *editor) endCompose() {
	if ed.compose != "" && ed.takeBack() {
		return
	}
	ed.imeCut = 0
	ed.imeEdit, ed.imeStep = false, false
	if ed.compose != "" {
		ed.dropCompose()
		ed.refresh()
	}
}

// editCommand performs an edit command of a menu or a shortcut.
func (ed *editor) editCommand(name string) bool {
	if !ed.canCommand(name) {
		// A key of the editor's all the same, that does nothing now.
		return known(name)
	}
	ed.commitCompose()
	a, z := ed.selection()
	switch name {
	case "copy":
		ed.c.Clipboard().SetData(ed.copied(a, z))
	case "cut":
		if ed.c.Clipboard().SetData(ed.copied(a, z)) == nil {
			ed.deleteRange(a, z, false)
		}
	case "delete":
		ed.deleteRange(a, z, false)
	case "paste", "pasteAndMatchStyle":
		if ed.pasteImages() {
			break
		}
		if s := ed.c.Clipboard().Text(); s != "" {
			ed.placeCaret()
			a, z = ed.selection()
			ed.replace(a, z, normalizeNewlines(s), false)
		}
	case "selectAll":
		ed.setSel(0, ed.text.Len(), text.Downstream)
	case "bold":
		ed.toggle(strong, parser.Strong)
	case "italic":
		ed.toggle(emphasis, parser.Emphasis)
	case "undo", "redo":
		before := ed.doc.version
		if name == "redo" {
			ed.doc.Redo()
		} else {
			ed.doc.Undo()
		}
		ed.sync()
		if ed.doc.version != before {
			ed.changed()
		}
	}
	return true
}

func known(name string) bool {
	switch name {
	case "copy", "cut", "delete", "paste", "pasteAndMatchStyle", "selectAll", "undo", "redo", "bold", "italic":
		return true
	}
	return false
}

// canCommand reports whether an edit command acts now.
func (ed *editor) canCommand(name string) bool {
	switch name {
	case "copy":
		return ed.anchor != ed.caret
	case "selectAll":
		return true
	}
	if ed.readOnly {
		return false
	}
	switch name {
	case "cut", "delete":
		return ed.anchor != ed.caret
	case "paste", "pasteAndMatchStyle":
		return true
	case "bold", "italic":
		return !ed.doc.plain
	case "undo":
		return ed.compose != "" || len(ed.doc.undo) > 0
	case "redo":
		return len(ed.doc.redo) > 0
	}
	return false
}

// Command takes a command of the Edit menu, or Bold or Italic of the Format menu, as ui.TextClient's commander:
// it reports whether it acts now, and does it when run is set.
func (ed *editor) Command(name string, run bool) bool {
	ed.sync()
	if !run || !ed.canCommand(name) {
		return ed.canCommand(name)
	}
	took := ed.editCommand(name)
	ed.act()
	return took
}
