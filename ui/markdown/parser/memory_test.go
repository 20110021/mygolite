package parser

import (
	"runtime"
	"strings"
	"testing"
)

// Writing keeps no memory of the edits before: what a document holds
// follows its text, not how many keys it took.
func TestWritingMemory(t *testing.T) {
	const paragraphs, keys = 60, 120
	for _, c := range []struct {
		name string
		tail string // the text after what is written
	}{{"at the end", ""}, {"before other text", "\n\nThe end.\n"}} {
		t.Run(c.name, func(t *testing.T) {
			// Long enough for blocks to keep text of their own (ownFrom).
			src := strings.Repeat("夜色把街道压得很低，只有**钟声**还在响。\n\n", 1200)
			written := Parse(src + c.tail)
			inlinesAll(written)
			at := len(src)
			put := func(s string) {
				written.Edit(at, at, s)
				at += len(s)
				inlinesAll(written)
			}
			before := liveHeap()
			for range paragraphs {
				for range keys {
					put("字")
				}
				put("\n\n")
			}
			grew := int64(liveHeap()) - int64(before)
			// The text takes 22 KB, twice that with the blocks' own, and
			// all it was on the way 2 MB.
			if grew > 512<<10 {
				t.Errorf("writing %d KB keeps %d KB", paragraphs*keys*len("字")>>10, grew>>10)
			}
			runtime.KeepAlive(written)
		})
	}
}

// liveHeap returns how many bytes the heap holds that are in use.
func liveHeap() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
