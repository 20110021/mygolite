package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// letter is where a rune of a line shows, how large, and on which visual line.
type letter struct{ x, y, size float32 }

// letterAt returns how rune i of line p shows now.
func letterAt(ed *editor, p, i int) letter {
	lv := ed.rows[ed.ids[p]]
	l, n, x := bodyLayout(lv.t)
	i = lv.display(i) - n
	ln := l.Lines[l.CaretLine(caretBefore(i))]
	at := letter{x + runeX(l, i), lv.above + ln.Baseline, l.Params.Style.Size}
	tr := lv.turn
	if tr == nil {
		return at
	}
	d := max(ed.c.Now().Sub(tr.since), 0)
	if tr.since.IsZero() {
		d = 0
	}
	if tr.grow == nil {
		at.x += tr.part(n+i).after(d, defaultSettle).dx.x
		return at
	}
	g := ed.grownBy(lv, d)
	at.x = x + runeX(l, i)*g.k + g.dx(i)
	at.y += g.below(l.CaretLine(caretBefore(i)))
	at.size *= g.k
	return at
}

func (a letter) near(b letter, by float32) bool {
	return abs32(a.x-b.x) <= by && abs32(a.y-b.y) <= by && abs32(a.size-b.size) <= by
}

// The letters of a line that becomes a heading, another one, or text again go
// on from where, and as large as, they were.
func TestHeadingGrows(t *testing.T) {
	back := func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }
	typed := func(s string) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Type(s) } }
	for _, c := range []struct {
		name, src string
		line, at  int // the caret, and before what is watched
		do        func(tt *ui.Tester)
		by        int // how many runes it puts in
	}{
		{"to a heading", "#夜航船\n\n灯火", 0, 1, typed(" "), 1},
		{"to text", "# 夜航船\n\n灯火", 0, 2, back, -1},
		{"to another", "# 夜航船\n\n灯火", 0, 1, typed("#"), 1},
		{"in a quote", "> #夜航船\n\n灯火", 0, 3, typed(" "), 1},
		{"in a list", "一\n\n1. #夜航船\n\n灯火", 2, 4, typed(" "), 1},
		{"out of a list's", "- # 夜航船\n\n灯火", 0, 4, back, -1},
		{"not the first line", "灯火\n\n#夜航船\n", 2, 1, typed(" "), 1},
		{"with marks", "灯火\n\n# 夜**航**`船`~~火~~[灯](a)\n", 2, 2, back, -1},
	} {
		tt, ed := newTester(t, c.src)
		at := ed.text.paraStart(c.line) + c.at
		ed.setSel(at, at, 0)
		settle(tt)
		was := letterAt(ed, c.line, c.at)
		c.do(tt)
		lv := ed.rows[ed.ids[c.line]]
		if lv.turn == nil || lv.turn.grow == nil {
			t.Errorf("%s: it does not grow", c.name)
			continue
		}
		i := c.at + c.by
		size, _, _ := bodyLayout(lv.t)
		full := abs32(size.Params.Style.Size - was.size)
		now := letterAt(ed, c.line, i)
		if !now.near(was, max(full, 4)*0.35) {
			t.Errorf("%s: from %+v it is at %+v at once", c.name, was, now)
		}
		if x := ed.slide.cx + ed.slide.x.x - lv.left; abs32(x-now.x) > 0.6 {
			t.Errorf("%s: the caret is at %v, the letter after it at %v", c.name, x, now.x)
		}
		if len(ed.left) > 0 || !ed.arrived.IsZero() {
			t.Errorf("%s: the caret left its line", c.name)
		}
		for k := range 12 {
			before := now
			tt.Advance(frame)
			if now = letterAt(ed, c.line, i); abs32(now.size-before.size) > full*0.35 {
				t.Errorf("%s, frame %d: from %+v to %+v", c.name, k, before, now)
			}
		}
		settle(tt)
		if lv.turn != nil {
			t.Errorf("%s: it did not come to rest", c.name)
		}
		frames := tt.Stats().Frames
		tt.Advance(200 * time.Millisecond)
		if n := tt.Stats().Frames - frames; n > 1 {
			t.Errorf("%s: at rest it took %d frames", c.name, n)
		}
	}
}

// The caret goes along where the line has no other text, before or after.
func TestBareHeadingGrows(t *testing.T) {
	for _, c := range []struct {
		name, src  string
		start, end int // the selection, in line 2
		do         func(tt *ui.Tester)
		gone       int
	}{
		{"the mark deleted", "灯火\n\n#\n\n灯火", 1, 1, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, 1},
		{"all deleted", "灯火\n\n# 夜航船\n\n灯火", 0, 5, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, 5},
		{"the mark typed", "灯火\n\n\n\n灯火", 0, 0, func(tt *ui.Tester) { tt.Type("#") }, 0},
		{"in a list", "灯火\n\n- #\n\n灯火", 3, 3, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, 1},
	} {
		tt, ed := newTester(t, c.src)
		at := ed.text.paraStart(2)
		ed.setSel(at+c.end, at+c.end, 0)
		settle(tt)
		s := &ed.slide
		y, h := s.cy, s.h
		ed.setSel(at+c.start, at+c.end, 0)
		tt.Frame()
		c.do(tt)
		lv := ed.rows[ed.ids[2]]
		if lv.turn == nil || lv.turn.grow == nil {
			t.Errorf("%s: it does not grow", c.name)
			continue
		}
		n := 0
		for _, q := range lv.turn.grow.gone {
			n += len(q.x)
		}
		if n != c.gone {
			t.Errorf("%s: %d letters fade, want %d", c.name, n, c.gone)
		}
		if len(ed.left) > 0 || !ed.arrived.IsZero() {
			t.Errorf("%s: the caret left its line", c.name)
		}
		most := max(abs32(s.h-h), 0)
		settled := func() (float32, float32) { return s.cy + s.y.x, s.h }
		var ys, hs []float32
		ys, hs = append(ys, y), append(hs, h)
		for range 30 {
			y, h := settled()
			ys, hs = append(ys, y), append(hs, h)
			tt.Advance(frame)
		}
		fullY, fullH := abs32(ys[len(ys)-1]-ys[0]), abs32(hs[len(hs)-1]-hs[0])
		if fullH < 5 || most > fullH*0.35 {
			t.Errorf("%s: %v high from %v, %v of it at once", c.name, hs[len(hs)-1], hs[0], most)
		}
		for i := 1; i < len(ys); i++ {
			if abs32(ys[i]-ys[i-1]) > max(fullY*0.35, 0.3) || abs32(hs[i]-hs[i-1]) > fullH*0.35 {
				t.Errorf("%s, frame %d: from %v, %v to %v, %v", c.name, i, ys[i-1], hs[i-1], ys[i], hs[i])
			}
		}
	}
	// Text that goes to another line does not fade where it was.
	tt, ed := newTester(t, "灯火\n\n# 夜航船\n")
	at := ed.text.paraStart(2)
	ed.setSel(at, at, 0)
	settle(tt)
	tt.Key(0, ui.KeyEnter)
	for _, lv := range ed.rows {
		if lv.turn != nil && lv.turn.grow != nil && len(lv.turn.grow.gone) > 0 {
			t.Errorf("Enter: %+v fades", lv.turn.grow.gone)
		}
	}
}

// What changes a line on its way goes on from there, as fast.
func TestHeadingGrowsOn(t *testing.T) {
	tt, ed := newTester(t, "灯火\n\n#夜航船\n")
	ed.setSel(5, 5, 0)
	settle(tt)
	watch := func() letter {
		s, _ := ed.text.line(2)
		return letterAt(ed, 2, len([]rune(s))-1)
	}
	for k, do := range []func(){
		func() { tt.Type(" ") },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Type(" ") },
		func() { tt.Type("#") }, // text now: "# #"
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Type("###") },
		func() { tt.Type(" ") },
		func() { tt.Key(ui.Cmd, ui.KeyZ) },
		func() { tt.Compose("ye", 2) },
	} {
		a := watch()
		tt.Advance(frame)
		b := watch()
		do()
		c := watch()
		// As far as it went in the frame before, and what sets off then.
		if by := 7 + 1.5*(abs32(b.x-a.x)+abs32(b.y-a.y)); !c.near(b, by) {
			t.Errorf("step %d: from %+v, %+v to %+v", k, a, b, c)
		}
		tt.Advance(2 * frame)
	}
	settle(tt)
	if lv := ed.rows[ed.ids[2]]; lv.turn != nil {
		t.Error("it did not come to rest")
	}
}

// Of a line that breaks elsewhere as a heading, the letters that stay on their
// visual line go there, and the others fade.
func TestLongHeadingGrows(t *testing.T) {
	long := strings.Repeat("海风从窗外吹进来", 9) // on two lines, and as a heading on three
	tt, ed := newTester(t, "#"+long+"\n\n灯火")
	ed.setSel(1, 1, 0)
	settle(tt)
	tt.Type(" ")
	lv := ed.rows[ed.ids[0]]
	g := lv.turn.grow
	l, _, _ := bodyLayout(lv.t)
	if len(l.Lines) < 3 || len(g.lines) != len(l.Lines) {
		t.Fatalf("%d lines, %d of them known", len(l.Lines), len(g.lines))
	}
	if r := g.runes[4]; r.was != 3 || r.gap.x != 0 {
		t.Errorf("a letter of the first line: %+v", r)
	}
	if r := g.runes[l.Lines[1].Start]; r.was != -1 || r.gap.x != 1 || r.dx != (spring{}) {
		t.Errorf("one that went to the second: %+v", r)
	}
	n := 0
	for _, q := range g.gone {
		n += len(q.x)
	}
	if r := g.runes[l.Lines[1].End-1]; r.was != -1 {
		t.Errorf("one of a line that starts otherwise: %+v", r)
	}
	kept := 0
	for _, r := range g.runes {
		if r.was >= 0 {
			kept++
		}
	}
	if n == 0 || n+kept != 1+len([]rune(long)) {
		t.Errorf("%d fade where they were, %d go on", n, kept)
	}
	// The caret goes along with the letters that stay, not with the others.
	if !g.keeps(lv, 2) || g.keeps(lv, l.Lines[2].Start) {
		t.Error("where the caret goes along")
	}
	settle(tt)
	if lv.turn != nil {
		t.Error("it did not come to rest")
	}
}

// It all changes at once where it is asked to, and in a very long line.
func TestHeadingAtOnce(t *testing.T) {
	grows := func(tt *ui.Tester, ed *editor) bool {
		ed.setSel(1, 1, 0)
		settle(tt)
		tt.Type(" ")
		tr := ed.rows[ed.ids[0]].turn
		return tr != nil && tr.grow != nil
	}
	tt, ed := newTester(t, "#夜航船\n")
	tt.SetReduceMotion(true)
	if grows(tt, ed) {
		t.Error("with less motion it grows")
	}
	tt, ed = newTester(t, "#夜航船\n", Options{Motion: func() Motion { return Motion{HardText: true} }})
	if grows(tt, ed) {
		t.Error("with HardText it grows")
	}
	tt, ed = newTester(t, "#"+strings.Repeat("字", maxGrown)+"\n")
	if grows(tt, ed) {
		t.Error("a very long line grows")
	}
}

// What is behind the text goes with it.
func TestGrownSelection(t *testing.T) {
	tt, ed := newTester(t, "灯火\n\n- #夜航船\n")
	ed.setSel(7, 7, 0)
	settle(tt)
	tt.Type(" ")
	lv := ed.rows[ed.ids[2]]
	d := ed.c.Now().Sub(lv.turn.since)
	g := ed.grownBy(lv, d)
	r := g.selection(5, 6)
	if len(r) != 1 {
		t.Fatalf("%+v", r)
	}
	a, b := letterAt(ed, 2, 5), letterAt(ed, 2, 6)
	if abs32(r[0].X-a.x) > 0.1 || abs32(r[0].X+r[0].W-b.x) > 0.1 {
		t.Errorf("it is at %+v, the letters from %v to %v", r[0], a.x, b.x)
	}
	if full := lv.t.selection(5, 6)[0]; r[0].H >= full.H {
		t.Errorf("it is %v high at once", r[0].H)
	}
}

// BenchmarkGrowFrame draws a frame of a heading on its way.
func BenchmarkGrowFrame(b *testing.B) {
	for name, n := range map[string]int{"20 letters": 20, "100 letters": 97} {
		b.Run(name, func(b *testing.B) {
			var s strings.Builder
			for i := range n {
				s.WriteRune(rune(0x4e00 + i*7))
			}
			tt, ed := newTester(b, "#"+s.String()+"\n")
			ed.setSel(1, 1, 0)
			settle(tt)
			for i := 0; b.Loop(); i++ {
				if i%10 == 0 {
					b.StopTimer()
					if settle(tt); i%20 == 0 {
						tt.Type(" ")
					} else {
						tt.Key(0, ui.KeyBackspace)
					}
					b.StartTimer()
				}
				tt.Advance(frame)
			}
		})
	}
}
