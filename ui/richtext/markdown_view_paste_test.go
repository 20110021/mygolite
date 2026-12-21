package richtext

import (
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Clipboard payloads captured from the Markdown view before its removal.
func TestPasteFromMarkdownView(t *testing.T) {
	const md = "## Plan\n\nSome **bold** and `code`.\n\n- [x] done"
	const html = `<meta charset="utf-8"><h2>Plan</h2>
<p>Some <strong>bold</strong> and <code>code</code>.</p>
<ul>
<li><input type="checkbox" checked="" disabled="" /> done</li>
</ul>
`
	want := TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 2}, Runs: []Run{{Text: "Plan"}}},
		Paragraph{Runs: []Run{{Text: "Some "}, {Text: "bold", Attributes: Attributes{Weight: 700}}, {Text: " and "}, {Text: "code", Attributes: Attributes{Code: true}}, {Text: "."}}},
		Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true}, Runs: []Run{{Text: "done"}}},
	)
	for only, b := range map[transfer.Format][]byte{transfer.HTML: []byte(html), transfer.Markdown: []byte(md)} {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(only, b), transfer.Bytes(transfer.Text, []byte("plain")))))
		tt.Key(ui.Cmd, ui.KeyV)
		if dump(doc.Text()) != dump(want) {
			t.Errorf("pasted from %s %q:\n%s\nwant\n%s", only, b, dump(doc.Text()), dump(want))
		}
	}
}
