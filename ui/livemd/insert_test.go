package livemd

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestInsertImages(t *testing.T) {
	const x = "![](a.png)"
	for _, c := range []struct {
		src    string
		caret  int
		before bool
		want   string // | is the caret
	}{
		{"", 0, false, x + "\n|"},
		{"上文", 1, false, "上文\n" + x + "\n|"},
		{"上文\n", 3, false, "上文\n" + x + "\n|"},
		{"上文\n\n下文", 3, false, "上文\n" + x + "\n|下文"},
		{"上文\n下文", 1, false, "上文\n" + x + "\n|下文"},
		{"　　上文\n　　", 6, false, "　　上文\n" + x + "\n　　|"},
		{"　　上文", 3, false, "　　上文\n" + x + "\n　　|"},
		{"　　上文\n　　下文", 3, false, "　　上文\n" + x + "\n　　|下文"},
		{"上文\n下文", 3, true, "上文\n" + x + "\n|下文"},
		{"上文", 0, true, x + "\n|上文"},
		{"# 题", 2, false, "# 题\n" + x + "\n|"},
		{"- 一", 3, false, "- 一\n\n" + x + "\n|"},
		{"> 引", 3, false, "> 引\n\n" + x + "\n|"},
		{"|a|\n|-|\n|b|", 9, false, "|a|\n|-|\n|b|\n\n" + x + "\n|"},
	} {
		d := NewDocument(c.src)
		d.SetSelection(c.caret, c.caret)
		p := d.CaretPlace()
		p.before = c.before
		d.InsertImages(p, "a.png")
		_, caret := d.Selection()
		r := []rune(d.Text())
		if got := string(r[:caret]) + "|" + string(r[caret:]); got != c.want {
			t.Errorf("into %q at %d: %q, want %q", c.src, c.caret, got, c.want)
		}
		d.Undo()
		if _, caret := d.Selection(); d.Text() != c.src || caret != c.caret {
			t.Errorf("undone it is %q, at %d", d.Text(), caret)
		}
		d.Redo()
		if _, at := d.Selection(); at != caret {
			t.Errorf("redone the caret is at %d, want %d", at, caret)
		}
	}
}

// A place stays where it is while the text around it changes.
func TestPlaceMoves(t *testing.T) {
	d := NewDocument("一\n二\n三")
	d.SetSelection(3, 3)
	p := d.CaretPlace()
	d.Replace(0, 0, "零\n")
	d.Replace(d.Len(), d.Len(), "尾")
	d.InsertImages(p, "a.png", "b.png")
	if got, want := d.Text(), "零\n一\n二\n![](a.png)\n![](b.png)\n三尾"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	d.SetText("别的")
	d.InsertImages(p, "a.png")
}

// Any name is found again by what is written for it.
func TestImageAddress(t *testing.T) {
	for _, name := range []string{"灯火.png", "灯 火.png", "a (1).png", "100%.png", "100%25.png", "a#b?.png", "a&amp;b.png", "<a>.png", `a\b.png`, "*a*_b_.png", "a)b(.png", "![].png"} {
		md := parser.New(new(Document).extensions())
		src := "![](" + imageAddress("images/"+name) + ")"
		md.Set(src)
		in := readLine(md, src, 0)
		files, err := pictureFiles("/d", in.dest)
		if !in.image || err != nil || !slices.Contains(files, filepath.FromSlash("/d/images/"+name)) {
			t.Errorf("%q is %s: %v, %q", name, src, in.image, files)
		}
	}
}

func imagesTester(t *testing.T, src string) (*ui.Tester, *editor, *[]Images) {
	var got []Images
	tt, ed := newTester(t, src, Options{OnImages: func(in Images) { got = append(got, in) }})
	return tt, ed, &got
}

func TestPasteImages(t *testing.T) {
	tt, ed, got := imagesTester(t, "上\n下")
	png := transfer.Bytes(transfer.PNG, []byte("png"))
	tt.SetClipboardData(transfer.New(transfer.NewItem(png)))
	tt.Key(ui.Cmd, ui.KeyV)
	if len(*got) != 1 || string((*got)[0].PNG) != "png" || ed.doc.Text() != "上\n下" {
		t.Fatalf("a picture pasted is %+v", *got)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(png, transfer.Bytes(transfer.Text, []byte("字")))))
	tt.Key(ui.Cmd, ui.KeyV)
	if len(*got) != 1 || ed.doc.Text() != "字上\n下" {
		t.Errorf("a picture with text pasted %q", ed.doc.Text())
	}
	dir := t.TempDir()
	files, err := transfer.FileData(dir+"/a.PNG", dir+"/b.txt", dir+"/c.heic")
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(files)
	tt.Key(ui.Cmd, ui.KeyV)
	if len(*got) != 2 || len((*got)[1].Files) != 2 {
		t.Errorf("files pasted are %+v", *got)
	}
}

func TestDropImages(t *testing.T) {
	tt, ed, got := imagesTester(t, "一\n二\n三")
	b := ed.rows[ed.ids[1]].el.LayoutBounds()
	line := int(b.Y) + 1 // within it, wherever the row starts
	was := tt.Image().RGBAAt(100, line)
	if !tt.DragFiles(ui.Point{X: 100, Y: b.Y + 2}) || ed.gap != 1 {
		t.Fatalf("files dragged go before line %d", ed.gap)
	}
	tt.Frame()
	if tt.Image().RGBAAt(100, line) == was {
		t.Error("no line shows where they go")
	}
	tt.DropFiles(ui.Point{X: 100, Y: b.Y + 2}, "/a.png", "/b.txt")
	tt.Frame()
	if ed.gap != -1 || tt.Image().RGBAAt(100, line) != was {
		t.Error("the line stays after the drop")
	}
	tt.DropFiles(ui.Point{X: 100, Y: 390}, "/a.png", "/c.jpg")
	// Only images show where they go, and are taken.
	at := ui.Point{X: 100, Y: b.Y + 2}
	if tt.DragFiles(at, "/b.txt", "/c.md") || ed.gap != -1 {
		t.Errorf("text files are taken, before line %d", ed.gap)
	}
	if !tt.DragFiles(at, "/b.txt", "/c.webp") || ed.gap != 1 {
		t.Errorf("an image with a text file goes before line %d", ed.gap)
	}
	tt.DragFilesOut()
	if tt.DropFiles(at, "/b.txt") || ed.gap != -1 {
		t.Error("a text file dropped is taken")
	}
	if len(*got) != 2 || len((*got)[0].Files) != 1 {
		t.Fatalf("dropped %+v", *got)
	}
	ed.doc.InsertImages((*got)[1].Place, "a.png", "c.jpg")
	ed.doc.InsertImages((*got)[0].Place, "a.png")
	if got, want := ed.doc.Text(), "一\n![](a.png)\n二\n三\n![](a.png)\n![](c.jpg)\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
