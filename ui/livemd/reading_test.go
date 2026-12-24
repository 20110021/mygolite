package livemd

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/ui"
)

func readingTester(t testing.TB, src string, on bool, o Options) (*ui.Tester, *editor, *ui.Signal[bool]) {
	t.Helper()
	ro := ui.NewSignal(on)
	o.ReadOnlyFunc = ro.Get
	tt, ed := newTester(t, src, o)
	return tt, ed, ro
}

// Read-only, nothing in the editor changes the document, and it shows as it
// reads; then all is as before.
func TestReadOnlyComesAndGoes(t *testing.T) {
	const src = "前**粗**后\n- 一\n- 二"
	changes, images := 0, 0
	tt, ed, ro := readingTester(t, src, false, Options{OnChange: func() { changes++ }, OnImages: func(Images) { images++ }})
	ed.setSel(3, 3, 0)
	tt.Type("新")
	settle(tt)
	const now = "前**新粗**后\n- 一\n- 二"
	if shown(ed, 0) != "前**新粗**后" || changes != 1 {
		t.Fatalf("typed, it shows %q", shown(ed, 0))
	}
	ro.Set(true)
	settle(tt)
	caret := func() bool { return ed.rows[ed.ids[0]].shown.caret >= 0 }
	var n platform.AccessNode
	if ed.access(&n); shown(ed, 0) != "前新粗后" || caret() || n.States&platform.AccessReadOnly == 0 {
		t.Errorf("read-only it shows %q, a caret: %v, states %v", shown(ed, 0), caret(), n.States)
	}
	at := ui.Point{X: 100, Y: 20}
	tt.SetClipboard("贴")
	for _, act := range []func(){
		func() { tt.Type("字") },
		func() { ed.SetMarkedText(nil, "zi", ui.TextInputRange{Start: 2, End: 2}) },
		func() { ed.ReplaceText(nil, "字") },
		func() { tt.Key(0, ui.KeyEnter) },
		func() { tt.Key(0, ui.KeyBackspace) },
		func() { tt.Key(0, ui.KeyDelete) },
		func() { tt.Key(0, ui.KeyTab) },
		func() { tt.Key(ui.Cmd, ui.KeyV) },
		func() { tt.Key(ui.Cmd, ui.KeyB) },
		func() { tt.Key(ui.Cmd, ui.KeyZ) },
		func() { ed.setSel(0, 5, 0); tt.Key(ui.Cmd, ui.KeyX) },
		func() { tt.DropFiles(at, "/a.png") },
	} {
		act()
		tt.Frame()
		if err := tt.Focus("Markdown"); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"cut", "paste", "undo", "redo", "bold", "delete"} {
		if ed.Command(name, false) {
			t.Errorf("%s acts", name)
		}
	}
	if ed.doc.Text() != now || changes != 1 || images != 0 || ed.compose != "" || tt.DragFiles(at) {
		t.Errorf("read-only it became %q, %d changes, %d images, composing %q", ed.doc.Text(), changes, images, ed.compose)
	}
	ed.setSel(0, 5, 0)
	if tt.Key(ui.Cmd, ui.KeyC); tt.Clipboard() != "前**新粗"[:len("前**新粗")] {
		t.Errorf("copied %q", tt.Clipboard())
	}
	ro.Set(false)
	settle(tt)
	ed.setSel(4, 4, 0) // which shows the caret
	tt.Frame()
	if !caret() || shown(ed, 0) != "前**新粗**后" {
		t.Errorf("again to be written, it shows %q, a caret: %v", shown(ed, 0), caret())
	}
	tt.Type("字")
	if ed.doc.Text() != "前**新字粗**后\n- 一\n- 二" || !tt.DragFiles(at) {
		t.Errorf("typed, it is %q", ed.doc.Text())
	}
	// What is being composed is kept.
	ed.SetMarkedText(nil, "xin", ui.TextInputRange{Start: 3, End: 3})
	ro.Set(true)
	settle(tt)
	if ed.doc.Text() != "前**新字xin粗**后\n- 一\n- 二" || ed.compose != "" {
		t.Errorf("composing, it became %q", ed.doc.Text())
	}
}

// Read-only, the keys scroll, softly, and what is selected stays.
func TestReadOnlyKeysScroll(t *testing.T) {
	tt, ed, _ := readingTester(t, strings.Repeat("海风从窗外吹进来。\n", 200), true, viewed(16, 30, NewViewport(0, 0)))
	ed.setSel(2, 5, 0)
	settle(tt)
	line := ed.look.rowHeight()
	y := func() float32 {
		at, above := ed.opts.Viewport.Top()
		return (float32(ed.text.paraAt(at)) + above) * line
	}
	tt.Key(0, ui.KeyDown)
	if d := y(); d <= 0 || d > line {
		t.Errorf("the first frame scrolls %v", d)
	}
	settle(tt)
	if d := y(); abs32(d-2*line) > 0.5 {
		t.Errorf("down scrolls %v, want %v", d, 2*line)
	}
	tt.Key(0, ui.KeyUp)
	settle(tt)
	if d := y(); abs32(d) > 0.5 {
		t.Errorf("up scrolls to %v", d)
	}
	for range 3 { // while on its way
		tt.Key(0, ui.KeyDown)
	}
	settle(tt)
	if d := y(); abs32(d-6*line) > 0.5 {
		t.Errorf("down three times scrolls %v, want %v", d, 6*line)
	}
	top := func() int { at, _ := ed.opts.Viewport.Top(); return ed.text.paraAt(at) }
	was := top()
	tt.Key(0, ui.KeySpace)
	tt.Advance(time.Second)
	if n := top(); n <= was+5 {
		t.Errorf("space goes from line %d to %d", was, n)
	}
	tt.Key(ui.Shift, ui.KeySpace)
	tt.Advance(time.Second)
	if n := top(); n != was {
		t.Errorf("and back to %d, not %d", n, was)
	}
	tt.Key(0, ui.KeyEnd)
	settle(tt)
	if last := ed.rows[ed.ids[len(ed.ids)-1]]; last == nil {
		t.Error("the end is not in view")
	}
	tt.Key(0, ui.KeyDown) // no further
	settle(tt)
	tt.Key(0, ui.KeyHome)
	settle(tt)
	if d := y(); abs32(d) > 0.5 || ed.anchor != 2 || ed.caret != 5 {
		t.Errorf("home scrolls to %v, %d to %d selected", d, ed.anchor, ed.caret)
	}
	tt.Key(ui.Shift, ui.KeyRight)
	if ed.anchor != 2 || ed.caret != 6 {
		t.Errorf("shift and right selects %d to %d", ed.anchor, ed.caret)
	}
}
