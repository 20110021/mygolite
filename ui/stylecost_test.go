package ui

import (
	"reflect"
	"testing"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// Costs of a change to each attribute, by styleDiff and reposes.
var styleCosts = map[string]struct {
	bits   uint32
	repose bool
}{
	"Repaint":     {dirtyPaint, false},
	"Pose":        {dirtyPaint, true},
	"Text paint":  {dirtyPaint | dirtyInherit, false},
	"Layout":      {dirtyLayout | dirtyPaint, false},
	"Text layout": {dirtyText | dirtyLayout | dirtyPaint | dirtyInherit, false},
	"Visibility":  {dirtyPaint | dirtyAccess | dirtyInherit, false},
	"Resolved":    {0, false},
}

// costSamples are an attribute of each name the cost table lists, with a
// value other than the zero value of what it sets: a bundle of its forms
// where they set different units (s.Radius of one corner and of each).
func costSamples() map[string]style.Attr {
	c := style.RGB(1, 2, 3)
	return map[string]style.Attr{
		"s.Background": style.Background(c), "s.BorderColor": style.BorderColor(c), "s.BorderStyle": style.BorderStyle(style.Dashed),
		"s.Radius": style.Of(style.Radius(4), style.Radius(1, 2, 3, 4)), "ui.GradientFill": GradientFill(LinearGradient{From: c, To: c}),
		"ui.BorderGradient": BorderGradient(LinearGradient{From: c, To: c}), "s.Shadow": style.Of(style.Shadow(style.BoxShadow{Blur: 2, Color: c}), style.Shadow(style.BoxShadow{Blur: 2, Color: c}, style.BoxShadow{Y: 1, Color: c})),
		"s.ClipInset": style.ClipInset(style.Inset{Top: 1}), "s.Cursor": style.Cursor(style.CursorPointer),
		"s.BackfaceHidden": style.BackfaceHidden(true), "s.Blur": style.Blur(4), "s.ZIndex": style.ZIndex(1),

		"s.Pose": style.Pose(style.Transform{X: 1, Scale: 2}), "s.X": style.X(1), "s.Y": style.Y(1),
		"s.Translate": style.Translate(1, 2), "s.TranslatePercent": style.TranslatePercent(10, 20), "s.TranslateZ": style.TranslateZ(1),
		"s.Scale": style.Scale(2), "s.ScaleX": style.ScaleX(2), "s.ScaleY": style.ScaleY(2),
		"s.Rotate": style.Rotate(10), "s.RotateX": style.RotateX(10), "s.RotateY": style.RotateY(10),
		"s.Skew": style.Skew(1, 2), "s.Origin": style.Origin(0.1, 0.2), "s.Perspective": style.Perspective(100), "s.Opacity": style.Opacity(0.5),
		"ui.Transforms": Transforms([]style.Transform{{Rotate: 10}, {X: 1}}),

		"s.TextColor": style.TextColor(c), "s.Underline": style.Underline(true), "s.Strikethrough": style.Strikethrough(true),
		"s.WavyUnderline": style.WavyUnderline(true), "s.DottedUnderline": style.DottedUnderline(true), "s.DecorationColor": style.DecorationColor(c),
		"s.DecorationThickness": style.DecorationThickness(2), "s.UnderlineOffset": style.UnderlineOffset(2), "s.TextBackground": style.TextBackground(c),
		"ui.TextStroke": TextStroke(1, c), "ui.TextShadow": TextShadow(1, 1, 1, c), "s.SelectionColor": style.SelectionColor(c),
		"s.CaretColor": style.CaretColor(c), "s.PlaceholderColor": style.PlaceholderColor(c), "s.CaretWidth": style.CaretWidth(2),

		"s.Direction": style.Direction(style.Horizontal), "s.Reverse": style.Reverse(true), "s.Width": style.Width(10), "s.Height": style.Height(10),
		"s.MinWidth": style.MinWidth(10), "s.MinHeight": style.MinHeight(10), "s.MaxWidth": style.MaxWidth(10), "s.MaxHeight": style.MaxHeight(10),
		"s.Padding": style.Padding(1), "s.PaddingTop": style.PaddingTop(1), "s.PaddingRight": style.PaddingRight(1),
		"s.PaddingBottom": style.PaddingBottom(1), "s.PaddingLeft": style.PaddingLeft(1), "s.PaddingX": style.PaddingX(1),
		"s.PaddingY": style.PaddingY(1), "s.PaddingStart": style.PaddingStart(1), "s.PaddingEnd": style.PaddingEnd(1),
		"s.Margin": style.Margin(1), "s.MarginTop": style.MarginTop(1), "s.MarginRight": style.MarginRight(1),
		"s.MarginBottom": style.MarginBottom(1), "s.MarginLeft": style.MarginLeft(1), "s.MarginX": style.MarginX(1),
		"s.MarginY": style.MarginY(1), "s.MarginStart": style.MarginStart(1), "s.MarginEnd": style.MarginEnd(1),
		"s.HitSlop": style.HitSlop(1), "s.HitSlopTop": style.HitSlopTop(1), "s.HitSlopRight": style.HitSlopRight(1),
		"s.HitSlopBottom": style.HitSlopBottom(1), "s.HitSlopLeft": style.HitSlopLeft(1), "s.HitSlopX": style.HitSlopX(1),
		"s.HitSlopY": style.HitSlopY(1), "s.HitSlopStart": style.HitSlopStart(1), "s.HitSlopEnd": style.HitSlopEnd(1),
		"s.Gap": style.Gap(1), "s.GapX": style.GapX(1), "s.GapY": style.GapY(1), "s.Wrap": style.Wrap(true), "s.WrapReverse": style.WrapReverse(true),
		"s.Grow": style.Grow(1), "s.NoShrink": style.NoShrink(true), "s.Basis": style.Basis(10), "s.Shrink": style.Shrink(2), "s.AspectRatio": style.AspectRatio(1.5),
		"s.Align": style.Align(style.Center), "s.Justify": style.Justify(style.Center), "s.AlignSelf": style.AlignSelf(style.Center),
		"s.AlignContent": style.AlignContent(style.Center), "s.Columns": style.Columns(style.Tracks(style.Fr(1))), "s.Rows": style.Rows(style.Tracks(style.Fr(1))),
		"s.AutoRows": style.AutoRows(style.Tracks(style.Fixed(20))), "s.AutoColumns": style.AutoColumns(style.Tracks(style.Fixed(20))), "s.AutoFlow": style.AutoFlow(style.FlowColumn),
		"s.JustifyItems": style.JustifyItems(style.Center), "s.JustifySelf": style.JustifySelf(style.Center),
		"s.ColumnStart": style.ColumnStart(1), "s.RowStart": style.RowStart(1), "s.ColumnSpan": style.ColumnSpan(2), "s.RowSpan": style.RowSpan(2),
		"s.Order": style.Order(1), "s.Size": style.Size(10), "s.Insets": style.Insets(1),
		"s.Position": style.Position(style.Absolute), "s.Top": style.Top(1), "s.Right": style.Right(1), "s.Bottom": style.Bottom(1), "s.Left": style.Left(1),
		"s.InsetStart": style.InsetStart(1), "s.InsetEnd": style.InsetEnd(1), "s.Attach": style.Attach(style.AnchorTop, style.AnchorTop),
		"s.Overflow": style.Overflow(style.Scroll), "s.SnapAlign": style.SnapAlign(style.Center), "s.SnapAlignX": style.SnapAlignX(style.Center),
		"s.SnapAlignY": style.SnapAlignY(style.Center), "s.BorderWidth": style.Of(style.BorderWidth(1), style.BorderWidth(1, 2)),
		"s.Collapse": style.Collapse(true),

		"s.Font": style.Font("Inter"), "s.FontSize": style.FontSize(12), "s.FontWeight": style.FontWeight(style.Bold), "s.Italic": style.Italic(true),
		"s.LineHeight": style.LineHeight(1.5), "s.LetterSpacing": style.LetterSpacing(1), "s.TextAlign": style.TextAlign(style.Center),
		"s.MaxLines": style.MaxLines(2), "s.NoWrap": style.NoWrap(true), "s.SingleLine": style.SingleLine(true), "s.FixedLineHeight": style.FixedLineHeight(20),
		"s.FontFeatures": style.FontFeatures("tnum"), "s.TabSize": style.TabSize(4), "s.Balance": style.Balance(true), "s.Pretty": style.Pretty(true),
		"s.BreakAll": style.BreakAll(true),
		"s.Ellipsis": style.Ellipsis("…"), "s.BaselineShift": style.BaselineShift(2),
		"s.TextBoxTrim": style.TextBoxTrim(style.TrimBoth), "s.TextBoxEdge": style.TextBoxEdge(style.EdgeCap, style.EdgeAlphabetic),

		"s.Invisible": style.Invisible(true),

		"s.Hover": style.Hover(style.Opacity(0.5)), "s.Pressed": style.Pressed(style.Opacity(0.5)), "s.Focused": style.Focused(style.Opacity(0.5)),
		"s.FocusVisible": style.FocusVisible(style.Opacity(0.5)), "s.Disabled": style.Disabled(style.Opacity(0.5)),
		"s.Checked": style.Checked(style.Opacity(0.5)), "s.Invalid": style.Invalid(style.Opacity(0.5)), "s.FocusWithin": style.FocusWithin(style.Opacity(0.5)),
		"s.GroupHover": style.GroupHover(style.Opacity(0.5)), "s.GroupPressed": style.GroupPressed(style.Opacity(0.5)),
		"s.GroupFocusWithin": style.GroupFocusWithin(style.Opacity(0.5)), "ui.Animate": Animate(&Transition{Opacity: true}),
		"s.Enter": style.Enter(style.Opacity(0)), "s.Exit": style.Exit(style.Opacity(0)),
	}
}

// Check each attribute against the expected cost and cover every public unit.
func TestStyleCostTable(t *testing.T) {
	rows := map[string][]string{
		"Repaint":     {"s.Background", "s.BorderColor", "s.BorderStyle", "s.Radius", "ui.GradientFill", "ui.BorderGradient", "s.Shadow", "s.ClipInset", "s.Cursor", "s.BackfaceHidden", "s.Blur", "s.ZIndex"},
		"Pose":        {"s.Pose", "s.X", "s.Y", "s.Translate", "s.TranslatePercent", "s.TranslateZ", "s.Scale", "s.ScaleX", "s.ScaleY", "s.Rotate", "s.RotateX", "s.RotateY", "s.Skew", "s.Origin", "s.Perspective", "ui.Transforms", "s.Opacity"},
		"Text paint":  {"s.TextColor", "s.Underline", "s.Strikethrough", "s.WavyUnderline", "s.DottedUnderline", "s.DecorationColor", "s.DecorationThickness", "s.UnderlineOffset", "s.TextBackground", "ui.TextStroke", "ui.TextShadow", "s.SelectionColor", "s.CaretColor", "s.PlaceholderColor", "s.CaretWidth"},
		"Layout":      {"s.Direction", "s.Reverse", "s.Width", "s.Height", "s.MinWidth", "s.MinHeight", "s.MaxWidth", "s.MaxHeight", "s.Padding", "s.PaddingTop", "s.PaddingRight", "s.PaddingBottom", "s.PaddingLeft", "s.PaddingX", "s.PaddingY", "s.PaddingStart", "s.PaddingEnd", "s.Margin", "s.MarginTop", "s.MarginRight", "s.MarginBottom", "s.MarginLeft", "s.MarginX", "s.MarginY", "s.MarginStart", "s.MarginEnd", "s.Gap", "s.GapX", "s.GapY", "s.Wrap", "s.WrapReverse", "s.Grow", "s.NoShrink", "s.Basis", "s.Shrink", "s.AspectRatio", "s.Align", "s.Justify", "s.AlignSelf", "s.AlignContent", "s.Columns", "s.Rows", "s.AutoRows", "s.AutoColumns", "s.AutoFlow", "s.JustifyItems", "s.JustifySelf", "s.ColumnStart", "s.RowStart", "s.ColumnSpan", "s.RowSpan", "s.Order", "s.Size", "s.Insets", "s.Position", "s.Top", "s.Right", "s.Bottom", "s.Left", "s.InsetStart", "s.InsetEnd", "s.Attach", "s.Overflow", "s.SnapAlign", "s.SnapAlignX", "s.SnapAlignY", "s.BorderWidth", "s.Collapse"},
		"Text layout": {"s.Font", "s.FontSize", "s.FontWeight", "s.Italic", "s.LineHeight", "s.LetterSpacing", "s.TextAlign", "s.MaxLines", "s.NoWrap", "s.SingleLine", "s.FixedLineHeight", "s.FontFeatures", "s.TabSize", "s.Balance", "s.Pretty", "s.BreakAll", "s.TextBoxTrim", "s.TextBoxEdge", "s.Ellipsis", "s.BaselineShift"},
		"Visibility":  {"s.Invisible"},
		"Resolved":    {"s.HitSlop", "s.HitSlopTop", "s.HitSlopRight", "s.HitSlopBottom", "s.HitSlopLeft", "s.HitSlopX", "s.HitSlopY", "s.HitSlopStart", "s.HitSlopEnd", "s.Hover", "s.Pressed", "s.Focused", "s.FocusVisible", "s.Disabled", "s.Checked", "s.Invalid", "s.FocusWithin", "s.GroupHover", "s.GroupPressed", "s.GroupFocusWithin", "ui.Animate", "s.Enter", "s.Exit"},
	}
	samples := costSamples()
	listed := map[string]string{}
	for c, names := range rows {
		want, ok := styleCosts[c]
		if !ok {
			t.Errorf("the table names a cost %q the test does not know", c)
		}
		for _, n := range names {
			if was, ok := listed[n]; ok {
				t.Errorf("%s is listed under %s and %s", n, was, c)
			}
			listed[n] = c
			x, ok := samples[n]
			if !ok {
				t.Errorf("the cost table lists %s, which the test has no sample of", n)
				continue
			}
			var a, b cstyle
			var tb styleTable
			tb.decode(&b, x)
			if got := styleDiff(&a, &b); got != want.bits {
				t.Errorf("%s is listed as %s (%#x), but a change of it marks %#x", n, c, want.bits, got)
			}
			if got := reposes(&a, &b); got != want.repose {
				t.Errorf("%s is listed as %s, but a change of it reposes %v", n, c, got)
			}
		}
	}
	for n := range samples {
		if _, ok := listed[n]; !ok {
			t.Errorf("%s is not in the cost table", n)
		}
	}
	// Every unit is set by an attribute listed, but those apps cannot give.
	var all cstyle
	var tb styleTable
	for _, x := range samples {
		tb.decode(&all, x)
	}
	for u, unit := range sa.UnitNames {
		if unit[0] >= 'a' && unit[0] <= 'z' {
			continue // internal: set by widgets
		}
		if !sa.Has(all.p(), uint(u)) {
			t.Errorf("no attribute in the cost table sets %s", unit)
		}
	}

}

// poke gives v a value other than its zero, reporting whether it could:
// the first field of a struct it can set, for one.
func poke(v reflect.Value, name string) bool {
	if !v.CanSet() {
		v = reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	case reflect.String:
		v.SetString("x")
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
	case reflect.Array:
		return v.Len() > 0 && poke(v.Index(0), name)
	case reflect.Struct:
		for i := range v.NumField() {
			if poke(v.Field(i), name) {
				return true
			}
		}
		return false
	case reflect.Interface:
		switch name {
		case "Gradient", "BorderGradient":
			v.Set(reflect.ValueOf(LinearGradient{}))
		case "Transition":
			v.Set(reflect.ValueOf(&Transition{}))
		default:
			return false
		}
	default:
		return false
	}
	return true
}
