package livemd

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// 「 is what indents a paragraph in the sources of these tests.
func wide(s string) string   { return strings.ReplaceAll(s, "「", typedIndent) }
func narrow(s string) string { return strings.ReplaceAll(s, typedIndent, "「") }

func TestTypedIndentKeys(t *testing.T) {
	const shift = ui.Shift
	for _, c := range []struct {
		src  string
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{"|他说", 0, ui.KeyTab, "「|他说"},
		{"|", 0, ui.KeyTab, "「|"},
		{"「|他说", 0, ui.KeyTab, "「|他说"}, // once is enough
		{"他|说", 0, ui.KeyTab, "他\t|说"},
		{" |他说", 0, ui.KeyTab, "「|他说"},
		{"他说\n\n|他说", 0, ui.KeyTab, "他说\n\n「|他说"},
		{"# |一", 0, ui.KeyTab, "# \t|一"},
		{"- 一\n- |二", 0, ui.KeyTab, "- 一\n  - |二"},
		{"```\n|x\n```", 0, ui.KeyTab, "```\n    |x\n```"},
		{"「他|说", shift, ui.KeyTab, "他|说"},
		{"\t他|说", shift, ui.KeyTab, "他|说"},
		{"他|说", shift, ui.KeyTab, "他|说"},

		{"「他说|", 0, ui.KeyEnter, "「他说\n「|"},
		{"「他|说", 0, ui.KeyEnter, "「他\n「|说"},
		{"他说|", 0, ui.KeyEnter, "他说\n|"},
		{"「他说\n「|", 0, ui.KeyEnter, "「他说\n\n「|"},
		{"\t他说|", 0, ui.KeyEnter, "\t他说\n「|"},
		{"「他说|", shift, ui.KeyEnter, "「他说\n|"},
		{"# 一|", 0, ui.KeyEnter, "# 一\n|"},
		{"「\"a| b\"", 0, ui.KeyEnter, "「\"a\n「|b\""},

		{"「|他说", 0, ui.KeyBackspace, "|他说"},
		{"他\n「|", 0, ui.KeyBackspace, "他\n|"},
		{"「他|说", 0, ui.KeyBackspace, "「|说"},
		{"「他|\n「说", 0, ui.KeyDelete, "「他|说"},
		{"他|\n说", 0, ui.KeyDelete, "他|说"},

		{"「|他说", 0, ui.KeyLeft, "「|他说"},
		{"一\n「|他说", 0, ui.KeyLeft, "一|\n「他说"},
		{"一|\n「他说", 0, ui.KeyRight, "一\n「|他说"},
		{"|\n「他说", 0, ui.KeyDown, "\n「|他说"},
		{"「他说\n|", 0, ui.KeyUp, "「|他说\n"},
		{"「他说|", 0, ui.KeyHome, "「|他说"},
	} {
		src, at := caretOf(wide(c.src))
		tt, ed := newTester(t, src)
		ed.doc.SetIndent(IndentTyped)
		ed.doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(c.mods, c.key)
		tt.Frame()
		if got := narrow(withCaret(ed)); got != c.want {
			t.Errorf("%q key %v %v\n got %q\nwant %q", c.src, c.mods, c.key, got, c.want)
		}
		if ed.doc.CanUndo() {
			if ed.doc.Undo(); ed.doc.text.String() != src || ed.doc.caret != at || ed.doc.CanUndo() {
				t.Errorf("%q key %v undoes to %q, caret %d", c.src, c.key, narrow(ed.doc.text.String()), ed.doc.caret)
			}
		}
	}
}

// A marker typed where a paragraph would start makes what it does at the
// start of a line.
func TestTypedIndentMarkers(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"- a", "- a"}, {"1. a", "1. a"}, {"## a", "## a"}, {"> a", "> a"}, {"```", "```"},
		{"a - b", "「a - b"}, {"-a", "「-a"}, {"#a b", "「#a b"}, {"1.5 b", "「1.5 b"}, {"`a`", "「`a`"},
	} {
		tt, ed := newTester(t, "")
		ed.doc.SetIndent(IndentTyped)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		for _, r := range c.typed {
			tt.Type(string(r))
		}
		if got := narrow(ed.text.String()); got != c.want {
			t.Errorf("typing %q gives %q, want %q", c.typed, got, c.want)
		}
	}
}

func TestIndentSelectedParagraphs(t *testing.T) {
	src := "# 章\n一\n\n\t二\n- 项\n三\n四"
	tt, ed := newTester(t, src)
	ed.doc.SetIndent(IndentTyped)
	ed.doc.SetSelection(0, strings.Count(src[:strings.Index(src, "\n- ")], "")-1)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got, want := narrow(ed.text.String()), "# 章\n「一\n\n\t二\n- 项\n三\n四"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if got, want := narrow(ed.text.String()), "# 章\n一\n\n二\n- 项\n三\n四"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	ed.doc.Undo()
	ed.doc.Undo()
	if got := ed.doc.text.String(); got != src {
		t.Errorf("undoes to %q", got)
	}
}

// start returns where the first rune of line p that is not blank shows.
func startOf(ed *editor, p int) float32 {
	lv := ed.view(p, ed.width)
	r := []rune(lv.info.text)
	i := 0
	for i < len(r) && strings.ContainsRune(" \t\u3000", r[i]) {
		i++
	}
	x, _, _ := ed.caretAt(lv, lv.display(i), text.Downstream)
	return x
}

func TestAutoIndent(t *testing.T) {
	long := strings.Repeat("一段很长的文字，", 20)
	src := long + "\n\n「有\n\t有\n  有\n# 章\n- 项\n  续\n> 引\n```\n码\n\n```\n| a |\n|---|\n\n**粗**"
	src = wide(src)
	tt, ed := newTester(t, src, Options{FontSize: 16})
	ed.doc.SetSelection(1, 1)
	tt.Frame()
	version, undo := ed.doc.text.String(), len(ed.doc.undo)
	ed.doc.SetIndent(IndentAuto)
	tt.Frame()
	if ed.doc.text.String() != version || len(ed.doc.undo) != undo || ed.doc.Indent() != IndentAuto {
		t.Error("the text changed")
	}
	const in = 2 * 16
	for p, want := range []float32{in, in, in, in, in, 0, -1, -1, -1, 0, 0, 0, 0, 0, 0, in, in} {
		if want < 0 {
			continue
		}
		if x := startOf(ed, p); abs32(x-want) > 0.6 {
			t.Errorf("line %d, %q, starts at %v, want %v", p, ed.view(p, ed.width).info.text, x, want)
		}
	}
	lv := ed.view(0, ed.width)
	s, _, y, _ := lv.t.line(lv.t.positionAt(0, 1e6))
	if x, _, _ := lv.t.caretAt(caretBefore(s)); y == 0 || x != 0 {
		t.Errorf("the second line starts at %v", x)
	}
	for d := range 60 {
		x, y, h := ed.caretAt(lv, d, text.Downstream)
		if got := lv.t.positionAt(x, y+h/2).Index; got != d {
			t.Errorf("%d is hit as %d", d, got)
		}
	}
	// Tab at the start does nothing, and Enter only starts a line.
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if ed.text.String() != src {
		t.Error("Tab changed the text")
	}
	tt.Key(0, ui.KeyEnter)
	if ed.text.String() != "\n"+src || abs32(startOf(ed, 0)-in) > 0.6 {
		t.Errorf("Enter gives a line at %v", startOf(ed, 0))
	}
	ed.doc.SetIndent(IndentNone)
	tt.Frame()
	if x := startOf(ed, 0); x != 0 {
		t.Errorf("without an indent a line starts at %v", x)
	}
}

// Setting it lays out every line in view again, and marks no edit.
func TestSetIndentIsNoEdit(t *testing.T) {
	edits := 0
	tt, ed := newTester(t, "一\n二\n\n\t三", Options{FontSize: 16, OnChange: func() { edits++ }})
	ids := append([]uint64(nil), ed.ids...)
	ed.doc.SetIndent(IndentAuto)
	tt.Frame()
	for p, id := range ed.ids {
		if id != ids[p] {
			t.Fatal("the rows were made anew")
		}
		if lv := ed.rows[id]; lv.key.indent != IndentAuto {
			t.Errorf("line %d was not laid out", p)
		}
	}
	if edits != 0 || ed.doc.CanUndo() {
		t.Error("it was an edit")
	}
	if md := ed.doc.parsed(); md.Block(md.Len()-1).Kind != parser.Paragraph {
		t.Error("a paragraph a tab indents is code")
	}
	if ed.doc.SetIndent(IndentNone); ed.doc.parsed().Block(ed.doc.parsed().Len()-1).Kind != parser.CodeBlock {
		t.Error("it is not code without an indent")
	}
}

func TestIndentRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	parts := []string{"「", "「", "\t", "    ", " ", "\n", "\n", "\n\n", "字", "a b", "- ", "1. ", "> ", "# ", "```\n", "**x**", "`", "\r"}
	keys := []ui.Key{ui.KeyEnter, ui.KeyEnter, ui.KeyTab, ui.KeyTab, ui.KeyBackspace, ui.KeyDelete, ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome}
	for range 200 {
		var b strings.Builder
		for range 2 + rng.IntN(16) {
			b.WriteString(wide(parts[rng.IntN(len(parts))]))
		}
		tt, ed := newTester(t, b.String())
		src := ed.doc.text.String()
		for range 14 {
			switch rng.IntN(8) {
			case 0:
				ed.doc.SetIndent(Indent(rng.IntN(3)))
			case 1:
				at := rng.IntN(ed.text.Len() + 1)
				ed.doc.SetSelection(at, rng.IntN(ed.text.Len()+1))
			case 2:
				tt.Type(strings.Trim(parts[rng.IntN(len(parts))], "「\r\n\t") + "x")
			default:
				tt.Key([]ui.Modifiers{0, 0, ui.Shift}[rng.IntN(3)], keys[rng.IntN(len(keys))])
				if err := tt.Focus("Markdown"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			d := ed.doc
			whole := parser.New(d.extensions())
			whole.Set(d.text.String())
			for p := range d.text.ParagraphCount() {
				s, at := d.text.line(p)
				if got, want := readLine(d.parsed(), s, at), readLine(whole, s, at); !got.same(want) {
					t.Fatalf("%q line %d edited reads %+v, whole %+v", d.text.String(), p, got, want)
				}
			}
		}
		for ed.doc.CanUndo() {
			ed.doc.Undo()
		}
		if got := ed.doc.text.String(); got != src {
			t.Fatalf("%q undoes to %q", src, got)
		}
	}
}

func TestTidyIndents(t *testing.T) {
	const mixed = "第一章 灯塔\n\n    一\n　二\n\t三\n　　四\n 五\n　　\n六\n\n# 标题\n\n- 项\n  续\n\n> 　　引\n\n```\n    码\n```\n\n| a |\n|---|\n|　b |\n"
	const rest = "六\n\n# 标题\n\n- 项\n  续\n\n> 　　引\n\n```\n    码\n```\n\n| a |\n|---|\n|　b |\n"
	for _, c := range []struct {
		in        Indent
		src, want string
		n         int
	}{
		{IndentTyped, mixed, "第一章 灯塔\n\n　　一\n　　二\n　　三\n　　四\n　　五\n\n" + rest, 4},
		{IndentAuto, mixed, "第一章 灯塔\n\n一\n二\n三\n四\n五\n\n" + rest, 5},
		// Four spaces are code there.
		{IndentNone, "上\n\n    码\n\n　　一", "上\n\n    码\n\n一", 1},
		// What the spaces keep from being something else stays.
		{IndentAuto, "　　一\n　　---\n　　二\n\n　　- 三\n\n　　1. 四\n\n　　# 五\n\n　　六", "一\n　　---\n二\n\n　　- 三\n\n　　1. 四\n\n　　# 五\n\n六", 3},
		{IndentAuto, "　　a|b\n　　-|-\n\n　　一", "　　a|b\n　　-|-\n\n一", 1},
		{IndentTyped, "　　一\n\n二", "　　一\n\n二", 0},
		{IndentTyped, "", "", 0},
		{IndentAuto, "一\n　　\n二", "一\n\n二", 0},
	} {
		d := NewDocument(c.src)
		d.SetIndent(c.in)
		n, changed := d.TidyIndents()
		if got := d.Text(); got != c.want || n != c.n || changed != (c.src != c.want) {
			t.Errorf("%v: %q\n becomes %q, %d, %v\n    want %q, %d", c.in, c.src, got, n, changed, c.want, c.n)
		}
		if changed {
			if d.Undo(); d.Text() != c.src || d.CanUndo() {
				t.Errorf("one undo gives %q", d.Text())
			}
		} else if d.CanUndo() {
			t.Error("an undo of nothing")
		}
	}
}

func TestTidySelection(t *testing.T) {
	d := NewDocument("  一\n  二\n  三\n  四")
	d.SetIndent(IndentTyped)
	d.SetSelection(d.text.paraStart(3), 7) // of the second line, to the start of the last
	if n, _ := d.TidyIndents(); n != 2 || d.Text() != "  一\n　　二\n　　三\n  四" {
		t.Errorf("%d: %q", n, d.Text())
	}
	if a, z := d.Selection(); a != d.text.paraStart(3) || z != 7 {
		t.Errorf("selected %d, %d", a, z)
	}
	// The caret stays by its text, and the indent it is to write after.
	d = NewDocument("    一二\n　　")
	d.SetIndent(IndentTyped)
	for _, c := range [][2]int{{5, 3}, {2, 2}, {0, 2}} {
		d.SetSelection(c[0], c[0])
		d.TidyIndents()
		if _, got := d.Selection(); got != c[1] {
			t.Errorf("the caret at %d goes to %d, want %d", c[0], got, c[1])
		}
		d.Undo()
	}
	d.SetSelection(d.Len(), d.Len())
	if d.TidyIndents(); d.Text() != "　　一二\n　　" {
		t.Errorf("the line of the caret is %q", d.Text())
	}
}

func BenchmarkTidyIndents(b *testing.B) {
	src := strings.Repeat("    船上的人不多，她在本子里记了一张表，写到第三行，灯灭了。\n\n", 30000)
	for b.Loop() {
		d := NewDocument(src)
		d.SetIndent(IndentTyped)
		if n, _ := d.TidyIndents(); n != 30000 {
			b.Fatal(n)
		}
	}
}
