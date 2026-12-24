package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestDifference(t *testing.T) {
	for _, c := range []struct{ old, s, want string }{
		{"一二", "一二", ""},
		{"", "一", "0-0 一"},
		{"一", "", "0-3 "},
		{"一三", "一二三", "3-3 二"},
		{"一丁二", "一七二", "3-6 七"}, // which share bytes
		{"　　甲\n　　乙", "　　甲\n　　丙\n　　乙", "10-10 　　丙\n"},
		{"　　甲\n　　丙\n　　乙", "　　甲\n　　乙", "10-20 "},
		{"甲\n甲\n", "甲\n甲\n甲\n", "8-8 甲\n"},
		{"甲", "甲\n", "3-3 \n"},
	} {
		start, end, with := difference(c.old, c.s)
		got := fmt.Sprintf("%d-%d %s", start, end, with)
		if start == end && with == "" {
			got = ""
		}
		if got != c.want || c.old[:start]+with+c.old[end:] != c.s {
			t.Errorf("%q to %q is %q, want %q", c.old, c.s, got, c.want)
		}
	}
}

// The caret stays with its text.
func TestReloadCaret(t *testing.T) {
	for _, c := range []struct{ src, now, want string }{
		{"甲\n乙|丙\n", "甲\n乙丙\n", "甲\n乙|丙\n"},
		{"甲\n乙|丙\n", "新\n甲\n乙丙\n", "新\n甲\n乙|丙\n"},
		{"甲\n|乙丙\n", "甲\n新\n乙丙\n", "甲\n新\n|乙丙\n"},
		{"甲\n　　|乙\n", "甲\n　　新\n　　乙\n", "甲\n　　新\n　　|乙\n"},
		{"甲\n新\n乙|丙\n", "甲\n乙丙\n", "甲\n乙|丙\n"},
		{"甲\n乙|丙\n丁", "改\n乙丙\n改丁", "改\n乙|丙\n改丁"}, // with changes around it
		{"甲\n乙丙|\n丁", "新甲\n新\n乙丙\n新丁", "新甲\n新\n乙丙|\n新丁"},
		{"甲\n乙丙|\n丁", "甲\n丁", "甲\n|丁"},
		{"|甲\n乙", "新\n甲\n乙", "|新\n甲\n乙"},
		{"一二|三", "一二三四五", "一二|三四五"},
		{"一二三|", "一二三四五", "一二三|四五"},
		{"一二|三", "一", "一|"},
		{"一二|三", "", "|"},
		{"甲\n|", "甲\n乙\n", "甲\n|乙\n"},
		{"甲|\r\n乙", "新\r\n甲\r\n乙", "新\n甲|\n乙"},
	} {
		src, at := caretOf(strings.ReplaceAll(c.src, "\r", ""))
		if strings.Contains(c.src, "\r") {
			src = strings.ReplaceAll(src, "\n", "\r\n")
		}
		d := NewDocument(src)
		d.SetSelection(at, at)
		d.Reload(c.now)
		r := []rune(d.text.String())
		if got := string(r[:d.caret]) + "|" + string(r[d.caret:]); got != c.want || d.Text() != c.now || d.anchor != d.caret {
			t.Errorf("%q read again as %q is %q, want %q", c.src, c.now, got, c.want)
		}
	}
	// The same text is no change; another clears the history.
	d := NewDocument("一")
	d.Replace(1, 1, "二")
	v := d.Version()
	if d.Reload("一二"); d.Version() != v || !d.CanUndo() {
		t.Error("the same text changed the document")
	}
	if d.Reload("一二\r\n"); d.CanUndo() || d.Text() != "一二\r\n" {
		t.Errorf("read again it is %q, undo %v", d.Text(), d.CanUndo())
	}
}

// At its start a text shows what starts it now.
func TestReloadAtTheStart(t *testing.T) {
	tt, ed := newTester(t, book(3000), viewed(16, 30, NewViewport(0, 0)))
	ed.doc.Reload("新的开头。\n\n" + book(3000))
	settle(tt)
	if top, above := ed.opts.Viewport.Top(); top != 0 || above != 0 || shown(ed, 0) != "新的开头。" || !ed.quiet {
		t.Errorf("it shows from %d, %v, first %q", top, above, shown(ed, 0))
	}
}

// Whatever another app does to a file, what the user reads stays where it is,
// frame by frame, and the caret with its text.
func TestReloadKeepsTheView(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	lines := func(n int) []string {
		var out []string
		for i := range n {
			switch rng.IntN(9) {
			case 0:
				out = append(out, "")
			case 1:
				out = append(out, fmt.Sprintf("## 第 %d 章 %d", i, rng.IntN(1e6)))
			case 2:
				out = append(out, fmt.Sprintf("- 项 %d", rng.IntN(1e6)))
			default:
				out = append(out, fmt.Sprintf("　　第 %d 段，", rng.IntN(1e6))+strings.Repeat("海风从**窗外**吹进来，", 1+rng.IntN(6)))
			}
		}
		return out
	}
	moved := 0
	for round := range 40 {
		old := lines(300)
		tt, ed := newTester(t, strings.Join(old, "\n"), viewed(16, 30, NewViewport(0, 0)))
		ed.list.ScrollBy(float32(2000 + rng.IntN(4000)))
		settle(tt)
		if round%4 == 0 {
			tt.SetFocused(false)
		}
		top, _ := ed.opts.Viewport.Top()
		p := ed.text.paraAt(top)
		for old[p] == "" { // one that can be told from others
			ed.list.ScrollBy(ed.look.rowHeight())
			settle(tt)
			top, _ = ed.opts.Viewport.Top()
			p = ed.text.paraAt(top)
		}
		caret := p
		if round%3 == 0 {
			caret = p + 3 // in view
		} else if round%3 == 1 {
			caret = 5
		}
		for old[caret] == "" {
			caret++
		}
		ed.doc.anchor, ed.doc.caret = ed.text.paraStart(caret)+1, ed.text.paraStart(caret)+1
		// Lines come, go and change, but for the top one and the caret's.
		var now []string
		for i, s := range old {
			if n := rng.IntN(12); i == p || i == caret || n > 3 {
				now = append(now, s)
			} else if n == 0 {
				now = append(now, "改过的一段。")
			} else if n == 1 {
				now = append(now, s, "新的一段。", "")
			}
		}
		if round%10 == 9 { // far more of them than are in view
			now = append(lines(3000), now...)
		}
		was := ed.rows[ed.ids[p]]
		y, reads, at := was.el.Bounds().Y, *was.info, top-ed.text.paraStart(p)
		ed.doc.Reload(strings.Join(now, "\n"))
		for frame := range 30 {
			tt.Frame()
			got, _ := ed.opts.Viewport.Top()
			q := ed.text.paraAt(got)
			lv := ed.rows[ed.ids[q]]
			if s, _ := ed.text.line(q); s != old[p] || lv == nil {
				t.Fatalf("round %d, frame %d: the top line is %q, was %q", round, frame, s, old[p])
			} else if !lv.info.same(&reads) {
				// It wraps otherwise, as in an item that came before it: what
				// was read at the top is in the line there.
				from, to, _ := topLine(ed)
				if r := ed.text.paraStart(q) + at; r < from || r > to {
					t.Fatalf("round %d, frame %d: rune %d of the top line is not at the top, which has %d to %d", round, frame, at, from, to)
				}
				moved++
			} else if b := lv.el.Bounds().Y; abs32(b-y) > 0.6 {
				t.Fatalf("round %d, frame %d: the top line went from %v to %v", round, frame, y, b)
			}
		}
		if s, _ := ed.text.line(ed.caretPara()); s != old[caret] || ed.caret != ed.text.paraStart(ed.caretPara())+1 {
			t.Errorf("round %d: the caret went from %q to %q", round, old[caret], s)
		}
		whole := parser.New(ed.doc.extensions())
		whole.Set(ed.text.String())
		for k := range ed.text.ParagraphCount() {
			s, at := ed.text.line(k)
			if !readLine(ed.doc.parsed(), s, at).same(readLine(whole, s, at)) {
				t.Fatalf("round %d: line %d reads otherwise than in the whole text", round, k)
			}
		}
	}
	if moved == 0 || moved > 300 {
		t.Errorf("the top line reads otherwise in %d frames of 1200", moved)
	}
}
