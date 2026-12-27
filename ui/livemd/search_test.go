package livemd

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func selected(d *Document) string {
	return d.text.Slice(min(d.anchor, d.caret), max(d.anchor, d.caret)).String()
}

func TestSearchSteps(t *testing.T) {
	d := NewDocument("灯火 Ab\n灯火 aB🌊AB\n灯火")
	s := NewSearch(d)
	for _, c := range []struct {
		do    func()
		at, n int
		caret int
	}{
		{func() { s.SetQuery("灯火") }, 1, 3, 2},
		{func() { s.Step(1) }, 2, 3, 8},
		{func() { s.Step(1) }, 3, 3, 17},
		{func() { s.Step(1) }, 1, 3, 2},
		{func() { s.Step(-1) }, 3, 3, 17},
		{func() { d.SetSelection(4, 4) }, 2, 3, 4},
		{func() { s.Step(1) }, 2, 3, 8},
		{func() { d.SetSelection(4, 4); s.Step(-1) }, 1, 3, 2},
		{func() { s.SetQuery("ab") }, 1, 3, 5},
		{func() { s.Step(1); s.Step(1) }, 3, 3, 14},
		{func() { s.SetQuery("abc") }, 0, 0, 12},
		{func() { s.Step(1) }, 0, 0, 12},
		{func() { s.SetQuery("") }, 0, 0, 12},
	} {
		c.do()
		if _, caret := d.Selection(); s.Position() != c.at || s.Count() != c.n || caret != c.caret {
			t.Errorf("%q: at %d of %d, caret %d, want %d of %d, caret %d", s.Query(), s.Position(), s.Count(), caret, c.at, c.n, c.caret)
		}
	}
	d.SetSelection(3, 5)
	if !s.UseSelection() || s.Query() != "Ab" || s.Position() != 1 {
		t.Errorf("the selection searches for %q", s.Query())
	}
	for _, sel := range [][2]int{{2, 2}, {4, 9}} {
		if d.SetSelection(sel[0], sel[1]); s.UseSelection() {
			t.Errorf("selection %v searches for %q", sel, s.Query())
		}
	}
}

func TestSearchReplace(t *testing.T) {
	src := "灯火，灯火\n\n- 灯火\n"
	d := NewDocument(src)
	s := NewSearch(d)
	if s.SetQuery("灯火"); !s.Replace("灯火灯") || d.Text() != "灯火灯，灯火\n\n- 灯火\n" || s.Position() != 2 || s.Count() != 3 {
		t.Errorf("replaced to %q, at %d of %d", d.Text(), s.Position(), s.Count())
	}
	d.SetSelection(0, 0)
	if s.Replace("x"); selected(d) != "灯火" || !strings.HasPrefix(d.Text(), "灯火灯") {
		t.Errorf("at no match, replaced to %q", d.Text())
	}
	d.Undo()
	if d.Text() != src || d.CanUndo() {
		t.Errorf("undone to %q", d.Text())
	}
	d.SetSelection(6, 6) // before the empty line
	if n := s.ReplaceAll("星"); n != 3 || d.Text() != "星，星\n\n- 星\n" || d.caret != 4 {
		t.Errorf("%d replaced, to %q, caret %d", n, d.Text(), d.caret)
	}
	if n := s.ReplaceAll("月"); n != 0 {
		t.Errorf("%d replaced again", n)
	}
	d.Undo()
	if d.Text() != src || d.CanUndo() {
		t.Errorf("all undone to %q", d.Text())
	}
	d.Redo()
	if d.Text() != "星，星\n\n- 星\n" || d.caret != 4 {
		t.Errorf("redone to %q, caret %d", d.Text(), d.caret)
	}
}

// ReplaceAll does what strings.ReplaceAll does, and what the search finds in
// a document edited is what one made of its text has.
func TestSearchRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	parts := []string{"灯", "火", "a", "\n", "**", "🌊", " "}
	random := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		return b.String()
	}
	for range 3000 {
		src, q, with := random(rng.IntN(40)), strings.ReplaceAll(random(1+rng.IntN(2)), "\n", "灯"), random(rng.IntN(3))
		d := NewDocument(src)
		s := NewSearch(d)
		s.SetQuery(q)
		at := rng.IntN(d.Len() + 1)
		d.SetSelection(at, at)
		s.ReplaceAll(with)
		if want := strings.ReplaceAll(src, q, with); d.Text() != want {
			t.Fatalf("%q with %q for %q gives %q, want %q", src, with, q, d.Text(), want)
		}
		if d.caret < 0 || d.caret > d.Len() {
			t.Fatalf("%q: caret %d", src, d.caret)
		}
		if s.Count() != strings.Count(d.Text(), q) {
			t.Fatalf("%q: %d matches of %q", d.Text(), s.Count(), q)
		}
		if d.Undo(); d.Text() != src {
			t.Fatalf("%q undone to %q", src, d.Text())
		}
	}
}

// The editor marks what is found while the search shows, scrolls to it with
// room around it, and shows what hides one.
func TestSearchShows(t *testing.T) {
	src := "头 灯火 与**灯火**\n" + strings.Repeat("字\n\n", 100) + "海 灯火\n" + strings.Repeat("字\n\n", 100) + "灯火"
	d := NewDocument(src)
	s := NewSearch(d)
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() { Editor(d, Options{Search: s}) }, 600, 400)
	defer tt.Close()
	tt.Frame()
	s.SetQuery("灯火")
	tt.Frame()
	if len(ed.found(0, ed.view(0, ed.width))) != 0 {
		t.Error("marked while the search does not show")
	}
	s.SetShown(true)
	tt.Frame()
	if m := ed.found(0, ed.view(0, ed.width)); len(m) != 2 || !m[0].current || m[1].current || m[1].start != 6 {
		t.Errorf("line 0 has %+v", m)
	}
	s.Step(1)
	tt.Frame()
	if m := ed.found(0, ed.view(0, ed.width)); len(m) != 2 || m[0].current || !m[1].current {
		t.Errorf("at the second, line 0 has %+v", m)
	}
	if strings.Contains(shown(ed, 0), "*") {
		t.Errorf("a match in sight shows its marks: %q", shown(ed, 0))
	}
	s.Step(1)
	tt.Frame()
	p := ed.caretPara()
	lv := ed.rows[ed.ids[p]]
	if lv == nil || !strings.Contains(shown(ed, p), "灯火") || len(ed.found(p, lv)) != 1 {
		t.Fatalf("line %d shows %q", p, shown(ed, p))
	}
	if b := lv.el.LayoutBounds(); b.Y < 100 || b.Y+b.H > 300 {
		t.Errorf("the match is at %+v, without room around it", b)
	}
	s.Step(1)
	tt.Frame()
	last := ed.rows[ed.ids[ed.caretPara()]]
	if last == nil || last.el.LayoutBounds().Y > 400 {
		t.Error("the last line is out of view")
	}
	s.SetQuery("**")
	s.Step(1)
	tt.Frame()
	if m := ed.found(0, ed.view(0, ed.width)); !strings.Contains(shown(ed, 0), "**灯火**") || len(m) != 2 || !m[s.Position()-1].current {
		t.Errorf("at marks found, line 0 shows %q with %+v", shown(ed, 0), m)
	}
	s.SetQuery("头")
	tt.Frame()
	if strings.Contains(shown(ed, 0), "*") {
		t.Errorf("the marks still show: %q", shown(ed, 0))
	}
	painted := ed.stats.painted
	tt.Frame()
	s.SetShown(false)
	tt.Frame()
	if ed.stats.painted == painted {
		t.Error("the marks were not taken away")
	}
}

func BenchmarkSearch(b *testing.B) {
	d := NewDocument(strings.Repeat("远处的灯火一点点亮起来，像是有人在说话。\n", 50000))
	s := NewSearch(d)
	for _, q := range []string{"灯火", "a灯"} {
		b.Run(q, func(b *testing.B) {
			for range b.N {
				s.query, s.version = q, 0
				s.matches()
			}
		})
	}
	b.Run("ReplaceAll", func(b *testing.B) {
		s.query = "灯火"
		for range b.N {
			s.ReplaceAll("星光")
			d.Undo()
		}
	})
}

// Matches updated around edits are those a search from the start finds, also
// where matches could overlap, or letters differ in case or in bytes.
func TestSearchFollowsEdits(t *testing.T) {
	queries := []string{"a", "aa", "aba", "Aa", "文", "文文", "a文", "i", "\n"}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 0))
		letters := [][]rune{[]rune("a"), []rune("aAb\n"), []rune("文字a\n"), []rune("İiIıa")}[seed%4]
		some := func(n int) string {
			b := make([]rune, r.IntN(n+1))
			for i := range b {
				b[i] = letters[r.IntN(len(letters))]
			}
			return string(b)
		}
		d := NewDocument(some(60))
		s := NewSearch(d)
		s.query = queries[r.IntN(len(queries))]
		s.matches()
		for range 40 {
			for range 1 + r.IntN(3) {
				a := r.IntN(d.Len() + 1)
				switch r.IntN(8) {
				case 0:
					d.Undo()
				case 1:
					d.Redo()
				case 2:
					d.Reload(some(60))
				default:
					d.replace(a, min(d.Len(), a+r.IntN(6)), some(5), false)
				}
			}
			whole := NewSearch(d)
			whole.query = s.query
			if got, want := s.matches(), whole.matches(); !slices.Equal(got, want) {
				t.Fatalf("seed %d: %q in %q is at %v, want %v", seed, s.query, d.Text(), got, want)
			}
		}
	}
}
