// Command demo opens a window with a livemd editor, to try how it feels:
//
//	go run ./ui/livemd/demo [file.md]
//
// It never writes the file. ⌘1 to ⌘4 set how softly things move, and ⌘0
// whether what is typed does; ⌘5 to ⌘8 set the caret's shape.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/livemd"
)

//go:embed sample.md
var sample string

func main() {
	title, src := "livemd", sample
	if len(os.Args) > 1 {
		b, err := os.ReadFile(os.Args[1])
		if err != nil {
			log.Fatal(err)
		}
		title, src = os.Args[1]+" (not saved)", string(b)
	}
	doc := livemd.NewDocument(src)
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: "livemd", Submenu: []*mygo.MenuItem{{Role: mygo.RoleQuit}}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		mygo.NewWindow(mygo.WindowOptions{Title: title, Width: 860, Height: 680, Content: ui.View(func() { view(doc) })})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// settles are how softly things move at ⌘1 to ⌘4.
var settles = []struct {
	name string
	d    time.Duration
}{{"轻快", 120 * time.Millisecond}, {"柔和", 180 * time.Millisecond}, {"很柔", 260 * time.Millisecond}, {"慢", 380 * time.Millisecond}}

// carets are its widths at ⌘5 to ⌘8.
var carets = []struct {
	name string
	w    float32
}{{"细直线", 1}, {"细圆角", 1.5}, {"中圆角", 1.75}, {"粗圆角", 2}}

func view(doc *livemd.Document) {
	at, hard, shape := ui.NewSignal(1), ui.NewSignal(false), ui.NewSignal(2)
	key := func(k ui.Key, m ui.Modifiers) bool {
		if m != ui.Super {
			return false
		}
		switch k {
		case ui.Key1, ui.Key2, ui.Key3, ui.Key4:
			at.Set(int(k - ui.Key1))
		case ui.Key5, ui.Key6, ui.Key7, ui.Key8:
			shape.Set(int(k - ui.Key5))
		case ui.Key0:
			hard.Set(!hard.Peek())
		default:
			return false
		}
		return true
	}
	fill := style.Of(style.Width(style.Fill), style.Height(style.Fill))
	ui.Column().Style(fill, style.Background(style.Palette.Surface)).Children(func() {
		ui.DynamicOn(shape.Get, func(i int) {
			livemd.Editor(doc, livemd.Options{
				FontSize: 16, LineHeight: 1.8, MaxWidth: 640, PaddingX: 32, PaddingY: 48, Placeholder: "写点什么…",
				Theme:  livemd.Theme{CaretWidth: carets[i].w},
				OnKey:  key,
				Motion: func() livemd.Motion { return livemd.Motion{Settle: settles[at.Peek()].d, HardText: hard.Peek()} },
			}).Style(style.Width(style.Fill), style.Grow(1), style.Height(0)).Focus()
		})
		ui.Text(func() string {
			s := settles[at.Get()]
			typed := "开"
			if hard.Get() {
				typed = "关"
			}
			return fmt.Sprintf("⌘1–4 柔和程度：%s（%d 毫秒）　⌘0 打字柔和出现：%s　⌘5–8 光标：%s（%g 点）", s.name, s.d.Milliseconds(), typed, carets[shape.Get()].name, carets[shape.Get()].w)
		}).Style(style.Padding(8, 16), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}
