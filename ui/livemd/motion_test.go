package livemd

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const frame = 16 * time.Millisecond

// settle lets what moves come to rest.
func settle(tt *ui.Tester) { tt.Advance(800 * time.Millisecond) }

func TestCaretSlides(t *testing.T) {
	tt, ed := newTester(t, "one two three\n\nfour five six\n")
	settle(tt)
	tt.Key(0, ui.KeyEnd)
	x := ed.slide.x.x
	if x >= 0 {
		t.Fatalf("End: the caret shows %v from its place, want left of it", x)
	}
	for range 3 {
		tt.Advance(frame)
		if ed.slide.x.x <= x {
			t.Fatalf("it went from %v to %v", x, ed.slide.x.x)
		}
		x = ed.slide.x.x
	}
	settle(tt)
	if ed.slide.x != (spring{}) {
		t.Errorf("at rest it is %v off", ed.slide.x)
	}
	frames := tt.Stats().Frames
	tt.Advance(200 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n > 1 {
		t.Errorf("at rest it took %d frames", n)
	}
	// A new line: the caret is there at once.
	tt.Key(0, ui.KeyEnter)
	if ed.slide.x.x != 0 || ed.slide.y.x != 0 {
		t.Errorf("Enter: the caret is %v, %v off", ed.slide.x, ed.slide.y)
	}
	// The arrows take it from line to line.
	tt.Key(0, ui.KeyUp)
	if ed.slide.y.x <= 0 {
		t.Errorf("Up: the caret is %v below its place, want more than 0", ed.slide.y)
	}
}

// While a key repeats, the caret goes in step with the text after it.
func TestCaretKeepsStep(t *testing.T) {
	tt, ed := newTester(t, "他沿着海边走了很久很久他沿着海边走了很久很久\n")
	ed.setSel(15, 15, 0)
	settle(tt)
	for n := range 5 {
		tt.Key(0, ui.KeyBackspace)
		for k := range 5 {
			lv := ed.rows[ed.ids[0]]
			tr := lv.turn
			if tr == nil {
				t.Fatalf("deletion %d, frame %d: the text is at rest", n, k)
			}
			dx := tr.part(lv.displayLen()-1).after(ed.c.Now().Sub(tr.since), defaultSettle).dx.x
			if x := ed.slide.x.x; abs32(x-dx) > 0.05 {
				t.Errorf("deletion %d, frame %d: the caret is %v off, the text %v", n, k, x, dx)
			}
			tt.Frame()
		}
	}
}

// The caret slides along its line wherever the line is, as after a scroll.
func TestCaretSlidesAnywhere(t *testing.T) {
	tt, ed := newTester(t, strings.Repeat("一段文字，有一些字。\n\n", 40)+"```\ncode here\n```\n")
	for i := range ed.text.ParagraphCount() {
		if i%2 == 1 && i < 80 || i == 80 || i > 81 {
			continue
		}
		at := ed.text.paraStart(i) + 5
		ed.setSel(at, at, 0)
		settle(tt)
		for _, by := range []float32{0, 0.37, 7.13} {
			tt.Scroll(ui.Point{X: 100, Y: 100}, 0, by)
			settle(tt)
			tt.Type("a")
			if ed.slide.x.x >= 0 {
				t.Errorf("line %d: typed, the caret is there at once", i)
			}
			settle(tt)
			tt.Key(0, ui.KeyBackspace)
			if ed.slide.x.x <= 0 {
				t.Errorf("line %d: deleted, the caret is there at once", i)
			}
			settle(tt)
		}
	}
}

// Composing shows the caret, as typing does, wherever its blink was.
func TestCaretShowsComposing(t *testing.T) {
	tt, ed := newTester(t, "一段文字。\n")
	ed.setSel(3, 3, 0)
	for range 8 {
		tt.Advance(170 * time.Millisecond)
		for i, s := range []string{"n", "ni", "n", ""} {
			tt.Compose(s, len(s))
			if lv := ed.rows[ed.ids[0]]; lv.shown.caret < 0 {
				t.Errorf("step %d: the caret is hidden", i)
			}
			tt.Advance(170 * time.Millisecond)
		}
	}
}

// What is deleted fades as the caret goes over it.
func TestDeletedFades(t *testing.T) {
	const line = "他沿着海边走了很久很久"
	start := func(at int) (*ui.Tester, *editor, func() []ghost) {
		tt, ed := newTester(t, line+"\n\n另一段\n")
		ed.setSel(at, at, 0)
		settle(tt)
		return tt, ed, func() []ghost {
			if tr := ed.rows[ed.ids[0]].turn; tr != nil {
				return tr.ghosts
			}
			return nil
		}
	}
	for _, at := range []int{11, 6} { // at the end, and in the middle
		tt, ed, ghosts := start(at)
		tt.Key(0, ui.KeyBackspace)
		g := ghosts()
		if len(g) != 1 || g[0].start != at-1 || g[0].end != at || g[0].seen.x != 1 {
			t.Fatalf("at %d: %+v", at, g)
		}
		tr := ed.rows[ed.ids[0]].turn
		for range 6 {
			q := g[0].after(ed.c.Now().Sub(tr.since), defaultSettle)
			if x, want := q.x+q.edge.x, ed.slide.cx-ed.rows[ed.ids[0]].left+ed.slide.x.x; abs32(x-want) > 0.05 {
				t.Errorf("at %d: it shows up to %v, the caret is at %v", at, x, want)
			}
			tt.Frame()
		}
		// The key held: those before go on fading.
		tt.Key(0, ui.KeyBackspace)
		if g = ghosts(); len(g) != 2 || g[0].seen.x >= 1 || g[0].seen.x <= 0 || g[1].seen.x != 1 {
			t.Errorf("at %d, twice: %+v", at, g)
		}
		settle(tt)
		if g = ghosts(); g != nil {
			t.Errorf("at %d, at rest: %+v", at, g)
		}
	}
	// Text that went to another line, or that other text took the place of,
	// is not deleted.
	for name, do := range map[string]func(tt *ui.Tester, ed *editor){
		"Enter": func(tt *ui.Tester, _ *editor) { tt.Key(0, ui.KeyEnter) },
		"typed": func(tt *ui.Tester, _ *editor) { tt.Type("天") },
		"typed over": func(tt *ui.Tester, ed *editor) {
			ed.setSel(4, 6, 0)
			tt.Type("天")
		},
		"line": func(tt *ui.Tester, ed *editor) {
			ed.setSel(12, 12, 0)
			tt.Key(0, ui.KeyBackspace)
		},
	} {
		tt, ed, ghosts := start(6)
		do(tt, ed)
		if g := ghosts(); g != nil {
			t.Errorf("%s: %+v", name, g)
		}
	}
	// Deleted forwards, the text after closes over it.
	tt, _, ghosts := start(5)
	tt.Key(0, ui.KeyDelete)
	if g := ghosts(); len(g) != 1 || g[0].start != 5 || g[0].edge.x <= 0 {
		t.Errorf("Delete: %+v", g)
	}
	// A selection of many runes goes at once.
	long := strings.Repeat("字", maxRolled+8)
	tt, ed := newTester(t, long+"\n")
	ed.setSel(0, maxRolled+1, 0)
	settle(tt)
	tt.Key(0, ui.KeyBackspace)
	if tr := ed.rows[ed.ids[0]].turn; tr != nil && tr.ghosts != nil {
		t.Errorf("a long selection: %+v", tr.ghosts)
	}
}

func TestMarksTurn(t *testing.T) {
	tt, ed := newTester(t, "one **two** three\n")
	settle(tt)
	lv := ed.rows[ed.ids[0]]
	for range 4 {
		tt.Key(0, ui.KeyRight)
	}
	tr := lv.turn
	if tr == nil {
		t.Fatal("the marks came at once")
	}
	if p := tr.part(0); p.gap.x != 0 || p.dx.x != 0 {
		t.Errorf("before the marks: %+v", p)
	}
	if p := tr.part(4); p.gap.x != 1 {
		t.Errorf("the opening mark: %+v", p)
	}
	two, three := tr.part(6), tr.part(12)
	if two.gap.x != 0 || two.dx.x >= 0 || three.dx.x >= two.dx.x {
		t.Errorf("the text slides from %v and %v", two.dx.x, three.dx.x)
	}
	settle(tt)
	if lv.turn != nil {
		t.Error("the line did not come to rest")
	}
	tt.Key(0, ui.KeyHome)
	if tr = lv.turn; tr == nil || len(tr.out) != 2 || tr.part(4).dx.x <= 0 {
		t.Errorf("the marks did not go: %+v", tr)
	}
	settle(tt)
	// What is typed fades in, and the text after it slides, on from where
	// it is as more comes.
	tt.Type("x")
	if tr = lv.turn; tr == nil || tr.part(0).gap.x != typedGap || tr.part(1).dx.x >= 0 {
		t.Fatalf("typing: %+v", tr)
	}
	one := tr.part(1).dx.x
	tt.Advance(frame)
	tt.Type("x")
	if tr = lv.turn; tr.part(2).dx.x >= one*1.3 || tr.part(0).gap.x <= 0 {
		t.Errorf("typing on: %+v after %v", tr.parts, one)
	}
	ed.opts.Motion = func() Motion { return Motion{HardText: true} }
	settle(tt)
	tt.Type("x")
	if lv.turn != nil {
		t.Error("with HardText, typing slid the text")
	}
}

func TestTypedMarksTurn(t *testing.T) {
	tt, ed := newTester(t, "")
	tt.Type("a **b**")
	settle(tt)
	tt.Type(" ")
	if tr := ed.rows[ed.ids[0]].turn; tr == nil || len(tr.out) != 2 {
		t.Errorf("typing past the construct: %+v", tr)
	}
}

func TestViewGlides(t *testing.T) {
	tt, ed := newTester(t, strings.Repeat("a line of text\n", 60))
	settle(tt)
	// How far down the view is, the lines being as high.
	at := func() float32 {
		i := ed.caretPara()
		b := ed.rows[ed.ids[i]].el.LayoutBounds()
		return float32(i)*b.H - b.Y
	}
	still := at()
	seen := map[float32]bool{}
	for range 40 {
		tt.Key(0, ui.KeyDown)
		for range 6 {
			seen[at()] = true
			tt.Advance(frame)
		}
	}
	settle(tt)
	if at() <= still {
		t.Fatal("the view did not follow the caret")
	}
	if len(seen) < 60 {
		t.Errorf("the view was at %d places on its way, want steps between lines", len(seen))
	}
	i := ed.caretPara()
	lv := ed.rows[ed.ids[i]]
	_, y, h := ed.caretIn(i, lv)
	if need, ok := ed.outOfView(i, lv.above+y, h); !ok || need != 0 {
		t.Errorf("the caret is %v out of view", need)
	}
}

// TestMotionStrip writes the frames of a turn to $LIVEMD_STRIP, to look at.
func TestMotionStrip(t *testing.T) {
	path := os.Getenv("LIVEMD_STRIP")
	if path == "" {
		t.Skip("LIVEMD_STRIP is not set")
	}
	tt, _ := newTester(t, "他抬头看见**远处的灯火**一点点亮起来，有`code`和*很慢*的风。\n", Options{FontSize: 18, LineHeight: 1.8, PaddingX: 16, PaddingY: 6})
	settle(tt)
	var shots []*image.RGBA
	shoot := func() {
		im := tt.Image()
		c := image.NewRGBA(image.Rect(0, 0, im.Rect.Dx(), im.Rect.Dy()/8))
		draw.Draw(c, c.Rect, im, image.Point{}, draw.Src)
		shots = append(shots, c)
	}
	for range 4 {
		tt.Key(0, ui.KeyRight)
		settle(tt)
	}
	shoot()
	tt.Key(0, ui.KeyRight)
	for range 11 {
		shoot()
		tt.Advance(frame)
	}
	settle(tt)
	tt.Key(0, ui.KeyHome)
	for range 11 {
		shoot()
		tt.Advance(frame)
	}
	settle(tt)
	for _, c := range []string{"天", "色", "暗"} {
		tt.Type(c)
		for range 5 {
			shoot()
			tt.Advance(frame)
		}
	}
	w, h := shots[0].Rect.Dx(), shots[0].Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h*len(shots)))
	for i, s := range shots {
		draw.Draw(out, image.Rect(0, i*h, w, (i+1)*h), s, image.Point{}, draw.Src)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}

// BenchmarkTurnFrame draws a frame of a paragraph of 2000 runes on its way,
// typed at its start: each of its lines slides on its own.
func BenchmarkTurnFrame(b *testing.B) {
	tt, ed := newTester(b, strings.Repeat("风从**河面**上吹过来，谁也没有再开口。", 90))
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

// Past a picture, higher than half the view, the view glides too.
func TestViewGlidesPastPictures(t *testing.T) {
	for _, height := range []int{675, 2000} {
		dir := t.TempDir()
		writePicture(t, filepath.Join(dir, "a.png"), 1200, height)
		tt, ed := newTester(t, strings.Repeat("前文\n", 20)+"![](a.png)\n\n"+strings.Repeat("后文\n", 30), Options{ImageDirFunc: func() string { return dir }})
		const line = 20
		ed.doc.SetSelection(ed.text.paraStart(line), ed.text.paraStart(line))
		for range 4 {
			settlePictures(t, tt, ed) // each may bring the next into view
		}
		top := func() float32 {
			y, ok := ed.rowTop(line)
			if !ok {
				t.Fatal("the picture's line is not laid out")
			}
			return y
		}
		press := func(key ui.Key, to int) {
			t.Helper()
			was, start, most, steps := top(), top(), float32(0), []float32{}
			tt.Key(0, key)
			for range 40 {
				now := top()
				most, was = max(most, abs32(now-was)), now
				steps = append(steps, now)
				tt.Frame()
			}
			far := abs32(was - start)
			if ed.caretPara() != to || far < 200 || most > far/4 {
				t.Errorf("a picture %d high: to line %d, %v far, %v in a frame: %v", height, ed.caretPara(), far, most, steps)
			}
			lv := ed.view(to, ed.width)
			_, y, h := ed.caretIn(to, lv)
			if need, ok := ed.outOfView(to, lv.above+y, h); !ok || need != 0 {
				t.Errorf("the caret is %v out of view", need)
			}
		}
		press(ui.KeyDown, line+1)
		// The line of the picture is above the view now.
		ed.list.ScrollBy(ed.view(line, ed.width).h - 60 + top())
		tt.Frame()
		press(ui.KeyUp, line)
	}
}
