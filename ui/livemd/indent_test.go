package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestTabInLists(t *testing.T) {
	const tab, back = ui.Modifiers(0), ui.Shift
	for _, c := range []struct {
		src  string
		mods ui.Modifiers
		want string
	}{
		{"- a\n- b|", tab, "- a\n  - b|"},
		{"- a\n- |", tab, "- a\n  - |"},
		{"- a\n|- b", tab, "- a\n  |- b"},
		{"- a\n-| b", tab, "- a\n  -| b"},
		{"- a\n  |- b", back, "- a\n|- b"},
		{"- a|\n- b", tab, "- a|\n- b"}, // nothing to be under
		{"- a\n  - b\n- c|", tab, "- a\n  - b\n  - c|"},
		{"- a\n    * b\n- c|", tab, "- a\n    * b\n    * c|"},
		{"- a\n- b|\n  - c\n\n  d\n- e", tab, "- a\n  - b|\n    - c\n\n    d\n- e"},
		{"- a\n\n- b|", tab, "- a\n\n  - b|"},
		{"1. a\n2. b|\n3. c\n4. d", tab, "1. a\n   1. b|\n2. c\n3. d"},
		{"1. a\n   1. x\n2. b|\n3. c", tab, "1. a\n   1. x\n   2. b|\n2. c"},
		{"1. a\n   - x\n2. b|", tab, "1. a\n   - x\n   - b|"},
		{"10. a\n11. b|\n    b", tab, "10. a\n    1. b|\n       b"},
		{"> - a\n> - b|\n>   c", tab, "> - a\n>   - b|\n>     c"},
		{"- a\n- b\n  c|", tab, "- a\n  - b\n    c|"},
		{"- a\n- ```\n  x|\n  ```", tab, "- a\n- ```\n  x\t|\n  ```"},
		{"- a\n- ```|\n  x\n    y\n  ```", tab, "- a\n  - ```|\n    x\n      y\n    ```"},
		{"a|", tab, "a\t|"},
		{"\t- a\n\t- b|", tab, "\t- a\n\t- b\t|"}, // code
		{"- a\n\t- b\n\t- c|", tab, "- a\n\t- b\n\t  - c|"},
		{"- a\n\t- b\n- c|", tab, "- a\n\t- b\n\t- c|"},

		{"- a\n  - b|", back, "- a\n- b|"},
		{"- a\n  - |", back, "- a\n- |"},
		{"- a|", back, "- a|"},
		{"- a\n  - b|\n    - x\n  - c\n- d", back, "- a\n- b|\n  - x\n  - c\n- d"},
		{"1. a\n   - b|\n   - c\n2. d\n3. e", back, "1. a\n2. b|\n   - c\n3. d\n4. e"},
		{"1. a\n   1. b|\n   2. c\n   3. d", back, "1. a\n2. b|\n   1. c\n   2. d"},
		{"9. a\n   - b|\n     b\n   - c\n10. d", back, "9. a\n10. b|\n    b\n    - c\n11. d"},
		{"8. a\n   - b|\n9. d\n   d", back, "8. a\n9. b|\n10. d\n    d"},
		{"> - a\n>   - b|", back, "> - a\n> - b|"},
		{"- a\n\t- b|\n\t\t- c", back, "- a\n- b|\n    - c"},
		{"9. a\n   - b|\n\n   p\n10. c", back, "9. a\n10. b|\n\n    p\n11. c"},
		{"- - a|", back, "- - a|"},
	} {
		src, at := caretOf(c.src)
		tt, ed := newTester(t, src)
		ed.doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(c.mods, ui.KeyTab)
		tt.Frame()
		if got := withCaret(ed); got != c.want {
			t.Errorf("%q mods %v\n got %q\nwant %q", c.src, c.mods, got, c.want)
		}
		if ed.doc.CanUndo() {
			if ed.doc.Undo(); ed.doc.text.String() != src || ed.doc.caret != at || ed.doc.CanUndo() {
				t.Errorf("%q undoes to %q, caret %d", c.src, ed.doc.text.String(), ed.doc.caret)
			}
			ed.doc.Redo()
			tt.Frame()
			if got := withCaret(ed); got != c.want {
				t.Errorf("%q redoes to %q", c.src, got)
			}
		}
	}
}

func TestTabMovesSelectedItems(t *testing.T) {
	src := "1. a\n2. b\n3. c\n   - x\n4. d"
	tt, ed := newTester(t, src)
	a, z := strings.Index(src, "b"), strings.Index(src, "x")
	ed.doc.SetSelection(a, z)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got, want := ed.text.String(), "1. a\n   1. b\n   2. c\n      - x\n2. d"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := ed.text.Slice(ed.anchor, ed.caret).String(); got != "b\n   2. c\n      - " {
		t.Errorf("selected %q", got)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if got := ed.text.String(); got != src {
		t.Errorf("back out %q", got)
	}
	// Whole lines stay selected whole.
	ed.doc.SetSelection(strings.Index(src, "2."), strings.Index(src, "4."))
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := ed.text.Slice(ed.anchor, ed.caret).String(); got != "   1. b\n   2. c\n      - x\n" {
		t.Errorf("lines selected %q", got)
	}
	// Items of two lists, in one step of undo.
	src = "- a\n  - p\n  - x\n- b"
	tt, ed = newTester(t, src)
	ed.doc.SetSelection(strings.Index(src, "x"), len(src))
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got, want := ed.text.String(), "- a\n  - p\n    - x\n  - b"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if ed.doc.Undo(); ed.doc.text.String() != src || ed.doc.CanUndo() {
		t.Errorf("undoes to %q", ed.doc.text.String())
	}
}

// outline writes the items' depths and first lines, without markers.
func outline(d *Document) (string, int) {
	md := d.parsed()
	var b strings.Builder
	n := 0
	for i := range md.Len() {
		switch md.Block(i).Kind {
		case parser.Item:
			n++
		case parser.Paragraph:
			for k := range md.LineCount(i) {
				s, _ := md.Line(i, k)
				fmt.Fprintf(&b, "%s|", strings.TrimSpace(s))
			}
		}
	}
	return b.String(), n
}

// Whatever the lists, Tab and Shift+Tab leave as many items, with the text
// they had, and nested lists whose numbers go on one by one do after.
func TestTabRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	id := 0
	var list func(b *strings.Builder, quote, in string, depth int)
	list = func(b *strings.Builder, quote, in string, depth int) {
		kind, from := rng.IntN(4), 1+rng.IntN(2)*8
		if depth > 0 {
			from = 1
		}
		for k := range 1 + rng.IntN(4) {
			m := []string{"- ", "* ", fmt.Sprintf("%d. ", from+k), fmt.Sprintf("%d) ", from+k)}[kind]
			id++
			fmt.Fprintf(b, "%s%s%st%d\n", quote, in, m, id)
			deeper := in + strings.Repeat(" ", len(m))
			if rng.IntN(5) == 0 {
				fmt.Fprintf(b, "%s%su%d\n", quote, deeper, id)
			}
			if depth < 3 && rng.IntN(2) == 0 {
				list(b, quote, deeper, depth+1)
			}
			if rng.IntN(6) == 0 {
				fmt.Fprintf(b, "%s\n%s%sp%d\n", quote, quote, deeper, id)
			}
		}
	}
	for range 250 {
		var b strings.Builder
		list(&b, []string{"", "> "}[rng.IntN(2)], "", 0)
		src := strings.TrimSuffix(b.String(), "\n")
		tt, ed := newTester(t, src)
		text, n := outline(ed.doc)
		for range 6 {
			at := rng.IntN(ed.text.Len() + 1)
			to := at
			if rng.IntN(3) == 0 {
				to = rng.IntN(ed.text.Len() + 1)
			}
			ed.doc.SetSelection(at, to)
			tt.Frame()
			mods := []ui.Modifiers{0, ui.Shift}[rng.IntN(2)]
			before := ed.text.String()
			if !ed.indent(mods != 0) {
				continue
			}
			if text2, n2 := outline(ed.doc); text2 != text || n2 != n {
				t.Fatalf("%v from %d to %d of\n%s\ngives\n%s\n%d items %s\nwere %d %s", mods, at, to, before, ed.text.String(), n2, text2, n, text)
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

// The marker slides with its text.
func TestTabSlides(t *testing.T) {
	tt, ed := newTester(t, "- a\n- b")
	ed.doc.SetSelection(7, 7)
	settle(tt)
	x := ed.view(1, ed.width).t.(*hungText).x
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	lv := ed.view(1, ed.width)
	if to := lv.t.(*hungText).x; lv.turn == nil || to <= x || lv.turn.in.x != x-to {
		t.Fatalf("from %v to %v: %+v", x, to, lv.turn)
	}
	if dx := lv.turn.part(lv.displayLen() - 1).dx.x; dx != lv.turn.in.x {
		t.Errorf("the text slides from %v, the marker from %v", dx, lv.turn.in.x)
	}
	settle(tt)
	if lv.turn != nil {
		t.Error("the line did not come to rest")
	}
}
