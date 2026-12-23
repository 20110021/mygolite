package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui/livemd"
)

// mdDoc is what md-type and md-scroll show: a novel of a million runes,
// the caret in the middle of it for typing.
var mdDoc *livemd.Document

func livemdContent() {
	var b strings.Builder
	n := 0
	for i := 0; n < 1_000_000; i++ {
		p := "他抬起头，看见**远处的灯火**一点点亮起来，像是有人在*很慢很慢地*说话。风从河面上吹过来，带着潮湿的气味，谁也没有再开口。\n\n"
		if i%60 == 0 {
			p = fmt.Sprintf("## 第%d章\n\n", i/60+1)
		}
		b.WriteString(p)
		n += len([]rune(p))
	}
	mdDoc = livemd.NewDocument(b.String())
	if mode == "md-type" {
		mdDoc.SetSelection(n/2, n/2)
	}
	livemd.Editor(mdDoc, livemd.Options{FontSize: 16, LineHeight: 1.8, MaxWidth: 640, PaddingX: 32, PaddingY: 48}).Style(fill).Focus()
}
