package livemd

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sourceTester is newTester with the editor showing the source while on is
// true.
func sourceTester(t testing.TB, src string, on bool) (*ui.Tester, *editor, *ui.Signal[bool]) {
	t.Helper()
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "a.png"), 600, 500)
	show := ui.NewSignal(on)
	o := viewed(16, 30, NewViewport(0, 0))
	o.SourceFunc = show.Get
	o.ImageDirFunc = func() string { return dir }
	tt, ed := newTester(t, src, o)
	settlePictures(t, tt, ed)
	return tt, ed, show
}

// The source shows as plain text does, and gone it leaves no trace.
func TestSourceView(t *testing.T) {
	tt, ed, show := sourceTester(t, everything, false)
	was := map[int]string{}
	for p := range ed.text.ParagraphCount() {
		was[p] = shown(ed, p)
	}
	n := ed.doc.Count(0, ed.doc.Len())
	show.Set(true)
	settle(tt)
	first := ed.view(1, ed.width) // the first has no room above it
	for p := range ed.text.ParagraphCount() {
		lv := ed.view(p, ed.width)
		if s, _ := ed.text.line(p); shown(ed, p) != s {
			t.Errorf("%q shows as %q", s, shown(ed, p))
		}
		if lv.h != first.h || lv.left != first.left || lv.key.folds {
			t.Errorf("line %d is %v high at %v, the first %v at %v", p, lv.h, lv.left, first.h, first.left)
		}
		for _, r := range lv.runs {
			if r.color != ed.look.Text {
				t.Errorf("line %d has %v", p, r.color)
			}
		}
	}
	for i := range []rune(everything) {
		if ed.caret != i {
			t.Fatalf("right: the caret is at %d, want %d", ed.caret, i)
		}
		tt.Key(0, ui.KeyRight)
	}
	if got := ed.doc.Count(0, ed.doc.Len()); got != n || ed.doc.Plain() {
		t.Errorf("the source counts %+v, the document %+v", got, n)
	}
	ed.doc.SetSelection(len([]rune(everything)), len([]rune(everything)))
	show.Set(false)
	settle(tt)
	for p := range ed.text.ParagraphCount() {
		if got := shown(ed, p); got != was[p] {
			t.Errorf("line %d shows as %q again, was %q", p, got, was[p])
		}
	}
}

// The document is Markdown all the same.
func TestSourceKeys(t *testing.T) {
	for _, c := range []struct {
		src  string
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{"- 一|", 0, ui.KeyEnter, "- 一\n- |"},
		{"1. 一|", 0, ui.KeyEnter, "1. 一\n2. |"},
		{"- 一\n- |二", 0, ui.KeyTab, "- 一\n  - |二"},
		{"```|", 0, ui.KeyEnter, "```\n|\n```"},
		{"「他说|", 0, ui.KeyEnter, "「他说\n「|"},
		{"```\n|码\n```\n尾", 0, ui.KeyDown, "```\n码\n|```\n尾"},
		{"- 一|", 0, ui.KeyHome, "|- 一"},
	} {
		src, at := caretOf(wide(c.src))
		tt, ed, _ := sourceTester(t, src, true)
		ed.doc.SetIndent(IndentTyped)
		ed.doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(c.mods, c.key)
		tt.Frame()
		if got := narrow(withCaret(ed)); got != c.want {
			t.Errorf("%q key %v\n got %q\nwant %q", c.src, c.key, got, c.want)
		}
	}
	tt, ed, _ := sourceTester(t, "那是灯火", true)
	ed.doc.SetSelection(2, 4)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if got := shown(ed, 0); got != "那是**灯火**" {
		t.Errorf("made bold it shows %q", got)
	}
	// What is composed is text as what is around it.
	ed.doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	ed.SetMarkedText(nil, "xin", ui.TextInputRange{Start: 3, End: 3})
	if lv := ed.view(0, ed.width); lv.key.composeAs != 0 {
		t.Errorf("composed it reads as %v", lv.key.composeAs)
	}
	ed.ReplaceText(nil, "新")
	if got := ed.text.String(); got != "**新**那是**灯火**" {
		t.Errorf("composed in bold it is %q", got)
	}
}

// Going to the source and back, the caret's line stays where it is on the
// screen, or, with the caret out of view, what is read at its top.
func TestSourceKeepsThePlace(t *testing.T) {
	src := strings.Repeat("# 章\n\n　　海风从**窗外**吹进来，带着一点*咸味*，他笑了一下。\n\n![](a.png)\n\n```\n码\n```\n\n- 项\n", 20)
	for _, inView := range []bool{true, false} {
		tt, ed, show := sourceTester(t, src, false)
		line := ed.text.ParagraphCount() / 2
		for !strings.Contains(string(ed.runesOf(line)), "海风") {
			line++
		}
		at := ed.text.paraStart(line) + 6
		ed.setSel(at, at, 0)
		settle(tt)
		settlePictures(t, tt, ed)
		ed.list.ScrollBy(150) // from the bottom, where the caret came in view
		settle(tt)
		if !inView {
			ed.list.ScrollBy(-3000)
			settle(tt)
			settlePictures(t, tt, ed)
		}
		for _, on := range []bool{true, false, true, false} {
			lv := ed.rows[ed.ids[line]]
			if inView != (lv != nil && ed.caretHeld(line)) {
				t.Fatalf("source %v: the caret is in view: %v", !on, !inView)
			}
			top, _ := ed.opts.Viewport.Top()
			p := ed.text.paraAt(top)
			var y float32
			if inView {
				y = lv.el.LayoutBounds().Y
			}
			show.Set(on)
			for frame := range 40 {
				tt.Frame()
				if inView {
					if lv = ed.rows[ed.ids[line]]; lv == nil || abs32(lv.el.LayoutBounds().Y-y) > 1 || frame > 20 && abs32(lv.el.Bounds().Y-y) > 1 {
						t.Fatalf("source %v, frame %d: the caret's line left its place", on, frame)
					}
				} else if now, _ := ed.opts.Viewport.Top(); ed.text.paraAt(now) != p {
					t.Fatalf("source %v, frame %d: the top is line %d, was %d", on, frame, ed.text.paraAt(now), p)
				}
			}
			settlePictures(t, tt, ed)
			if ed.caret != at {
				t.Errorf("the caret went from %d to %d", at, ed.caret)
			}
		}
	}
}

// Marks slide in and out as at the caret, and a plain document has none.
func TestSourceMoves(t *testing.T) {
	tt, ed, show := sourceTester(t, "尾\n前**粗**后\n平常的一行", false)
	for _, on := range []bool{true, false} {
		show.Set(on)
		tt.Frame()
		if ed.view(1, ed.width).turn == nil {
			t.Errorf("source %v: the marks do not move", on)
		}
		if ed.view(2, ed.width).turn != nil {
			t.Errorf("source %v: a line without marks moves", on)
		}
		settle(tt)
	}
	ed.doc.SetPlain(true)
	settle(tt)
	laid := ed.stats.laid
	show.Set(true)
	settle(tt)
	if ed.stats.laid != laid {
		t.Errorf("plain text laid out %d lines for its source", ed.stats.laid-laid)
	}
}

// Each time, however soon after the last, the lines glide to their places from
// where they show, far as that may be, and what becomes another thing fades.
func TestSourceGlides(t *testing.T) {
	para := "　　海风从**窗外**吹进来，带着一点*咸味*，他笑了一下，又停住。\n\n"
	src := strings.Repeat("## 章\n\n"+para+"![](a.png)\n\n"+para+"```\n码\n码\n```\n\n| 船 | 号 |\n|---|---|\n| 甲 | 17 |\n\n- 项 **一**\n\n", 12)
	for _, gap := range []int{60, 7, 2} {
		tt, ed, show := sourceTester(t, src, false)
		at := ed.text.paraStart(30)
		ed.setSel(at, at, 0)
		settle(tt)
		settlePictures(t, tt, ed)
		ed.list.ScrollBy(150)
		settle(tt)
		settlePictures(t, tt, ed)
		far, faded, speed := float32(0), 0, map[uint64]float32{}
		for n := range 8 {
			was := tops(ed)
			seen := map[uint64][2]float32{} // now, and two frames on
			for id, lv := range ed.rows {
				if tr := lv.turn; tr != nil && tr.was > 0 {
					at := func(d time.Duration) float32 {
						return 1 - tr.was*(spring{x: 1}).after(ed.c.Now().Add(d).Sub(tr.since), ed.motion().Settle).x
					}
					seen[id] = [2]float32{at(0), at(2 * motionStep)}
				}
			}
			show.Set(n%2 == 0)
			tt.Frame()
			for id, y := range tops(ed) {
				y0, ok := was[id]
				lv := ed.rows[id]
				if !ok || y0 > 400 && y > 400 {
					continue
				}
				way := abs32(lv.el.LayoutBounds().Y - y0)
				far = max(far, way)
				if d := abs32(y - y0); d > way*0.2+12+speed[id] { // on as fast as it was
					t.Fatalf("every %d frames, switch %d: a line jumped %v of %v", gap, n, d, way)
				}
				if tr := lv.turn; lv.key.folds || strings.HasPrefix(lv.info.text, "## ") || lv.info.code != noCode {
					if tr == nil || tr.was == 0 {
						t.Fatalf("every %d frames, switch %d: %q does not fade", gap, n, lv.info.text)
					}
					faded++
					if s, ok := seen[id]; ok && (tr.was < s[0]-0.02 || tr.was > s[1]+0.02) {
						t.Errorf("every %d frames, switch %d: %q was seen %v, and fades from %v", gap, n, lv.info.text, s, tr.was)
					}
				}
			}
			for range gap - 1 {
				was := tops(ed)
				tt.Frame()
				clear(speed)
				for id, y := range tops(ed) {
					if y0, ok := was[id]; ok {
						speed[id] = abs32(y - y0)
					}
				}
			}
		}
		if far < 300 || faded == 0 {
			t.Errorf("every %d frames: lines went %v at most, %d faded", gap, far, faded)
		}
		settle(tt)
		for id, y := range tops(ed) {
			if lv := ed.rows[id]; abs32(y-lv.el.LayoutBounds().Y) > 0.5 || lv.turn != nil && lv.el.LayoutBounds().Y < 400 {
				t.Errorf("a line does not come to rest: %v from its place", y-lv.el.LayoutBounds().Y)
			}
		}
	}
}
