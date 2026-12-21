//go:build (darwin && !ios) || (windows && (amd64 || arm64))

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestConsumeActivationClick(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("native/%v", enabled), func(t *testing.T) {
			var clicks, pressesAtSecondClick, frames, nativeDowns, nativeUps atomic.Int32
			opts := mygo.WindowOptions{
				Width: 300, Height: 200, X: 40, Y: 40,
				ConsumeActivationClick: enabled,
			}
			// The halves count the presses and releases that reach
			// them, and their clicks.
			observe := func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					nativeDowns.Add(1)
				case ui.PointerRelease:
					nativeUps.Add(1)
				}
			}
			opts.Content = ui.View(func() {
				root := ui.Box().Style(fill).Draw(countFrames(&frames))
				root.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
						ui.Box().Style(style.Grow(1)).OnPointer(observe).OnClick(func() { clicks.Add(1) })
						ui.Box().Style(style.Grow(1)).OnPointer(observe).OnClick(func() { pressesAtSecondClick.Store(clicks.Add(1)) })
					})
				})
			})
			w := newWindow(t, opts)
			eventually(t, "the native frame built", func() bool { return frames.Load() > 0 })
			shownOnScreen(t, w)
			other := newWindow(t, mygo.WindowOptions{Width: 200, Height: 150, X: 400, Y: 40, Content: ui.View(func() { ui.Text("Other") })})
			other.Focus()
			requireForeground(t, other)
			eventually(t, "the other window focused", other.IsFocused)
			checkActivationHit(t, w, "native", enabled)
			if !appClick(w, 100, 100) {
				t.Skip("click automation not available on this platform")
			}
			eventually(t, "the clicked window focused", w.IsFocused)
			// Use a different target for the second click. Its handler
			// records the count after both presses have been handled,
			// so a transient count of one cannot satisfy the assertion.
			appClick(w, 200, 100)
			want := int32(2)
			if enabled {
				want = 1
			}
			eventually(t, "the second native click handled", func() bool { return pressesAtSecondClick.Load() > 0 })
			if got := pressesAtSecondClick.Load(); got != want {
				t.Fatalf("clicks after the second click = %d, want %d", got, want)
			}
			if got := nativeDowns.Load(); got != want {
				t.Fatalf("pointer downs after the second click = %d, want %d", got, want)
			}
			if got := nativeUps.Load(); got != want {
				t.Fatalf("pointer ups after the second click = %d, want %d", got, want)
			}
		})
	}
}
