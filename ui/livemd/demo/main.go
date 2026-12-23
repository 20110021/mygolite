// Command demo opens a window with a livemd editor, to try how it feels:
//
//	go run ./ui/livemd/demo [file.md]
//
// It never writes the file.
package main

import (
	_ "embed"
	"log"
	"os"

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

func view(doc *livemd.Document) {
	fill := style.Of(style.Width(style.Fill), style.Height(style.Fill))
	ui.Column().Style(fill, style.Background(style.Palette.Surface)).Children(func() {
		livemd.Editor(doc, livemd.Options{
			FontSize: 16, LineHeight: 1.8, MaxWidth: 640, PaddingX: 32, PaddingY: 48, Placeholder: "写点什么…",
		}).Style(fill).Focus()
	})
}
