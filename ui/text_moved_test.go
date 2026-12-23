package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestTextMoved checks that a text whose runes are each somewhere else
// paints as its pieces painted alone, once for each rune that shows.
func TestTextMoved(t *testing.T) {
	const s = "灯火 one two 三，gone"
	red, blue := style.RGB(200, 0, 0), style.RGB(0, 0, 200).Alpha(0.4)
	piece := func(r int) (dx float32, c style.Color) {
		switch {
		case r < 4:
			return 0, red
		case r < 10:
			return -7.3, blue
		case r < 13:
			return 12.6, red
		}
		return 3, style.Color{}
	}
	calls := 0
	glyphs := func(draw func(p *Painter, l *TextLayout)) []scene.Glyph {
		tt := NewTester(func() {
			l := ShapeText(s, style.FontSize(16), 90)
			Box().Style(style.Size(200, 100)).Draw(func(p *Painter, r Rect) { draw(p, l) })
		}, 200, 100)
		tt.Frame()
		g := slices.Clone(tt.scene().Glyphs)
		slices.SortFunc(g, func(a, b scene.Glyph) int {
			if a.Y != b.Y {
				return int(a.Y - b.Y)
			}
			return int(a.X - b.X)
		})
		return g
	}
	one := glyphs(func(p *Painter, l *TextLayout) {
		calls = 0
		p.TextMoved(l, 20, 5, func(r int) (float32, style.Color) { calls++; return piece(r) })
	})
	many := glyphs(func(p *Painter, l *TextLayout) {
		for _, at := range []int{0, 4, 10} {
			dx, _ := piece(at)
			p.TextColored(l, 20+dx, 5, red, func(r int) (style.Color, bool) {
				if d, c := piece(r); d == dx {
					return c, true
				}
				return red.Alpha(0), true
			})
		}
	})
	if len(one) == 0 || !slices.Equal(one, many) {
		t.Errorf("moved:\n%v\nin pieces:\n%v", one, many)
	}
	if n := len([]rune(s)); calls > n {
		t.Errorf("asked for %d runes of %d", calls, n)
	}
}
