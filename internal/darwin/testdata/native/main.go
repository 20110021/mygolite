package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.WhenReady(func() { mygo.NewWindow(mygo.WindowOptions{Content: ui.View(func() { ui.Text("Native") })}) })
	mygo.App.Run()
}
