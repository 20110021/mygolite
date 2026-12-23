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
