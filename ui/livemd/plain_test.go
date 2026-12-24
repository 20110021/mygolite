package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// plainTester is newTester with plain text, which is never parsed.
func plainTester(t testing.TB, src string, options ...Options) (*ui.Tester, *editor) {
	t.Helper()
	d := NewDocument(src)
	d.SetPlain(true)
	tt, ed := testerOf(t, d, options...)
	t.Cleanup(func() {
		if d.plain && d.md != nil {
			t.Error("plain text was parsed")
		}
	})
	return tt, ed
}

// everything has a line of each kind Markdown knows.
const everything = `---
title: 夜航
---
# 标题
第一章
======
**粗** *斜* ~~删~~ 5*3*2 _旧_
- 项
  1. 项
- [ ] 事
> 引
***
![](a.png)
[链](https://example.com)
| a | b |
|---|---|
| c | d |
` + "```go\n    码\n```\n" + `
    四格
<b>标</b> &amp; \*
尾`

func TestPlainShowsTheSource(t *testing.T) {
	tt, ed := plainTester(t, everything, Options{FontSize: 16, LineHeight: 1.8, ImageDirFunc: func() string { return "/none" }})
	for i, r := range []rune(everything) {
		if ed.caret != i {
			t.Fatalf("right: the caret is at %d, want %d", ed.caret, i)
		}
		if r == '\n' || i == 0 {
			p := ed.caretPara()
			lv := ed.view(p, ed.width)
			if s, _ := ed.text.line(p); shown(ed, p) != s {
				t.Errorf("%q shows as %q", s, shown(ed, p))
			}
			if first := ed.view(0, ed.width); lv.h != first.h || lv.left != first.left || lv.above != first.above {
				t.Errorf("line %d is %v high at %v, %v; the first %v at %v, %v", p, lv.h, lv.left, lv.above, first.h, first.left, first.above)
			}
			for _, r := range lv.runs {
				if r.color != ed.look.Text {
					t.Errorf("line %d has %v", p, r.color)
				}
			}
		}
		tt.Key(0, ui.KeyRight)
	}
}

// The keys write what is typed, and nothing of Markdown's.
func TestPlainKeys(t *testing.T) {
	for _, c := range []struct {
		src  string
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{"- 一|", 0, ui.KeyEnter, "- 一\n|"},
		{"1. 一|\n2. 二", 0, ui.KeyEnter, "1. 一\n|\n2. 二"},
		{"> 引|", 0, ui.KeyEnter, "> 引\n|"},
		{"- |", 0, ui.KeyEnter, "- \n|"},
		{"```|", 0, ui.KeyEnter, "```\n|"},
		{"**粗|**", 0, ui.KeyEnter, "**粗\n|**"},
		{"- |一", 0, ui.KeyBackspace, "-|一"},
		{"**|粗**", 0, ui.KeyBackspace, "*|粗**"},
		{"**粗|**", 0, ui.KeyBackspace, "**|**"},
		{"一|二", ui.Cmd, ui.KeyB, "一|二"},
		{"一|二", ui.Cmd, ui.KeyI, "一|二"},
		{"- 一\n- |二", 0, ui.KeyTab, "- 一\n- \t|二"},
		{"- 一\n|- 二", 0, ui.KeyTab, "- 一\n「|- 二"},
		{"```\n|码\n```", 0, ui.KeyTab, "```\n「|码\n```"},
		{"「- 一|", 0, ui.KeyEnter, "「- 一\n「|"},
		{"「|# 一", 0, ui.KeyBackspace, "|# 一"},
		{"    # 一|", ui.Shift, ui.KeyTab, "# 一|"},
		{"一|\n「- 二", 0, ui.KeyDelete, "一|- 二"},
		{"一\n「|- 二", 0, ui.KeyLeft, "一|\n「- 二"},
	} {
		src, at := caretOf(wide(c.src))
		tt, ed := plainTester(t, src)
		ed.doc.SetIndent(IndentTyped)
		ed.doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(c.mods, c.key)
		tt.Frame()
		if got := narrow(withCaret(ed)); got != c.want {
			t.Errorf("%q key %v %v\n got %q\nwant %q", c.src, c.mods, c.key, got, c.want)
		}
	}
	// Markers do not take the indent away.
	for _, s := range []string{"- a", "1. a", "## a", "> a", "```", "**a** b"} {
		tt, ed := plainTester(t, "")
		ed.doc.SetIndent(IndentTyped)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		for _, r := range s {
			tt.Type(string(r))
		}
		if got := narrow(ed.text.String()); got != "「"+s {
			t.Errorf("typing %q gives %q", s, got)
		}
	}
}

// Bold and Italic are of Markdown alone.
func TestPlainCommands(t *testing.T) {
	_, ed := plainTester(t, "一二三")
	ed.doc.SetSelection(1, 2)
	for _, name := range []string{"bold", "italic"} {
		if ed.Command(name, false) || ed.Command(name, true) || ed.text.String() != "一二三" {
			t.Errorf("%s acts on plain text: %q", name, ed.text.String())
		}
	}
	if !ed.Command("copy", false) {
		t.Error("nothing to copy")
	}
	ed.doc.SetPlain(false)
	if !ed.Command("bold", true) || ed.text.String() != "一**二**三" {
		t.Errorf("Markdown again, bold gives %q", ed.text.String())
	}
}

func TestPlainTakesNoImages(t *testing.T) {
	got := 0
	tt, ed := plainTester(t, "一\n二", Options{OnImages: func(Images) { got++ }})
	at := ui.Point{X: 100, Y: 20}
	if tt.DragFiles(at) || ed.gap != -1 {
		t.Error("plain text would take a file")
	}
	tt.DropFiles(at, "/a.png")
	files, err := transfer.FileData(t.TempDir() + "/a.png")
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(files)
	tt.Key(ui.Cmd, ui.KeyV)
	ed.doc.InsertImages(ed.doc.CaretPlace(), "a.png")
	if s := ed.text.String(); got != 0 || strings.Contains(s, "![") {
		t.Errorf("%d images given, the text is %q", got, s)
	}
	ed.doc.SetPlain(false)
	tt.Frame()
	if !tt.DragFiles(at) {
		t.Error("Markdown takes no file")
	}
	tt.DropFiles(at, "/a.png")
	ed.doc.SetPlain(true)
	tt.Frame()
	if tt.DragFiles(at); got != 1 {
		t.Errorf("%d images given, want 1", got)
	}
}

func TestPlainCount(t *testing.T) {
	for _, c := range []struct {
		src, part string // all of src without part
		want      Count
	}{
		{"", "", Count{}},
		{"他抬起头。\n\n　　“走吧。”\n", "", Count{10, 4, 2}},
		{"# 夜航\n正文", "", Count{4, 0, 2}},
		{"5*3*2", "", Count{1, 0, 1}},
		{"见un**believ**able", "", Count{2, 0, 1}},
		{"[灯火](https://example.com)", "", Count{3, 0, 1}},
		{"<b>灯</b>", "", Count{3, 0, 1}},
		{"&amp;", "", Count{1, 0, 1}},
		{"一二\n三四\n五六", "二\n三", Count{2, 0, 2}},
		{"一二\n三四\n五六", "\n三四\n", Count{2, 0, 1}},
		{"hello", "ell", Count{1, 0, 1}},
	} {
		d := NewDocument(c.src)
		d.SetPlain(true)
		at, n := 0, d.Len()
		if c.part != "" {
			at, n = len([]rune(c.src[:strings.Index(c.src, c.part)])), len([]rune(c.part))
		}
		if got := d.Count(at, at+n); got != c.want {
			t.Errorf("%q of %q has %+v, want %+v", c.part, c.src, got, c.want)
		}
	}
	// Lines beyond one batch of the text's.
	d := NewDocument(strings.Repeat("一，二\n", 100_000))
	d.SetPlain(true)
	if got := d.Count(0, d.Len()); got != (Count{300_000, 100_000, 100_000}) {
		t.Errorf("a long text has %+v", got)
	}
}

// Going from one to the other shows at once, and leaves the text, the
// selection and the history of undo as they are.
func TestSetPlain(t *testing.T) {
	tt, ed := newTester(t, "尾\n# 题\n前**粗**后")
	d := ed.doc
	d.SetSelection(0, 0)
	tt.Type("新")
	reads := func(plain bool, title, body string) {
		t.Helper()
		tt.Frame()
		if a, b := shown(ed, 1), shown(ed, 2); d.Plain() != plain || a != title || b != body {
			t.Errorf("plain %v shows %q, %q; want %q, %q", d.Plain(), a, b, title, body)
		}
		if _, caret := d.Selection(); d.Text() != "新尾\n# 题\n前**粗**后" || caret != 1 || !d.CanUndo() {
			t.Errorf("plain %v: the text is %q, the caret at %d", plain, d.Text(), caret)
		}
	}
	reads(false, "题", "前粗后")
	n := d.Count(0, d.Len())
	h := ed.view(1, ed.width).h
	d.SetPlain(true)
	reads(true, "# 题", "前**粗**后")
	if got := ed.view(1, ed.width).h; got >= h {
		t.Errorf("a heading is %v high, as text %v", h, got)
	}
	d.SetPlain(false)
	reads(false, "题", "前粗后")
	if got := d.Count(0, d.Len()); got != n {
		t.Errorf("counts %+v, was %+v", got, n)
	}
	d.Undo()
	if d.Text() != "尾\n# 题\n前**粗**后" {
		t.Errorf("undoes to %q", d.Text())
	}
}

func TestPlainIndent(t *testing.T) {
	// Every line that has text is a paragraph.
	tt, ed := plainTester(t, "一\n# 二\n- 三")
	at := startOf(ed, 0)
	ed.doc.SetIndent(IndentAuto)
	tt.Frame()
	for p := range 3 {
		if got := startOf(ed, p); got <= at {
			t.Errorf("line %d starts at %v, unindented lines at %v", p, got, at)
		}
	}
	const src = "    一\n　二\n　　- 三\n\t# 四\n　　\n五\n　　a|b\n　　-|-"
	for _, c := range []struct {
		in   Indent
		want string
		n    int
	}{
		{IndentTyped, "　　一\n　　二\n　　- 三\n　　# 四\n\n五\n　　a|b\n　　-|-", 3},
		{IndentAuto, "一\n二\n- 三\n# 四\n\n五\na|b\n-|-", 6},
		{IndentNone, "一\n二\n- 三\n# 四\n\n五\na|b\n-|-", 6},
	} {
		d := NewDocument(src)
		d.SetPlain(true)
		d.SetIndent(c.in)
		if n, changed := d.TidyIndents(); n != c.n || !changed || d.Text() != c.want {
			t.Errorf("%v: %d, %v, %q\nwant %d, %q", c.in, n, changed, d.Text(), c.n, c.want)
		}
		if d.Undo(); d.Text() != src || d.CanUndo() || d.md != nil {
			t.Errorf("one undo gives %q", d.Text())
		}
	}
}

// Whatever is done, the lines show what the text has.
func TestPlainRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	parts := []string{"「", "\t", "    ", "\n", "\n\n", "字", "a b", "- ", "1. ", "> ", "# ", "```\n", "**x**", "`", "|a|\n|-|\n", "![](a.png)\n"}
	keys := []ui.Key{ui.KeyEnter, ui.KeyEnter, ui.KeyTab, ui.KeyBackspace, ui.KeyBackspace, ui.KeyDelete, ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown}
	for range 150 {
		var b strings.Builder
		for range 2 + rng.IntN(14) {
			b.WriteString(wide(parts[rng.IntN(len(parts))]))
		}
		tt, ed := plainTester(t, b.String(), Options{ImageDirFunc: func() string { return "/none" }})
		for range 14 {
			d := ed.doc
			switch rng.IntN(7) {
			case 0:
				d.SetIndent(Indent(rng.IntN(3)))
			case 1:
				d.SetSelection(rng.IntN(ed.text.Len()+1), rng.IntN(ed.text.Len()+1))
			case 2:
				s := strings.Trim(parts[rng.IntN(len(parts))], "「\n\t") + "x"
				r := []rune(d.text.String())
				a, z := min(d.anchor, d.caret), max(d.anchor, d.caret)
				tt.Type(s)
				if got, want := d.text.String(), string(r[:a])+s+string(r[z:]); got != want {
					t.Fatalf("typing %q gives %q, want %q", s, got, want)
				}
			default:
				tt.Key([]ui.Modifiers{0, 0, ui.Shift}[rng.IntN(3)], keys[rng.IntN(len(keys))])
				if err := tt.Focus("Markdown"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			for p := range ed.text.ParagraphCount() {
				if s, _ := ed.text.line(p); shown(ed, p) != s {
					t.Fatalf("%q shows as %q", s, shown(ed, p))
				}
			}
		}
		for ed.doc.CanUndo() {
			ed.doc.Undo()
		}
		if got := ed.doc.text.String(); got != b.String() {
			t.Fatalf("%q undoes to %q", b.String(), got)
		}
	}
}

// Opening a document, up to its first frame.
func BenchmarkOpen(b *testing.B) {
	for _, n := range []int{100_000, 1_000_000, 5_000_000} {
		src := book(n)
		for _, plain := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/plain=%v", n, plain), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					d := NewDocument(src)
					d.SetPlain(plain)
					tt, _ := testerOf(b, d, Options{FontSize: 16, LineHeight: 1.8})
					tt.Close()
				}
			})
		}
	}
}
