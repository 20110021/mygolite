package livemd

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// render writes how the lines of src read with the marks hidden, and what
// is strong, emphasized, struck, code and links between <s>, <e>, <d>, <c> and <a>.
func render(src string) string {
	t := newSource(src)
	md := parser.New(new(Document).extensions())
	md.Set(src)
	var lines []string
	for p := range t.ParagraphCount() {
		s, at := t.line(p)
		info := readLine(md, s, at)
		var b strings.Builder
		if info.heading > 0 {
			b.WriteString(strings.Repeat("h", info.heading) + ":")
		}
		runes, from := []rune(s), 0
		for _, seg := range info.segments {
			piece := string(runes[from:seg.end])
			from = seg.end
			if seg.hides(revealed{-1, -1, -1}) {
				continue
			}
			for _, x := range []struct {
				l looks
				s string
			}{{code, "c"}, {emphasis, "e"}, {strong, "s"}, {struck, "d"}, {linked, "a"}} {
				if seg.look&x.l != 0 {
					piece = "<" + x.s + ">" + piece + "</" + x.s + ">"
				}
			}
			b.WriteString(piece)
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

func TestReadLine(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"", ""},
		{"普通文字", "普通文字"},
		{"前**粗体**后", "前<s>粗体</s>后"},
		{"*斜*和_a_", "<e>斜</e>和_a_"},
		{"a _b_ __c__", "a <e>b</e> <s>c</s>"},
		{"`code` ``a`b``", "<c>code</c> <c>a`b</c>"},
		{"***x***", "<s><e>x</e></s>"},
		{"**a *b* c**", "<s>a </s><s><e>b</e></s><s> c</s>"},
		{"**a `b`**", "<s>a </s><s><c>b</c></s>"},
		{"未闭合 **粗", "未闭合 **粗"},
		{`\*不是\*`, `\*不是\*`},
		{"# 标题", "h:标题"},
		{"### 标题 ###", "hhh:标题"},
		{"# a **b**", "h:a <s>b</s>"},
		{"#不是标题", "#不是标题"},
		{"#", "h:"},
		{"标题\n===\n正文", "h:标题\n===\n正文"},
		{"#标题\n---", "hh:#标题\n---"},
		{"**跨\n行**", "<s>跨</s>\n<s>行</s>"},
		{"```\n**a**\n# b\n```", "```\n**a**\n# b\n```"},
		{"    **a**", "    **a**"},
		{"- **a**\n- # b", "- <s>a</s>\n- h"[:len("- <s>a</s>\n")] + "h:- b"},
		{"> *a*\n> # b", "> <e>a</e>\nh:> b"},
		{"| **a** | b |\n|---|---|\n| `c` | d |", "| **a** | b |\n|---|---|\n| `c` | d |"}, // its cells have the styles
		{"[**a**](u) ~~*b*~~", "<a><s>a</s></a> <d><e>b</e></d>"},
		{"他~~没有~~回头", "他<d>没有</d>回头"},
		{"**~~a~~** ~~`b`~~", "<d><s>a</s></d> <d><c>b</c></d>"},
		{"好~谢谢~再见 ~a~ ~~~b~~~", "好~谢谢~再见 ~a~ ~~~b~~~"}, // prose has one
		{"~~跨\n行~~", "<d>跨</d>\n<d>行</d>"},
		{"---\ntitle: **x**\n---\n\n*a*", "---\ntitle: **x**\n---\n\n<e>a</e>"},
		{"一\n\n---\n二\n\n* * *\n***", "一\n\n\n二\n\n\n"},
		{"> ___\n- ***\n一\n---", "> \n- \nhh:一\n---"},
		{"- [ ] 一\n- [x]  **二**\n- [ ] \n- [ ]\n1. [x] 三\n[ ] 四", "- 一\n- <s>二</s>\n- \n- [ ]\n1. [x] 三\n[ ] 四"},
		{"见[说明](https://a.com/x)一节", "见<a>说明</a>一节"},
		{"[a](b \"t\") [a][r] [r] [q]\n\n[r]: u", "<a>a</a> <a>a</a> <a>r</a> [q]\n\n[r]: u"},
		{"看 https://a.com/x，<https://b.com>和a@b.com", "看 <a>https://a.com/x</a>，<a>https://b.com</a>和<a>a@b.com</a>"},
		{"[](u) [a]() [ ](u) ![图](u)", "[](u) [a]() [ ](u) ![图](u)"}, // still being written, or no link
		{"[![构建](b.svg)](u) [![](b.svg)](u)", "<a>构建</a> [![](b.svg)](u)"},
		{"[一\n二](u)三", "<a>一</a>\n<a>二</a>三"},
		{"**[a](u) b** [`c`](u)", "<a><s>a</s></a><s> b</s> <a><c>c</c></a>"},
		{"[a\\]b](u) [a&amp;](u)", "<a>a\\]b</a> <a>a&amp;</a>"},
		{"a\rb\n**c**\r\nd", "ab\n<s>c</s>\nd"},
	} {
		if got := render(c.src); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.src, got, c.want)
		}
	}
}

// Whatever the text, the segments cover each line in order, hide nothing
// but marks, and an edited document reads as one parsed whole.
func TestReadLineRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	parts := []string{"*", "**", "***", "_", "__", "`", "``", "#", "# ", "## ", " ", "  ", "\n", "\n\n", "字", "文字", "a", "b c", "> ", "- ", "- [ ] ", "[x] ", "1. ", "```\n", "===\n", "---\n", "|", "[", "](x)", "~~", "\\", "\r", "\t", "<b>", "&amp;", "$", "😀"}
	gen := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		return b.String()
	}
	address := regexp.MustCompile(`\]\([^\n]*\)|\[`)
	for range 4000 {
		d := NewDocument(gen(1 + rng.IntN(25)))
		d.parsed()
		for range 4 {
			a := rng.IntN(d.Len() + 1)
			d.Replace(a, a+rng.IntN(d.Len()-a+1)/2, gen(rng.IntN(5)))
			src := d.text.String()
			whole := parser.New(d.extensions())
			whole.Set(src)
			for p := range d.text.ParagraphCount() {
				s, at := d.text.line(p)
				info := readLine(d.parsed(), s, at)
				if want := readLine(whole, s, at); !info.same(want) {
					t.Fatalf("%q line %d edited reads %+v, whole %+v", src, p, info.segments, want.segments)
				}
				runes, from := []rune(s), 0
				if info.runes != len(runes) {
					t.Fatalf("%q line %d has %d runes, not %d", src, p, info.runes, len(runes))
				}
				for _, seg := range info.segments {
					if seg.end <= from {
						t.Fatalf("%q line %d: %+v", src, p, info.segments)
					}
					if cut := string(runes[from:seg.end]); seg.hides(revealed{-1, -1, -1}) && taskBox(strings.TrimSpace(cut)+" ") == 0 && strings.Trim(address.ReplaceAllString(cut, ""), "*_`#~- \t\r") != "" {
						t.Fatalf("%q line %d hides %q", src, p, cut)
					}
					from = seg.end
				}
				if from != len(runes) {
					t.Fatalf("%q line %d: segments end at %d of %d", src, p, from, len(runes))
				}
			}
		}
	}
}

func TestSetextUnderlineIsFaint(t *testing.T) {
	d := NewDocument("a\n===\n\n===\n\n---")
	for p, want := range []role{content, faint, content, content, content, opening} {
		s, at := d.text.line(p)
		if info := readLine(d.parsed(), s, at); s != "" && info.segments[0].role != want {
			t.Errorf("line %d, %q: role %d, want %d", p, s, info.segments[0].role, want)
		}
	}
}

func BenchmarkReadLine(b *testing.B) {
	d := NewDocument(book(1_000_000))
	p := d.text.ParagraphCount() / 2 &^ 1
	s, at := d.text.line(p)
	md := d.parsed()
	for b.Loop() {
		readLine(md, s, at)
	}
}
