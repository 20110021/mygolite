package livemd

import (
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// placed is a letter as it shows: where on its visual line, how wide, and how
// much of its color it has. come says that it was typed.
type placed struct {
	y, x, w, a float32
	r          rune
	come       bool
}

// lettersOf returns the letters of the first line as they show now, what went
// to another visual line where it was too.
func lettersOf(ed *editor) []placed {
	lv := ed.rows[ed.ids[0]]
	tr, d := lv.turn, lv.into(ed)
	var out []placed
	each := func(l *text.Layout, ly float32, at func(i int) (dx, a float32, ok bool), come func(i int) bool) {
		rs := []rune(l.Params.Text)
		for li := range l.Lines {
			ln := &l.Lines[li]
			for i := ln.Start; i < min(ln.End, len(rs)); i++ {
				dx, a, ok := at(i)
				if !ok || unicode.IsSpace(rs[i]) {
					continue
				}
				b := l.Selection(i, i+1)
				out = append(out, placed{ly + ln.Y, b[0].X + dx, b[0].W, a, rs[i], come(i)})
			}
		}
	}
	lv.t.each(func(l *text.Layout, _, ly float32, r0 int) {
		part := func(i int) part {
			if tr == nil {
				return part{}
			}
			return tr.part(r0+i).after(d, defaultSettle)
		}
		each(l, ly, func(i int) (float32, float32, bool) {
			q := part(i)
			return q.dx.x, clamp01(1 - q.gap.x), true
		}, func(i int) bool { q := part(i); return q.gap.x > 0 && !q.crossed })
	})
	if tr == nil {
		return out
	}
	for _, s := range tr.strips {
		each(s.l, s.ly, func(i int) (float32, float32, bool) {
			for _, c := range s.at {
				if i += s.r0; i >= c.start && i < c.end {
					c = c.after(d, defaultSettle)
					return c.to + c.dx.x, clamp01(c.seen.x), true
				}
				i -= s.r0
			}
			return 0, 0, false
		}, func(int) bool { return false })
	}
	return out
}

// overlap returns how far two letters are over each other at most, but for
// what was typed and those hardly seen, and which.
func overlap(ps []placed) (worst float32, of string) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].y < ps[j].y || ps[i].y == ps[j].y && ps[i].x < ps[j].x })
	for i := range ps {
		for j := i + 1; j < len(ps) && ps[j].y == ps[i].y && ps[j].x < ps[i].x+ps[i].w; j++ {
			a, b := ps[i], ps[j]
			if a.r == b.r && b.x-a.x < 0.5 {
				continue // one that goes back to where it is still going from
			}
			if !a.come && !b.come && min(a.a, b.a) > 0.1 {
				if w := a.x + a.w - b.x; w > worst {
					worst, of = w, string(a.r)+string(b.r)
				}
			}
		}
	}
	return worst, of
}

// What an edit takes to another visual line goes there along with the text
// beside it: no letter is over another, on any frame, nor there at once.
func TestCrossingLines(t *testing.T) {
	long := strings.Repeat("海风从窗外吹进来带着一点咸味灯火在身后一盏一盏地亮起来", 8)
	x := func(tt *ui.Tester) { tt.Type("x") }
	words := strings.Repeat("harbour lights came on one by one behind the slow boat ", 6)
	for _, c := range []struct {
		name string
		src  string
		at   int
		keys []func(tt *ui.Tester)
	}{
		{"typing", long, 3, []func(tt *ui.Tester){func(tt *ui.Tester) { tt.Type("新") }, func(tt *ui.Tester) { tt.Type("字") }, func(tt *ui.Tester) { tt.Type("来") }}},
		{"deleting", long, 9, []func(tt *ui.Tester){func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }}},
		{"composing", long, 3, []func(tt *ui.Tester){func(tt *ui.Tester) { tt.Compose("z", 1) }, func(tt *ui.Tester) { tt.Compose("zhuang", 6) }, func(tt *ui.Tester) { tt.Type("装") }}},
		// As many as take a word to another line in any font.
		{"words", words, 8, []func(tt *ui.Tester){x, x, x, x, x, x, x, x, x, x, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, func(tt *ui.Tester) { tt.Type(" ") }}},
		{"bold", long, 3, []func(tt *ui.Tester){func(tt *ui.Tester) { tt.Command("bold") }}},
		{"a list", "- " + long, 5, []func(tt *ui.Tester){func(tt *ui.Tester) { tt.Type("新") }, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }}},
	} {
		for _, wait := range []int{0, 2, 5, 40} { // frames between the keys
			tt, ed := newTester(t, c.src+"\n\n另一段\n")
			ed.setSel(c.at, c.at, 0)
			settle(tt)
			if c.name == "bold" {
				ed.setSel(c.at, c.at+3, 0)
				settle(tt)
			}
			crossed := false
			look := func(when string) {
				t.Helper()
				if tr := ed.rows[ed.ids[0]].turn; tr != nil && len(tr.strips) > 0 {
					crossed = true
				}
				if w, of := overlap(lettersOf(ed)); w > 1 {
					t.Errorf("%s, a key every %d frames, %s: %q are %v over each other", c.name, wait, when, of, w)
				}
			}
			for _, key := range c.keys {
				key(tt)
				look("at first")
				for range wait {
					tt.Frame()
					look("on their way")
				}
			}
			for range 30 {
				tt.Frame()
				look("after")
			}
			settle(tt)
			if tr := ed.rows[ed.ids[0]].turn; tr != nil {
				t.Errorf("%s: the line did not come to rest", c.name)
			}
			if !crossed {
				t.Errorf("%s: nothing went to another line", c.name)
			}
		}
	}
}

// A letter goes on from where it showed, on the line it leaves and on the one
// it comes to, in step with the letters beside it.
func TestCrossingKeepsStep(t *testing.T) {
	long := strings.Repeat("海风从窗外吹进来带着一点咸味灯火在身后一盏一盏地亮起来", 8)
	tt, ed := newTester(t, long+"\n")
	ed.setSel(3, 3, 0)
	settle(tt)
	lv := ed.rows[ed.ids[0]]
	_, first, _, _ := lv.t.line(caretBefore(0)) // the first letter of the second line
	tt.Type("新")
	tr := lv.turn
	if tr == nil || len(tr.strips) != 1 {
		t.Fatalf("typing took nothing to another line: %+v", tr)
	}
	c := tr.strips[0].at[0]
	if c.start != first-1 || c.end != first || c.to <= 0 || c.alone || c.seen.x != 1 {
		t.Errorf("the last letter of the first line goes as %+v", c)
	}
	in, by := tr.part(first), tr.part(first+1)
	if !in.crossed || in.gap.x != 1 || in.dx != by.dx || by.dx.x >= 0 {
		t.Errorf("it comes to the second as %+v, and the one after it as %+v", in, by)
	}
	if out := c.after(0, defaultSettle); out.to+out.dx.x != 0 {
		t.Errorf("it starts %v from where it was", out.to+out.dx.x)
	}
	// Taken back at once, it goes back from where it is by then.
	for range 4 {
		tt.Frame()
	}
	tt.Key(0, ui.KeyBackspace)
	tr = lv.turn
	if len(tr.strips) != 2 {
		t.Fatalf("what crossed before does not go on: %+v", tr.strips)
	}
	if c = tr.strips[1].at[0]; c.to >= 0 || c.seen.x <= 0 || c.seen.x >= 1 {
		t.Errorf("back from the second line it goes as %+v", c)
	}
	// Much text typed at once does not take the lines far over it.
	settle(tt)
	tt.SetClipboard("灯火在身后一盏一盏地亮起来像是有人")
	tt.Command("paste")
	tr = lv.turn
	for _, p := range tr.parts {
		if p.dx.x != 0 {
			t.Errorf("a long paste: text goes %v", p.dx.x)
		}
	}
	for _, s := range tr.strips {
		for _, c := range s.at {
			if c.to != 0 || !c.alone {
				t.Errorf("a long paste: %+v", c)
			}
		}
	}
	// Nor does anything cross where text is not to move.
	settle(tt)
	ed.opts.Motion = func() Motion { return Motion{HardText: true} }
	tt.Type("新")
	if lv.turn != nil {
		t.Errorf("with HardText: %+v", lv.turn)
	}
}

// BenchmarkCrossFrame draws a frame of a paragraph of 2000 runes, each of whose
// lines a letter leaves and another comes to.
func BenchmarkCrossFrame(b *testing.B) {
	tt, ed := newTester(b, strings.Repeat("海风从窗外吹进来带着一点咸味灯火在身后一盏一盏地亮起来", 72))
	ed.doc.SetSelection(1, 1)
	settle(tt)
	for i := 0; b.Loop(); i++ {
		if i%8 == 0 {
			b.StopTimer()
			tt.Type("字")
			b.StartTimer()
		}
		tt.Frame()
	}
}
