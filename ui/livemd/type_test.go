package livemd

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// OnType hears what the user types, composing too, and nothing else.
func TestOnType(t *testing.T) {
	n := 0
	tt, _ := newTester(t, "一", Options{OnType: func() { n++ }})
	defer tt.Close()
	for _, step := range []struct {
		name string
		do   func()
		want int
	}{
		{"a character", func() { tt.Type("好") }, 1},
		{"a composition", func() { tt.Compose("n", 1); tt.Compose("ni", 2) }, 2},
		{"what it commits", func() { tt.Type("你") }, 1},
		{"a new line", func() { tt.Key(0, ui.KeyEnter) }, 1},
		{"Backspace", func() { tt.Key(0, ui.KeyBackspace) }, 0},
		{"an arrow", func() { tt.Key(0, ui.KeyLeft) }, 0},
		{"pasting", func() { tt.SetClipboard("纸"); tt.Key(ui.Cmd, ui.KeyV) }, 0},
		{"undoing", func() { tt.Key(ui.Cmd, ui.KeyZ) }, 0},
	} {
		n = 0
		step.do()
		if n != step.want {
			t.Errorf("%s types %d times, want %d", step.name, n, step.want)
		}
	}
}
