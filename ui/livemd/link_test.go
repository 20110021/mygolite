package livemd

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wordMod is what has keys act by words.
var wordMod = map[bool]ui.Modifiers{true: ui.Alt, false: ui.Ctrl}[platform.MacKeys]

func TestLink(t *testing.T) {
	var opened []string
	src := "见[安装说明](docs/a.md)一节\n\n| 甲 | 乙 |\n|---|---|\n| 一 | [二二](u) |\n\n尾"
	tt, ed := newTester(t, src, Options{FontSize: 16, LineHeight: 1.8,
		OnLink:   func(to string) { opened = append(opened, to) },
		LinkMenu: func(m *ui.Menu, to string) { m.Item("Open " + to) }})
	defer tt.Close()
	tt.SetScale(2)
	end := ed.doc.Len()
	ed.doc.SetSelection(end, end)
	settle(tt)
	if got := shown(ed, 0); got != "见安装说明一节" {
		t.Fatalf("it shows %q", got)
	}
	row := ed.rows[ed.ids[0]]
	place := func(a, b int) ui.Rect { // display runes of the first line
		r, box := row.t.selection(a, b)[0], row.el.LayoutBounds()
		return ui.Rect{X: box.X + row.left + r.X, Y: box.Y + row.above + r.Y, W: r.W, H: r.H}
	}
	middle := func(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }
	// There is a line under its text and nothing else's.
	im := tt.Image()
	under := func(r ui.Rect) int { return inkIn(im, ui.Rect{X: r.X, Y: r.Y + r.H/2 + 9, W: r.W, H: 5}, 2) }
	if a, b := under(place(1, 5)), under(place(5, 7)); a < 200 || b > 10 {
		t.Errorf("under a link are %d pixels, under the text after it %d", a, b)
	}
	// The pointer is a hand over it with Cmd held, as that is pressed too.
	tt.MoveTo(middle(place(2, 3)))
	if c := tt.Cursor(); c != style.CursorText {
		t.Errorf("over it the cursor is %v", c)
	}
	tt.HoldModifiers(ui.Cmd)
	if c := tt.Cursor(); c != style.CursorPointer {
		t.Errorf("with Cmd the cursor is %v", c)
	}
	tt.HoldModifiers(0)
	if c := tt.Cursor(); c != style.CursorText {
		t.Errorf("without it again the cursor is %v", c)
	}
	// Cmd and a click open it, and leave the caret.
	click := func(p ui.Point) {
		tt.Press(p, ui.Cmd)
		tt.Release(p)
		tt.Frame()
	}
	click(middle(place(2, 3)))
	if !slices.Equal(opened, []string{"docs/a.md"}) || ed.caret != end || ed.dragging {
		t.Fatalf("it opened %q, the caret at %d", opened, ed.caret)
	}
	// In a table too.
	lv := ed.rows[ed.ids[4]]
	b, c := lv.el.LayoutBounds(), lv.cells[1]
	click(ui.Point{X: b.X + lv.left + c.x + 10, Y: b.Y + lv.above + c.y + 10})
	if !slices.Equal(opened, []string{"docs/a.md", "u"}) {
		t.Errorf("in a table it opened %q", opened)
	}
	// Not let go of elsewhere, nor beside it.
	opened = nil
	tt.Press(middle(place(2, 3)), ui.Cmd)
	tt.MoveTo(middle(place(6, 7)))
	tt.Release(middle(place(6, 7)))
	click(middle(place(6, 7)))
	if len(opened) != 0 {
		t.Errorf("it opened %q", opened)
	}
	// A right-click has the app's items first.
	tt.RightClickAt(middle(place(2, 3)))
	tt.Frame()
	if m := tt.Menu(); len(m) < 5 || m[0] != "Open docs/a.md" {
		t.Errorf("the menu has %q", m)
	}
	tt.CloseMenu()
	ed.doc.SetSelection(end, end)
	settle(tt)
	tt.RightClickAt(middle(place(6, 7)))
	tt.Frame()
	if m := tt.Menu(); len(m) == 0 || slices.Contains(m, "Open docs/a.md") {
		t.Errorf("beside it the menu has %q", m)
	}
	tt.CloseMenu()
	// A click alone has the caret there, and its source shows.
	ed.doc.SetSelection(end, end)
	settle(tt)
	tt.ClickAt(middle(place(2, 3)))
	settle(tt)
	if got := shown(ed, 0); got != "见[安装说明](docs/a.md)一节" {
		t.Errorf("clicked, it shows %q", got)
	}
}

// Beside a link the caret leaves it as it is; within it, its source shows.
func TestLinkEdges(t *testing.T) {
	const src = "看见[灯火](https://a.com/x)一点"
	const closed, open = "看见灯火一点", src
	tt, ed := newWriter(t, src, 24) // 一|点
	defer tt.Close()
	is := func(what string, caret int, show string) {
		t.Helper()
		tt.Frame()
		if got := shown(ed, 0); ed.caret != caret || got != show {
			t.Fatalf("%s: the caret is at %d and it shows %q, want %d and %q", what, ed.caret, got, caret, show)
		}
	}
	is("at first", 24, closed)
	tt.Key(0, ui.KeyLeft)
	is("left", 23, closed)
	tt.Key(0, ui.KeyLeft)
	is("left into it", 5, open)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	is("to its start", 3, open)
	tt.Key(0, ui.KeyLeft)
	is("out of it", 2, closed)
	tt.Key(0, ui.KeyLeft)
	is("on", 1, closed)
	tt.Key(0, ui.KeyRight)
	is("back", 2, closed)
	tt.Key(0, ui.KeyRight)
	is("into it again", 3, open)
	// Words are those that show.
	ed.moveTo(24, 0, false)
	tt.Key(wordMod, ui.KeyLeft)
	if got := shown(ed, 0); got != closed {
		t.Errorf("a word left it shows %q, the caret at %d", got, ed.caret)
	}
	// A click at the edge of its text goes beside it, or within it when on it.
	ed.moveTo(0, 0, false)
	settle(tt)
	row := ed.rows[ed.ids[0]]
	b, r := row.el.LayoutBounds(), row.t.selection(2, 4)[0]
	y := b.Y + row.above + r.Y + r.H/2
	tt.ClickAt(ui.Point{X: b.X + row.left + r.X + r.W + 2, Y: y})
	is("clicked after it", 23, closed)
	settle(tt)
	tt.ClickAt(ui.Point{X: b.X + row.left + r.X + r.W - 2, Y: y})
	is("clicked at its end", 5, open)
}

func TestLinkEdgeEdits(t *testing.T) {
	for _, c := range []struct {
		src  string
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{"看[灯火](u)|一", 0, ui.KeyBackspace, "看[灯](u)|一"},
		{"看[灯](u)|一", 0, ui.KeyBackspace, "看|一"},
		{"看[灯火](u)一|", 0, ui.KeyBackspace, "看[灯火](u)|"},
		{"看|[灯火](u)一", 0, ui.KeyDelete, "看|[火](u)一"},
		{"看|[灯](u)一", 0, ui.KeyDelete, "看|一"},
		{"看|[灯火](u)一", 0, ui.KeyBackspace, "|[灯火](u)一"},
		{"[灯火](u)|一", 0, ui.KeyDelete, "[灯火](u)|"},
		{"[a **bc**](u)|", 0, ui.KeyBackspace, "[a **b**](u)|"},
		{"[a **b**](u)|", 0, ui.KeyBackspace, "[a ](u)|"},
		{"|[**b** a](u)", 0, ui.KeyDelete, "|[ a](u)"},
		{"[**b**](u)|", 0, ui.KeyBackspace, "|"},
		{"[`ab`](u)|", 0, ui.KeyBackspace, "[`a`](u)|"},
		{"[e\u0301x](u)|", 0, ui.KeyBackspace, "[e\u0301](u)|"},
		{"[a](u)[b](v)|", 0, ui.KeyBackspace, "[a](u)|"},
		{"[ab](u)|[cd](v)", 0, ui.KeyBackspace, "[a](u)|[cd](v)"},
		{"[ab](u)|[cd](v)", 0, ui.KeyDelete, "[ab](u)|[d](v)"},
		{"[two words](u)|", wordMod, ui.KeyBackspace, "[two ](u)|"},
		{"[two words](u), |", wordMod, ui.KeyBackspace, "[two ](u)|"},
		{"|, [two words](u)", wordMod, ui.KeyDelete, "|[ words](u)"},
		{"a [word](u)|", wordMod, ui.KeyBackspace, "a |"},
		{"<https://a.b>| c", 0, ui.KeyBackspace, "<https://a.>| c"},
		{"**[ab](u)**| c", 0, ui.KeyBackspace, "**[ab](u)*| c"}, // its marks show
	} {
		src := strings.Replace(c.src, "|", "", 1)
		at := len([]rune(c.src[:strings.Index(c.src, "|")]))
		tt, ed := newWriter(t, src, at)
		tt.Key(c.mods, c.key)
		tt.Frame()
		r := []rune(ed.doc.Text())
		if got := string(r[:ed.caret]) + "|" + string(r[ed.caret:]); got != c.want {
			t.Errorf("%q becomes %q, want %q", c.src, got, c.want)
		}
		ed.doc.Undo()
		tt.Frame()
		if got := ed.doc.Text(); got != src {
			t.Errorf("undone, %q is %q", c.src, got)
		}
		tt.Close()
	}
}

// What is typed beside a link is no part of it. One whose end has just been
// typed shows until the caret goes, for the user to put it right.
func TestLinkTyped(t *testing.T) {
	tt, ed := newWriter(t, "看[灯](u)一", 7)
	defer tt.Close()
	tt.Type("了")
	tt.Frame()
	if got := ed.doc.Text(); got != "看[灯](u)了一" || shown(ed, 0) != "看灯了一" {
		t.Fatalf("typed after it, it is %q and shows %q", got, shown(ed, 0))
	}
	ed.doc.SetText("看[灯](u")
	ed.moveTo(ed.doc.Len(), 0, false)
	tt.Type(")")
	tt.Frame()
	if got := shown(ed, 0); got != "看[灯](u)" {
		t.Errorf("as it ends it shows %q", got)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := ed.doc.Text(); got != "看[灯](u" {
		t.Errorf("its end deleted, it is %q", got)
	}
	tt.Type(")")
	tt.Type("。")
	tt.Frame()
	if got := shown(ed, 0); got != "看灯。" {
		t.Errorf("typed on, it shows %q", got)
	}
}

// The search shows the source of the link it is in, from its first mark on.
func TestSearchInLink(t *testing.T) {
	const src = "看[灯火](sea)一"
	for query, want := range map[string]string{"[灯": src, "看[": src, "sea": src, ")一": src, "灯火": "看灯火一"} {
		doc := NewDocument(src)
		s := NewSearch(doc)
		var ed *editor
		madeEditor = func(e *editor) { ed = e }
		tt := ui.NewTester(func() { Editor(doc, Options{Search: s}) }, 600, 400)
		madeEditor = nil
		tt.Frame()
		s.SetShown(true)
		s.SetQuery(query)
		s.Step(1)
		tt.Frame()
		if got := shown(ed, 0); got != want {
			t.Errorf("at %q it shows %q, want %q", query, got, want)
		}
		tt.Close()
	}
}

// Down from a link goes to the line below as it is once the link has closed,
// not to where the text that was there moves.
func TestDownFromLink(t *testing.T) {
	const address = "https://example.com/a/long/way.html"
	const head = "长网址放在句子中间：他抬头看见[远处的灯火"
	at := len([]rune(head))
	line := func(ed *editor) (p, n int, x float32) { // the caret's, and which of its lines
		p = ed.caretPara()
		lv := ed.view(p, ed.width)
		x, y, h := ed.caretIn(p, lv)
		return p, int((y + h/2) / ed.look.rowHeight()), x
	}
	tail := "](" + address + ")一点点亮起来，风从河面上吹过来，楼下的门响了一声。"
	tt, ed := newWriter(t, head+tail+"\n\n尾行也有一些字，比那一处还要长一点，好让光标回到原来的地方", at)
	defer tt.Close()
	_, _, x := line(ed)
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if p, n, x1 := line(ed); p != 0 || n != 1 || x1 > x+1 || strings.Contains(shown(ed, 0), "http") {
		t.Errorf("down goes to line %d of %d, at %v from %v, showing %q", n, p, x1, x, shown(ed, 0))
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	if p, n, x1 := line(ed); p != 2 || n != 0 || x1 < x-16 || x1 > x+16 {
		t.Errorf("then down goes to line %d of %d, at %v from %v", n, p, x1, x)
	}
	// Without a line left below, it goes to the next paragraph.
	short := head + "](" + address + ")一点点亮起来"
	tt2, ed2 := newWriter(t, short+"\n尾", at)
	defer tt2.Close()
	for k := 0; ed2.caretPara() == 0; k++ {
		b := ed2.text.byteOf(ed2.caret)
		if in := b > strings.Index(short, "[") && b < strings.Index(short, "一点"); !in || k > 4 {
			t.Fatalf("down goes to %d, beside the link in its line", ed2.caret)
		}
		tt2.Key(0, ui.KeyDown)
		tt2.Frame()
	}
	// From the last line of all, to its end.
	tt3, ed3 := newWriter(t, "看[灯火](u)一点", 3)
	defer tt3.Close()
	tt3.Key(0, ui.KeyDown)
	if ed3.caret != ed3.doc.Len() {
		t.Errorf("down from the last line goes to %d", ed3.caret)
	}
	// The selection goes there too.
	ed.moveTo(at, 0, false)
	settle(tt)
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if _, n, _ := line(ed); n != 1 || ed.anchor != at {
		t.Errorf("selecting down goes to line %d, from %d", n, ed.anchor)
	}
}
