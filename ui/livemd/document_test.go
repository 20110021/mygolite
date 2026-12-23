package livemd

import (
	"testing"
	"time"
)

// A file comes back as it was: the document never writes it anew.
func TestTextIsTheSource(t *testing.T) {
	for _, s := range []string{
		"", "\n", "a\n\n\n\nb", "* 甲\n+ 乙\n", "__粗__ _斜_", "标题\n===\n", "---\ntitle: x\n---\n", "[a][r]\n\n[r]: https://x.y",
		"a\r\nb\r\n", "a\r\nb\n", "a\rb", bom + "# x\r\n", "<div>\nhi\n</div>", "注[^1]\n\n[^1]: 内容", "a  \nb\t", "\xff坏\xfe",
	} {
		d := NewDocument(s)
		if got := d.Text(); got != s {
			t.Errorf("%q comes back as %q", s, got)
		}
		n := d.Len()
		d.Replace(n, n, "x")
		if got := d.Text(); got != s+"x" {
			t.Errorf("%q with x is %q", s, got)
		}
		d.Undo()
		if got := d.Text(); got != s {
			t.Errorf("%q undone is %q", s, got)
		}
	}
	d := NewDocument("a\r\nb")
	d.Replace(1, 1, "\nx")
	if got := d.Text(); got != "a\r\nx\r\nb" {
		t.Errorf("a new line in a CRLF file: %q", got)
	}
}

func TestUndoJoinsTyping(t *testing.T) {
	now := time.Unix(0, 0)
	defer func(f func() time.Time) { clock = f }(clock)
	clock = func() time.Time { return now }
	d := NewDocument("")
	typeAt := func(s string) {
		_, c := d.Selection()
		d.replace(c, c, s, true)
	}
	typeAt("a")
	typeAt("b")
	now = now.Add(2 * undoPause)
	typeAt("c")
	d.Undo()
	if d.Text() != "ab" {
		t.Fatalf("after a pause: %q", d.Text())
	}
	d.Undo()
	if d.Text() != "" || d.CanUndo() {
		t.Fatalf("typing is one step: %q", d.Text())
	}
	d.Redo()
	d.Redo()
	if _, c := d.Selection(); d.Text() != "abc" || c != 3 || d.CanRedo() {
		t.Fatalf("redone: %q, caret %d", d.Text(), c)
	}
}
