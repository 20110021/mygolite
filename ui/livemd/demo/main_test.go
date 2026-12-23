package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/livemd"
)

func TestView(t *testing.T) {
	doc := livemd.NewDocument(sample)
	tt := ui.NewTester(func() { view(doc) }, 860, 680)
	tt.Frame()
	tt.Type("x")
	if doc.Text() != "x"+sample {
		t.Fatal("the editor does not have the focus")
	}
}
