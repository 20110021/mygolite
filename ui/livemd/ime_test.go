package livemd

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestGivenUpComposition composes over a selection, gives it up in each way
// a system may, and expects all as it was: the text, the selection the way
// it was made, and the steps of undo.
func TestGivenUpComposition(t *testing.T) {
	mark := func(ed *editor, s string) {
		ed.SetMarkedText(nil, s, ui.TextInputRange{Start: len(s), End: len(s)})
	}
	for name, giveUp := range map[string]func(*editor){
		"empty mark":       func(ed *editor) { mark(ed, "") },
		"empty mark twice": func(ed *editor) { mark(ed, ""); mark(ed, "") },
		"empty commit":     func(ed *editor) { ed.ReplaceText(nil, "") },
		"both":             func(ed *editor) { mark(ed, ""); ed.ReplaceText(nil, "") },
		"unmarked":         func(ed *editor) { mark(ed, ""); ed.UnmarkText() },
		"focus lost":       func(ed *editor) { ed.endCompose() },
	} {
		for _, sel := range [][2]int{{1, 3}, {3, 1}, {5, 6}, {0, 11}} {
			tt, ed := newTester(t, "甲乙丙**丁**\n\n戊己")
			ed.doc.SetSelection(sel[0], sel[1])
			tt.Frame()
			before := marked(ed.doc)
			for range 2 { // composing again does the same
				mark(ed, "n")
				tt.Frame()
				mark(ed, "ni")
				tt.Frame()
				if ed.caret != ed.anchor || ed.doc.Text() == "甲乙丙**丁**\n\n戊己" {
					t.Fatalf("%s %v: composing left %s", name, sel, marked(ed.doc))
				}
				giveUp(ed)
				tt.Frame()
				if got := marked(ed.doc); got != before || ed.anchor != sel[0] || ed.caret != sel[1] || ed.compose != "" {
					t.Fatalf("%s %v: %s became %s (%d to %d), composing %q", name, sel, before, got, ed.anchor, ed.caret, ed.compose)
				}
				if u, r := len(ed.doc.undo), len(ed.doc.redo); u != 0 || r != 0 {
					t.Fatalf("%s %v: %d steps to undo, %d to redo", name, sel, u, r)
				}
			}
			tt.Close()
		}
	}
}

// TestCommitAfterEmptyMark has an input method clear its marked text before
// it commits: the commit replaces the selection all the same, in one step.
func TestCommitAfterEmptyMark(t *testing.T) {
	tt, ed := newTester(t, "甲乙丙丁")
	ed.doc.SetSelection(1, 3)
	tt.Frame()
	ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	ed.SetMarkedText(nil, "", ui.TextInputRange{})
	ed.ReplaceText(nil, "你")
	tt.Frame()
	if got := marked(ed.doc); got != "甲你|丁" {
		t.Fatalf("committed %s", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := marked(ed.doc); got != "甲[乙丙]丁" || len(ed.doc.undo) != 0 {
		t.Fatalf("one undo leaves %s and %d steps", got, len(ed.doc.undo))
	}
}

// TestGivenUpAfterAnotherEdit changes the text while something is composed:
// giving up then undoes nothing, as the last step is another's.
func TestGivenUpAfterAnotherEdit(t *testing.T) {
	tt, ed := newTester(t, "甲乙丙丁")
	ed.doc.SetSelection(1, 3)
	tt.Frame()
	ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	ed.doc.Replace(2, 2, "戊")
	tt.Frame()
	ed.SetMarkedText(nil, "", ui.TextInputRange{})
	tt.Frame()
	if got := ed.doc.Text(); got != "甲丁戊" {
		t.Fatalf("left %q", got)
	}
}
