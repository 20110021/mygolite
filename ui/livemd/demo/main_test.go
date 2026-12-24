package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/livemd"
)

func TestView(t *testing.T) {
	doc := livemd.NewDocument(sample)
	tt := ui.NewTester(func() { view(doc) }, 860, 680)
	tt.Frame()
	tt.Type("x")
	if want := strings.Replace(sample, "# ", "# x", 1); doc.Text() != want { // in the title
		t.Fatal("the editor does not have the focus")
	}
}

func TestSoftnessKeys(t *testing.T) {
	tt := ui.NewTester(func() { view(livemd.NewDocument(sample)) }, 860, 680)
	tt.Frame()
	tt.Key(ui.Super, ui.Key3)
	tt.Key(ui.Super, ui.Key0)
	tt.Key(ui.Super, ui.Key6)
	if want := "⌘1–4 柔和程度：很柔（260 毫秒）　⌘0 打字柔和出现：关　⌘5–8 光标：细圆角（1.5 点）"; !tt.HasText(want) {
		t.Errorf("no %q in %q", want, tt.Texts())
	}
	if tt.Type("x"); !tt.Focused("Markdown") {
		t.Error("the editor lost the focus")
	}
}
