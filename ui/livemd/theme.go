package livemd

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Theme sets how the text looks. What it leaves zero takes the default's.
type Theme struct {
	// Text is the color of the text, Mark that of the Markdown marks in
	// sight, and Heading that of headings, Text's when unset.
	Text, Mark, Heading style.Color
	Caret, Selection    style.Color
	// CaretWidth is how wide the caret is, in DIPs, its ends round; the
	// default is 1.75, and 1 is a plain line.
	CaretWidth float32
	// Muted is the color of the placeholder.
	Muted style.Color
	// Match is behind what a search found, MatchCurrent behind the one it
	// is at, whose text is MatchText.
	Match, MatchCurrent, MatchText style.Color
	// QuoteBar is the color of the bar beside a quote. The markers of
	// lists are Muted.
	QuoteBar style.Color
	// LinkLine is the color of the line under a link, and Rule that of the
	// line a thematic break is.
	LinkLine, Rule style.Color
	// CodeFont is the family of code, CodeSize its size beside the
	// text's, Code its color and CodeBackground what is behind it.
	CodeFont             string
	CodeSize             float32
	Code, CodeBackground style.Color
	// CodeBlock is what is behind a code block.
	CodeBlock style.Color
	// StrongWeight is the weight of strong text.
	StrongWeight int
	// Headings are the looks of headings from level 1 to 6.
	Headings [6]HeadingStyle
}

// HeadingStyle is the look of a level of headings: its size beside the
// text's, its weight, the height of its lines in ems of its own size, and
// the room above it in ems of the text's.
type HeadingStyle struct {
	Size       float32
	Weight     int
	LineHeight float32
	Top        float32
}

var defaultTheme = Theme{
	Match: style.Palette.Text.Alpha(0.12), MatchCurrent: style.Palette.Text, MatchText: style.Palette.Background,
	QuoteBar: style.Palette.TextMuted.Alpha(0.35), LinkLine: style.Palette.TextMuted.Alpha(0.6), Rule: style.Palette.TextMuted.Alpha(0.35),
	Text: style.Palette.Text, Mark: style.Palette.TextMuted.Alpha(0.6),
	Caret: style.Palette.Text, Selection: style.Palette.Selection, Muted: style.Palette.TextMuted,
	CaretWidth: 1.75,
	CodeFont:   "monospace", CodeSize: 0.9, Code: style.Palette.Text, CodeBackground: style.Palette.SurfaceHover,
	StrongWeight: 700,
	Headings: [6]HeadingStyle{
		{Size: 1.75, Weight: 700, LineHeight: 1.35, Top: 0.6},
		{Size: 1.45, Weight: 700, LineHeight: 1.4, Top: 0.5},
		{Size: 1.25, Weight: 600, LineHeight: 1.45, Top: 0.4},
		{Size: 1.1, Weight: 600, LineHeight: 1.5, Top: 0.3},
		{Size: 1, Weight: 600, Top: 0.2},
		{Size: 1, Weight: 600, Top: 0.2},
	},
}

func or[T comparable](v *T, def T) {
	var zero T
	if *v == zero {
		*v = def
	}
}

// resolve returns t with the default's for what it leaves zero.
func (t Theme) resolve() Theme {
	d := &defaultTheme
	if !t.Text.IsSet() {
		t.Text = d.Text
	}
	for _, c := range []struct {
		c   *style.Color
		def style.Color
	}{
		{&t.Mark, d.Mark}, {&t.Heading, t.Text}, {&t.Caret, d.Caret}, {&t.Selection, d.Selection},
		{&t.Muted, d.Muted}, {&t.QuoteBar, d.QuoteBar}, {&t.LinkLine, d.LinkLine}, {&t.Rule, d.Rule}, {&t.Code, d.Code},
		{&t.Match, d.Match}, {&t.MatchCurrent, d.MatchCurrent}, {&t.MatchText, d.MatchText}, {&t.CodeBackground, d.CodeBackground}, {&t.CodeBlock, defaultCodeBlock},
	} {
		if !c.c.IsSet() {
			*c.c = c.def
		}
	}
	or(&t.CaretWidth, d.CaretWidth)
	or(&t.CodeFont, d.CodeFont)
	or(&t.CodeSize, d.CodeSize)
	or(&t.StrongWeight, d.StrongWeight)
	for i := range t.Headings {
		or(&t.Headings[i], d.Headings[i])
	}
	return t
}

// look is how the text of an editor looks: its theme and its font.
type look struct {
	Theme
	family string
	size   float32
	lineH  float32
}

// rowHeight is about how high a line of one visual line is.
func (lk *look) rowHeight() float32 { return lk.size * max(lk.lineH, 1.4) }

// lineStyle returns the text style of a line of a heading of level, or of
// the body for 0.
func (lk *look) lineStyle(level int) text.Style {
	s := text.Style{Family: lk.family, Size: lk.size, LineHeight: lk.lineH}
	if level > 0 {
		h := &lk.Headings[min(level, 6)-1]
		s.Size *= h.Size
		s.Weight = h.Weight
		if h.LineHeight > 0 {
			s.LineHeight = h.LineHeight
		}
	}
	return s
}

// run is how a run of a line paints, up to end in display runes.
type run struct {
	end       int
	color, bg style.Color
	radius    float32
	// strike and under say a line goes through it, or under it (lines.go).
	strike, under bool
	// look is how it reads, and mark says it is a mark (restyle.go).
	look looks
	mark bool
}

// run returns how text of a line of a heading of level, or 0, that reads as
// l paints, and its font beside the line's.
func (lk *look) run(l looks, level int, mark bool) (run, text.Span) {
	r := run{look: l, mark: mark}
	var sp text.Span
	base := lk.lineStyle(level)
	r.color = lk.Text
	if level > 0 {
		r.color = lk.Heading
	}
	if l&strong != 0 {
		sp.Weight = max(lk.StrongWeight, base.Weight)
	}
	sp.Italic = l&emphasis != 0
	if l&code != 0 {
		sp.Family, sp.Size = lk.CodeFont, base.Size*lk.CodeSize
		r.color, r.bg, r.radius = lk.Code, lk.CodeBackground, max(3, sp.Size/4)
	}
	r.strike, r.under = l&struck != 0, l&linked != 0
	if mark {
		r.color, r.strike, r.under = lk.Mark, false, false
	}
	return r, sp
}
