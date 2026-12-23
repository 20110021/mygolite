package livemd

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestCount(t *testing.T) {
	for _, c := range []struct {
		src              string
		all, marks, para int
	}{
		{"", 0, 0, 0},
		{"\n \n　　\n", 0, 0, 0},
		{"他抬起头。", 5, 1, 1},
		{"　　“走吧。”她说。\n　　没有人回答……", 15, 6, 2},
		{"等等——那是灯火", 8, 2, 1},
		{"他用Crane写了3.14页，共2026字", 11, 1, 1},
		{"hello, world don't well-known", 4, 0, 1},
		{"It’s ‘fine’", 4, 2, 1},
		{"你好,世界 - 。", 5, 1, 1},
		{"コーヒー ③", 5, 0, 1},
		{"é e\u0301 👍", 3, 1, 1},
		// Markdown's marks.
		{"# 夜航\n正文", 4, 0, 2},
		{"夜航\n===\n正文", 4, 0, 2},
		{"**灯火**和*星*`光`~~暗~~", 6, 0, 1},
		{"un**believ**able", 1, 0, 1},
		{"- 一\n- 二\n  - 三\n\n1. 四\n2. 五", 5, 0, 5},
		{"- [ ] 一\n- [x] 二", 2, 0, 2},
		{"> 引用\n> 两行", 4, 0, 2},
		{"[灯火](https://example.com/a \"题\")", 2, 0, 1},
		{"![图](a.png)字", 1, 0, 1},
		{"见https://example.com/a?b=1", 2, 0, 1},
		{"[灯][a]\n\n[a]: https://example.com \"题\"", 1, 0, 1},
		{"一\n\n---\n\n***\n二", 2, 0, 2},
		{"```go\n代码 x\n\n二\n```", 4, 0, 2},
		{"| 一 | 二 |\n|---|---|\n| 三 | a |", 4, 0, 2},
		{"灯火[^1]\n\n[^1]: 注", 3, 0, 2},
		{"\\*灯\\* &amp; &copy;", 2, 1, 1},
		{"<b>灯</b>火<!-- 注 -->", 2, 0, 1},
		{"<div title=\"题\">\n灯火\n<!-- 注\n解 -->\n</div>", 2, 0, 1},
		{"---\ntitle: 夜航\n---\n正文", 2, 0, 1},
	} {
		d := NewDocument(c.src)
		if got, want := d.Count(0, d.Len()), (Count{c.all, c.marks, c.para}); got != want {
			t.Errorf("%q has %+v, want %+v", c.src, got, want)
		}
	}
}

func TestCountRange(t *testing.T) {
	for _, c := range []struct {
		src, part string
		want      Count
	}{
		{"他抬起头，看见灯火。", "头，看", Count{3, 1, 1}},
		{"一**二三**四", "二三**", Count{2, 0, 1}},
		{"[灯火](https://example.com)", "火](https", Count{1, 0, 1}},
		{"一二\n三四\n五六", "二\n三", Count{2, 0, 2}},
		{"一 &amp; 二", "&amp; 二", Count{1, 0, 1}},
		{"a `b\nc` d", "b\nc", Count{2, 0, 2}},
		{"\t灯火\n", "火", Count{1, 0, 1}},
		{"- a\n\n\t\t```\n\t\t灯火\n\t\t```", "火", Count{1, 0, 1}},
		{"<p>\n灯火<i title=\"题\">星</i>\n</p>", "火<i title=\"题\">星", Count{2, 0, 1}},
		{"hello", "ell", Count{1, 0, 1}},
		{"正文", "", Count{}},
	} {
		d := NewDocument(c.src)
		at := len([]rune(c.src[:strings.Index(c.src, c.part)]))
		n := len([]rune(c.part))
		if got := d.Count(at+n, at); got != c.want {
			t.Errorf("%q of %q has %+v, want %+v", c.part, c.src, got, c.want)
		}
	}
}

// However it is edited, a text counts as when it is read anew, and its parts
// add up to it.
func TestCountRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	bits := []string{"灯火", "。", "\n", "\n\n", "*", "**", "`", "# ", "- ", "> ", "a1", " ", "　　", "<b>", "```\n", "[a](b)", "| ", "\t", "……", "&amp;"}
	for range 300 {
		d := NewDocument("")
		if r.IntN(2) == 0 {
			d.SetIndent(IndentTyped)
		}
		for range 25 {
			a := r.IntN(d.Len() + 1)
			z := min(a+r.IntN(4)*r.IntN(2), d.Len())
			d.Replace(a, z, bits[r.IntN(len(bits))])
			if r.IntN(8) == 0 {
				d.Undo()
			}
			whole := NewDocument(d.Text())
			whole.SetIndent(d.indent)
			got, want := d.Count(0, d.Len()), whole.Count(0, d.Len())
			if got != want {
				t.Fatalf("%q has %+v, want %+v", d.Text(), got, want)
			}
			// Cut where the lines end.
			var sum Count
			for p := range d.text.ParagraphCount() {
				s := d.text.paraStart(p)
				l := d.Count(s, s+d.text.paraLen(p))
				sum.Characters += l.Characters
				sum.Punctuation += l.Punctuation
				sum.Paragraphs += l.Paragraphs
			}
			if sum != want {
				t.Fatalf("the lines of %q have %+v, all of it %+v", d.Text(), sum, want)
			}
		}
	}
}

func BenchmarkCount(b *testing.B) {
	line := "　　他抬起头，看见远处一点点亮起来，像是有人在*很慢很慢地*说话。那是灯火，隔着海面。\n"
	for _, n := range []int{10_000, 100_000, 1_000_000} {
		for _, sep := range []string{"", "\n"} {
			d := NewDocument(strings.Repeat(line+sep, n/len([]rune(line))))
			d.SetIndent(IndentTyped)
			b.Run(fmt.Sprintf("%d/%d", n, 1+len(sep)), func(b *testing.B) {
				d.Count(0, d.Len())
				for b.Loop() {
					d.countedOf = countKey{}
					d.Count(0, d.Len())
				}
			})
		}
	}
}
