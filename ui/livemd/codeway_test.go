package livemd

import (
	"fmt"
	"image"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// scaleOf returns the pixels per DIP of a frame of a tester's window.
func scaleOf(img *image.RGBA) float32 { return float32(img.Bounds().Dx()) / 600 }

// oneBlock looks down the view, right of all text, and returns what is wrong
// with the backgrounds of code there: that a block is not in one color, as its
// parts lie over each other, or that there are more or fewer than want.
func oneBlock(tt *ui.Tester, ed *editor, want int) string {
	img := tt.Image()
	s := scaleOf(img)
	b := ed.el.Bounds()
	x := int((b.X + ed.margin(b.W) + ed.column(b.W) - 2.5*codeRadius) * s)
	at := func(y int) int {
		r, _, _, _ := img.At(x, y).RGBA()
		return int(r >> 8)
	}
	y, end := int(b.Y*s)+1, int((b.Y+b.H)*s)-1
	paper, blocks := 255, 0
	for y < end {
		if at(y) >= paper-1 {
			y++
			continue
		}
		from := y
		for y < end && at(y) < paper-1 {
			y++
		}
		blocks++
		mid := at((from + y) / 2)
		for k := from + 2; k < y-2; k++ { // but for its edges
			if d := at(k) - mid; d < -1 || d > 1 {
				return fmt.Sprintf("a block from %d to %d is %d at %d, and %d in its middle", from, y, at(k), k, mid)
			}
		}
	}
	if want >= 0 && blocks != want {
		return fmt.Sprintf("%d blocks show, want %d", blocks, want)
	}
	return ""
}

const codeText = "上\n```\none\ntwo\n```\n中\n下\n下\n下"

// The background of a code block stays one as lines come, go, and turn to code
// or to text, and lies under no text that follows it.
func TestCodeBlockIsOne(t *testing.T) {
	typed := func(s string) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Type(s) } }
	key := func(m ui.Modifiers, k ui.Key) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Key(m, k) } }
	for _, c := range []struct {
		name, src string // with a bar for the caret
		do        func(tt *ui.Tester)
		after     int // blocks at the end
	}{
		{"a fence closes", "上\n```\none\ntwo\n``|\n中\n下", typed("`"), 1},
		{"a fence opens", "上\n``|\none\ntwo\n```\n中\n下", typed("`"), 1},
		{"Enter after a fence", "上\n```|\n中\n下", key(0, ui.KeyEnter), 1},
		{"Enter after a fence at the end", "上\n```|", key(0, ui.KeyEnter), 1},
		{"Enter in code", strings.Replace(codeText, "one", "one|", 1), key(0, ui.KeyEnter), 1},
		{"Enter at its end", strings.Replace(codeText, "two", "two|", 1), key(0, ui.KeyEnter), 1},
		{"Backspace in code", strings.Replace(codeText, "two", "|two", 1), key(0, ui.KeyBackspace), 1},
		{"a line joins its fence", strings.Replace(codeText, "one", "|one", 1), key(0, ui.KeyBackspace), 1},
		{"a fence breaks", strings.Replace(codeText, "```\none", "```|\none", 1), key(0, ui.KeyBackspace), 0},
		{"Enter above", strings.Replace(codeText, "上", "上|", 1), key(0, ui.KeyEnter), 1},
		{"into code", strings.Replace(codeText, "上", "上|", 1), key(0, ui.KeyDown), 1},
		{"out of code", strings.Replace(codeText, "one", "|one", 1), key(ui.Cmd, ui.KeyUp), 1},
	} {
		at := len([]rune(c.src[:strings.Index(c.src, "|")]))
		tt, ed := newWriter(t, strings.Replace(c.src, "|", "", 1), at)
		c.do(tt)
		for k := range 40 {
			if bad := oneBlock(tt, ed, -1); bad != "" {
				t.Errorf("%s, frame %d: %s", c.name, k, bad)
				break
			}
			tt.Frame()
		}
		settle(tt)
		if bad := oneBlock(tt, ed, c.after); bad != "" {
			t.Errorf("%s, at rest: %s", c.name, bad)
		}
		frames := tt.Stats().Frames
		tt.Advance(20 * frame)
		if n := tt.Stats().Frames - frames; n > 1 {
			t.Errorf("%s: at rest it took %d frames", c.name, n)
		}
	}
}

// What follows a block makes way for it, and is not under it meanwhile.
func TestCodeBlockOpens(t *testing.T) {
	tt, ed := newWriter(t, "上\n```\n中\n下\n下", 5)
	tt.Key(0, ui.KeyEnter)
	for k := range 12 {
		img := tt.Image()
		s := scaleOf(img)
		b := ed.rows[ed.ids[4]].el.Bounds()
		x, y := int((b.X+ed.margin(b.W)+ed.column(b.W)-20)*s), int((b.Y+b.H/2)*s)
		if r, _, _, _ := img.At(x, y).RGBA(); r>>8 < 254 {
			t.Fatalf("frame %d: the line after the block is over it", k)
		}
		tt.Frame()
	}
}

// Each letter goes on from where it was as its line turns to code, and back,
// in the middle of the way too.
func TestCodeGrows(t *testing.T) {
	tt, ed := newWriter(t, "上\n``\nfunc main\n```\n下", 4)
	at := func() letter {
		lv, a := ed.rows[ed.ids[2]], letterAt(ed, 2, 5)
		a.x += lv.left
		a.y += lv.el.Bounds().Y
		return a
	}
	was := at()
	for round, act := range []func(){
		func() { tt.Type("`") },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Type("`") },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Type("`") },
	} {
		act()
		for k := range 4 + 40*(round/4) {
			if k > 0 {
				tt.Frame()
			}
			now := at()
			if !now.near(was, 5) {
				t.Errorf("round %d, frame %d: a letter goes from %+v to %+v", round, k, was, now)
			}
			was = now
		}
	}
	settle(tt)
	lv := ed.rows[ed.ids[2]]
	if lv.turn != nil || lv.info.code != codeBody {
		t.Errorf("at rest: %+v, %v", lv.turn, lv.info.code)
	}
}

// Whatever is typed and wherever the view is, a block is one, and all comes to
// rest.
func TestCodeBlockAnyway(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	source := false
	for range 6 {
		tt, ed := newWriter(t, strings.Repeat("上\n```go\nfunc main\n\n    x := 1\n```\n\n中\n", 12), 40)
		for k := range 120 {
			n := ed.text.Len()
			switch r.IntN(12) {
			case 0, 1:
				tt.Key(0, ui.KeyEnter)
			case 2, 3:
				tt.Key(0, ui.KeyBackspace)
			case 4:
				tt.Type("`")
			case 5:
				tt.Type("```")
			case 6:
				tt.Type("x")
			case 7:
				tt.Key(ui.Cmd, ui.KeyZ)
			case 8:
				tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			case 9:
				tt.Scroll(ui.Point{X: 100, Y: 100}, 0, float32(r.IntN(400)-200))
			case 10:
				ed.setSel(r.IntN(n+1), r.IntN(n+1), 0)
			case 11:
				at := r.IntN(n + 1)
				ed.setSel(at, at, 0)
				if r.IntN(3) == 0 {
					source = !source
					ed.setSource(source)
				}
			}
			for range r.IntN(5) {
				tt.Frame()
			}
			if a, z := ed.selection(); a == z {
				if bad := oneBlock(tt, ed, -1); bad != "" {
					t.Fatalf("step %d: %s", k, bad)
				}
			}
		}
		if source {
			source = false
			ed.setSource(false)
		}
		settle(tt)
		frames := tt.Stats().Frames
		tt.Advance(20 * frame)
		if n := tt.Stats().Frames - frames; n > 1 {
			t.Errorf("at rest it took %d frames", n)
		}
	}
}

// BenchmarkCodeFrame draws a frame of a view of code: as a line comes, as all
// of it turns to code or to text, and with a letter typed.
func BenchmarkCodeFrame(b *testing.B) {
	line := "	return strings.Repeat(line, n) + tail\n"
	for _, c := range []struct {
		name     string
		at       int
		act, too func(tt *ui.Tester)
	}{
		{"line", 200, func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter) }, func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyZ) }},
		{"turning", 3, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }, func(tt *ui.Tester) { tt.Type("`") }},
		{"typing", 200, func(tt *ui.Tester) { tt.Type("x") }, func(tt *ui.Tester) { tt.Type("x") }},
	} {
		b.Run(c.name, func(b *testing.B) {
			tt, _ := newWriter(b, "```\n"+strings.Repeat(line, 60)+"```\n下\n", c.at)
			for i := 0; b.Loop(); i++ {
				if i%8 == 0 {
					b.StopTimer()
					if i%16 == 0 {
						c.act(tt)
					} else {
						c.too(tt)
					}
					b.StartTimer()
				}
				tt.Frame()
			}
		})
	}
}
