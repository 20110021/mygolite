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
