package livemd

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A document opens as it reads, and shows the marks at its caret once the
// user does something in it.
func TestOpensWithoutMarks(t *testing.T) {
	act := func(key ui.Key, mods ui.Modifiers) func(*ui.Tester, *editor) {
		return func(tt *ui.Tester, _ *editor) { tt.Key(mods, key) }
	}
	for _, c := range []struct {
		name, src string
		act       func(*ui.Tester, *editor)
		want      string // | is the caret
		shows     string // the first line
	}{
		{"right", "# 标题\n文", act(ui.KeyRight, 0), "# 标|题\n文", "# 标题"},
		{"left", "# 标题\n文", act(ui.KeyLeft, 0), "|# 标题\n文", "# 标题"},
		{"backspace", "# 标题\n文", act(ui.KeyBackspace, 0), "|# 标题\n文", "# 标题"},
		{"down", "# 标题\n文", act(ui.KeyDown, 0), "# 标题\n|文", "标题"},
		{"enter", "# 标题\n文", act(ui.KeyEnter, 0), "\n|# 标题\n文", ""},
		{"select", "# 标题\n文", act(ui.KeyRight, ui.Shift), "# 标|题\n文", "# 标题"},
		{"type", "# 标题\n文", func(tt *ui.Tester, _ *editor) { tt.Type("新") }, "# 新|标题\n文", "# 新标题"},
		{"type in bold", "**粗**", func(tt *ui.Tester, _ *editor) { tt.Type("新") }, "新|**粗**", "新**粗**"},
		{"compose", "# 标题", func(_ *ui.Tester, ed *editor) {
			ed.SetMarkedText(nil, "xin", ui.TextInputRange{Start: 3, End: 3})
			ed.ReplaceText(nil, "新")
		}, "# 新|标题", "# 新标题"},
		{"paste", "# 标题", func(tt *ui.Tester, _ *editor) {
			tt.SetClipboard("新")
			tt.Key(ui.Cmd, ui.KeyV)
		}, "# 新|标题", "# 新标题"},
		{"click", "# 标题", func(tt *ui.Tester, ed *editor) {
			at := point(ed, 3)
			b := ed.el.LayoutBounds()
			ev := ui.PointerEvent{Kind: ui.PointerPress, X: at.X - b.X, Y: at.Y - b.Y, Clicks: 1}
			ed.pointer(ev)
			ev.Kind = ui.PointerRelease
			ed.pointer(ev)
		}, "# 标|题", "# 标题"},
		{"the app selects", "# 标题", func(_ *ui.Tester, ed *editor) { ed.doc.SetSelection(0, 0) }, "|# 标题", "# 标题"},
	} {
		tt, ed := newTester(t, c.src)
		if s := shown(ed, 0); s != map[bool]string{true: "粗", false: "标题"}[c.src == "**粗**"] {
			t.Errorf("%s: opens as %q", c.name, s)
		}
		c.act(tt, ed)
		tt.Frame()
		if got := withCaret(ed); got != c.want || shown(ed, 0) != c.shows {
			t.Errorf("%s: %q, which shows as %q; want %q as %q", c.name, got, shown(ed, 0), c.want, c.shows)
		}
		for ed.doc.CanUndo() {
			ed.doc.Undo()
		}
		if got := ed.doc.Text(); got != c.src {
			t.Errorf("%s: undoes to %q", c.name, got)
		}
	}
}

// What the user does elsewhere leaves it as it opened, and so does the file
// being read again.
func TestStaysWithoutMarks(t *testing.T) {
	tt, ed := newTester(t, "# 标题\n文")
	is := func(what, want string) {
		t.Helper()
		tt.Frame()
		if got := shown(ed, 0); got != want {
			t.Errorf("%s: shows %q, want %q", what, got, want)
		}
	}
	tt.Key(ui.Cmd, ui.KeyS)
	is("a key of the app's", "标题")
	tt.SetFocused(false)
	tt.SetFocused(true)
	is("another window and back", "标题")
	ed.doc.SetIndent(IndentAuto)
	is("another indent", "标题")
	ed.doc.SetText("# 新题\n文")
	is("read again", "新题")
	tt.Key(0, ui.KeyRight)
	is("a key", "# 新题")
	ed.doc.SetText("# 又一题")
	is("read again after it", "# 又一题")
}

// A line whose source is folded away has no place for the caret until the
// source shows.
func TestOpensFolded(t *testing.T) {
	for _, src := range []string{"```\n码\n```", "| a |\n|---|\n| b |", "![](a.png)\n文"} {
		tt, ed := newTester(t, src, Options{ImageDirFunc: func() string { return t.TempDir() }})
		lv := ed.rows[ed.ids[0]]
		if lv.key.source || lv.shown.caret >= 0 {
			t.Errorf("%q opens with its source %v, the caret at %d", src, lv.key.source, lv.shown.caret)
		}
		tt.Key(0, ui.KeyLeft)
		tt.Frame()
		if lv := ed.rows[ed.ids[0]]; !lv.key.source || lv.shown.caret != 0 {
			t.Errorf("%q after a key has its source %v, the caret at %d", src, lv.key.source, lv.shown.caret)
		}
	}
}
