// Package livemd is an editor of Markdown source that shows it as it
// reads: headings are large, **bold** is bold, and the marks that make
// them so are hidden until the caret touches what they mark.
//
// The document is the source itself, never a model converted from it: what
// the user did not type stays as it was, byte for byte, and Document.Text
// is what a file holds. A document may be plain text instead, without any
// Markdown (Document.SetPlain).
//
//	doc := livemd.NewDocument(src)
//	livemd.Editor(doc, livemd.Options{MaxWidth: 680}).Style(s.Grow(1))
//
// Each line of the source is a row of a virtual list. The layout, the
// pointer, the keys and the input methods are adapted from MyGo's
// ui/richtext, which this fork no longer has.
package livemd
