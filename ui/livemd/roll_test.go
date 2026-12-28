package livemd

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	rollHead = "　　海风从窗外"
	rollText = "吹进来，带着一点咸味。他沿着堤岸走了很久，灯火在身后一盏一盏地亮起来，"
	rollTail = "像是有人在说话。"
	rollNext = "\n　　夜里的船慢慢靠岸。\n　　他停下来听。\n"
)

// newRoll returns a narrow window with a sentence in its first line, selected,
// or, without it, the caret where it is to go.
func newRoll(t testing.TB, with bool) (*ui.Tester, *editor) {
	src, a := rollHead+rollTail+rollNext, len([]rune(rollHead))
	if with {
		src = rollHead + rollText + rollTail + rollNext
	}
	tt, ed := newWriter(t, src, a)
	tt.Resize(260, 260)
	settle(tt)
	if with {
		ed.setSel(a, a+len([]rune(rollText)), 0)
		settle(tt)
	}
	ed.restartBlink()
	return tt, ed
}

// band returns how dark the row of line i is, where it shows.
func band(tt *ui.Tester, ed *editor, i int) float64 {
	img := tt.Image()
	s := float32(img.Rect.Dx()) / ed.el.Bounds().W
	b := ed.rows[ed.ids[i]].el.Bounds()
	n := 0
	for y := int(b.Y * s); y < min(int((b.Y+b.H)*s), img.Rect.Max.Y); y++ {
		for x := range img.Rect.Max.X {
			n += 255 - int(img.Pix[y*img.Stride+4*x])
		}
	}
	return float64(n) / 255
}

// A sentence comes as the lines below make room for it, and goes as they close
// over it: never over them, and bit by bit.
func TestSentenceRolls(t *testing.T) {
	for _, c := range []struct {
		name string
		with bool
		do   func(tt *ui.Tester)
	}{
		{"deleted", true, func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }},
		{"pasted", false, func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyV) }},
		{"undone", true, func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyZ) }},
	} {
		tt, ed := newRoll(t, c.with)
		tt.SetClipboard(rollText)
		rest := band(tt, ed, 1)
		if c.name == "undone" {
			tt.Key(0, ui.KeyBackspace)
			settle(tt)
		}
		from := ink(tt.Image())
		c.do(tt)
		var seen, bands []float64
		for range 24 {
			seen, bands = append(seen, ink(tt.Image())), append(bands, band(tt, ed, 1))
			tt.Frame()
		}
		to := seen[len(seen)-1]
		most := max(to-from, from-to) // in any font
		for k, v := range seen {
			if b := bands[k]; b-rest > most*0.12 {
				t.Errorf("%s, frame %d: the line below is %.0f dark, with what is over it, and %.0f without, on the way from %.0f to %.0f", c.name, k, b, rest, from, to)
			}
			was := from
			if k > 0 {
				was = seen[k-1]
			}
			if d := max(v-was, was-v); d > most*0.32 {
				t.Errorf("%s, frame %d: from %.0f to %.0f dark at once, on the way from %.0f to %.0f", c.name, k, was, v, from, to)
			}
		}
		settle(tt)
		if ed.rows[ed.ids[0]].turn != nil {
			t.Errorf("%s: it did not come to rest", c.name)
		}
	}
}

// More than some sentences are there at once, as is a letter typed over one.
func TestMuchComesAtOnce(t *testing.T) {
	tt, ed := newRoll(t, false)
	tt.SetClipboard(strings.Repeat(rollText, 8))
	tt.Key(ui.Cmd, ui.KeyV)
	if tr := ed.rows[ed.ids[0]].turn; tr != nil {
		t.Errorf("much came bit by bit: %+v", tr.parts)
	}
	tt, ed = newRoll(t, true)
	tt.Type("天")
	tr, at := ed.rows[ed.ids[0]].turn, len([]rune(rollHead))
	if tr == nil {
		t.Fatal("a sentence typed over went at once")
	}
	if p := tr.part(at); p.roll != 0 || p.gap.x != typedGap {
		t.Errorf("a letter typed over a sentence comes as %+v", p)
	}
	for _, s := range tr.strips {
		if s.at[0].taken && s.at[0].start == at {
			t.Errorf("%+v is under it", s.at[0])
		}
	}
}

// Whatever comes and goes, and however fast, all comes to rest as if it had been
// there.
func TestRollsAnyway(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 9))
	for round := range 8 {
		tt, ed := newWriter(t, strings.Repeat(rollHead+rollText+"**灯火**"+rollTail+"\n", 6)+"- "+rollText+"\n# "+rollText, 30)
		if round%2 == 0 {
			tt.Resize(260, 400)
		}
		for range 120 {
			n := ed.text.Len()
			switch r.IntN(8) {
			case 0, 1:
				a := r.IntN(n + 1)
				ed.setSel(a, min(n, a+20+r.IntN(80)), 0)
				if r.IntN(2) == 0 {
					tt.Key(0, ui.KeyBackspace)
				}
			case 2:
				tt.SetClipboard(rollText + []string{"", "`灯`", "**火", rollText}[r.IntN(4)])
				tt.Key(ui.Cmd, ui.KeyV)
			case 3:
				tt.Key(ui.Cmd, ui.KeyZ)
			case 4:
				tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			case 5:
				tt.Type("海")
			case 6:
				tt.Key(0, []ui.Key{ui.KeyEnter, ui.KeyBackspace, ui.KeyLeft}[r.IntN(3)])
			case 7:
				tt.Compose("hai", 3)
				tt.Type("海")
			}
			for range r.IntN(4) {
				tt.Frame()
			}
			for _, lv := range ed.rows {
				if lv.turn == nil {
					continue
				}
				last := 0
				for _, p := range lv.turn.parts {
					if p.end <= last && p.end > 0 || p.end > lv.displayLen() {
						t.Fatalf("a part ends at %d, after %d, in a line of %d", p.end, last, lv.displayLen())
					}
					last = p.end
				}
				for _, s := range lv.turn.strips {
					last := 0
					for _, c := range s.at {
						if c.start < last || c.end <= c.start {
							t.Fatalf("%+v goes after rune %d", c, last)
						}
						last = c.end
					}
				}
			}
		}
		settle(tt)
		settle(tt)
		ed.restartBlink()
		frames := tt.Stats().Frames
		tt.Advance(20 * frame)
		if n := tt.Stats().Frames - frames; n > 1 {
			t.Errorf("round %d: at rest it took %d frames", round, n)
		}
		still := func() []byte {
			ed.restartBlink()
			for _, lv := range ed.rows {
				if lv.el.Valid() {
					lv.el.Repaint()
				}
			}
			tt.Frame()
			return bytes.Clone(tt.Image().Pix)
		}
		ed.setSel(0, 0, 0)
		tt.Advance(4 * time.Second) // the scrollbar goes too
		a := still()
		for _, lv := range ed.rows {
			if lv.turn != nil && lv.el.Valid() && lv.el.Bounds().H > 0 && lv.el.Bounds().Y+lv.el.Bounds().H > 0 && lv.el.Bounds().Y < ed.el.Bounds().H {
				t.Errorf("a line in view is not at rest")
			}
		}
		if !bytes.Equal(a, still()) {
			t.Error("at rest it goes on changing")
		}
	}
}

// BenchmarkRollFrame draws a frame of a long paragraph a sentence comes to, and
// goes from.
func BenchmarkRollFrame(b *testing.B) {
	long := strings.Repeat("海风从窗外吹进来", 125)
	tt, _ := newWriter(b, long+long, 1000)
	tt.SetClipboard(rollText)
	for i := 0; b.Loop(); i++ {
		if i%8 == 0 {
			b.StopTimer()
			if i%16 == 0 {
				tt.Key(ui.Cmd, ui.KeyV)
			} else {
				tt.Key(ui.Cmd, ui.KeyZ)
			}
			b.StartTimer()
		}
		tt.Frame()
	}
}
