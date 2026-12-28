package livemd

import (
	"image"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// ink returns how dark a frame is, in all.
func ink(img *image.RGBA) float64 {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		n += 255 - int(img.Pix[i])
	}
	return float64(n) / 255
}

// Text whose marks are complete, or no longer are, goes from one look to the
// other bit by bit: it is never darker nor paler than both, but for what two
// fonts lie over each other, and does not turn in a frame.
func TestTextRestyles(t *testing.T) {
	typed := func(s string) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Type(s) } }
	back := func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace) }
	bold := func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyB) }
	for _, c := range []struct {
		name, src string // with a bar at each end of the selection
		do        func(tt *ui.Tester)
		most      float64 // how much of it may change in a frame
	}{
		{"bold", "海 **灯火阑珊处 sea wind*| 上", typed("*"), 0.09},
		{"italic", "海 *灯火阑珊处 sea wind| 上", typed("*"), 0.09},
		{"code", "海 `灯火阑珊处 sea wind| 上", typed("`"), 0.09},
		{"a link", "海 [灯火阑珊处 sea wind](a| 上", typed(")"), 0.03},
		{"struck", "海 ~~灯火阑珊处 sea wind~| 上", typed("~"), 0.03},
		{"bold no more", "海 **灯火阑珊处 sea wind**| 上", back, 0.09},
		{"code no more", "海 `灯火阑珊处 sea wind`| 上", back, 0.09},
		{"struck no more", "海 ~~灯火阑珊处 sea wind~~| 上", back, 0.03},
		{"bold by a key", "海 |灯火阑珊处 sea wind| 上", bold, 0.03},
		{"plain by a key", "海 **|灯火阑珊处 sea wind|** 上", bold, 0.03},
	} {
		ends := strings.Split(c.src, "|")
		tt, ed := newWriter(t, strings.Join(ends, ""), 0)
		a := len([]rune(ends[0]))
		if len(ends) == 2 {
			ed.setSel(a-1, a-1, 0)
			settle(tt)
			tt.Key(0, ui.KeyRight)
			tt.Advance(20 * frame) // at rest, and the caret as dark as it gets
		} else {
			ed.setSel(a, a+len([]rune(ends[1])), 0)
			settle(tt)
		}
		seen := []float64{ink(tt.Image())}
		c.do(tt)
		for range 24 {
			seen = append(seen, ink(tt.Image()))
			tt.Frame()
		}
		from, to := seen[0], seen[len(seen)-1]
		for k, v := range seen {
			if v < min(from, to)*0.87 || v > max(from, to)*1.03 {
				t.Errorf("%s, frame %d: %.0f dark, on the way from %.0f to %.0f", c.name, k, v, from, to)
			}
			if k > 0 && max(v-seen[k-1], seen[k-1]-v) > max(from, to)*c.most {
				t.Errorf("%s, frame %d: from %.0f to %.0f dark at once, on the way from %.0f to %.0f", c.name, k, seen[k-1], v, from, to)
			}
		}
		settle(tt)
		if lv := ed.rows[ed.ids[0]]; lv.turn != nil {
			t.Errorf("%s: it did not come to rest", c.name)
		}
	}
}

// Each letter goes on from where, and as dark as, it was, as marks come and go
// before it is at rest.
func TestRestylesOn(t *testing.T) {
	tt, ed := newWriter(t, "海 `灯火 sea wind 上", 14)
	settle(tt)
	lv := func() *lineView { return ed.rows[ed.ids[0]] }
	at := func() float32 { return letterAt(ed, 0, 10).x }
	ed.restartBlink()
	x, dark := at(), ink(tt.Image())
	tt.Type("`")
	settle(tt)
	ed.restartBlink()
	most := (ink(tt.Image()) - dark) * 0.35 // of what completing it changes, in any font
	tt.Key(0, ui.KeyBackspace)
	settle(tt)
	ed.restartBlink()
	for round := range 6 {
		if round%2 == 0 {
			tt.Type("`")
		} else {
			tt.Key(0, ui.KeyBackspace)
		}
		for k := range 4 {
			if k > 0 {
				tt.Frame()
			}
			x1, dark1 := at(), ink(tt.Image())
			if abs32(x1-x) > 4 || max(dark1-dark, dark-dark1) > most {
				t.Errorf("round %d, frame %d: a letter from %v to %v, %.0f to %.0f dark, and at most %.0f", round, k, x, x1, dark, dark1, most)
			}
			x, dark = x1, dark1
		}
		if n := len(lv().turn.layers); n > maxLayers {
			t.Errorf("round %d: %d looks fade", round, n)
		}
	}
	settle(tt)
	if lv().turn != nil {
		t.Error("it did not come to rest")
	}
}

// Whatever marks come and go, what fades is of the text, in order, and comes to
// rest.
func TestRestylesAnyway(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	keys := []string{"*", "**", "`", "~~", "[", "](a)", "字", "ab ", "👍", "é", "\n"}
	for range 8 {
		tt, ed := newWriter(t, strings.Repeat("海风 **sea** `从窗` ~~外~~ *吹进来* [灯](a) ", 6)+"\n# 夜**航**船\n- 灯`火`", 20)
		for range 150 {
			n := ed.text.Len()
			switch r.IntN(8) {
			case 0, 1, 2:
				tt.Type(keys[r.IntN(len(keys))])
			case 3:
				tt.Key(0, ui.KeyBackspace)
			case 4:
				tt.Key(ui.Cmd, []ui.Key{ui.KeyB, ui.KeyI, ui.KeyZ}[r.IntN(3)])
			case 5:
				a := r.IntN(n + 1)
				ed.setSel(a, min(n, a+r.IntN(60)), 0)
			case 6:
				a := r.IntN(n + 1)
				ed.setSel(a, a, 0)
			case 7:
				tt.Compose("zh", 2)
				tt.Type("中")
			}
			for range r.IntN(4) {
				tt.Frame()
			}
			for _, lv := range ed.rows {
				if lv.turn == nil {
					continue
				}
				for _, s := range lv.turn.layers {
					last := 0
					for _, q := range s.of {
						if q.start < last || q.end <= q.start || q.at < 0 || q.at+q.end-q.start > lv.displayLen() {
							t.Fatalf("%+v fades after rune %d in a line of %d", q, last, lv.displayLen())
						}
						last = q.end
					}
				}
			}
		}
		settle(tt)
		frames := tt.Stats().Frames
		tt.Advance(20 * frame)
		if n := tt.Stats().Frames - frames; n > 1 {
			t.Errorf("at rest it took %d frames", n)
		}
	}
}

// BenchmarkRestyleFrame draws a frame of a long paragraph some of which turns
// bold, or to code, and back.
func BenchmarkRestyleFrame(b *testing.B) {
	for _, mark := range []string{"*", "`"} {
		b.Run(mark, func(b *testing.B) {
			long := strings.Repeat("海风从窗外吹进来", 125)
			tt, _ := newWriter(b, long+" "+mark+"灯火阑珊处 sea wind "+long, 1016)
			for i := 0; b.Loop(); i++ {
				if i%8 == 0 {
					b.StopTimer()
					if i%16 == 0 {
						tt.Type(mark)
					} else {
						tt.Key(0, ui.KeyBackspace)
					}
					b.StartTimer()
				}
				tt.Frame()
			}
		})
	}
}
