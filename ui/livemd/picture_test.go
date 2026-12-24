package livemd

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writePicture(t testing.TB, path string, w, h int) {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
}

// settlePictures has the pictures in view loaded.
func settlePictures(t testing.TB, tt *ui.Tester, ed *editor) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		tt.Frame()
		busy := ed.pics.busy > 0 || len(ed.pics.wait) > 0
		for _, lv := range ed.rows {
			busy = busy || lv.key.pic != nil && lv.key.pic.loading
		}
		if !busy {
			tt.Advance(time.Second)
			return
		}
		if time.Now().After(end) {
			t.Fatal("the pictures do not load")
		}
	}
}

func pictureTester(t testing.TB, src string) (*ui.Tester, *editor, string) {
	dir := t.TempDir()
	writePicture(t, filepath.Join(dir, "images", "灯 火.png"), 300, 200)
	writePicture(t, filepath.Join(dir, "wide.png"), 3000, 1000)
	tt, ed := newTester(t, src, Options{ImageDirFunc: func() string { return dir }})
	settlePictures(t, tt, ed)
	return tt, ed, dir
}

func isRed(tt *ui.Tester, x, y float32) bool {
	c := tt.Image().RGBAAt(int(x), int(y))
	return c.R > 200 && c.G < 60 && c.B < 60
}

func TestImageLines(t *testing.T) {
	for _, c := range []struct {
		src  string
		line int
		want bool
	}{
		{"![灯](a.png)", 0, true},
		{"　　![灯](a.png)　", 0, true},
		{"文\n![灯](a.png)\n文", 1, true},
		{"![灯][一]\n\n[一]: a.png", 0, true},
		{"看![灯](a.png)", 0, false},
		{"![灯](a.png)看", 0, false},
		{"![灯](a.png)![灯](a.png)", 0, false},
		{"![灯\n火](a.png)", 0, false},
		{"![灯\n火](a.png)", 1, false},
		{"[灯](a.png)", 0, false},
		{"`![灯](a.png)`", 0, false},
		{"    ![灯](a.png)", 0, false},
		{"- ![灯](a.png)", 0, false},
	} {
		d := NewDocument(c.src)
		s, at := d.text.line(c.line)
		if in := readLine(d.parsed(), s, at); in.image != c.want || in.image && in.dest != "a.png" {
			t.Errorf("line %d of %q: an image %v of %q", c.line, c.src, in.image, in.dest)
		}
	}
}

func TestPictureFiles(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		dir, dest, want string
		err             error
	}{
		{dir, "images/a.png", filepath.Join(dir, "images", "a.png"), nil},
		{dir, "../a.png", filepath.Join(filepath.Dir(dir), "a.png"), nil},
		{"", "a.png", "", fs.ErrNotExist},
		{"", filepath.ToSlash(filepath.Join(dir, "a.png")), filepath.Join(dir, "a.png"), nil},
		{dir, "一:二.png", filepath.Join(dir, "一:二.png"), nil},
		{dir, "https://example.com/a.png", "", ErrRemoteImage},
		{dir, "HTTP://example.com/a.png", "", ErrRemoteImage},
		{dir, "//example.com/a.png", "", ErrRemoteImage},
		{dir, `\\server\a.png`, "", ErrRemoteImage},
		{dir, "%2F%2Fserver/a.png", "", ErrRemoteImage},
		{dir, "file://server/a.png", "", ErrRemoteImage},
		{dir, "data:image/png;base64,AAAA", "", errors.ErrUnsupported},
	} {
		got, err := pictureFiles(c.dir, c.dest)
		if !errors.Is(err, c.err) || err == nil && got[0] != c.want {
			t.Errorf("%q is %q, %v; want %q, %v", c.dest, got, err, c.want, c.err)
		}
	}
	if runtime.GOOS != "windows" {
		for _, dest := range []string{"file:///a%20b.png", "file:/a%20b.png", "file://localhost/a%20b.png"} {
			if got, err := pictureFiles("", dest); err != nil || got[len(got)-1] != "/a b.png" {
				t.Errorf("%q is %q, %v", dest, got, err)
			}
		}
	}
}

func TestPicture(t *testing.T) {
	src := "上\n![灯](images/灯%20火.png)\n下"
	tt, ed, dir := pictureTester(t, src)
	lv := ed.view(1, ed.width)
	b := lv.el.LayoutBounds()
	gap := ed.pictureGap()
	if want := 200 + 2*gap; b.H != want {
		t.Errorf("the line is %v high, want %v", b.H, want)
	}
	if !isRed(tt, 300, b.Y+gap+100) || !isRed(tt, 155, b.Y+gap+100) || isRed(tt, 145, b.Y+gap+100) {
		t.Error("the picture is not in the middle, at its size")
	}

	// The caret goes through its source.
	tt.Key(0, ui.KeyDown)
	h := lv.textH
	tt.Frame()
	if mid := lv.el.LayoutBounds().H; mid <= b.H || mid >= b.H+h {
		t.Errorf("the line went from %v to %v high at once", b.H, mid)
	}
	tt.Advance(time.Second)
	if now := lv.el.LayoutBounds().H; now != b.H+h || !isRed(tt, 300, b.Y+gap+h+100) {
		t.Errorf("the line is %v high with its source, want %v", now, b.H+h)
	}
	tt.Key(0, ui.KeyDown)
	tt.Advance(time.Second)
	if now := lv.el.LayoutBounds().H; now != b.H || ed.caretPara() != 2 {
		t.Errorf("the line is %v high after the caret left to %d, want %v", now, ed.caretPara(), b.H)
	}

	// A click on it shows its source, and typing changes it.
	tt.ClickAt(ui.Point{X: 300, Y: b.Y + gap + 100})
	tt.Advance(time.Second)
	if !lv.key.source || ed.caret != 2+lv.info.runes {
		t.Errorf("the caret is at %d after a click on the picture", ed.caret)
	}
	tt.Type("字")
	tt.Advance(time.Second)
	if lv := ed.view(1, ed.width); lv.key.pic != nil || lv.h != lv.textH {
		t.Error("a picture beside text")
	}
	tt.Key(0, ui.KeyBackspace)
	settlePictures(t, tt, ed)
	if ed.doc.Text() != src || ed.view(1, ed.width).key.pic == nil {
		t.Errorf("the text is %q", ed.doc.Text())
	}

	// With all selected it is tinted.
	ed.doc.SetSelection(0, ed.doc.Len())
	tt.Advance(time.Second)
	if c := tt.Image().RGBAAt(300, int(b.Y+gap+100)); !ed.paintKeyOf(1, lv).pic || c.R > 215 || c.B < 30 {
		t.Errorf("a picture selected is %v", c)
	}

	// Its file changes while the user is in another app.
	writePicture(t, filepath.Join(dir, "images", "灯 火.png"), 100, 50)
	tt.SetWindowActive(false)
	tt.Frame()
	tt.SetWindowActive(true)
	settlePictures(t, tt, ed)
	if h := lv.key.pic.shown.h; h != 50 {
		t.Errorf("the picture is still %v high", h)
	}
}

func TestPictureWide(t *testing.T) {
	tt, ed, _ := pictureTester(t, "上\n![](wide.png)")
	lv := ed.view(1, ed.width)
	w, h := ed.pictureSize(lv.key.pic, ed.column(ed.width))
	if w != ed.column(ed.width) || abs32(h-w/3) > 0.01 {
		t.Errorf("a wide picture is %v×%v in %v", w, h, ed.column(ed.width))
	}
	if bw, bh := lv.key.pic.shown.bitmap.Size(); bw > pictureMaxW || bh > pictureMaxH {
		t.Errorf("kept in %d×%d pixels", bw, bh)
	}
	_ = tt
	if w, h := ed.pictureSize(&picture{shown: loadedPicture{w: 100, h: 1000}}, 500); w != 48 || h != 480 {
		t.Errorf("a high picture is %v×%v", w, h)
	}
}

func TestPictureErrors(t *testing.T) {
	dir := t.TempDir()
	at := ui.NewSignal("")
	os.WriteFile(filepath.Join(dir, "bad.png"), []byte("no picture"), 0o644)
	var seen []error
	tt, ed := newTester(t, "上\n![](a.png)\n![](bad.png)\n![](https://example.com/a.png)", Options{
		ImageDirFunc:   at.Get,
		ImageErrorFunc: func(err error) string { seen = append(seen, err); return "错" },
	})
	settlePictures(t, tt, ed)
	if e := ed.view(1, ed.width).key.pic.shown.err; !errors.Is(e, fs.ErrNotExist) {
		t.Errorf("without a directory: %v", e)
	}
	at.Set(dir)
	settlePictures(t, tt, ed)
	for i, want := range []error{fs.ErrNotExist, image.ErrFormat, ErrRemoteImage} {
		if e := ed.view(i+1, ed.width).key.pic.shown.err; !errors.Is(e, want) {
			t.Errorf("line %d has %v, want %v", i+1, e, want)
		}
	}
	if len(seen) == 0 {
		t.Error("the errors do not show")
	}
	// It comes, and shows once the user is back.
	writePicture(t, filepath.Join(dir, "a.png"), 30, 20)
	tt.SetWindowActive(false)
	tt.Frame()
	tt.SetWindowActive(true)
	settlePictures(t, tt, ed)
	if p := ed.view(1, ed.width).key.pic; p.shown.err != nil || p.shown.w != 30 {
		t.Errorf("a file that came: %+v", p.shown)
	}
}

// Only pictures near the view are read, and those far from it dropped.
func TestPicturesInView(t *testing.T) {
	src := ""
	for range 60 {
		src += "![](images/灯%20火.png)\n\n"
	}
	src += "尾\n![](wide.png)"
	tt, ed, _ := pictureTester(t, src)
	if ed.pics.all["wide.png"] != nil {
		t.Error("a picture far below is read")
	}
	small := ed.pics.all["images/灯%20火.png"]
	ed.doc.SetSelection(ed.doc.Len(), ed.doc.Len())
	settlePictures(t, tt, ed)
	if p := ed.pics.all["wide.png"]; p == nil || p.shown.bitmap == nil {
		t.Fatal("the picture at the end does not show")
	}
	ed.doc.SetText("空")
	tt.Advance(time.Second)
	ed.pics.all["wide.png"].shown.bitmap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4200, 4200)))
	ed.trimPictures()
	if small.shown.bitmap != nil || small.shown.w != 300 {
		t.Errorf("a picture out of view is %+v", small.shown)
	}
	ed.doc.SetText("上\n![](images/灯%20火.png)")
	settlePictures(t, tt, ed)
	if small.shown.bitmap == nil {
		t.Error("a picture dropped does not come back")
	}
}

// The search shows the source of an image it is in.
func TestSearchInPicture(t *testing.T) {
	doc := NewDocument("上\n![灯火](images/a.png)\n下")
	s := NewSearch(doc)
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() { Editor(doc, Options{Search: s, ImageDirFunc: t.TempDir}) }, 600, 400)
	settlePictures(t, tt, ed)
	if ed.view(1, ed.width).key.source {
		t.Error("the source shows")
	}
	s.SetShown(true)
	s.SetQuery("灯火")
	s.Step(1)
	tt.Advance(time.Second)
	if lv := ed.view(1, ed.width); !lv.key.source || len(ed.found(1, lv)) != 1 {
		t.Error("what was found does not show")
	}
}

// An image's source reads as a table's does: what the user writes in it
// stands out from its marks.
func TestImageSource(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"![灯 **火**](a(1).png)", "[![]灯 **火**[](]a(1).png[)]"},
		{"　　![](a.png)　", "　　[![](]a.png[)]　"},
		{"![灯][一]\n\n[一]: a.png", "![灯][一]"},
	} {
		d := NewDocument(c.src)
		s, at := d.text.line(0)
		in, got, from := readLine(d.parsed(), s, at), "", 0
		for _, seg := range in.segments {
			end := runeOffset(s, seg.end)
			if x := s[from:end]; seg.role == faint {
				got += "[" + x + "]"
			} else {
				got += x
			}
			from = end
		}
		if got != c.want || !in.image {
			t.Errorf("%q reads %q, want %q", c.src, got, c.want)
		}
	}
}

// The caret going to an image by the keys brings its picture into view, also
// one that loads after it came, but not once the user has scrolled.
func TestPictureShowsWithCaret(t *testing.T) {
	const line = 60 // far enough down to scroll either way
	src := strings.Repeat("前文\n", line) + "![](a.png)\n\n" + strings.Repeat("后文\n", 30)
	// below returns how far the picture's end is out of view.
	below := func(ed *editor) float32 {
		at, _ := ed.rowTop(line)
		return at + ed.view(line, ed.width).h - 400
	}
	setup := func(size int, name string) (*ui.Tester, *editor, string) {
		dir := t.TempDir()
		writePicture(t, filepath.Join(dir, name), size, size/2)
		tt, ed := newTester(t, src, Options{ImageDirFunc: func() string { return dir }})
		ed.doc.SetSelection(ed.text.paraStart(line-1), ed.text.paraStart(line-1))
		tt.Frame()
		return tt, ed, dir
	}
	// Loaded before.
	tt, ed, _ := setup(1200, "a.png")
	for range 3 {
		settlePictures(t, tt, ed)
	}
	if below(ed) < 100 {
		t.Fatalf("the picture shows already: %v", below(ed))
	}
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if y := below(ed); ed.caretPara() != line || abs32(y) > 1 {
		t.Errorf("the picture ends %v below the view", y)
	}
	// A click there leaves the view.
	tt, ed, _ = setup(1200, "a.png")
	for range 3 {
		settlePictures(t, tt, ed)
	}
	ed.list.ScrollBy(60)
	tt.Frame()
	was := below(ed)
	b := ed.rows[ed.ids[line]].el.LayoutBounds()
	tt.ClickAt(ui.Point{X: b.X + 60, Y: b.Y + 30})
	settle(tt)
	if y := below(ed); ed.caretPara() != line || y < was-1 {
		t.Errorf("a click on line %d takes the picture from %v to %v", ed.caretPara(), was, y)
	}
	// Loading late, and with the user gone.
	for _, scroll := range []float32{0, 80, -80} {
		tt, ed, dir := setup(1200, "later.png")
		tt.Key(0, ui.KeyDown)
		for range 3 {
			settlePictures(t, tt, ed)
		}
		if p := ed.view(line, ed.width).key.pic; !p.ready || p.shown.err == nil {
			t.Fatal("the picture is there already")
		}
		if err := os.Rename(filepath.Join(dir, "later.png"), filepath.Join(dir, "a.png")); err != nil {
			t.Fatal(err)
		}
		was, _ := ed.rowTop(line)
		ed.list.ScrollBy(scroll)
		tt.Frame()
		at, _ := ed.rowTop(line)
		if abs32(was-at-scroll) > 1 {
			t.Fatalf("scrolling by %v goes from %v to %v", scroll, was, at)
		}
		was = at
		ed.checkPictures()
		settlePictures(t, tt, ed)
		settle(tt)
		if ed.view(line, ed.width).key.pic.shown.h == 0 {
			t.Fatal("the picture did not load")
		}
		if y := below(ed); scroll == 0 && abs32(y) > 1 {
			t.Errorf("a picture loaded late ends %v below the view", y)
		}
		if at, _ := ed.rowTop(line); scroll != 0 && abs32(at-was) > 1 {
			t.Errorf("scrolled by %v, the view goes from %v to %v as the picture loads", scroll, was, at)
		}
	}
}
