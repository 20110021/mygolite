package livemd

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCodeLines(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string // a letter for each line
	}{
		{"上\n```go\nx\n\ny\n```\n下", "-obbbc-"},
		{"```\n```", "oc"},
		{"~~~\n```\n~~~\n", "obc-"},
		{"上\n```go\nx\n下", "----"}, // not closed
		{"    x", "-"},
		{"上\n\n    x\n\n下", "-----"},
		{"- 一\n  ```\n  x\n  ```", "----"},
		{"> ```\n> x\n> ```", "---"},
		{"```\n# 一\n**二**\n![](a.png)\n```", "obbbc"},
	} {
		d := NewDocument(c.src)
		got := ""
		for p := range d.text.ParagraphCount() {
			s, at := d.text.line(p)
			in := readLine(d.parsed(), s, at)
			got += string("-obc"[in.code])
			if in.code != noCode && (in.heading != 0 || in.image || in.body || len(in.segments) > 1) {
				t.Errorf("line %d of %q reads as more than code", p, c.src)
			}
		}
		if got != c.want {
			t.Errorf("%q is %s, want %s", c.src, got, c.want)
		}
	}
}

func TestCodeFolds(t *testing.T) {
	tt, ed := newTester(t, "上\n```go\nabc\n    de\n```\n下", Options{PaddingY: 20})
	h := func(p int) float32 { return ed.rows[ed.ids[p]].el.LayoutBounds().H }
	size := ed.look.size
	edge := size * (codePadY + codeGap)
	if h(1) != edge || h(4) != edge {
		t.Errorf("the fences take %v and %v, want %v", h(1), h(4), edge)
	}
	open := edge + ed.rows[ed.ids[1]].textH
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if mid := h(1); mid <= edge || mid >= open {
		t.Errorf("a fence goes from %v to %v high at once", edge, mid)
	}
	tt.Advance(time.Second)
	if ed.caretPara() != 1 || h(1) != open || h(4) != open {
		t.Errorf("with the caret at line %d the fences take %v and %v, want %v", ed.caretPara(), h(1), h(4), open)
	}
	ed.doc.SetSelection(0, 0)
	tt.Advance(time.Second)

	// A click in the room above the code is in its first line, one below in
	// its last.
	for _, c := range []struct{ fence, line int }{{1, 2}, {4, 3}} {
		b := ed.rows[ed.ids[c.fence]].el.LayoutBounds()
		tt.ClickAt(ui.Point{X: b.X + 60, Y: b.Y + b.H/2})
		if ed.caretPara() != c.line {
			t.Errorf("a click by fence %d goes to line %d, want %d", c.fence, ed.caretPara(), c.line)
		}
		ed.doc.SetSelection(0, 0)
		tt.Advance(time.Second)
	}
}

func TestCodeKeys(t *testing.T) {
	const down, enter, tab = ui.KeyDown, ui.KeyEnter, ui.KeyTab
	for _, c := range []struct {
		name, src string
		mods      ui.Modifiers
		key       ui.Key
		want      string
	}{
		{"closes a fence", "上\n```go|\n下", 0, enter, "上\n```go\n|\n```\n下"},
		{"closes a long one", "~~~~|", 0, enter, "~~~~\n|\n~~~~"},
		{"closes one before another", "```|\n上\n```go\nx\n```", 0, enter, "```\n|\n```\n上\n```go\nx\n```"},
		{"closes one before a plain one", "```|\n上\n```\nx\n```", 0, enter, "```\n|\n```\n上\n```\nx\n```"},
		{"leaves a whole one", "```go|\nx\n```", 0, enter, "```go\n|\nx\n```"},
		{"leaves text", "``|", 0, enter, "``\n|"},
		{"keeps the spaces", "```\n    x|\n```", 0, enter, "```\n    x\n    |\n```"},
		{"keeps those before the caret", "```\n  |  x\n```", 0, enter, "```\n  \n  |  x\n```"},
		{"tab", "```\na|b\n```", 0, tab, "```\na    |b\n```"},
		{"shift-tab", "```\n      a|b\n```", ui.Shift, tab, "```\n  a|b\n```"},
		{"goes on after it", "```\nx|\n```\n下", 0, down, "```\nx\n```\n下|"},
		{"goes to a new line", "```\nx|\n```", 0, down, "```\nx\n```\n|"},
		{"goes to one from the fence", "```\nx\n```|", 0, down, "```\nx\n```\n|"},
		{"stays in it", "```\nx|\ny\n```", 0, down, "```\nx\ny|\n```"},
	} {
		var src []rune
		at := 0
		for i, r := range []rune(c.src) {
			if r == '|' {
				at = i
				continue
			}
			src = append(src, r)
		}
		for _, in := range []Indent{IndentNone, IndentTyped} {
			tt, ed := newTester(t, string(src))
			ed.doc.SetIndent(in)
			ed.doc.SetSelection(at, at)
			tt.Frame()
			tt.Key(c.mods, c.key)
			tt.Frame()
			r := []rune(ed.doc.Text())
			if got := string(r[:ed.caret]) + "|" + string(r[ed.caret:]); got != c.want {
				t.Errorf("%s: got %q, want %q", c.name, got, c.want)
			}
			if ed.doc.Text() != string(src) {
				ed.doc.Undo()
				if ed.doc.Text() != string(src) || ed.doc.CanUndo() {
					t.Errorf("%s: more than a step of undo", c.name)
				}
			}
		}
	}
	// Lines selected move together.
	tt, ed := newTester(t, "```\na\n\nb\n```")
	ed.doc.SetSelection(4, 8)
	tt.Key(0, tab)
	if got, want := ed.doc.Text(), "```\n    a\n\n    b\n```"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	tt.Key(ui.Shift, tab)
	if got, want := ed.doc.Text(), "```\na\n\nb\n```"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Text after a fence being typed stays text.
func TestCodeTyped(t *testing.T) {
	tt, ed := newTester(t, "\n**粗**")
	for range 3 {
		tt.Type("`")
	}
	tt.Frame()
	if in := ed.codeAt(1); in.code != noCode || ed.codeAt(0).code != noCode {
		t.Error("an open fence makes code")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Type("a")
	tt.Frame()
	if got, want := ed.doc.Text(), "```\na\n```\n**粗**"; got != want || shown(ed, 3) != "粗" {
		t.Errorf("got %q, shown as %q", got, shown(ed, 3))
	}
}

// The search shows the fence it is in.
func TestSearchInFence(t *testing.T) {
	doc := NewDocument("上\n```golang\nx\n```")
	s := NewSearch(doc)
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() { Editor(doc, Options{Search: s}) }, 600, 400)
	tt.Frame()
	s.SetShown(true)
	s.SetQuery("golang")
	s.Step(1)
	tt.Advance(time.Second)
	if lv := ed.view(1, ed.width); lv.opened() != 1 {
		t.Error("what was found does not show")
	}
}
