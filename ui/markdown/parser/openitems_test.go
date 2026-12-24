package parser

import "testing"

func TestOpenItems(t *testing.T) {
	count := func(ext Extensions, src string) (items, headings int) {
		d := New(ext)
		d.Set(src)
		for i := range d.Len() {
			switch d.Block(i).Kind {
			case Item:
				items++
			case Heading:
				headings++
			}
		}
		return
	}
	for _, c := range []struct {
		src             string
		items, headings int // with the extension
		plain, plainH   int
	}{
		{"- a\n  - ", 2, 0, 1, 1},
		{"- a\n  * ", 2, 0, 1, 0},
		{"1. a\n   1. ", 2, 0, 1, 0},
		{"1. a\n   2. ", 1, 0, 1, 0},
		{"a\n- ", 1, 0, 0, 1},
		{"a\n-", 0, 1, 0, 1},
		{"a\n---", 0, 1, 0, 1},
		{"a\n- b", 1, 0, 1, 0},
	} {
		if i, h := count(Default|ExtOpenItems, c.src); i != c.items || h != c.headings {
			t.Errorf("%q: %d items, %d headings", c.src, i, h)
		}
		if i, h := count(Default, c.src); i != c.plain || h != c.plainH {
			t.Errorf("%q without it: %d items, %d headings", c.src, i, h)
		}
	}
}

func TestOpenTask(t *testing.T) {
	for _, c := range []struct {
		src  string
		ext  Extensions
		want Task
	}{
		{"- [ ] ", Default, NoTask}, {"- [ ] ", Default | ExtOpenItems, Unchecked}, {"- [x] \n- a", Default | ExtOpenItems, Checked},
		{"- [ ]", Default | ExtOpenItems, NoTask}, {"- [ ] a", Default, Unchecked},
	} {
		d := New(c.ext)
		d.Set(c.src)
		if got := d.Block(2).Task; got != c.want {
			t.Errorf("%q is task %v, want %v", c.src, got, c.want)
		}
	}
}

func TestNoIndentedCode(t *testing.T) {
	for _, c := range []struct {
		src  string
		want Kind
	}{
		{"\ta **b**", Paragraph}, {"a\n\n    b", Paragraph}, {"- a\n\n      b", Paragraph}, {"```\n\ta\n```", CodeBlock},
	} {
		d := New(Default | ExtNoIndentedCode)
		d.Set(c.src)
		if got := d.Block(d.Len() - 1).Kind; got != c.want {
			t.Errorf("%q ends with a %v, want a %v", c.src, got, c.want)
		}
	}
}

func TestTwoTildes(t *testing.T) {
	struck := func(ext Extensions, src string) (n int) {
		d := New(ext)
		d.Set(src)
		for _, x := range d.Inlines(1) {
			if x.Kind == Strikethrough {
				n++
			}
		}
		return n
	}
	for _, src := range []string{"~a~", "好 ~谢谢~ 啊"} {
		if a, b := struck(Default, src), struck(Default|ExtTwoTildes, src); a != 1 || b != 0 {
			t.Errorf("%q is struck %d times, and %d with two tildes only", src, a, b)
		}
	}
	if struck(Default|ExtTwoTildes, "~~a~~ ~b") != 1 {
		t.Error("two tildes do not strike")
	}
}
