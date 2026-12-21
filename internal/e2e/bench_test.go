//go:build !js

package e2e

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The benchmarks time what the real backend adds to the Go side that the
// root package's benchmarks measure: the webview's messages, its custom
// scheme, and opening windows. Like the tests, they need a desktop session:
//
//	MYGO_E2E=1 go test -run '^$' -bench . ./internal/e2e

// BenchmarkContentWindowOpen opens a window of native UI, until it paints
// its first frame.
func BenchmarkContentWindowOpen(b *testing.B) {
	built := make(chan struct{}, 1)
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(8)).Children(func() {
			ui.Text("Bench").Style(style.FontSize(20))
			for i := range 20 {
				ui.Text("Row " + strconv.Itoa(i))
			}
		}).Draw(func(*ui.Painter, ui.Rect) {
			select {
			case built <- struct{}{}:
			default:
			}
		})
	}
	for b.Loop() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "Bench", Width: 400, Height: 300, Content: ui.View(view)})
		select {
		case <-built:
		case <-time.After(wait.Guard):
			b.Fatal("no frame")
		}
		w.Destroy()
	}
}
