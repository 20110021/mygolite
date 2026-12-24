package livemd

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Typing in the middle of a text whose lines have no empty ones between them,
// which is one paragraph to Markdown.
func BenchmarkTypeInLines(b *testing.B) {
	line := strings.Repeat("船离岸的时候，**灯火**还没有熄。", 8)
	for _, n := range []int{100_000, 1_000_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			d := NewDocument(strings.Repeat(line+"\n", n/len([]rune(line))))
			tt, ed := testerOf(b, d)
			defer tt.Close()
			at := ed.text.paraStart(ed.text.paraAt(d.Len()/2)) + 40
			d.SetSelection(at, at)
			ed.reveal = true
			tt.Advance(time.Second)
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("字")
			}
		})
	}
}

func lineAt(d *Document, k int) *lineInfo {
	src, at := d.text.String(), 0
	for range k {
		at += strings.IndexByte(src[at:], '\n') + 1
	}
	s, _, _ := strings.Cut(src[at:], "\n")
	return d.read(s, at)
}

// The lines of a long paragraph, which is parsed in pieces, read, count and
// copy as those of a short one do.
func TestLongParagraph(t *testing.T) {
	for _, some := range []string{"\t一**二**\n", "一*二*[三](/x)\n", "  `一`~~二~~\n", "**一\n\t二**三\n"} {
		short := NewDocument(strings.Repeat(some, 6))
		long := NewDocument(strings.Repeat(some, 60))
		short.SetIndent(IndentTyped)
		long.SetIndent(IndentTyped)
		// The first line and the last are of the ends of the paragraph.
		n := strings.Count(some, "\n")
		for k := n; k < 58*n; k++ {
			got, want := lineAt(long, k), lineAt(short, n+k%n)
			g, w := *got, *want
			g.start, w.start = 0, 0
			if !g.same(&w) {
				t.Fatalf("line %d of %q reads as %+v, want %+v", k, some, g, w)
			}
		}
		a, b := short.Count(0, short.Len()), long.Count(0, long.Len())
		if b.Characters != 10*a.Characters || b.Paragraphs != 10*a.Paragraphs {
			t.Errorf("%q counts %+v 60 times, %+v 6 times", some, b, a)
		}
		one, _, _ := strings.Cut(short.formatted(0, short.Len()), "<p")
		body := func(d *Document) string {
			return strings.ReplaceAll(strings.TrimPrefix(d.formatted(0, d.Len()), one), "\n", "")
		}
		if got, want := strings.Count(body(long), "一"), 60; got != want {
			t.Errorf("%q has %d of %d lines when copied", some, got, want)
		}
		if got, want := body(long), strings.Repeat(body(short), 10); len(some) == len("\t一**二**\n") && got != want {
			t.Errorf("%q is copied as\n%s, want\n%s", some, got, want)
		}
	}
}
