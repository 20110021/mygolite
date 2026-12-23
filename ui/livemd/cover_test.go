package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// matchAt returns where the match the search is at shows in the editor.
func matchAt(t *testing.T, ed *editor) ui.Rect {
	t.Helper()
	i := ed.caretPara()
	lv := ed.rows[ed.ids[i]]
	if lv == nil {
		t.Fatal("the match is out of view")
	}
	for _, m := range ed.found(i, lv) {
		if m.current {
			r, b, eb := lv.t.selection(m.start, m.end)[0], lv.el.LayoutBounds(), ed.el.LayoutBounds()
			return ui.Rect{X: b.X + lv.left + r.X - eb.X, Y: b.Y + lv.above + r.Y - eb.Y, W: r.W, H: r.H}
		}
	}
	t.Fatal("no match shows")
	return ui.Rect{}
}

func TestMatchUnderCover(t *testing.T) {
	const w, h = 300, 90
	line := strings.Repeat("字", 24)
	for _, c := range []struct {
		name, src string
		moves     bool
	}{
		{"right", line + "灯\n" + strings.Repeat("字\n", 60), true},
		{"second line", line + "\n" + line + "灯\n" + strings.Repeat("字\n", 60), true},
		{"short", line + "灯", true},
		{"heading", "# " + strings.Repeat("字", 13) + "灯\n字", true},
		{"quote", "> " + line + "灯\n字", true},
		{"left", "灯" + line + "\n字", false},
		{"below", line + "\n\n\n\n" + line + "灯\n字", false},
	} {
		doc := NewDocument(c.src)
		s := NewSearch(doc)
		cover := ui.NewSignal(false)
		var ed *editor
		madeEditor = func(e *editor) { ed = e }
		tt := ui.NewTester(func() {
			Editor(doc, Options{FontSize: 16, LineHeight: 1.8, PaddingX: 32, PaddingY: 32, Search: s, CoverFunc: func() (float32, float32) {
				if cover.Get() {
					return w, h
				}
				return 0, 0
			}})
		}, 600, 400)
		madeEditor = nil
		tt.Advance(time.Second)
		top := ed.rows[ed.ids[0]].el.LayoutBounds().Y + ed.rows[ed.ids[0]].above
		firstY := func() float32 {
			lv := ed.rows[ed.ids[0]]
			return lv.el.LayoutBounds().Y + lv.above
		}
		cover.Set(true)
		s.SetShown(true)
		tt.Advance(time.Second)
		if firstY() != top {
			t.Errorf("%s: the text moved with no match", c.name)
		}
		s.SetQuery("灯")
		tt.Frame()
		if y := firstY(); c.moves && (y <= top || ed.cover.space == ed.cover.want) {
			t.Errorf("%s: the text jumps by %v", c.name, y-top)
		}
		tt.Advance(time.Second)
		m := matchAt(t, ed)
		if m.X+m.W > 600-w && m.Y < h {
			t.Errorf("%s: the match at %+v is covered", c.name, m)
		}
		if moved := firstY() != top; moved != c.moves {
			t.Errorf("%s: the text moved by %v", c.name, firstY()-top)
		}
		s.SetShown(false)
		cover.Set(false)
		tt.Advance(time.Second)
		if y := firstY(); y != top {
			t.Errorf("%s: the text is %v off after", c.name, y-top)
		}
		tt.Close()
	}
}
