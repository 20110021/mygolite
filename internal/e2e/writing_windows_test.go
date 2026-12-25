//go:build windows && (amd64 || arm64)

package e2e

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestCaretBreathes watches a caret at rest on the screen: the system fades
// it out and in, for which the window draws no frame, also after the GPU
// device went.
func TestCaretBreathes(t *testing.T) {
	ms := time.Millisecond
	var frames atomic.Int32
	var supported atomic.Bool
	since := time.Now()
	w := newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 300, Height: 200, AlwaysOnTop: true, Content: ui.View(func() {
		c := ui.Current()
		setBackground(style.RGB(255, 255, 255))
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			frames.Add(1)
			supported.Store(c.BreathesCaret())
			p.Caret(ui.Rect{X: r.X + 100, Y: r.Y + 60, W: 6, H: 40}, style.RGB(0, 0, 0), 1, since,
				ui.Breath{Rest: 300 * ms, Lit: 330 * ms, Fade: 250 * ms, Dark: 230 * ms, Cycles: 28})
		})
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if !supported.Load() {
		if onMain(win.TestReducesMotion) {
			t.Skip("animations are off: a setting of this computer")
		}
		if !onMain(win.TestCanCompose) {
			t.Skip("no DirectComposition")
		}
		t.Fatal("the system does not fade the caret")
	}
	breathes := func(when string) {
		t.Helper()
		eventually(t, when+": the system's caret", func() bool {
			return onMain(func() bool { return win.TestRestingCaret(w.NativeHandle()) })
		})
		time.Sleep(200 * ms) // the frames' own is gone by then
		drawn := frames.Load()
		lo, hi, between, samples := 255, 0, 0, 0
		for start := time.Now(); time.Since(start) < 2500*ms; {
			r, _, _, ok := screenColor(w, 103, 80)
			if !ok {
				t.Fatal("the screen cannot be read")
			}
			v := int(r)
			lo, hi = min(lo, v), max(hi, v)
			if v > 40 && v < 215 {
				between++
			}
			samples++
		}
		t.Logf("%s: from %d to %d, %d of %d samples between, %d frames", when, lo, hi, between, samples, frames.Load()-drawn)
		if lo > 10 || hi < 245 || between < 5 {
			t.Errorf("%s: the caret does not fade out and in", when)
		}
		if n := frames.Load() - drawn; n != 0 {
			t.Errorf("%s: the window drew %d frames", when, n)
		}
	}
	breathes("at rest")
	if onMain(func() bool { return win.TestLoseComposition(false) }) {
		time.Sleep(500 * ms)
		breathes("after the device went")
	}
}

// TestWindowButtonsFade fades the window controls of a hidden title bar:
// they go from the screen, and still take clicks.
func TestWindowButtonsFade(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 400, Height: 200, AlwaysOnTop: true, TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(func() {
		setBackground(style.RGB(255, 255, 255))
	})})
	// The close button's red under the pointer.
	red := func() (int, bool) {
		_, g, _, ok := titleButtonColor(w, "close")
		return int(g), ok
	}
	eventually(t, "the close button", func() bool { g, ok := red(); return ok && g < 80 })
	w.SetWindowButtonsOpacity(0.5)
	eventually(t, "half of the close button", func() bool { g, ok := red(); return ok && g > 120 && g < 180 })
	w.SetWindowButtonsOpacity(0)
	eventually(t, "the close button gone", func() bool { g, ok := red(); return ok && g > 250 })
	if n := len(onMain(func() []string { return win.TestCaptionButtons(w.NativeHandle()) })); n != 3 {
		t.Errorf("%d buttons take clicks, want 3", n)
	}
	w.SetWindowButtonsOpacity(1)
	eventually(t, "the close button back", func() bool { g, ok := red(); return ok && g < 80 })
}

// TestPointerHidesTyping types with the pointer over a text input: it hides
// until it moves.
func TestPointerHidesTyping(t *testing.T) {
	value := ui.NewSignal("")
	focused := false
	w := newWindow(t, mygo.WindowOptions{X: 40, Y: 40, Width: 300, Height: 200, AlwaysOnTop: true, Content: ui.View(func() {
		ui.TextInput(value).OnFocus(func(f bool) { focused = f }).Focus()
	})})
	eventually(t, "the field's focus", func() bool { return onMain(func() bool { return focused }) })
	if !onMain(win.TestHidesPointer) {
		t.Skip("the pointer stays while typing: a setting of this computer")
	}
	move := func(x float64) {
		mygo.RunOnMain(func() { win.TestInputMove(w.NativeHandle(), x, 100) })
	}
	shows := func() bool { return onMain(win.TestPointerShows) }
	move(100)
	eventually(t, "the pointer", shows)
	mygo.RunOnMain(func() { win.TestSurfaceTyping(w.NativeHandle(), 'A', 0, 0x11) }) // Ctrl+A
	if !shows() {
		t.Error("a shortcut hid the pointer")
	}
	mygo.RunOnMain(func() { win.TestSurfaceTyping(w.NativeHandle(), 'A', 'a') })
	if shows() {
		t.Error("the pointer stays while typing")
	}
	move(140)
	eventually(t, "the pointer after it moved", shows)
}
