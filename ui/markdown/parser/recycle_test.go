package parser

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
	"unsafe"
)

// TestRecycleMatchesWhole edits, appends to and sets documents that write
// their source over the memory of those before, overwritten as soon as it
// is gone, and checks they read as when parsed whole.
func TestRecycleMatchesWhole(t *testing.T) {
	poison = true
	defer func() { poison = false }()
	r := rand.New(rand.NewPCG(7, 12))
	pieces := []string{"", "x", "\n", "\n\n", "- ", "> ", "# ", "```go\n", "**", "*", "[a]", "[a]: /u 'title'\n", "|", "| a | b |\n|---|---|\n| c | d |\n", "    ", "text", "`", "$$", "[^1]", "[^1]: note\n", "[l](/dest \"t\")", "\\|", "é"}
	exts := []Extensions{Default, Default | ExtFrontmatter}
	for n, src := range corpus(t) {
		d := New(exts[n%2])
		d.Recycle()
		d.Set(src)
		cur := src
		for step := range 200 {
			from := r.IntN(len(cur) + 1)
			to := min(len(cur), from+r.IntN(12)*r.IntN(2))
			switch r.IntN(6) {
			case 0:
				from, to = len(cur), len(cur)
			case 1: // near the last
				from = max(0, len(cur)-r.IntN(20)-1)
				to = from
			}
			text := pieces[r.IntN(len(pieces))]
			next := cur[:from] + text + cur[to:]
			if !utf8.ValidString(next) {
				continue
			}
			if r.IntN(5) == 0 {
				d.Set(next)
			} else {
				d.Edit(from, to, text)
			}
			if d.Source() != next {
				t.Fatalf("source %q, want %q", d.Source(), next)
			}
			fresh := New(exts[n%2])
			fresh.Set(next)
			if got, want := dumpTableEdit(d), dumpTableEdit(fresh); got != want {
				t.Fatalf("step %d, [%d, %d) to %q:\ngot  %s\nwant %s", step, from, to, text, got, want)
			}
			at := r.IntN(len(next) + 1)
			top := 0
			for j := 1; j < len(d.blocks) && int(d.blocks[j].parse.firstLine) <= at; j = d.blocks[j].Next {
				top = j
			}
			if got := d.topAt(at); got != top {
				t.Fatalf("topAt(%d) = %d, want %d in %q", at, got, top, next)
			}
			cur = next
		}
	}
}

// TestRecycleOwnText checks that a document that recycles takes changes
// made of its own source, which they overwrite.
func TestRecycleOwnText(t *testing.T) {
	d := New(Default)
	d.Recycle()
	d.Set("one two three\n")
	d.Edit(0, 0, "zero ")
	d.Edit(0, 0, d.Source()[5:13])
	if got, want := d.Source(), "one two zero one two three\n"; got != want {
		t.Fatalf("source %q, want %q", got, want)
	}
	d.Set(d.Source()[8:])
	if got, want := d.Source(), "zero one two three\n"; got != want {
		t.Fatalf("source %q, want %q", got, want)
	}
	d.Edit(0, len(d.Source()), "")
	d.Append("end")
	if got := d.HTML(); got != "<p>end</p>\n" {
		t.Fatalf("HTML %q", got)
	}
}

// TestEditsKeepNoSource checks that what blocks keep of the source they
// were read from does not hold all of it, and that a document that
// recycles allocates none for a change.
func TestEditsKeepNoSource(t *testing.T) {
	var b strings.Builder
	for i := range 8000 {
		fmt.Fprintf(&b, "%d some **bold** text of a paragraph, and [a link](/there \"title\") in it.\n\n", i)
	}
	for _, recycle := range []bool{false, true} {
		d := New(Default)
		if recycle {
			d.Recycle()
		}
		d.Set(b.String())
		heap := func() int64 {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return int64(m.HeapAlloc)
		}
		edit := func(i int) {
			p := 1 + i%d.Len()/2
			d.Edit(d.Block(p).End, d.Block(p).End, "x")
			d.Inlines(p)
		}
		edit(0)
		edit(1)
		before := heap()
		for i := range 100 {
			edit(i * 30)
		}
		if grown := heap() - before; grown > int64(4*b.Len()) {
			t.Errorf("recycle %v: 100 edits of %d bytes hold %d more", recycle, b.Len(), grown)
		}
		if recycle {
			var m0, m1 runtime.MemStats
			runtime.ReadMemStats(&m0)
			for i := range 100 {
				edit(i * 30)
			}
			runtime.ReadMemStats(&m1)
			if n := (m1.TotalAlloc - m0.TotalAlloc) / 100; n > uint64(b.Len()/10) {
				t.Errorf("an edit of %d bytes allocates %d", b.Len(), n)
			}
			at := unsafe.StringData(d.src)
			edit(0)
			if unsafe.StringData(d.src) != at {
				t.Error("an edit moves the source to other memory")
			}
		}
		runtime.KeepAlive(d)
	}
}
