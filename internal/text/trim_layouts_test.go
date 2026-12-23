package text

import (
	"strconv"
	"testing"
)

// A window going idle keeps the layouts its last frames asked for, and not
// those each key left behind, which no frame comes to forget.
func TestTrimLayouts(t *testing.T) {
	s := New()
	st := Style{Size: 14}
	label := s.Layout(Params{Text: "label", Style: st})
	var last *Layout
	for i := range 50 {
		s.Layout(Params{Text: "label", Style: st})
		last = s.Layout(Params{Text: "typed " + strconv.Itoa(i), Style: st, Width: 200})
		s.EndFrame()
	}
	if s.layoutCount < 51 {
		t.Fatalf("%d layouts kept while frames go on", s.layoutCount)
	}
	s.TrimLayouts()
	if s.layoutCount > 4 || s.layoutBytes <= 0 {
		t.Errorf("%d layouts, %d bytes kept once idle", s.layoutCount, s.layoutBytes)
	}
	if s.Layout(Params{Text: "label", Style: st}) != label || s.Layout(Params{Text: "typed 49", Style: st, Width: 200}) != last {
		t.Error("forgot what the last frame asked for")
	}
	for range 5 {
		s.EndFrame()
	}
	if s.TrimLayouts(); s.layoutCount != 0 || s.layoutBytes != 0 || s.newest != nil {
		t.Errorf("%d layouts, %d bytes left", s.layoutCount, s.layoutBytes)
	}
}
