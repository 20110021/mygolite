package livemd

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func newTester(t testing.TB, src string, options ...Options) (*ui.Tester, *editor) {
	t.Helper()
	return testerOf(t, NewDocument(src), options...)
}

func testerOf(t testing.TB, doc *Document, options ...Options) (*ui.Tester, *editor) {
	t.Helper()
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Editor(doc, options...) })
	}, 600, 400)
	if err := tt.Focus("Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	return tt, ed
}

// shown returns what line p shows.
func shown(ed *editor, p int) string {
	var b strings.Builder
	ed.view(p, ed.width).t.each(func(l *text.Layout, _, _ float32, _ int) { b.WriteString(l.Params.Text) })
	return b.String()
}

func TestMarksShowAtTheCaret(t *testing.T) {
	tt, ed := newTester(t, "# 标题\n前**粗**后 *斜*\n尾")
	for _, c := range []struct {
		caret       int
		title, body string
	}{
		{0, "# 标题", "前粗后 斜"},
		{4, "# 标题", "前粗后 斜"},
		{5, "标题", "前粗后 斜"},
		{6, "标题", "前**粗**后 斜"}, // at its edge
		{9, "标题", "前**粗**后 斜"},
		{11, "标题", "前**粗**后 斜"},
		{12, "标题", "前粗后 斜"},
		{13, "标题", "前粗后 *斜*"},
		{17, "标题", "前粗后 斜"},
	} {
		ed.doc.SetSelection(c.caret, c.caret)
		tt.Frame()
		if a, b := shown(ed, 0), shown(ed, 1); a != c.title || b != c.body {
			t.Errorf("caret at %d shows %q, %q; want %q, %q", c.caret, a, b, c.title, c.body)
		}
	}
	ed.doc.SetSelection(8, 8)
	tt.SetFocused(false)
	tt.Frame()
	if got := shown(ed, 1); got != "前粗后 斜" {
		t.Errorf("without the focus shows %q", got)
	}
}

// The arrows go through every rune of the source, both ways.
func TestArrowsGoThroughMarks(t *testing.T) {
	src := "# a **b**\n前**粗**后`c`***x***\n\n尾"
	tt, ed := newTester(t, src)
	ed.doc.SetSelection(0, 0) // the marks there show
	tt.Frame()
	n := ed.text.Len()
	for i := 0; i <= n; i++ {
		if ed.caret != i {
			t.Fatalf("right: caret at %d, want %d", ed.caret, i)
		}
		tt.Key(0, ui.KeyRight)
	}
	for i := n; i >= 0; i-- {
		if ed.caret != i {
			t.Fatalf("left: caret at %d, want %d", ed.caret, i)
		}
		tt.Key(0, ui.KeyLeft)
	}
}

// display and undisplay are each other's inverse over what shows.
func TestDisplay(t *testing.T) {
	tt, ed := newTester(t, "尾\n# a **b** `c` d\n**x**")
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	for p := range ed.text.ParagraphCount() {
		lv := ed.view(p, ed.width)
		for d := 0; d <= lv.displayLen(); d++ {
			if got := lv.display(lv.undisplay(d)); got != d {
				t.Errorf("line %d: %d shows at %d", p, d, got)
			}
		}
	}
	// A heading's start is after its prefix.
	if got := ed.view(1, ed.width).undisplay(0); got != 2 {
		t.Errorf("a heading starts at %d", got)
	}
}

func point(ed *editor, i int) ui.Point {
	p := ed.text.paraAt(i)
	lv := ed.view(p, ed.width)
	b := lv.el.LayoutBounds()
	x, y, h := ed.caretAt(lv, lv.display(i-ed.text.paraStart(p)), text.Downstream)
	return ui.Point{X: b.X + lv.left + x, Y: b.Y + lv.above + y + h/2}
}

// A click goes where the text was as it was pressed, and the marks there
// show once it is released.
func TestClick(t *testing.T) {
	_, ed := newTester(t, "尾\n前面**粗体字**后面")
	at := point(ed, 7) // 粗|体
	b := ed.el.LayoutBounds()
	ev := ui.PointerEvent{Kind: ui.PointerPress, X: at.X - b.X, Y: at.Y - b.Y, Clicks: 1}
	ed.pointer(ev)
	if ed.caret != 7 || shown(ed, 1) != "前面粗体字后面" {
		t.Fatalf("pressed: caret %d, %q", ed.caret, shown(ed, 1))
	}
	ev.Kind = ui.PointerRelease
	ed.pointer(ev)
	if ed.caret != 7 || shown(ed, 1) != "前面**粗体字**后面" {
		t.Fatalf("released: caret %d, %q", ed.caret, shown(ed, 1))
	}
}

func TestTyping(t *testing.T) {
	tt, ed := newTester(t, "")
	for _, r := range "# 标题" {
		tt.Type(string(r))
	}
	tt.Key(0, ui.KeyEnter)
	for _, r := range "写**粗**" {
		tt.Type(string(r))
	}
	if got := ed.doc.Text(); got != "# 标题\n写**粗**" {
		t.Fatalf("typed %q", got)
	}
	if shown(ed, 0) != "标题" || shown(ed, 1) != "写**粗**" {
		t.Fatalf("shows %q, %q", shown(ed, 0), shown(ed, 1))
	}
	tt.Type("字")
	if shown(ed, 1) != "写粗字" {
		t.Fatalf("shows %q", shown(ed, 1))
	}
	// Backspace takes the runes of the source.
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if got := ed.doc.Text(); got != "# 标题\n写**粗*" {
		t.Fatalf("deleted: %q", got)
	}
	tt.Key(0, ui.KeyTab)
	if got := ed.doc.Text(); got != "# 标题\n写**粗*\t" {
		t.Fatalf("tab: %q", got)
	}
}

func TestComposition(t *testing.T) {
	tt, ed := newTester(t, "前**粗**后")
	ed.doc.SetSelection(4, 4) // in the strong text, at its end
	tt.Frame()
	tt.Compose("ni hao", 6)
	tt.Frame()
	if got := shown(ed, 0); got != "前**粗ni hao**后" || ed.doc.Text() != "前**粗**后" {
		t.Fatalf("composing shows %q, the text %q", got, ed.doc.Text())
	}
	r, ok := ed.MarkedRange()
	if !ok || r != (platform.TextRange{Start: 4, End: 10}) {
		t.Fatalf("marked %+v %v", r, ok)
	}
	a, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: 4, End: 4})
	z, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: 10, End: 10})
	if z.X <= a.X {
		t.Fatalf("the candidates' window goes from %v to %v", a.X, z.X)
	}
	for u := 0; u <= 13; u++ {
		// Every place maps to a point and back.
		b, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: u, End: u})
		if got, _ := ed.IndexForPoint(ui.Point{X: b.X + 0.1, Y: b.Y + b.H/2}); got != u {
			t.Errorf("unit %d is at %v, where %d is", u, b.X, got)
		}
	}
	tt.Type("你好")
	if got := ed.doc.Text(); got != "前**粗你好**后" || ed.caret != 6 {
		t.Fatalf("committed %q, caret %d", got, ed.caret)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := ed.doc.Text(); got != "前**粗**后" {
		t.Fatalf("one undo leaves %q", got)
	}
	// In place of a selection: the deletion and the commit are one step.
	ed.doc.SetSelection(0, 6)
	tt.Frame()
	tt.Compose("wo", 2)
	tt.Type("我")
	if got := ed.doc.Text(); got != "我后" {
		t.Fatalf("over the selection: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := ed.doc.Text(); got != "前**粗**后" {
		t.Fatalf("one undo leaves %q", got)
	}
}

func TestCompositionBesideHiddenMarks(t *testing.T) {
	tt, ed := newTester(t, "**a** 中 **b**")
	ed.doc.SetSelection(7, 7)
	tt.Frame()
	tt.Compose("x y", 1)
	tt.Frame()
	if got := shown(ed, 0); got != "a 中x y b" {
		t.Fatalf("shows %q", got)
	}
	lv := ed.view(0, ed.width)
	if at, n := lv.composed(); at != 3 || n != 3 {
		t.Fatalf("composed at %d, %d long", at, n)
	}
	for u := 0; u <= 16; u++ {
		b, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: u, End: u})
		got, _ := ed.IndexForPoint(ui.Point{X: b.X + 0.1, Y: b.Y + b.H/2})
		if c, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: got, End: got}); c.X != b.X {
			t.Errorf("unit %d at %v reads as %d at %v", u, b.X, got, c.X)
		}
	}
}

func TestReadOnly(t *testing.T) {
	tt, ed := newTester(t, "a**b**", Options{ReadOnly: true})
	ed.doc.SetSelection(3, 3)
	tt.Frame()
	tt.Type("x")
	tt.Key(0, ui.KeyBackspace)
	if ed.doc.Text() != "a**b**" || shown(ed, 0) != "ab" {
		t.Fatalf("%q shows %q", ed.doc.Text(), shown(ed, 0))
	}
}

func TestClipboard(t *testing.T) {
	tt, ed := newTester(t, "前**粗**后")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Key(0, ui.KeyRight)
	tt.Key(ui.Cmd, ui.KeyV)
	if got := ed.doc.Text(); got != "前**粗**后前**粗**后" {
		t.Fatalf("pasted %q", got)
	}
}

// Lines keep their ids, and so their rows, as those around them change.
func TestLinesKeepIDs(t *testing.T) {
	_, ed := newTester(t, "a\nb\nc")
	ids := slices.Clone(ed.ids)
	check := func(what string, want ...int) {
		t.Helper()
		ed.sync()
		if len(ed.ids) != len(want) || len(ed.ids) != ed.text.ParagraphCount() {
			t.Fatalf("%s: %d ids, %d lines", what, len(ed.ids), ed.text.ParagraphCount())
		}
		for i, k := range want {
			if k >= 0 && ed.ids[i] != ids[k] || k < 0 && slices.Contains(ids, ed.ids[i]) {
				t.Fatalf("%s: line %d has another's id", what, i)
			}
		}
	}
	ed.doc.Replace(2, 2, "\n") // before b
	check("a line before", 0, -1, 1, 2)
	ed.doc.Undo()
	check("undone", 0, 1, 2)
	ed.doc.Replace(3, 3, "x\ny") // in b
	check("a line after", 0, 1, -1, 2)
	ed.doc.Replace(1, 6, "")
	check("joined", 0, 2)
}

// A fence changes how the lines after it read.
func TestFence(t *testing.T) {
	tt, ed := newTester(t, "\n**a**")
	if shown(ed, 1) != "a" {
		t.Fatalf("shows %q", shown(ed, 1))
	}
	ed.doc.SetSelection(0, 0)
	tt.Type("```")
	tt.Frame()
	if shown(ed, 1) != "**a**" {
		t.Fatalf("in code shows %q", shown(ed, 1))
	}
}

func TestThemeColors(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, c := range []struct {
		theme         Theme
		text, heading style.Color
	}{
		{Theme{}, defaultTheme.Text, defaultTheme.Text},
		{Theme{Text: red}, red, red},
		{Theme{Heading: red}, defaultTheme.Text, red},
	} {
		lk := look{Theme: c.theme.resolve(), size: 16}
		for level, want := range []style.Color{c.text, c.heading} {
			if r, _ := lk.run(0, level, false); r.color != want || !want.IsSet() {
				t.Errorf("%+v: level %d is %v, want %v", c.theme, level, r.color, want)
			}
		}
	}
}

// book returns Markdown of about n runes, as a novel is.
func book(n int) string {
	var b strings.Builder
	for i, k := 0, 0; k < n; i++ {
		p := "他抬起头，看见**远处的灯火**一点点亮起来，像是有人在*很慢很慢地*说话。风从河面上吹过来，带着潮湿的气味，谁也没有再开口。夜色把街道压得很低，只有`钟声`还在响。\n\n"
		if i%60 == 0 {
			p = fmt.Sprintf("## 第%d章\n\n", i/60+1)
		}
		b.WriteString(p)
		k += len([]rune(p))
	}
	return b.String()
}

// Typing in a long document lays out and paints one line.
func TestBudgetTyping(t *testing.T) {
	tt, ed := newTester(t, book(200_000))
	at := ed.text.paraStart(ed.text.ParagraphCount()/2&^1) + 3
	ed.doc.SetSelection(at, at)
	tt.Frame()
	tt.Type("字")
	for range 5 { // too few to wrap the line, which moves those below
		before := ed.stats
		tt.Type("字")
		if laid, painted := ed.stats.laid-before.laid, ed.stats.painted-before.painted; laid != 1 || painted != 1 {
			t.Fatalf("a key lays out %d lines and paints %d", laid, painted)
		}
	}
}

func BenchmarkType(b *testing.B) {
	for _, c := range []struct {
		name, src string
	}{
		{"10k", book(10_000)}, {"100k", book(100_000)}, {"1M", book(1_000_000)},
		{"line10k", strings.ReplaceAll(book(10_000), "\n", "")}, {"line100k", strings.ReplaceAll(book(100_000), "\n", "")},
	} {
		b.Run(c.name, func(b *testing.B) {
			tt, ed := newTester(b, c.src, Options{FontSize: 16, LineHeight: 1.8})
			at := ed.text.paraStart(ed.text.ParagraphCount()/2&^1) + 3
			if strings.HasPrefix(c.name, "line") {
				at = ed.text.Len() / 2
			}
			ed.doc.SetSelection(at, at)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("字")
			}
		})
	}
}

func BenchmarkArrow(b *testing.B) {
	tt, ed := newTester(b, book(1_000_000))
	at := ed.text.Len() / 2
	ed.doc.SetSelection(at, at)
	tt.Frame()
	for b.Loop() {
		tt.Key(0, ui.KeyRight)
	}
}
