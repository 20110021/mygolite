package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTableLines(t *testing.T) {
	for _, c := range []struct {
		src  string
		want string // a letter for each line
	}{
		{"上\n\n| a | b |\n|---|--:|\n| 1 | 2 |\n| 3 |\n\n下", "--hdrr--"},
		{"a|b\n-|-", "hd"},
		{"上\na|b\n-|-\n1|2", "-hdr"},
		{"| a | b |", "-"},
		{"- | a |\n  |---|", "--"},
		{"> | a |\n> |---|", "--"},
	} {
		d := NewDocument(c.src)
		got, last := "", 0
		for p := range d.text.ParagraphCount() {
			s, at := d.text.line(p)
			in := readLine(d.parsed(), s, at)
			got += string("-hdr"[in.table])
			if in.last {
				last++
			}
		}
		if got != c.want || last != min(1, strings.Count(c.want, "d")) {
			t.Errorf("%q is %s with %d last lines, want %s", c.src, got, last, c.want)
		}
	}
}

// cells returns what the cells of line p show.
func cells(ed *editor, p int) string {
	var s []string
	for _, c := range ed.view(p, ed.width).cells {
		s = append(s, c.l.Params.Text)
	}
	return strings.Join(s, "/")
}

func TestTableFolds(t *testing.T) {
	src := "上\n\n| 姓名 | **身份** | 年龄 |\n|---|:-:|--:|\n| 林晚 | a\\|b `c` | 27 |\n| 陈渡 | | 9 |\n\n下"
	tt, ed := newTester(t, src, Options{PaddingY: 20})
	for p, want := range map[int]string{2: "姓名/身份/年龄", 3: "", 4: "林晚/a|b c/27", 5: "陈渡//9"} {
		if got := cells(ed, p); got != want {
			t.Errorf("line %d has cells %q, want %q", p, got, want)
		}
	}
	h := func(p int) float32 { return ed.rows[ed.ids[p]].el.LayoutBounds().H }
	if h(3) != 1 {
		t.Errorf("the line under the header is %v high", h(3))
	}
	// Columns line up: the numbers at their right.
	a, b := ed.view(4, ed.width).cells[2], ed.view(5, ed.width).cells[2]
	xa, _, _ := a.l.CaretAt(caretBefore(2))
	xb, _, _ := b.l.CaretAt(caretBefore(1))
	if a.x != b.x || abs32(xa-xb) > 0.1 {
		t.Errorf("the numbers end at %v and %v", a.x+xa, b.x+xb)
	}

	// A click goes to the rune pressed, and shows the source.
	r := ed.rows[ed.ids[4]]
	row := r.el.LayoutBounds()
	c := r.cells[1]
	x, _, _ := c.l.CaretAt(caretBefore(2)) // before b
	tt.ClickAt(ui.Point{X: row.X + r.left + c.x + x, Y: row.Y + row.H/2})
	if got := string([]rune(src)[ed.caret:]); !strings.HasPrefix(got, "b `c`") {
		t.Errorf("a click goes before %q", got)
	}
	was := row.H
	tt.Advance(30 * time.Millisecond)
	tt.Advance(time.Second)
	if h(3) < 10 || h(4) == was || !r.key.source {
		t.Errorf("with the caret in it the lines are %v and %v high", h(3), h(4))
	}
	tt.Type("字")
	tt.Frame()
	if !strings.Contains(ed.doc.Text(), "a\\|字b `c`") {
		t.Errorf("typed into %q", ed.doc.Text())
	}
	// So does the caret at the end of its last line, but not below it.
	end := ed.text.paraStart(6) - 1
	for at, want := range map[int]bool{end: true, end + 1: false} {
		ed.doc.SetSelection(at, at)
		tt.Advance(time.Second)
		if got := ed.view(3, ed.width).key.source; got != want {
			t.Errorf("with the caret at %d the source shows: %v", at-end, got)
		}
	}
	ed.doc.SetSelection(0, 0)
	tt.Advance(time.Second)
	if h(3) != 1 || cells(ed, 4) != "林晚/a|字b c/27" {
		t.Errorf("after the edit: %v high, %q", h(3), cells(ed, 4))
	}
}

func TestTableWidths(t *testing.T) {
	long := strings.Repeat("很长的一段话", 20)
	tt, ed := newTester(t, "上\n\n| 一 | 二 |\n|---|---|\n| 短 | "+long+" |")
	g := ed.view(2, ed.width).key.grid
	if g == nil {
		t.Fatal("no grid")
	}
	if room := ed.column(ed.width); g.total() > room+0.1 || g.total() < room*0.95 {
		t.Errorf("a wide table takes %v of %v", g.total(), room)
	}
	if n := len(ed.view(4, ed.width).cells[1].l.Lines); n < 2 {
		t.Errorf("the long cell has %d lines", n)
	}
	// What has no room, or cells that would not show, stays source.
	many := "|" + strings.Repeat(" 很长的一格 |", 30)
	for _, src := range []string{
		"上\n\n" + many + "\n|" + strings.Repeat("---|", 30),
		"上\n\n| a |\n|---|\n| 1 | 2 |",
	} {
		ed.doc.SetText(src)
		ed.doc.SetSelection(0, 0)
		tt.Advance(time.Second)
		if lv := ed.view(2, ed.width); lv.key.grid != nil || lv.opened() != 1 {
			t.Errorf("%.20q shows as a table", src)
		}
	}
}

// Editing elsewhere does not measure a table again.
func TestTableKept(t *testing.T) {
	tt, ed := newTester(t, "上\n\n| 一 | 二 |\n|---|---|\n| 三 | 四 |")
	g := ed.view(2, ed.width).key.grid
	tt.Type("字")
	tt.Frame()
	if ed.view(2, ed.width).key.grid != g {
		t.Error("the table was measured again")
	}
	ed.doc.Replace(ed.doc.Len()-2, ed.doc.Len()-2, "更长的内容")
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	if now := ed.view(2, ed.width).key.grid; now == g || now.w[1] <= g.w[1] {
		t.Error("the columns did not follow an edit")
	}
}

func TestSearchInTable(t *testing.T) {
	doc := NewDocument("上\n\n| 灯 | 火 |\n|---|---|\n| 灯 | 四 |")
	s := NewSearch(doc)
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() { Editor(doc, Options{Search: s}) }, 600, 400)
	tt.Frame()
	s.SetShown(true)
	s.SetQuery("灯")
	s.Step(1)
	tt.Advance(time.Second)
	if !ed.view(2, ed.width).key.source {
		t.Error("what was found does not show")
	}
}

func BenchmarkTypeByTable(b *testing.B) { benchTable(b, 0) }
func BenchmarkTypeInTable(b *testing.B) { benchTable(b, 30) }

func benchTable(b *testing.B, at int) {
	tt, ed := newTester(b, "上\n\n| 一 | 二 | 三 |\n|---|---|---|\n"+strings.Repeat("| 灯火 | 一点点亮起来 | 27 |\n", 500))
	ed.doc.SetSelection(at, at)
	tt.Advance(time.Second)
	b.ResetTimer()
	for b.Loop() {
		tt.Type("字")
		tt.Frame()
	}
}
