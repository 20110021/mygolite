//go:build windows && (amd64 || arm64)

package text

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// Runs placed by the advances before them are where hit testing finds them,
// whatever a text mixes.
func TestDWriteRunPlaces(t *testing.T) {
	words := []string{"他抬起头，", "看见远处的灯火", "「谁也没有再开口。」", "——", "……", "a quiet town", " ", "  ", "\t", "\n", "🌊", "👩‍👩‍👧", "é", "日本語かな", "한국어", "AVATAR", "ffi", "שלום", "123", "\u00ad", "\u200b", "\u3000"}
	rng := rand.New(rand.NewPCG(3, 4))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	defer func() { e.hitRuns = false }()
	for it := range 300 {
		var b strings.Builder
		for range 1 + rng.IntN(40) {
			b.WriteString(words[rng.IntN(len(words))])
		}
		text := []rune(b.String())
		style := Style{Size: float32(12 + rng.IntN(10))}
		if it%7 == 0 {
			style.LetterSpacing = 1.5
		}
		var spans []Span
		for at := 0; it%2 == 0 && at < len(text); {
			at = min(at+1+rng.IntN(12), len(text))
			sp := Span{End: at, Weight: []int{0, 700}[rng.IntN(2)], Italic: rng.IntN(4) == 0, Size: []float32{0, 0, 20}[rng.IntN(3)]}
			if rng.IntN(8) == 0 {
				sp.LetterSpacing = 2
			}
			spans = append(spans, sp)
		}
		width := []float32{0, 60, 200, 431.7}[rng.IntN(4)]
		e.resetScratch()
		e.hitRuns = false
		got := e.shapeText(text, style, spans, width, false, false)
		e.hitRuns = true
		want := e.shapeText(text, style, spans, width, false, false)
		if len(got) != len(want) {
			t.Fatalf("%q: %d lines, want %d", string(text), len(got), len(want))
		}
		for i := range want {
			if len(got[i].runs) != len(want[i].runs) {
				t.Fatalf("%q line %d: %d runs, want %d", string(text), i, len(got[i].runs), len(want[i].runs))
			}
			for k, w := range want[i].runs {
				g := got[i].runs[k]
				if g.font != w.font || g.start != w.start || len(g.glyphs) != len(w.glyphs) {
					t.Fatalf("%q line %d: run %d is another", string(text), i, k)
				}
				for j := range w.glyphs {
					if d := g.glyphs[j].X - w.glyphs[j].X; d > 0.02 || d < -0.02 {
						t.Fatalf("%q at %v line %d run %d glyph %d is at %v, want %v", string(text), width, i, k, j, g.glyphs[j].X, w.glyphs[j].X)
					}
				}
			}
		}
	}
}

// Long text takes time by its length.
func BenchmarkLayoutLong(b *testing.B) {
	for _, n := range []int{2000, 8000, 32000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s := newSystem()
			text := []rune(strings.Repeat("风从河面吹来，没有标点的一整段文字", n/17))
			s.mu.Lock()
			defer s.mu.Unlock()
			e := s.engine().(*dwrite)
			for b.Loop() {
				e.resetScratch()
				e.shapeText(text, Style{Size: 16}, nil, 536, false, false)
			}
		})
	}
}
