package livemd

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// walked returns the texts and selections of d as it goes back through all of
// its steps, and then forth through them, and leaves it where it was.
func walked(d *Document) (all []string, sels [][2]int) {
	note := func() {
		a, c := d.Selection()
		all, sels = append(all, d.Text()), append(sels, [2]int{a, c})
	}
	n := len(d.undo)
	for d.CanUndo() {
		d.Undo()
		note()
	}
	for d.CanRedo() {
		d.Redo()
		note()
	}
	for len(d.undo) > n {
		d.Undo()
	}
	return all, sels
}

// Another document of the text goes through the same steps, to the byte.
func TestHistoryOutlivesTheDocument(t *testing.T) {
	bits := []string{"字", "夜里起了雾。", "\n", "a", "🙂", "- 一\n- 二\n", "\xff", "e\u0301", ""}
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 1))
		src := []string{"", "灯\n火\n", bom + "a\r\nb\r\n", "坏\xe6\xb5字"}[seed%4]
		d := NewDocument(src)
		for range 1 + rng.IntN(40) {
			switch n := d.Len(); rng.IntN(8) {
			case 0:
				d.Undo()
			case 1:
				d.Redo()
			case 2:
				d.SetSelection(rng.IntN(n+1), rng.IntN(n+1))
			default:
				a := rng.IntN(n + 1)
				d.replace(a, min(n, a+rng.IntN(5)), bits[rng.IntN(len(bits))], rng.IntN(2) == 0)
			}
		}
		h := d.History(1 << 20)
		if h == nil {
			if d.CanUndo() || d.CanRedo() {
				t.Fatalf("seed %d: no history of %d steps", seed, len(d.undo)+len(d.redo))
			}
			continue
		}
		e := NewDocument(d.Text())
		if !e.SetHistory(h) {
			t.Fatalf("seed %d: the history is not taken", seed)
		}
		if e.Text() != d.Text() || len(e.undo) != len(d.undo) || len(e.redo) != len(d.redo) {
			t.Fatalf("seed %d: %d and %d steps, want %d and %d", seed, len(e.undo), len(e.redo), len(d.undo), len(d.redo))
		}
		if again := e.History(1 << 20); !bytes.Equal(again, h) {
			t.Errorf("seed %d: its own history is another", seed)
		}
		texts, sels := walked(d)
		texts2, sels2 := walked(e)
		for i := range texts {
			if texts[i] != texts2[i] || sels[i] != sels2[i] {
				t.Fatalf("seed %d, %d steps on: %q with %v, want %q with %v", seed, i, texts2[i], sels2[i], texts[i], sels[i])
			}
		}
	}
}

func TestHistoryOfAnotherText(t *testing.T) {
	d := NewDocument("灯火")
	if d.History(1<<20) != nil {
		t.Error("a document nothing was done in has a history")
	}
	d.Replace(2, 2, "阑珊")
	h := d.History(1 << 20)
	for _, s := range []string{"", "灯火", "灯火阑珊。"} {
		e := NewDocument(s)
		e.Replace(0, 0, "x")
		if e.SetHistory(h) || e.Text() != "x"+s || len(e.undo) != 1 {
			t.Errorf("%q takes the history of another text", s)
		}
	}
	// What a file writes otherwise is the same text.
	if e := NewDocument(bom + "灯火阑珊"); !e.SetHistory(h) {
		t.Error("a byte order mark makes it another text")
	}
}

// Whatever is damaged in it, a history is refused, and does no harm.
func TestHistoryDamaged(t *testing.T) {
	d := NewDocument("一\n二\n三\n")
	for i := range 6 {
		d.Replace(i, i+1, "字词")
	}
	d.Undo()
	d.Undo()
	h, text := d.History(1<<20), d.Text()
	e := NewDocument(text)
	for i := range h {
		if e.SetHistory(h[:i]) {
			t.Fatalf("taken when cut at %d", i)
		}
		for _, by := range []byte{1, 0x80, 0xff} {
			b := bytes.Clone(h)
			b[i] ^= by
			if e.SetHistory(b) {
				t.Fatalf("taken with byte %d changed", i)
			}
			// As if it had been written so.
			at := len(b) - historyEnd
			binary.LittleEndian.PutUint32(b[at:], crc32.ChecksumIEEE(b[:at]))
			if f := NewDocument(text); f.SetHistory(b) {
				walked(f)
			}
		}
	}
	if e.CanUndo() || e.CanRedo() || e.Text() != text {
		t.Error("a damaged history changed the document")
	}
}

// With little room the latest steps are kept.
func TestHistoryLimit(t *testing.T) {
	d := NewDocument("")
	for i := range 200 {
		d.Replace(i*10, i*10, strings.Repeat("字", 10))
		d.Replace(i*10, i*10+5, "")
		d.Replace(i*10, i*10, "abcde")
	}
	all := len(d.History(1 << 20))
	for _, limit := range []int{0, 60, 100, 1000, all - 1, all} {
		h := d.History(limit)
		if len(h) > limit {
			t.Errorf("%d bytes, with a limit of %d", len(h), limit)
		}
		e := NewDocument(d.Text())
		if e.SetHistory(h) != (h != nil) {
			t.Fatalf("a history of %d bytes is not taken", len(h))
		}
		if limit >= 1000 && len(e.undo) < limit/100 || (limit == all) != (len(e.undo) == len(d.undo)) {
			t.Errorf("%d steps of %d in %d bytes", len(e.undo), len(d.undo), limit)
		}
		for e.CanUndo() {
			e.Undo()
			d.Undo()
			if e.Text() != d.Text() {
				t.Fatal("it takes back another step")
			}
		}
		for d.CanRedo() {
			d.Redo()
		}
	}
}

// An editor goes on from it with the keys, and typing starts a step.
func TestEditorTakesBackAHistory(t *testing.T) {
	d := NewDocument("夜航\n")
	d.SetSelection(3, 3)
	d.Replace(3, 3, "灯火")
	h := d.History(1 << 20)
	tt, ed := newTester(t, d.Text())
	if !ed.doc.SetHistory(h) {
		t.Fatal("the history is not taken")
	}
	tt.Frame()
	if ed.doc.Text() != "夜航\n灯火" {
		t.Fatalf("it changed the text to %q", ed.doc.Text())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if ed.doc.Text() != "夜航\n" || ed.caret != 3 || ed.quiet {
		t.Errorf("undone it is %q, the caret at %d", ed.doc.Text(), ed.caret)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Type("。")
	tt.Key(ui.Cmd, ui.KeyZ)
	if ed.doc.Text() != "夜航\n灯火" {
		t.Errorf("what was typed since joins the step before: %q", ed.doc.Text())
	}
}

func BenchmarkHistory(b *testing.B) {
	d := NewDocument(strings.Repeat("夜里起了雾，码头上的灯一盏接一盏暗下去。\n", 50000)) // 1M
	for i := range maxUndo {
		d.Replace(i*900, i*900+20, strings.Repeat("字", 40))
	}
	h, text := d.History(1<<30), d.Text()
	b.Run("Keep", func(b *testing.B) {
		b.SetBytes(int64(len(h)))
		for b.Loop() {
			d.History(1 << 30)
		}
	})
	b.Run("Take", func(b *testing.B) {
		e := NewDocument(text)
		for b.Loop() {
			if !e.SetHistory(h) {
				b.Fatal("not taken")
			}
		}
	})
}
