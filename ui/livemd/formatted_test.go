package livemd

import (
	"errors"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// pickedOut returns the document of s without its ‹ and ›, which are where the
// selection starts and ends: all of it without them.
func pickedOut(s string) (d *Document, start, end int) {
	a, z := strings.Index(s, "‹"), strings.Index(s, "›")
	if a < 0 {
		d = NewDocument(s)
		return d, 0, d.Len()
	}
	start = len([]rune(s[:a]))
	end = len([]rune(s[:z])) - 1
	return NewDocument(strings.NewReplacer("‹", "", "›", "").Replace(s)), start, end
}

func TestFormatted(t *testing.T) {
	const p, p0 = `<p style="margin:0">`, `<p style="margin:0"><br></p>`
	// With room above and below.
	const pa, pb = `<p style="margin:0;margin-top:1em">`, `<p style="margin:0;margin-bottom:1em">`
	for _, c := range []struct{ name, src, want string }{
		{"no formatting", "船离岸了。\n\n灯火还没有熄。", ""},
		{"marks alone", "一‹**›二**", ""},
		{"inline", "一**粗**二*斜*三~~删~~四`码`", "一<strong>粗</strong>二<em>斜</em>三<del>删</del>四<code>码</code>"},
		{"half a word", "一**粗‹体字**二›三", "<strong>体字</strong>二"},
		{"in one another", "**粗*斜*体**", "<strong>粗<em>斜</em>体</strong>"},
		{"what HTML would read", "**a<b>&c**  d", "<strong>a&lt;b&gt;&amp;c</strong> &nbsp;d"},
		{"escapes and entities", `**5\*3 &amp; 2**`, "<strong>5*3 &amp; 2</strong>"},
		{"links", "[甲](https://a.b/?c=1&d) [乙](b.md) **丙**", `<a href="https://a.b/?c=1&amp;d">甲</a> 乙 <strong>丙</strong>`},
		{"a link that runs", "[甲](javascript:x)", ""},
		{"lines and room between them", "一\n**二**\n\n\n三", p + "一</p>" + p + "<strong>二</strong></p>" + p0 + p0 + p + "三</p>"},
		{"emphasis over lines", "**一\n二**", p + "<strong>一</strong></p>" + p + "<strong>二</strong></p>"},
		{"a typed indent", "　　一**二**\n\t三", p + "　　一<strong>二</strong></p>" + p + "　　三</p>"},
		{"a heading", "## ‹夜航›", "<h2>夜航</h2>"},
		{"part of a heading", "## 夜‹航›", ""},
		{"a heading and its text", "# 夜航\n\n一", "<h1>夜航</h1>" + pa + "一</p>"},
		{"a paragraph and a heading", "一\n\n# 夜航", pb + "一</p><h1>夜航</h1>"},
		{"a heading over a line", "夜航\n===\n一", "<h1>夜航</h1>" + p + "一</p>"},
		{"a list", "- 一\n- 二\n  - 三\n- 四", "<ul><li>一</li><li>二<ul><li>三</li></ul></li><li>四</li></ul>"},
		{"a list from its text on", "- ‹一\n- 二›", "<ul><li>一</li><li>二</li></ul>"},
		{"in an item", "- 一‹二›三", ""},
		{"a loose list with a number", "3. 一\n\n4. 二\n\n三", `<ol start="3"><li>一</li><li>二</li></ol>` + pa + "三</p>"},
		{"lines of an item", "- 一\n  二\n\n  三", "<ul><li>一<br>二<br><br>三</li></ul>"},
		{"tasks", "- [ ] 一\n- [x] 二", `<ul><li style="list-style-type:none">☐ 一</li><li style="list-style-type:none">☑ 二</li></ul>`},
		{"a quote", "> 一\n> 二\n>\n> 三\n\n四", "<blockquote>" + p + "一</p>" + p + "二</p>" + p0 + pb + "三</p></blockquote>" + pa + "四</p>"},
		{"a list in a quote", "> - 一\n> - 二", "<blockquote><ul><li>一</li><li>二</li></ul></blockquote>"},
		{"code", "一\n\n```go\nif a < b {\n    c()\n}\n```\n\n二", pb + "一</p><pre>if a &lt; b {\n    c()\n}</pre>" + pa + "二</p>"},
		{"a word of code", "```\na ‹b› c\n```", ""},
		{"a rule", "一\n\n---\n\n二", pb + "一</p><hr>" + pa + "二</p>"},
		{"a table", "| 甲 | 乙 |\n|---|--:|\n| **一** | 二 |", `<table border="1" style="border-collapse:collapse"><tr><th>甲</th><th style="text-align:right">乙</th></tr><tr><td><strong>一</strong></td><td style="text-align:right">二</td></tr></table>`},
		{"a cell", "| 甲 | 乙 |\n|---|---|\n| ‹**一**› | 二 |", ""},
		{"images", "**一**\n\n![灯塔](images/a.png)\n\n![](b.png)\n\n二", p + "<strong>一</strong></p>" + p0 + p + "灯塔</p>" + p0 + p + "二</p>"},
		{"an image alone", "![灯塔](images/a.png)", ""},
		{"with the end of a line", "‹**一**\n›二", p + "<strong>一</strong></p>"},
		{"from the end of a line", "一‹\n**二**›", p + "<strong>二</strong></p>"},
		{"HTML", "<b>一</b> **二**", "&lt;b&gt;一&lt;/b&gt; <strong>二</strong>"},
	} {
		d, a, z := pickedOut(c.src)
		got := strings.TrimPrefix(d.formatted(a, z), `<meta charset="utf-8">`)
		if got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	d := NewDocument("**一**\n二")
	d.SetIndent(IndentAuto)
	if got := d.formatted(0, d.Len()); !strings.HasSuffix(got, `<p style="margin:0;text-indent:2em"><strong>一</strong></p><p style="margin:0;text-indent:2em">二</p>`) {
		t.Errorf("indented: %s", got)
	}
	d.SetPlain(true)
	if got := d.formatted(0, d.Len()); got != "" {
		t.Errorf("plain text: %s", got)
	}
}

// Copying and cutting put the source on the clipboard beside the formatted
// text, and it alone where there is no other or the source shows.
func TestCopyFormatted(t *testing.T) {
	const src = "一**粗**二\n三"
	source := ui.NewSignal(false)
	tt, ed := newTester(t, src, Options{SourceFunc: source.Get})
	defer tt.Close()
	is := func(what, text, html string) {
		t.Helper()
		data := tt.ClipboardData()
		s, _ := data.Read(transfer.Text)
		h, _ := data.Read(transfer.HTML)
		if string(s) != text || strings.TrimPrefix(string(h), `<meta charset="utf-8">`) != html {
			t.Errorf("%s: %q and %q, want %q and %q", what, s, h, text, html)
		}
	}
	ed.doc.SetSelection(0, 7)
	tt.Key(ui.Cmd, ui.KeyC)
	is("copied", "一**粗**二", "一<strong>粗</strong>二")
	ed.doc.SetSelection(8, 9)
	tt.Key(ui.Cmd, ui.KeyC)
	is("without formatting", "三", "")
	source.Set(true)
	tt.Frame()
	ed.doc.SetSelection(0, 7)
	tt.Key(ui.Cmd, ui.KeyC)
	is("of the source", "一**粗**二", "")
	source.Set(false)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyX)
	is("cut", "一**粗**二", "一<strong>粗</strong>二")
	tt.Key(ui.Cmd, ui.KeyV)
	if got := ed.doc.Text(); got != src {
		t.Errorf("pasted back it is %q", got)
	}
}

// Any part of any text gives HTML whose tags close in order, and shows no more
// than the part does.
func TestFormattedNests(t *testing.T) {
	pieces := []string{"# ", "- ", "  - ", "1. ", "- [x] ", "> ", "**", "*", "`", "~~", "\n", "\n", "\n\n", "```\n", "---\n", "| 甲 | 乙 |\n|---|---|\n| 一 | 二 |\n", "[丙](https://a.b)", "![丁](c.png)", "字", "a<b", " ", "\t", "\\*", "&amp;", "　　", "===\n"}
	tag := regexp.MustCompile(`<(/?)([a-z0-9]+)[^>]*>`)
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		var b strings.Builder
		for range 1 + rnd.IntN(14) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
		}
		d := NewDocument(b.String())
		n := d.Len()
		start := rnd.IntN(n + 1)
		end := start + rnd.IntN(n-start+1)
		if rnd.IntN(3) == 0 {
			start, end = 0, n
		}
		got := d.formatted(start, end)
		var open []string
		for _, m := range tag.FindAllStringSubmatch(got, -1) {
			switch {
			case m[2] == "meta" || m[2] == "br" || m[2] == "hr":
			case m[1] == "":
				open = append(open, m[2])
			case len(open) == 0 || open[len(open)-1] != m[2]:
				t.Fatalf("%q from %d to %d closes %s: %s", d.Text(), start, end, m[2], got)
			default:
				open = open[:len(open)-1]
			}
		}
		if len(open) > 0 {
			t.Fatalf("%q from %d to %d leaves %v open: %s", d.Text(), start, end, open, got)
		}
		shown := strings.Count(tag.ReplaceAllString(got, ""), "字")
		if want := strings.Count(d.text.Slice(start, end).String(), "字"); shown > want || got != "" && start == 0 && end == n && shown != want {
			t.Fatalf("%q from %d to %d has %d of %d: %s", d.Text(), start, end, shown, want, got)
		}
	}
}

func BenchmarkFormatted(b *testing.B) {
	line := strings.Repeat("船离岸的时候，**灯火**还没有熄。", 8)
	for name, sep := range map[string]string{"paragraphs": "\n\n", "lines": "\n"} {
		b.Run(name, func(b *testing.B) {
			d := NewDocument(strings.Repeat(line+sep, 8000)) // a million characters
			for b.Loop() {
				d.formatted(0, d.Len())
			}
		})
	}
}

// What the clipboard does not take is not cut.
func TestCutKeepsWhatIsNotCopied(t *testing.T) {
	tt, ed := newTester(t, "一二三", Options{})
	defer tt.Close()
	ed.doc.SetSelection(0, 2)
	tt.FailClipboard(errors.New("busy"))
	tt.Key(ui.Cmd, ui.KeyX)
	if got := ed.doc.Text(); got != "一二三" {
		t.Errorf("cut to nowhere, it is %q", got)
	}
	tt.FailClipboard(nil)
	tt.Key(ui.Cmd, ui.KeyX)
	if got := ed.doc.Text(); got != "三" || tt.Clipboard() != "一二" {
		t.Errorf("cut, it is %q, and the clipboard has %q", got, tt.Clipboard())
	}
}
