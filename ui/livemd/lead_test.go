package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// levelsOf writes the lead of each line of src: the levels, each its kind
// and its part of the source, a capital where it starts, and the body.
func levelsOf(src string) string {
	d := NewDocument(src)
	var out []string
	for p := range d.text.ParagraphCount() {
		s, at := d.text.line(p)
		info := readLine(d.parsed(), s, at)
		var b strings.Builder
		from := 0
		for _, l := range info.levels {
			kind := "i"
			if l.quote {
				kind = "q"
			}
			if l.starts {
				kind = strings.ToUpper(kind)
			}
			fmt.Fprintf(&b, "%s(%s)", kind, s[from:l.end])
			from = l.end
		}
		out = append(out, b.String()+s[from:])
	}
	return strings.Join(out, "\n")
}

func TestLevels(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"- a\n- b", "I(- )a\nI(- )b"},
		{"- ", "I(- )"},
		{"-", "I(-)"},
		{"1. a\n   b\nc", "I(1. )a\ni(   )b\ni()c"},
		{"- a\n  - b\n    - c", "I(- )a\ni(  )I(- )b\ni(  )i(  )I(- )c"},
		{"- a\n    * b", "I(- )a\ni(    )I(* )b"},
		{"-\ta\n\t- b", "I(-\t)a\ni(\t)I(- )b"},
		{"- - a", "I(- )I(- )a"},
		{"> a\n> b\nc\n\nd", "Q(> )a\nQ(> )b\nq()c\n\nd"},
		{"> a\n> \n>\n\n> ", "Q(> )a\nQ(> )\nQ(>)\n\nQ(> )"},
		{">a\n>> b", "Q(>)a\nQ(>)Q(> )b"},
		{"> - a\n>   b", "Q(> )I(- )a\nQ(> )i(  )b"},
		{"- > a\n  > b", "I(- )Q(> )a\ni(  )Q(> )b"},
		{"- a\n\n  b", "I(- )a\n\ni(  )b"},
		{"- a\n\nb", "I(- )a\n\nb"},
		{"-      code", "I(- )     code"},
		{"- ```\n  - x\n  ```", "I(- )```\ni(  )- x\ni(  )```"},
		{"```\n- a\n> b\n```", "```\n- a\n> b\n```"},
		{"-a\n+b\n1.c", "-a\n+b\n1.c"},
		{"---\n- a", "---\nI(- )a"},
	} {
		if got := levelsOf(c.src); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}

// caretOf returns src without its |, and where that is.
func caretOf(src string) (string, int) {
	a, b, _ := strings.Cut(src, "|")
	return a + b, len([]rune(a))
}

func withCaret(ed *editor) string {
	r := []rune(ed.text.String())
	return string(r[:ed.caret]) + "|" + string(r[ed.caret:])
}

func TestEnterAndBackspaceInLists(t *testing.T) {
	enter, back := ui.KeyEnter, ui.KeyBackspace
	for _, c := range []struct {
		src  string
		key  ui.Key
		want string
	}{
		{"a|b", enter, "a\n|b"},
		{"- a|", enter, "- a\n- |"},
		{"* 一|二", enter, "* 一\n* |二"},
		{"- a| b", enter, "- a\n- |b"},
		{"1. a|", enter, "1. a\n2. |"},
		{"9) a|", enter, "9) a\n10) |"},
		{"1. a|\n2. b\n3. c", enter, "1. a\n2. |\n3. b\n4. c"},
		{"1. a|\n2. b\n5. c", enter, "1. a\n2. |\n3. b\n5. c"},
		{"8. a|\n9. b\n   b", enter, "8. a\n9. |\n10. b\n    b"},
		{"- [x] a|", enter, "- [x] a\n- [ ] |"},
		{"> a|", enter, "> a\n> |"},
		{"> - a|", enter, "> - a\n> - |"},
		{"- > a|", enter, "- > a\n  > |"},
		{"- a\n  - b|", enter, "- a\n  - b\n  - |"},
		{"- a\n  b|", enter, "- a\n  b\n  |"},
		{"- ```|", enter, "- ```\n  |"},
		{"> ```\n> |\n> ```", enter, "> ```\n> \n> |\n> ```"},
		{"|- a", enter, "\n|- a"},
		// Leaving.
		{"- |", enter, "|"},
		{"- a\n- |", enter, "- a\n\n|"},
		{"- a\n\n- |", enter, "- a\n\n|"},
		{"- [x] a\n- [ ] |", enter, "- [x] a\n\n|"},
		{"- a\n  - b\n  - |", enter, "- a\n  - b\n- |"},
		{"1. a\n   - b\n   - |\n2. c", enter, "1. a\n   - b\n2. |\n3. c"},
		{"> a\n> |", enter, "> a\n\n|"},
		{"> - a\n> - |", enter, "> - a\n>\n> |"},
		{"- |a", back, "|a"},
		{"- a\n- |b", back, "- a\n\n|b"},
		{"- a\n  - |b", back, "- a\n- |b"},
		{"> |a", back, "|a"},
		{"> a\n> |b", back, "> a|b"},
		{"- a\n  |b", back, "- a|b"},
		{"- a|", back, "- |"},
		{"- [x] |a", back, "- |a"},
		{"- [ ] |", back, "- |"},
		{"- a\n  - [ ] |b", back, "- a\n  - |b"},
		{"- [ ]| a", back, "- [ | a"},
		{"- [ ] |a", enter, "- [ ] \n- [ ] |a"},
		{"-| a", back, "| a"},
	} {
		src, at := caretOf(c.src)
		tt, ed := newTester(t, src)
		ed.doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(0, c.key)
		tt.Frame()
		if got := withCaret(ed); got != c.want {
			t.Errorf("%q key %v\n got %q\nwant %q", c.src, c.key, got, c.want)
		}
		// One step of undo.
		if ed.doc.Undo(); ed.doc.text.String() != src || ed.doc.caret != at {
			t.Errorf("%q key %v undoes to %q, caret %d", c.src, c.key, ed.doc.text.String(), ed.doc.caret)
		}
		if ed.doc.Redo(); true {
			tt.Frame()
			if got := withCaret(ed); got != c.want {
				t.Errorf("%q redoes to %q", c.src, got)
			}
		}
	}
}

func TestShiftEnterIsPlain(t *testing.T) {
	tt, ed := newTester(t, "- a")
	ed.doc.SetSelection(3, 3)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	if got := ed.text.String(); got != "- a\n" {
		t.Errorf("%q", got)
	}
}

// Wrapped lines, and the lines of an item, start where its text does, and
// showing the marks moves nothing.
func TestLeadAligns(t *testing.T) {
	long := strings.Repeat("一段很长的文字，", 20)
	tt, ed := newTester(t, "尾\n- "+long+"\n  续\n10. x\n> "+long)
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	lv := ed.view(1, ed.width)
	h := lv.t.(*hungText)
	left, _, _ := lv.t.caretAt(caretBefore(2))
	s, _, y, _ := lv.t.line(lv.t.positionAt(left, 1e6))
	if x, _, _ := lv.t.caretAt(caretBefore(s)); y == 0 || x != left || left != h.x {
		t.Errorf("wrapped line at %v, first %v", x, left)
	}
	if h2 := ed.view(2, ed.width).t.(*hungText); h2.x != h.x {
		t.Errorf("the item's next line at %v, not %v", h2.x, h.x)
	}
	if w, _ := lv.t.size(); w > ed.width-2*lv.left {
		t.Errorf("%v wide of %v", w, ed.width-2*lv.left)
	}
	if h2 := ed.view(3, ed.width).t.(*hungText); h2.x != h.x {
		t.Errorf("the text after 10. at %v, not %v", h2.x, h.x)
	}
	ed.doc.SetSelection(3, 3) // in the marker
	tt.Frame()
	if lv := ed.view(1, ed.width); !lv.key.lead || lv.t.(*hungText).x != h.x {
		t.Error("the marks do not show in place")
	}
	ed.doc.SetSelection(4, 4) // before the text
	tt.Frame()
	if ed.view(1, ed.width).key.lead {
		t.Error("the marks show at the start of the text")
	}
}

func TestLeadKeysAndPointer(t *testing.T) {
	src := "头\n- a **b**\n  - 二\n    续\n> 引\n> - # x\n\t尾\n12. c\n\n> "
	tt, ed := newTester(t, src)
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
	// Up and down come back.
	for range 20 {
		tt.Key(0, ui.KeyDown)
	}
	if ed.text.paraAt(ed.caret) != ed.text.ParagraphCount()-1 {
		t.Errorf("down stops at %d", ed.caret)
	}
	for range 20 {
		tt.Key(0, ui.KeyUp)
	}
	if ed.text.paraAt(ed.caret) != 0 {
		t.Errorf("up stops at %d", ed.caret)
	}
	// Home goes to the text, and then to the marks.
	ed.doc.SetSelection(5, 5)
	tt.Frame()
	tt.Key(0, ui.KeyHome)
	if ed.caret != 4 {
		t.Errorf("home at %d, want 4", ed.caret)
	}
	tt.Key(0, ui.KeyHome)
	if ed.caret != 2 {
		t.Errorf("home again at %d, want 2", ed.caret)
	}
	// A place in the text is where a click there goes.
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	for p := range ed.text.ParagraphCount() {
		lv := ed.view(p, ed.width)
		_, lead := bodyOf(lv.t)
		for d := lead; d <= lv.displayLen(); d++ {
			x, y, h := ed.caretAt(lv, d, text.Downstream)
			if got := lv.t.positionAt(x, y+h/2).Index; got != d {
				t.Errorf("line %d: %d is hit as %d", p, d, got)
			}
		}
	}
}

func TestComposeInLead(t *testing.T) {
	tt, ed := newTester(t, "- ab\n尾")
	for _, at := range []int{0, 1, 2, 3} {
		ed.doc.SetSelection(at, at)
		tt.Frame()
		ed.setCompose("pin", 3)
		ed.refresh()
		tt.Frame()
		lv := ed.view(0, ed.width)
		if d, n := lv.composed(); d != at || n != 3 || lv.displayLen() != 7 {
			t.Errorf("composed at %d: %d, %d of %d", at, d, n, lv.displayLen())
		}
		if s, _ := textOf(lv.t); s != "- ab"[:at]+"pin"+"- ab"[at:] {
			t.Errorf("composed at %d shows %q", at, s)
		}
		x0, _, _ := ed.caretAt(lv, at, text.Downstream)
		if x, _, _ := ed.caretIn(0, lv); x <= x0 {
			t.Errorf("composed at %d: caret at %v, start %v", at, x, x0)
		}
		ed.endCompose()
		tt.Frame()
	}
}

// Whatever the text and the keys, the leads are in order and the caret in
// the text, and what is laid out has every rune.
func TestLeadRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	parts := []string{"- ", "* ", "> ", ">", "1. ", "9. ", "  ", "    ", "\t", "\n", "\n", "\n\n", "字", "a b", "[ ] ", "```\n", "# ", "**x**", "---\n", "[^1]: ", "\r"}
	keys := []ui.Key{ui.KeyEnter, ui.KeyEnter, ui.KeyTab, ui.KeyTab, ui.KeyBackspace, ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd}
	for range 150 {
		var b strings.Builder
		for range 2 + rng.IntN(20) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		src := b.String()
		tt, ed := newTester(t, src)
		at := rng.IntN(ed.text.Len() + 1)
		ed.doc.SetSelection(at, at)
		for range 12 {
			key := keys[rng.IntN(len(keys))]
			before := withCaret(ed)
			mods := ui.Modifiers(0)
			if key == ui.KeyTab && rng.IntN(2) == 0 {
				mods = ui.Shift
			}
			tt.Key(mods, key)
			if err := tt.Focus("Markdown"); err != nil {
				t.Fatal(err)
			}
			if rng.IntN(3) == 0 {
				ed.insert(parts[rng.IntN(len(parts))])
			}
			tt.Frame()
			for p := range ed.text.ParagraphCount() {
				lv := ed.view(p, ed.width)
				from := 0
				for _, l := range lv.info.levels {
					if l.end < from || l.end > len(lv.info.text) {
						t.Fatalf("%q line %d: levels %+v", ed.text.String(), p, lv.info.levels)
					}
					from = l.end
				}
				if s, ok := textOf(lv.t); ok && len([]rune(s)) != lv.displayLen() {
					t.Fatalf("%q key %v, %q line %d shows %q, not %d runes", before, key, ed.text.String(), p, s, lv.displayLen())
				}
			}
		}
		for ed.doc.CanUndo() {
			ed.doc.Undo()
		}
		if got, want := ed.doc.text.String(), newSourceOf(src); got != want {
			t.Fatalf("%q undoes to %q", want, got)
		}
	}
}

func newSourceOf(src string) string {
	s, _ := readFormat(src)
	return s
}

// A long item is laid out in chunks, as a long line is, beside its lead.
func TestLongItem(t *testing.T) {
	old := chunkRunes
	chunkRunes = 100
	defer func() { chunkRunes = old }()
	long := strings.Repeat("一段很长的文字，", 60)
	tt, ed := newTester(t, "- "+long)
	lv := ed.view(0, ed.width)
	if chunksOf(lv.t) == nil {
		t.Fatal("not in chunks")
	}
	layAll(lv.t)
	n := lv.displayLen()
	x, y, h := ed.caretAt(lv, n, text.Downstream)
	if got := lv.t.positionAt(x, y+h/2).Index; got != n {
		t.Errorf("the end %d is hit as %d", n, got)
	}
	ed.doc.SetSelection(n, n)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if got := ed.text.String(); got != "- "+long+"\n- " {
		t.Errorf("enter gives …%q", got[len(got)-12:])
	}
}
