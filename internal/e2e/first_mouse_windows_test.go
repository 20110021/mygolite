//go:build windows && (amd64 || arm64)

package e2e

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestConsumeActivationClickInactiveInput checks wheel, hover, and file drops
// over an inactive window when ConsumeActivationClick is enabled on Windows:
// native UI and embedded WebViews keep all three while inactive, while a
// regular WebView2 page disables its child control until the window activates.
func TestConsumeActivationClickInactiveInput(t *testing.T) {
	file := filepath.Join(t.TempDir(), "drop.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	focusOther := func(t *testing.T) *mygo.Window {
		t.Helper()
		var frames atomic.Int32
		other := newWindow(t, mygo.WindowOptions{
			Width: 200, Height: 150, X: 400, Y: 40,
			Content: ui.View(func() {
				ui.Text("Other").Draw(countFrames(&frames))
			}),
		})
		eventually(t, "the other native frame built", func() bool { return frames.Load() > 0 })
		other.Focus()
		requireForeground(t, other)
		eventually(t, "the other window focused", other.IsFocused)
		// Park the pointer on the other window so a previous test's cursor
		// position cannot trigger hover on the target window before deactivation.
		mygo.RunOnMain(func() { win.TestInputMove(other.NativeHandle(), 50, 50) })
		return other
	}

	t.Run("native", func(t *testing.T) {
		var frames, hovered, dropped atomic.Int32
		var content ui.Element // main thread only
		w := newWindow(t, mygo.WindowOptions{
			Width: 300, Height: 200, X: 40, Y: 40,
			ConsumeActivationClick: true,
			Content: ui.View(func() {
				ui.ScrollView().Style(fill).Draw(countFrames(&frames)).Children(func() {
					content = ui.Box().Style(s.Width(300), s.Height(600)).
						OnHover(func(in bool) {
							if in {
								hovered.Store(1)
							}
						}).
						OnFileDrop(func(files []string) { dropped.Store(int32(len(files))) })
				})
			}),
		})
		// How far the content scrolled up, read on the main thread.
		scrolled := func() float32 { return onMain(func() float32 { return -content.Bounds().Y }) }
		eventually(t, "the native frame built", func() bool { return frames.Load() > 0 })
		focusOther(t)
		hovered.Store(0)

		eventually(t, "hover over inactive native UI", func() bool {
			mygo.RunOnMain(func() { win.TestInputMove(w.NativeHandle(), 100, 100) })
			return hovered.Load() == 1
		})
		mygo.RunOnMain(func() { win.TestInputWheel(w.NativeHandle(), 100, 100) })
		eventually(t, "wheel scroll over inactive native UI", func() bool {
			return scrolled() > 0
		})
		droppedFile, supported := dragFiles(w, 100, 100, []string{file})
		if !supported || !droppedFile {
			t.Fatalf("inactive native drop: supported=%v dropped=%v", supported, droppedFile)
		}
		eventually(t, "drop over inactive native UI", func() bool { return dropped.Load() == 1 })
		if w.IsFocused() {
			t.Fatal("hover, wheel, or drop activated the window")
		}
	})

}
