package livemd

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/ui"
)

// smallChunks has long lines laid out in chunks of n runes in a test.
func smallChunks(t testing.TB, n int) {
	was := chunkRunes
	chunkRunes = n
	t.Cleanup(func() { chunkRunes = was })
}

// longLine returns a line of n runes, or a few more, of words, marks and
// punctuation.
func longLine(r *rand.Rand, n int) string {
	words := []string{"他抬起头", "看见远处的灯火", "a quiet town", "**像是**有人在说话", "风从河面上吹过来，", "谁也没有再开口。", "`code`", "*她想起*那年冬天", "naïve ", "🌊"}
	var b strings.Builder
	for k := 0; k < n; {
		w := words[r.IntN(len(words))]
		b.WriteString(w)
		k += len([]rune(w))
	}
	return b.String()
}

// checkChunks checks that what is laid out of a long line has the lines
// that one layout of it has.
func checkChunks(t *testing.T, ed *editor, lv *lineView) *chunkText {
	t.Helper()
	ct, ok := lv.t.(*chunkText)
	if !ok {
		t.Fatalf("a line of %d runes is not in chunks", lv.info.runes)
	}
	var params text.Params
	var spans []text.Span
	var b strings.Builder
	for _, c := range ct.chunks {
		b.WriteString(c.l.Params.Text)
	}
	if ct.rest != nil {
		b.WriteString(string(ct.rest.runes[ct.rest.at:]))
	}
	params = ct.chunks[0].l.Params
	params.Text, params.After, params.Spans = b.String(), "", ""
	start := 0
	for _, rn := range lv.runs {
		c := ct.chunks[ct.at(min(start, ct.chunks[len(ct.chunks)-1].r1-1), false)]
		if start >= c.r1 {
			break // in the rest
		}
		for _, sp := range text.DecodeSpans(c.l.Params.Spans) {
			if sp.End > start-c.r0 {
				sp.End = rn.end
				spans = append(spans, sp)
				break
			}
		}
		start = rn.end
	}
	if start < len([]rune(params.Text)) && ct.rest != nil {
		for _, sp := range ct.rest.spans {
			if sp.End > start {
				spans = append(spans, sp)
			}
		}
	}
	params.Spans = text.EncodeSpans(spans)
	whole := ed.ts.Layout(params)
	k := 0
	for _, c := range ct.chunks {
		for i, ln := range c.l.Lines {
			w := whole.Lines[k]
			if ln.Start+c.r0 != w.Start || c.tops[i] != w.Y || len(ln.Glyphs) != len(w.Glyphs) || ln.Width != w.Width {
				t.Fatalf("line %d starts at %d, %v down with %d glyphs, not at %d, %v down with %d",
					k, ln.Start+c.r0, c.tops[i], len(ln.Glyphs), w.Start, w.Y, len(w.Glyphs))
			}
			k++
		}
	}
	if ct.rest == nil && (k != len(whole.Lines) || ct.h != whole.Height) {
		t.Fatalf("%d lines, %v high; want %d, %v", k, ct.h, len(whole.Lines), whole.Height)
	}
	if d := ct.h - whole.Height; math.Abs(float64(d)) > float64(6*whole.Lines[0].Height) {
		t.Fatalf("taken to be %v high, and is %v", ct.h, whole.Height)
	}
	return ct
}

// Typing at the top of a very long line leaves what is far below for a
// pause, however the lines move.
func TestTypingLeavesTheRest(t *testing.T) {
	smallChunks(t, 200)
	tt, ed := newTester(t, strings.Repeat("风从河面吹来没有标点的一整段文字", 500)+"\n\n尾")
	ed.doc.SetSelection(3, 3)
	tt.Advance(5 * time.Second)
	lv := ed.rows[ed.ids[0]]
	if checkChunks(t, ed, lv).rest != nil {
		t.Fatal("the rest is not laid out after a pause")
	}
	h := lv.h
	for range 30 {
		before := ed.stats.laid
		tt.Type("字")
		if n := ed.stats.laid - before; n > 12 {
			t.Fatalf("a key lays out %d chunks", n)
		}
		if checkChunks(t, ed, lv).rest == nil {
			t.Fatal("a key laid out everything")
		}
		tt.Advance(frame)
	}
	if d := lv.h - h; d < 0 || d > 3*ed.look.size*2 {
		t.Errorf("30 letters made it %v higher", d)
	}
	tt.Advance(5 * time.Second)
	if checkChunks(t, ed, lv).rest != nil {
		t.Error("the rest is not laid out after a pause")
	}
	if b := lv.el.LayoutBounds(); b.H != lv.h {
		t.Errorf("the row is %v high, its line %v", b.H, lv.h)
	}
	// Its end, while there is a rest.
	tt.Type("字")
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	if i := ed.caretPara(); i != 0 {
		t.Fatalf("up from the end is line %d", i)
	}
	if _, _, y, h := lv.t.line(text.CaretPosition{Index: lv.display(ed.caret), Affinity: ed.affinity}); y+h != lv.h {
		t.Errorf("up from below is at %v of %v", y+h, lv.h)
	}
}

// Whatever the user does, what shows is what an editor that lays out every
// line whole shows.
func TestLongLinesShowAsWhole(t *testing.T) {
	run := func(chunk int, seed uint64, check bool) [][]byte {
		was := chunkRunes
		chunkRunes = chunk
		defer func() { chunkRunes = was }()
		r := rand.New(rand.NewPCG(seed, 1))
		tt, ed := newTester(t, "头\n"+longLine(r, 5000)+"\n尾巴", Options{FontSize: 15, MaxWidth: 420, Motion: func() Motion { return Motion{HardText: true} }})
		var shots [][]byte
		for range 40 {
			switch r.IntN(9) {
			case 0, 1:
				tt.Type([]string{"字", "wide word ", "，", "**"}[r.IntN(4)])
			case 2:
				tt.Key(0, ui.KeyBackspace)
			case 3:
				tt.Key(0, []ui.Key{ui.KeyDown, ui.KeyUp, ui.KeyRight, ui.KeyEnd}[r.IntN(4)])
			case 4:
				i := r.IntN(ed.text.Len())
				ed.doc.SetSelection(i, i)
			case 5:
				i := r.IntN(ed.text.Len())
				ed.doc.SetSelection(i, min(i+r.IntN(900), ed.text.Len()))
			case 6:
				tt.Key(ui.Cmd, ui.KeyZ)
			case 7:
				tt.Key(ui.Cmd, []ui.Key{ui.KeyDown, ui.KeyUp}[r.IntN(2)])
			case 8:
				tt.Resize(500+float32(r.IntN(3))*40, 400)
			}
			tt.Advance(time.Duration(r.IntN(3)) * 200 * time.Millisecond)
			if check {
				if lv := ed.rows[ed.ids[1]]; lv != nil && lv.t != nil {
					if _, ok := lv.t.(*chunkText); ok {
						checkChunks(t, ed, lv)
					}
				}
			}
			tt.Advance(3 * time.Second) // at rest, caught up
			shots = append(shots, bytes.Clone(tt.Image().Pix))
		}
		return shots
	}
	for seed := range uint64(4) {
		a, b := run(150, seed, true), run(1<<30, seed, false)
		for i := range a {
			if !bytes.Equal(a[i], b[i]) {
				t.Fatalf("seed %d: step %d shows otherwise", seed, i)
			}
		}
	}
}

// A layout's first lines alone are as laid out with the rest ahead.
func TestHead(t *testing.T) {
	_, ed := newTester(t, "")
	r := rand.New(rand.NewPCG(7, 7))
	for range 20 {
		p := text.Params{Text: longLine(r, 400), Style: ed.look.lineStyle(0), Width: 300, KeepSpaces: true}
		l := ed.ts.Layout(p)
		n := 1 + r.IntN(len(l.Lines)-1)
		runes := []rune(p.Text)
		end := l.Lines[n].Start
		p.Text, p.After = string(runes[:end]), string(runes[end:min(end+chunkAhead, len(runes))])
		h, want := text.Head(l, n, p), ed.ts.Layout(p)
		if h.Width != want.Width || h.Height != want.Height || string(h.Runes) != string(want.Runes) || len(h.Lines) != len(want.Lines) || h.Params != want.Params {
			t.Fatalf("%v by %v, %d lines; want %v by %v, %d", h.Width, h.Height, len(h.Lines), want.Width, want.Height, len(want.Lines))
		}
		for i := range h.Lines {
			a, b := h.Lines[i], want.Lines[i]
			if a.X != b.X || a.Y != b.Y || a.Width != b.Width || a.Baseline != b.Baseline || a.Start != b.Start || a.End != b.End || len(a.Glyphs) != len(b.Glyphs) {
				t.Fatalf("line %d: %+v, want %+v", i, a, b)
			}
			for k := range a.Glyphs {
				if a.Glyphs[k] != b.Glyphs[k] {
					t.Fatalf("line %d, glyph %d: %+v, want %+v", i, k, a.Glyphs[k], b.Glyphs[k])
				}
			}
		}
	}
}

// Scrolled into the rest right after a key, a line shows as it is.
func TestScrollIntoTheRest(t *testing.T) {
	shot := func(chunk int) []byte {
		was := chunkRunes
		chunkRunes = chunk
		defer func() { chunkRunes = was }()
		tt, ed := newTester(t, strings.Repeat("风从河面吹来没有标点的一整段文字", 1500))
		ed.doc.SetSelection(3, 3)
		tt.Advance(5 * time.Second)
		tt.Type("字")
		if ct, ok := ed.rows[ed.ids[0]].t.(*chunkText); ok && ct.rest == nil {
			t.Fatal("a key laid out everything")
		}
		tt.Scroll(ui.Point{X: 200, Y: 200}, 0, 5000)
		// But for the scroll bar, whose thumb goes by the height the rest
		// is taken to have.
		im := tt.Image()
		var out []byte
		for y := range im.Rect.Dy() {
			out = append(out, im.Pix[y*im.Stride:][:4*(im.Rect.Dx()-16)]...)
		}
		return out
	}
	if !bytes.Equal(shot(200), shot(1<<30)) {
		t.Error("the text scrolled to shows otherwise")
	}
}

// How long chunks are best.
func BenchmarkTypeChunks(b *testing.B) {
	for name, src := range map[string]string{
		"marks": strings.ReplaceAll(book(10_000), "\n", ""),
		"plain": strings.Repeat("风从河面吹来，没有标点的一整段文字。", 600),
	} {
		for _, n := range []int{128, 256, 512, 1024, 2048} {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				smallChunks(b, n)
				tt, ed := newTester(b, src, Options{FontSize: 16, LineHeight: 1.8})
				ed.doc.SetSelection(5000, 5000)
				tt.Frame()
				for b.Loop() {
					tt.Type("字")
				}
			})
		}
	}
}

// A line longer than a chunk is laid out whole.
func TestChunkOfALine(t *testing.T) {
	smallChunks(t, 20)
	tt, ed := newTester(t, strings.Repeat("风从河面吹来没有标点的一整段文字", 40))
	tt.Advance(5 * time.Second)
	if ct := checkChunks(t, ed, ed.rows[ed.ids[0]]); len(ct.chunks) < 2 {
		t.Error("the line is not in chunks")
	}
}
