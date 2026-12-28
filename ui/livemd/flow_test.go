package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newWriter opens src as Crane does, 30 characters a line, the caret at rune
// at, all at rest.
func newWriter(t testing.TB, src string, at int) (*ui.Tester, *editor) {
	t.Helper()
	tt, ed := newTester(t, src, Options{FontSize: 16, LineHeight: 1.8, LineCharsFunc: func() int { return 30 }, PaddingX: 32, PaddingY: 32})
	ed.setSel(at, at, 0)
	ed.reveal = true
	ed.refresh()
	settle(tt)
	return tt, ed
}

// tops returns where the rows show, by their lines' ids.
func tops(ed *editor) map[uint64]float32 {
	m := map[uint64]float32{}
	for id, lv := range ed.rows {
		if lv.el.Valid() {
			m[id] = lv.el.Bounds().Y
		}
	}
	return m
}

// flows runs act, a change to the text, and checks frame by frame that no
// line that stays jumps, that lines move if they are to, and that they come
// to rest.
func flows(t *testing.T, name string, tt *ui.Tester, ed *editor, act func()) {
	t.Helper()
	// The most a line goes in a frame, on its way to the next.
	most := ed.look.rowHeight() * 0.18
	was := tops(ed)
	start := was
	act()
	moved := false
	for k := range 60 {
		now := tops(ed)
		for id, y := range now {
			if y0, ok := was[id]; ok && abs32(y-y0) > most {
				t.Fatalf("%s: frame %d: a line jumped from %v to %v", name, k, y0, y)
			}
			if y0, ok := start[id]; ok && k == 0 && y != y0 {
				moved = true
			}
		}
		was = now
		tt.Frame()
	}
	if !moved {
		t.Errorf("%s: no line set off in the first frame", name)
	}
	for id, lv := range ed.rows {
		if lv.el.Valid() && abs32(lv.el.Bounds().Y-lv.el.LayoutBounds().Y) > 0.01 {
			t.Errorf("%s: line %d did not come to rest", name, id)
		}
	}
	if len(ed.left) > 0 || !ed.arrived.IsZero() {
		t.Errorf("%s: carets fade still: %+v, %v", name, ed.left, ed.arrived)
	}
	frames := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n > 1 {
		t.Errorf("%s: at rest it took %d frames", name, n)
	}
}

const sea = "海风从窗外吹进来带着一点咸味海风从窗外吹进来带着一点咸味海风从窗外吹进来"

var seaLen = len([]rune(sea)) + 1 // with its newline

func TestLinesFlow(t *testing.T) {
	n := seaLen
	book := strings.Repeat(sea+"\n", 40)
	full := strings.Repeat("字", 30)
	enter := func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter) }
	back := func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }
	for _, c := range []struct {
		name, src string
		at        int
		act       func(tt *ui.Tester)
	}{
		{"Enter at the end", strings.TrimSuffix(book, "\n"), 40*n - 1, enter},
		{"Enter at a line's end", book, 20*n - 1, enter},
		{"Enter in a line", book, 20*n + 3, enter},
		{"Enter at a line's start", book, 20 * n, enter},
		{"Enter near the top", book, 2*n - 1, enter},
		{"Enter in an item", strings.Repeat("- "+sea+"\n", 30), (n+2)*12 + 5, enter},
		{"typing past the line's end", book + full, 40*n + 30, func(tt *ui.Tester) { tt.Type("新") }},
		{"typing past it in the text", strings.Repeat(sea+"\n", 20) + full + "\n" + book, 20*n + 30, func(tt *ui.Tester) { tt.Type("新") }},
		{"composing past it", book + full, 40*n + 30, func(tt *ui.Tester) { tt.Compose("xin", 3) }},
		{"back to the line before", book + full + "新", 40*n + 31, back},
		{"joining an empty line", book, 40 * n, back},
		{"joining a line", book, 20 * n, back},
		{"joining a short line", strings.Repeat(sea+"\n", 20) + "一段。\n二段。\n" + book, 20*n + 4, back},
	} {
		// Wherever the view is: whole offsets hide what rounding does.
		for _, by := range []float32{0, 0.37, 61.13} {
			tt, ed := newWriter(t, c.src, c.at)
			tt.Scroll(ui.Point{X: 100, Y: 100}, 0, by)
			settle(tt)
			flows(t, c.name, tt, ed, func() { c.act(tt) })
		}
	}
}

// BenchmarkFlowFrame draws a frame of a view of text whose lines glide.
func BenchmarkFlowFrame(b *testing.B) {
	for _, c := range []struct {
		name  string
		moves bool
	}{{"gliding", true}, {"typing", false}} {
		b.Run(c.name, func(b *testing.B) {
			tt, _ := newWriter(b, strings.Repeat(sea+"\n", 400), seaLen*200-1)
			for i := 0; b.Loop(); i++ {
				if i%8 == 0 {
					b.StopTimer()
					switch {
					case !c.moves:
						tt.Type("字")
					case i%16 == 0:
						tt.Key(0, ui.KeyEnter)
					default:
						tt.Key(0, ui.KeyBackspace)
					}
					b.StartTimer()
				}
				tt.Frame()
			}
		})
	}
}

// BenchmarkLineBreak breaks a line and joins it again, each with its first
// frame.
func BenchmarkLineBreak(b *testing.B) {
	tt, _ := newWriter(b, strings.Repeat(sea+"\n", 400), seaLen*200-1)
	for b.Loop() {
		tt.Key(0, ui.KeyEnter)
		tt.Key(0, ui.KeyBackspace)
	}
}

// The caret is on its new line at once, and fades where it was.
func TestCaretLeavesItsLine(t *testing.T) {
	book := strings.Repeat(sea+"\n", 40)
	end := len([]rune(book)) - 1
	tt, ed := newWriter(t, strings.TrimSuffix(book, "\n"), end)
	line, x, y := ed.slide.id, ed.slide.cx, ed.slide.cy
	ed.restartBlink()
	tt.Key(0, ui.KeyEnter)
	if ed.slide.id == line || ed.slide.x != (spring{}) || ed.slide.y != (spring{}) {
		t.Errorf("the caret is on its way: %+v", ed.slide)
	}
	if len(ed.left) != 1 || ed.left[0].id != line || ed.left[0].x != x || ed.left[0].y != y {
		t.Fatalf("it fades at %+v, want line %d at %v, %v", ed.left, line, x, y)
	}
	if ed.left[0].since.IsZero() {
		t.Error("the first frame did not draw it")
	}
	// The new line comes along right below the one before.
	for k := range 8 {
		i := ed.caretPara()
		a, b := ed.rows[ed.ids[i-1]].el, ed.rows[ed.ids[i]].el
		if gap := b.Bounds().Y - a.Bounds().Y - a.LayoutBounds().H; abs32(gap) > 0.01 {
			t.Errorf("frame %d: the new line shows %v below the one before", k, gap)
		}
		tt.Frame()
	}
	settle(tt)
	if len(ed.left) != 0 {
		t.Errorf("at rest carets fade: %+v", ed.left)
	}
	// Joined again, its line gone, it fades below the one before.
	ed.restartBlink()
	tt.Key(0, ui.KeyBackspace)
	if len(ed.left) != 1 || ed.left[0].id != line || ed.left[0].y <= y {
		t.Errorf("joined, it fades at %+v, want in line %d below %v", ed.left, line, y)
	}
	settle(tt)
	// Along its line it slides, and none stays behind.
	tt.Type("字")
	if len(ed.left) != 0 || ed.slide.x.x >= 0 {
		t.Errorf("typed: %+v, %+v", ed.left, ed.slide)
	}
	settle(tt)
	// While Enter repeats, no more than some do.
	for range 20 {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if len(ed.left) > maxLeft {
			t.Fatalf("%d carets fade", len(ed.left))
		}
	}
	settle(tt)
	if len(ed.left) != 0 {
		t.Errorf("at rest carets fade: %+v", ed.left)
	}
}

// Composing takes the caret to another visual line as typing does, wherever the
// caret came from: it fades where it was, and is not swept over the line.
func TestComposingCaretWraps(t *testing.T) {
	long := strings.Repeat("字", 200)
	_, ed := newWriter(t, long, 0)
	_, n, _, _ := ed.rows[ed.ids[0]].t.line(caretBefore(0))
	at := n - 2 // near the end of a visual line
	for _, after := range []string{"", long} {
		for _, moved := range []bool{false, true} {
			tt, ed := newWriter(t, strings.Repeat("字", at)+after, at)
			if !moved {
				tt.Type("字")
				tt.Key(0, ui.KeyBackspace)
			}
			settle(tt)
			last := ed.slide.cy
			for k, s := range []string{"z", "zhuangchuang", "z", ""} {
				ed.restartBlink()
				tt.Compose(s, len(s))
				wraps := k == 1 || k == 2
				if gone := abs32(ed.slide.cy-last) >= 1; gone != wraps {
					t.Fatalf("%q: the caret went to another line: %v, want %v", s, gone, wraps)
				}
				if wraps != (len(ed.left) == 1) || wraps && (ed.slide.x != (spring{}) || ed.slide.y != (spring{})) {
					t.Errorf("moved there %v, %q: the caret is %v, %v from its place, and fades at %+v", moved, s, ed.slide.x, ed.slide.y, ed.left)
				}
				last = ed.slide.cy
				settle(tt)
			}
		}
	}
}

// Text that a line break takes to another line fades in there.
func TestBrokenTextFades(t *testing.T) {
	tt, ed := newWriter(t, strings.Repeat(sea+"\n", 10), seaLen+10)
	gap := func(i int) float32 {
		lv := ed.view(i, ed.width)
		if lv.turn == nil {
			return 0
		}
		return lv.turn.part(lv.displayLen() - 1).gap.x
	}
	tt.Key(0, ui.KeyEnter)
	if g := gap(2); g != 1 {
		t.Errorf("Enter: the text lacks %v of its color, want 1", g)
	}
	settle(tt)
	if g := gap(2); g != 0 {
		t.Errorf("at rest it lacks %v", g)
	}
	tt.Key(0, ui.KeyBackspace)
	if g := gap(1); g != 1 {
		t.Errorf("Backspace: the text lacks %v of its color, want 1", g)
	}
	settle(tt)
	if g := gap(1); g != 0 {
		t.Errorf("at rest it lacks %v", g)
	}
}

// Changes of many lines, and all with less motion, are done at once.
func TestLinesAtOnce(t *testing.T) {
	src := strings.Repeat(sea+"\n", 40)
	still := func(name string, ed *editor) {
		t.Helper()
		for _, lv := range ed.rows {
			if lv.el.Valid() && abs32(lv.el.Bounds().Y-lv.el.LayoutBounds().Y) > 0.01 {
				t.Errorf("%s: a line is on its way", name)
				return
			}
		}
	}
	tt, ed := newWriter(t, src, seaLen*4)
	tt.Type(strings.Repeat("一行\n", 8))
	still("many lines", ed)
	settle(tt)
	tt.SetReduceMotion(true)
	tt.Key(0, ui.KeyEnter)
	still("less motion", ed)
	if len(ed.left) > 0 {
		t.Error("less motion: a caret fades")
	}
	frames := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n > 1 {
		t.Errorf("less motion: it took %d frames more", n)
	}
}
