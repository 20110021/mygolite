package parser

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// piecesOf returns the inlines of block i as InlinesIn gives them, and in
// how many runs.
func piecesOf(d *Document, i int) (all []Inline, runs int) {
	for in := range d.InlinesIn(i, 0, len(d.Source())) {
		n := len(all)
		for _, x := range in {
			x.Next += n
			all = append(all, x)
		}
		runs++
	}
	return all, runs
}

// checkPieces compares the inlines of d in pieces with those of its source
// parsed whole.
func checkPieces(t *testing.T, d *Document, what string) {
	t.Helper()
	whole := New(d.ext)
	whole.Set(strings.Clone(d.Source()))
	if whole.Len() != d.Len() {
		t.Fatalf("%s: %d blocks, want %d, of\n%q", what, d.Len(), whole.Len(), d.Source())
	}
	for i := range d.Len() {
		got, _ := piecesOf(d, i)
		want := whole.Inlines(i)
		for k := range max(len(got), len(want)) {
			if k >= len(got) || k >= len(want) || got[k] != want[k] {
				a, b := "none", "none"
				if k < len(got) {
					a = fmt.Sprintf("%+v", got[k])
				}
				if k < len(want) {
					b = fmt.Sprintf("%+v", want[k])
				}
				t.Fatalf("%s: inline %d of block %d is\n%s, want\n%s, of\n%q", what, k, i, a, b, d.Source())
			}
		}
	}
}

// lineBits are what random lines are made of: words most of the time, so
// that much of what goes on over lines is closed, some of it lines later.
var lineBits = []string{
	"船离岸", "的时候，", "灯火。", "word", " ", " ", "a", "“", "”", "。", ".", "x1", "  ",
	"*", "**", "***", "_", "__", "~", "~~", "`", "``", "```x", "$$", "$", "[", "]", "![", "](", ")", "(", "[a]", "[b]", "[^n]", "][", "](/u \"", "\"", "'",
	"<", ">", "<b>", "</b>", "<a href=\"", "<a>", "</a>", "<!--", "-->", "<?", "?>", "<https://a.b>", "\\", `\(`, `\)`, `\[`, `\]`, "&amp;", "&",
	"www.a.b", "https://c.d/e", "://", "m@n.org", "@who", "#12", "GH-3", "o/r#4", "-", "!", ":", "/",
	"**粗**", "*斜*", "`码`", "~~删~~", "[链](/x)", "$$y$$",
}

func randomLine(r *rand.Rand, odd int) string {
	var b strings.Builder
	b.WriteString([]string{"字", "字", "字", "\t字", "  字", "*", "[", "\\字"}[r.IntN(8)])
	for range r.IntN(7) {
		if r.IntN(100) < odd {
			b.WriteString(lineBits[r.IntN(len(lineBits))])
		} else {
			b.WriteString([]string{"风从河面", "吹过来，", "**灯**", "夜。"}[r.IntN(4)])
		}
	}
	if r.IntN(12) == 0 {
		b.WriteString([]string{"  ", "\\", " "}[r.IntN(3)])
	}
	return b.String()
}

// Paragraphs of many lines read in pieces as they do whole, before and after
// edits.
func TestPiecesMatchWhole(t *testing.T) {
	poison = true
	defer func() { poison = false }()
	seeds := 1500
	if testing.Short() {
		seeds = 200
	}
	many, short := 0, 0
	for seed := range seeds {
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		odd := []int{0, 3, 10, 40, 100}[r.IntN(5)]
		ext := []Extensions{Default, Default | ExtFrontmatter | ExtOpenItems | ExtTwoTildes | ExtNoIndentedCode, 0, GFM}[r.IntN(4)]
		nl := []string{"\n", "\n", "\n", "\r\n"}[r.IntN(4)]
		text := func(n int) string {
			var b strings.Builder
			for range n {
				b.WriteString(randomLine(r, odd))
				b.WriteString(nl)
				if r.IntN(60) == 0 {
					b.WriteString([]string{nl, "# 标题" + nl, "[a]: /one" + nl, nl + "[b]: /two" + nl + nl, nl + "[^n]: 注" + nl + nl}[r.IntN(5)])
				}
			}
			return b.String()
		}
		d := New(ext)
		if r.IntN(4) > 0 {
			d.Recycle()
		}
		d.Set(text(minPieceLines + r.IntN(60)))
		checkPieces(t, d, fmt.Sprintf("seed %d", seed))
		for e := range 12 {
			src := d.Source()
			a := r.IntN(len(src) + 1)
			switch r.IntN(8) {
			case 0:
				a = len(src)
			case 1:
				a = strings.LastIndexByte(src[:a], '\n') + 1
			}
			for a < len(src) && src[a]&0xC0 == 0x80 {
				a++
			}
			z := a
			if r.IntN(2) == 0 {
				z = min(len(src), a+r.IntN(1+[]int{4, 12, 300}[r.IntN(3)]))
				for z < len(src) && src[z]&0xC0 == 0x80 {
					z++
				}
			}
			s := ""
			switch r.IntN(6) {
			case 0, 1:
				s = "字"
			case 2, 3:
				s = lineBits[r.IntN(len(lineBits))]
			case 4:
				s = nl
			case 5:
				s = text(r.IntN(4))
			}
			d.Edit(a, z, s)
			if r.IntN(3) > 0 { // else more edits come before it is read
				checkPieces(t, d, fmt.Sprintf("seed %d, edit %d", seed, e))
			}
		}
		checkPieces(t, d, fmt.Sprintf("seed %d, at last", seed))
		for i := range d.Len() {
			if d.inPieces(i) {
				if _, n := piecesOf(d, i); n > 4 {
					many++
				} else {
					short++
				}
			}
		}
	}
	if many < seeds/10 {
		t.Errorf("only %d paragraphs were in pieces, %d were not", many, short)
	}
}

// An edit in a long paragraph parses the lines it touches again, and no
// more, and a paragraph full of what is never closed takes near linear work.
func TestPiecesWork(t *testing.T) {
	line := "船离岸的时候，**灯火**还没有熄，风从`河面`吹过来。\n"
	d := New(Default)
	d.Set(strings.Repeat(line, 4000))
	piecesOf(d, 1)
	at := 2000*len(line) + len("船离")
	for _, s := range []string{"字", "**", "\n"} {
		d.Edit(at, at, s)
		before := d.steps
		for range d.InlinesIn(1, at, at) {
		}
		work := d.steps - before
		if s != "**" && work > 1000 {
			t.Errorf("typing %q takes %d steps", s, work)
		}
		d.Edit(at, at+len(s), "")
		for range d.InlinesIn(1, at, at) {
		}
	}
	for _, line := range []string{"字 <x *y\n", "字 [ ) b\n", "字 ](a [ ) > `\n", "字 `` ` [a][ ] >\n", "*a <b `c\n", "a* > `` c\n", "字 *“a ](b\n"} {
		steps := func(n int) int {
			d := New(Default)
			d.Set(strings.Repeat(line, n))
			before := d.steps
			piecesOf(d, 1)
			return d.steps - before
		}
		if a, b := steps(500), steps(4000); b > 8*4*a {
			t.Errorf("%q takes %d steps 500 times, %d steps 4000 times", line, a, b)
		}
	}
}

// What goes on over two lines in a way random text seldom has.
func TestPiecesOverLines(t *testing.T) {
	for _, s := range []string{
		"[链](/x\n\"题\") 后", "[链](\n/x) 后", "![图](/x \"一\n二\") 后",
		"[a][b\n`c]` 后", "见 www.a.b/c\\\nfoo.d 后", "见 https://a.b\\\nfoo.d 后",
		"<b\nid=\"x\"> 后", "<!-- 一\n二 --> 后", "**粗\n\t体** 后", "`码\n码` 后", "$$x\ny$$ 后", "\\(x\ny\\) 后", "~~删\n除~~ 后",
	} {
		fill := strings.Repeat("字**灯**火\n", 20)
		d := New(Default)
		d.Set(fill + s + "\n" + fill + "\n[b `c]: /u\n")
		checkPieces(t, d, s)
		// Cut in two lines apart, and put together again.
		at := len(fill) + strings.IndexByte(s, '\n')
		d.Edit(at, at, "\n中")
		checkPieces(t, d, s+", cut")
		d.Edit(at, at+len("\n中"), "")
		checkPieces(t, d, s+", again")
	}
}
