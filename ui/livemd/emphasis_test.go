package livemd

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// marked is a document's text with its selection between [ and ], or its
// caret at |.
func marked(d *Document) string {
	r := []rune(d.text.String())
	a, z := min(d.anchor, d.caret), max(d.anchor, d.caret)
	if a == z {
		return string(r[:a]) + "|" + string(r[a:])
	}
	return string(r[:a]) + "[" + string(r[a:z]) + "]" + string(r[z:])
}

// setMarked has the editor show s, with the selection marked in it.
func setMarked(tt *ui.Tester, ed *editor, s string) {
	a := strings.IndexByte(s, '[')
	if a < 0 || !strings.Contains(s, "]") {
		a = strings.IndexByte(s, '|')
	}
	at := len([]rune(s[:a]))
	z := at
	if s[a] == '[' {
		i := strings.LastIndex(s, "]")
		z = at + len([]rune(s[a+1:i]))
		s = s[:a] + s[a+1:i] + s[i+1:]
	} else {
		s = s[:a] + s[a+1:]
	}
	ed.doc.SetText(s)
	ed.doc.SetSelection(at, z)
	tt.Frame()
}

func TestEmphasize(t *testing.T) {
	tt, ed := newTester(t, "", Options{FontSize: 16})
	defer tt.Close()
	ed.doc.SetIndent(IndentTyped)
	for _, c := range []struct{ do, from, want string }{
		{"bold", "一[灯火]二", "一**[灯火]**二"},
		{"italic", "一[灯火]二", "一*[灯火]*二"},
		{"bold", "一**[灯火]**二", "一[灯火]二"},
		{"bold", "一[**灯火**]二", "一[灯火]二"},
		{"italic", "一*[灯火]*二", "一[灯火]二"},
		{"bold", "__[灯火]__", "[灯火]"},
		// A part of it.
		{"bold", "**灯[火]**", "**灯**[火]"},
		{"bold", "**[灯]火**", "[灯]**火**"},
		{"bold", "**一[灯]火**", "**一**[灯]**火**"},
		{"italic", "*一[灯]火*", "*一*[灯]*火*"},
		// What is so only in part is made so whole.
		{"bold", "[一**灯**火]", "**[一灯火]**"},
		{"bold", "**一**[灯]火", "**一[灯]**火"},
		{"bold", "**一**[灯]**火**", "**一[灯]火**"},
		{"bold", "**一** [灯]", "**一 [灯]**"},
		// Blanks and the indentation stay out.
		{"bold", "一[ 灯火 ]二", "一[ **灯火** ]二"},
		{"bold", "[　　灯火]", "[　　**灯火]**"},
		{"bold", "[　　]灯火", "[　　]灯火"},
		// Each line has its own.
		{"bold", "[　　灯火\n\n　　“走吧。”\n]二", "[　　**灯火**\n\n　　**“走吧。”**\n]二"},
		{"bold", "　　**[灯火**\n　　**二]**", "　　[灯火\n　　二]"},
		{"bold", "**灯\n[火]**", "**灯**\n[火]"},
		{"bold", "[# 灯火\n- 一\n> 二]", "[# **灯火**\n- **一**\n> **二]**"},
		{"bold", "| [一 | 二] |\n|---|---|", "| **[一** | **二]** |\n|---|---|"},
		// Bold and italic at once.
		{"italic", "**[灯火]**", "***[灯火]***"},
		{"bold", "***[灯火]***", "*[灯火]*"},
		{"italic", "***[灯火]***", "**[灯火]**"},
		{"italic", "**灯[火]**", "**灯*[火]***"},
		{"bold", "[一*灯*]", "**[一*灯*]**"},
		{"bold", "*一[灯*火]", "***一[灯*火]**"},
		// Links and code.
		{"bold", "x[[灯](u)]", "x[[**灯**](u)]"},
		{"bold", "[一`灯`]", "**[一`灯`]**"},
		{"bold", "`一[灯]`", "`一[灯]`"},
		{"bold", "```\n[灯]\n```", "```\n[灯]\n```"},
		{"bold", "\\*[灯]", "\\***[灯]**"},
		// What is struck through stays so.
		{"bold", "一~~灯[火~~二]", "一~~灯**[火**~~**二]**"},
		{"bold", "[~~灯火~~]", "[~~**灯火**~~]"},
		{"bold", "~~**[灯火]**~~", "~~[灯火]~~"},
	} {
		setMarked(tt, ed, c.from)
		steps := len(ed.doc.undo)
		if !tt.Command(c.do) {
			t.Errorf("%s of %q is not taken", c.do, c.from)
		}
		got := marked(ed.doc)
		if got != c.want {
			t.Errorf("%s of %q is %q, want %q", c.do, c.from, got, c.want)
		}
		if got != c.from {
			if n := len(ed.doc.undo) - steps; n != 1 {
				t.Errorf("%s of %q takes %d steps", c.do, c.from, n)
			}
			tt.Command("undo")
			if back := marked(ed.doc); back != c.from {
				t.Errorf("undone, %q is %q", c.from, back)
			}
		}
	}
}

func TestTypeEmphasized(t *testing.T) {
	bold := func(tt *ui.Tester) { tt.Command("bold") }
	italic := func(tt *ui.Tester) { tt.Command("italic") }
	key := func(k ui.Key) func(tt *ui.Tester) { return func(tt *ui.Tester) { tt.Key(0, k) } }
	for _, c := range []struct {
		name, from string
		do         []any
		want       string
	}{
		{"typed", "一|二", []any{bold, "灯", "火"}, "一**灯火|**二"},
		{"alone", "|", []any{bold, "灯"}, "**灯|**"},
		{"nothing yet", "一|", []any{bold}, "一|"},
		{"twice", "一|", []any{bold, bold, "灯"}, "一灯|"},
		{"moved", "一二|", []any{bold, key(ui.KeyLeft), key(ui.KeyRight), "灯"}, "一二灯|"},
		{"left", "一|", []any{bold, "灯", bold, "火", "二"}, "一**灯**火二|"},
		{"left before text", "一|二", []any{bold, "灯", bold, "火"}, "一**灯**火|二"},
		{"both", "一|", []any{bold, italic, "灯", "火"}, "一***灯火|***"},
		{"one of both", "一|", []any{bold, italic, "灯", italic, "火"}, "一***灯*火|**"},
		{"other one of both", "一|", []any{bold, italic, "灯", bold, "火"}, "一***灯**火|*"},
		{"punctuation", "一|", []any{bold, "“", "灯", "。", "”"}, "一**“灯。”|**"},
		{"in the middle", "一**灯|火**二", []any{bold}, "一灯|火二"},
		{"in the middle of both", "***灯|火***", []any{italic}, "**灯|火**"},
		{"after it", "**灯**|", []any{bold, "火"}, "**灯火|**"},
		{"before it", "**|灯**", []any{bold, "火"}, "火|**灯**"},
		{"a space", "|", []any{bold, "a", " "}, "**a** |"},
		{"words", "|", []any{bold, "a", " ", "b"}, "**a b|**"},
		{"a space first", "一|", []any{bold, " ", "b"}, "一 **b|**"},
		{"left after a space", "|", []any{bold, "a", " ", bold, "b"}, "**a** b|"},
		{"emptied", "一|", []any{bold, "灯", key(ui.KeyBackspace)}, "一|"},
		{"emptied and on", "一|", []any{bold, "灯", key(ui.KeyBackspace), "火"}, "一**火|**"},
		{"both emptied", "***灯|***", []any{key(ui.KeyBackspace)}, "|"},
		{"enter", "　　|", []any{bold, "灯", key(ui.KeyEnter), "火"}, "　　**灯**\n　　火|"},
		{"enter before", "一**|灯**", []any{key(ui.KeyEnter)}, "一\n|**灯**"},
		{"code", "`灯|火`", []any{bold, "一"}, "`灯一|火`"},
		{"over it", "一**[灯火]**", []any{"二"}, "一**二|**"},
		{"struck", "~~灯|~~", []any{"火"}, "~~灯火|~~"},
		{"struck words", "~~a|~~", []any{" ", "b"}, "~~a b|~~"},
		{"struck and bold", "~~灯|~~", []any{bold, "火"}, "~~灯**火|**~~"},
		{"struck, emptied and on", "一~~灯|~~", []any{key(ui.KeyBackspace), "火"}, "一~~火|~~"},
		{"struck, enter", "~~灯|~~", []any{key(ui.KeyEnter)}, "~~灯~~\n|"},
	} {
		tt, ed := newTester(t, "", Options{FontSize: 16})
		ed.doc.SetIndent(IndentTyped)
		setMarked(tt, ed, c.from)
		for _, do := range c.do {
			switch do := do.(type) {
			case string:
				tt.Type(do)
			case func(*ui.Tester):
				do(tt)
			}
		}
		if got := marked(ed.doc); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		tt.Close()
	}
}

// An input method's text reads as asked while it is composed, and is one step
// of undo.
func TestComposeEmphasized(t *testing.T) {
	tt, ed := newTester(t, "一", Options{FontSize: 16})
	defer tt.Close()
	setMarked(tt, ed, "一|")
	tt.Command("bold")
	ed.SetMarkedText(nil, "deng", ui.TextInputRange{Start: 4, End: 4})
	tt.Frame()
	lv := ed.rows[ed.ids[0]]
	if r := lv.runAt(2); lv.key.composeAs != strong || r == nil {
		t.Errorf("composed as %v", lv.key.composeAs)
	}
	ed.ReplaceText(nil, "灯火")
	tt.Frame()
	if got := marked(ed.doc); got != "一**灯火|**" {
		t.Errorf("committed %q", got)
	}
	ed.SetMarkedText(nil, "er", ui.TextInputRange{Start: 2, End: 2})
	ed.ReplaceText(nil, "二")
	tt.Command("undo")
	if got := marked(ed.doc); got != "一**灯火|**" {
		t.Errorf("undone %q", got)
	}
	tt.Command("undo")
	if got := marked(ed.doc); got != "一|" {
		t.Errorf("undone twice %q", got)
	}
}

func TestEmphasizeReadOnly(t *testing.T) {
	tt, ed := newTester(t, "灯火", Options{FontSize: 16, ReadOnly: true})
	defer tt.Close()
	ed.doc.SetSelection(0, 2)
	tt.Command("bold")
	if got := ed.doc.Text(); got != "灯火" {
		t.Errorf("read only, it is %q", got)
	}
}

// looksOf returns the characters of a document that are its text's, each with
// how it reads.
func looksOf(d *Document) (text []rune, l []looks) {
	md := d.parsed()
	for p := range d.text.ParagraphCount() {
		s, at := d.text.line(p)
		r, from := []rune(s), 0
		for _, g := range readLine(md, s, at).segments {
			if g.role == content {
				text = append(text, r[from:g.end]...)
				for range g.end - from {
					l = append(l, g.look&(strong|emphasis))
				}
			}
			from = g.end
		}
		text, l = append(text, '\n'), append(l, 0)
	}
	return text, l
}

// Whatever is made bold and italic, again and again, the text stays, no mark
// shows as text, and what is not of the kind chosen reads as it did.
func TestEmphasizeRandom(t *testing.T) {
	tt, ed := newTester(t, "", Options{FontSize: 16})
	defer tt.Close()
	r := rand.New(rand.NewPCG(3, 4))
	bits := []string{"灯", "火", "，", "“", "”", "。", "a", " ", "\n", "二", "(", "　"}
	tried, refused := 0, 0
	for range 2500 {
		var b strings.Builder
		for range 3 + r.IntN(9) {
			b.WriteString(bits[r.IntN(len(bits))])
		}
		ed.doc.SetText(b.String())
		for range 8 {
			ed.doc.SetSelection(r.IntN(ed.doc.Len()+1), r.IntN(ed.doc.Len()+1))
			k := r.IntN(2)
			e, other := emphases[k], emphases[1-k]
			before, version := marked(ed.doc), ed.doc.version
			was, wasLook := looksOf(ed.doc)
			ed.toggle(e.look, e.kind)
			now, nowLook := looksOf(ed.doc)
			if string(was) != string(now) {
				t.Fatalf("%q became %q", before, marked(ed.doc))
			}
			for i := range was {
				if !isBlank(string(was[i])) && was[i] != '\u3000' && wasLook[i]&other.look != nowLook[i]&other.look {
					t.Fatalf("%q became %q, which changes the other", before, marked(ed.doc))
				}
			}
			if ed.doc.anchor == ed.doc.caret || strings.Trim(before[strings.Index(before, "["):strings.LastIndex(before, "]")], "[ \n　*") == "" {
				continue
			}
			tried++
			if ed.doc.version == version {
				refused++
			} else if slices.Equal(wasLook, nowLook) {
				t.Fatalf("%q became %q, which reads the same", before, marked(ed.doc))
			}
		}
	}
	// Few are, as a ( alone between letters.
	if refused*50 > tried {
		t.Errorf("%d of %d could not be", refused, tried)
	}
}

func BenchmarkEmphasize(b *testing.B) {
	tt, ed := newTester(b, strings.Repeat("　　他抬起头，看见远处一点点亮起来，像是有人在*很慢很慢地*说话。那是灯火，隔着海面。\n", 2500), Options{FontSize: 16})
	defer tt.Close()
	at := ed.text.paraStart(1200)
	ed.doc.SetSelection(at+3, at+8)
	for b.Loop() {
		tt.Command("bold")
	}
}
