package livemd

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An image on a line of its own shows as a picture, under its source while
// the caret is on the line. The source is laid out all the same, so that
// the caret, the selection and the search go through it as through any
// line; it only takes no room while it does not show.
//
// Pictures are read and decoded on goroutines, those of the lines in view
// alone, and kept no larger than they show.

// ErrRemoteImage is why an image from the network does not show.
var ErrRemoteImage = errors.New("livemd: images from the network are not shown")

const (
	// pictureHeight is the most a picture is high, in DIPs.
	pictureHeight = 480
	// pictureRadius rounds the corners of pictures.
	pictureRadius = 8
	// Pictures are kept in at most so many pixels, enough to show sharp
	// with two pixels to a DIP.
	pictureMaxW, pictureMaxH = 2560, 2 * pictureHeight
	// Larger ones are not read: files in bytes, and pictures in pixels.
	pictureMaxFile, pictureMaxPixels = 256 << 20, 128 << 20
	// pictureLoads is how many are read at once.
	pictureLoads = 2
	// pictureKeep is how many bytes those out of view may take.
	pictureKeep = 64 << 20
)

// picture is an image of the text, by its address.
type picture struct {
	dest string
	// files are the files it may be, of which the first there is is it.
	files []string
	// shown is what there is to show. gen counts its changes.
	shown loadedPicture
	gen   uint32
	// ready says it was loaded, if only to fail; loading that it is being,
	// or is to be, for the turn'th time.
	ready, loading bool
	turn           int
}

// loadedPicture is what became of loading a picture.
type loadedPicture struct {
	bitmap *ui.Bitmap // nil once dropped to save memory
	w, h   float32    // its size
	err    error
	// What the file was.
	file string
	size int64
	mod  time.Time
}

// pictures are those of an editor.
type pictures struct {
	dir  string
	all  map[string]*picture
	wait []*picture // to load, the last first
	busy int
	loop *ui.FrameLoop // of the lines whose source comes or goes
	// fresh says the loop had no frame yet, and gone that the editor went.
	fresh, gone bool
}

// pictureFiles returns the files an image of address dest may be, in a
// document of the directory dir: as written, or with its %20s unescaped.
func pictureFiles(dir, dest string) ([]string, error) {
	path := dest
	if strings.HasPrefix(dest, "//") || strings.HasPrefix(dest, `\\`) {
		return nil, ErrRemoteImage // of a server, to Windows too
	}
	// A letter alone is a drive.
	if scheme, rest, ok := strings.Cut(dest, ":"); ok && len(scheme) > 1 && !strings.ContainsAny(scheme, `/\.% `) {
		switch strings.ToLower(scheme) {
		case "http", "https", "ftp":
			return nil, ErrRemoteImage
		case "file":
			if path = strings.TrimPrefix(rest, "//"); path == rest || strings.HasPrefix(path, "/") {
				break
			}
			host, p, _ := strings.Cut(path, "/")
			if !strings.EqualFold(host, "localhost") {
				return nil, ErrRemoteImage
			}
			path = "/" + p
		case "data":
			return nil, errors.ErrUnsupported
		}
	}
	var files []string
	paths := []string{path}
	if p, err := url.PathUnescape(path); err == nil && p != path {
		paths = append(paths, p)
	}
	for _, p := range paths {
		if len(p) > 2 && p[0] == '/' && p[2] == ':' && filepath.Separator == '\\' {
			p = p[1:] // file:///C:/…
		}
		p = filepath.FromSlash(p)
		if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
			return nil, ErrRemoteImage
		}
		if !filepath.IsAbs(p) {
			if dir == "" {
				return nil, fs.ErrNotExist
			}
			p = filepath.Join(dir, p)
		}
		files = append(files, p)
	}
	return files, nil
}

// loadPicture reads the first of files there is, unless it is as it was.
func loadPicture(files []string, was loadedPicture) (l loadedPicture) {
	defer func() {
		if e := recover(); e != nil {
			// A broken file must not take the text down with it.
			l = loadedPicture{err: fmt.Errorf("livemd: decoding an image: %v", e)}
		}
	}()
	var info fs.FileInfo
	for _, file := range files {
		var err error
		if info, err = os.Stat(file); err == nil {
			l.file, l.err = file, nil
			break
		}
		if l.err == nil || !errors.Is(err, fs.ErrNotExist) {
			l.err = err
		}
	}
	if l.err != nil {
		return l
	}
	l.size, l.mod = info.Size(), info.ModTime()
	if was.bitmap != nil && was.file == l.file && was.size == l.size && was.mod.Equal(l.mod) {
		return was
	}
	if !info.Mode().IsRegular() || l.size > pictureMaxFile {
		l.err = errors.ErrUnsupported
		return l
	}
	f, err := os.Open(l.file)
	if err != nil {
		l.err = err
		return l
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, pictureMaxFile))
	if err != nil {
		l.err = err
		return l
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && (c.Width <= 0 || c.Height <= 0 || c.Width > pictureMaxPixels/c.Height) {
		err = errors.ErrUnsupported
	}
	if err != nil {
		l.err = err
		return l
	}
	w, h := float32(c.Width), float32(c.Height)
	scale := min(1, pictureMaxW/w, pictureMaxH/h)
	if l.bitmap, l.err = ui.DecodeBitmapScaled(data, max(int(max(w, h)*scale+0.5), 1)); l.err != nil {
		return l
	}
	if bw, bh := l.bitmap.Size(); bw > bh && w < h || bw < bh && w > h {
		w, h = h, w // a photo turned upright
	}
	l.w, l.h = w, h
	return l
}

// picture returns the image of address dest.
func (ed *editor) picture(dest string) *picture {
	ps := &ed.pics
	p := ps.all[dest]
	if p == nil {
		p = &picture{dest: dest}
		if ps.all == nil {
			ps.all = map[string]*picture{}
		}
		ps.all[dest] = p
		ed.locate(p)
	}
	return p
}

// locate finds which files p may be, and forgets what it was if they are
// others.
func (ed *editor) locate(p *picture) {
	files, err := pictureFiles(ed.pics.dir, p.dest)
	if p.gen > 0 && err == nil && slices.Equal(files, p.files) {
		return
	}
	p.files, p.shown = files, loadedPicture{err: err}
	p.ready, p.loading = err != nil, false
	p.gen++
	p.turn++
}

// setPictureDir sets the directory the addresses of images start from.
func (ed *editor) setPictureDir(dir string) {
	if dir == ed.pics.dir {
		return
	}
	ed.pics.dir = dir
	for _, p := range ed.pics.all {
		ed.locate(p)
	}
	ed.refresh()
}

// want has p loaded, unless it is.
func (ed *editor) want(p *picture) {
	if !p.loading && (!p.ready || p.shown.err == nil && p.shown.bitmap == nil) {
		ed.load(p)
	}
}

// checkPictures has the pictures in view loaded again where their files
// changed or came, as when the user is back from another app.
func (ed *editor) checkPictures() {
	for _, lv := range ed.rows {
		if p := lv.key.pic; p != nil && !p.loading && len(p.files) > 0 {
			ed.load(p)
		}
	}
}

func (ed *editor) load(p *picture) {
	p.loading = true
	ed.pics.wait = append(ed.pics.wait, p)
	// Once the lines laid out with it are in their rows.
	ed.c.After(0, ed.loadNext)
}

// pictureInView reports whether a row shows p.
func (ed *editor) pictureInView(p *picture) bool {
	for _, lv := range ed.rows {
		if lv.key.pic == p {
			return true
		}
	}
	return false
}

// loadNext starts loading the pictures asked for last, which are in view.
func (ed *editor) loadNext() {
	ps := &ed.pics
	for ps.busy < pictureLoads && len(ps.wait) > 0 && !ps.gone {
		p := ps.wait[len(ps.wait)-1]
		ps.wait = ps.wait[:len(ps.wait)-1]
		if !p.loading {
			continue // another file since
		}
		if !ed.pictureInView(p) {
			p.loading = false // until it is again
			continue
		}
		ps.busy++
		files, was, turn := p.files, p.shown, p.turn
		go func() {
			l := loadPicture(files, was)
			ed.c.Post(func() {
				ps.busy--
				if ps.gone {
					return
				}
				if p.turn == turn {
					ed.loaded(p, l)
				}
				ed.loadNext()
			})
		}()
	}
}

func (ed *editor) loaded(p *picture, l loadedPicture) {
	was := p.shown
	first := !p.ready
	p.ready, p.loading, p.shown = true, false, l
	if !first && was.bitmap == l.bitmap && (was.err == nil) == (l.err == nil) && (l.err == nil || was.err.Error() == l.err.Error()) {
		return
	}
	p.gen++
	ed.trimPictures()
	if i := ed.caretPara(); was.h != l.h && ed.whole && ed.focused && !ed.dragging && ed.view(i, ed.width).key.pic == p {
		// The caret went there before the picture was: it shows now, unless
		// the user has scrolled since.
		if at, ok := ed.rowTop(i); ok && (ed.gliding || abs32(at-ed.wholeY) < ed.look.rowHeight()/2) {
			ed.reveal, ed.revealSoft = true, true
		}
	}
	ed.refresh()
}

// trimPictures drops the pictures out of view once they take much memory:
// their sizes stay, for their lines to be as high.
func (ed *editor) trimPictures() {
	n := 0
	var out []*picture
	for _, p := range ed.pics.all {
		if !p.loading && !ed.pictureInView(p) {
			out = append(out, p)
			if b := p.shown.bitmap; b != nil {
				w, h := b.Size()
				n += 4 * w * h
			}
		}
	}
	for _, p := range out {
		if n > pictureKeep {
			p.shown.bitmap = nil
		}
		if len(out) > 1000 {
			delete(ed.pics.all, p.dest) // as addresses being typed
		}
	}
}

// pictureSize returns how large p shows in a column w wide, or its card
// while there is none.
func (ed *editor) pictureSize(p *picture, w float32) (float32, float32) {
	s := &p.shown
	if s.err != nil || s.w <= 0 || s.h <= 0 {
		return w, 4 * ed.look.size
	}
	scale := min(1, w/s.w, pictureHeight/s.h)
	return max(s.w*scale, 1), max(s.h*scale, 1)
}

// pictureGap is the room above and below a picture.
func (ed *editor) pictureGap() float32 { return ed.look.size * 0.875 }

// column returns how wide the lines of text are in rows of width.
func (ed *editor) column(width float32) float32 {
	w := width - 2*ed.margin(width)
	if ed.lineChars > 0 {
		w = min(w, float32(ed.lineChars)*ed.charWidth())
	}
	return max(w, 1)
}

// opened returns how much of the source of a line shows, from 0 to 1.
func (lv *lineView) opened() float32 {
	switch {
	case !lv.key.folds:
		return 1
	case lv.key.source:
		return max(0, min(1+lv.open.x, 1))
	}
	return max(0, min(lv.open.x, 1))
}

// setHeight takes the line's height from that of its text.
func (lv *lineView) setHeight(text float32) {
	lv.textH = text
	open := lv.opened()
	lv.h = lv.above + text*open + lv.gridH*(1-open) + lv.below
}

// turnSource has the source of a line go from how much of it showed to
// what is to.
func (ed *editor) turnSource(old, lv *lineView) {
	lv.open = spring{}
	if old.t == nil || !old.key.folds || !lv.key.folds || old.info.code != lv.info.code || old.info.table != lv.info.table || ed.still {
		return
	}
	lv.open = old.open
	if old.key.source != lv.key.source {
		if lv.key.source {
			lv.open.x--
		} else {
			lv.open.x++
		}
		if ps := &ed.pics; !ps.loop.Running() {
			ps.fresh = true
			// Not as rows are laid out.
			ed.c.After(0, ps.loop.Start)
		}
	}
}

// openStep is a frame of the lines whose source comes or goes, and reports
// whether another follows.
func (ed *editor) openStep(f ui.Frame) bool {
	d := f.Delta
	if ed.pics.fresh {
		ed.pics.fresh, d = false, motionStep
	}
	more := false
	for _, lv := range ed.rows {
		if lv.open == (spring{}) || !lv.el.Valid() {
			continue
		}
		lv.open = lv.open.after(d, ed.motion().Settle)
		if abs32(lv.open.x) < 0.005 && abs32(lv.open.v) < 0.3 || ed.still {
			lv.open = spring{}
		} else {
			more = true
		}
		lv.setHeight(lv.textH)
		lv.el.Relayout()
	}
	return more
}

// drawPicture paints the picture of a line in r, its row's box.
func (ed *editor) drawPicture(p *ui.Painter, lv *lineView, selected bool, r ui.Rect, a float32) {
	pic, lk := lv.key.pic, &ed.look
	col := ed.column(r.W)
	w, h := ed.pictureSize(pic, col)
	box := ui.Rect{X: r.X + lv.left + (col-w)/2, Y: r.Y + lv.above + lv.textH*lv.opened() + ed.pictureGap(), W: w, H: h}
	switch {
	case pic.shown.err != nil:
		p.Fill(box, lk.Text.Alpha(0.03*a), pictureRadius)
		p.Border(box, style.Palette.Border.Alpha(a), 1, pictureRadius)
		msg := pic.shown.err.Error()
		if f := ed.opts.ImageErrorFunc; f != nil {
			msg = f(pic.shown.err)
		}
		line := func(s string, size float32) *text.Layout {
			return ed.ts.Layout(text.Params{Text: s, Style: text.Style{Family: lk.family, Size: lk.size * size}, Width: max(w-2*lk.size, 1), MaxLines: 1})
		}
		dest := pic.dest
		if n := runeOffset(dest, 300); n < len(dest) {
			dest = dest[:n]
		}
		top, under := line(msg, 0.8125), line(dest, 0.75)
		gap := lk.size / 4
		y := box.Y + (h-top.Height-gap-under.Height)/2
		p.Text(top, box.X+(w-top.Width)/2, y, lk.Text.Alpha(a))
		p.Text(under, box.X+(w-under.Width)/2, y+top.Height+gap, lk.Muted.Alpha(a))
	case pic.shown.bitmap == nil:
		p.Fill(box, lk.Text.Alpha(0.03*a), pictureRadius)
	case a < 1:
		p.Clip(box, pictureRadius, func() {
			p.ImageRegion(pic.shown.bitmap, ui.Rect{}, box, ui.ImageOptions{Tint: style.RGBA(255, 255, 255, a)})
		})
	default:
		p.Clip(box, pictureRadius, func() { p.Image(pic.shown.bitmap, box, ui.FillBox) })
	}
	if selected {
		sel := lk.Selection
		if !ed.focused {
			sel = style.Palette.Text.Alpha(0.12)
		}
		// Paler too, to be seen on a dark picture.
		p.Fill(box, style.Palette.Background.Alpha(0.35), pictureRadius)
		p.Fill(box, sel, pictureRadius)
	}
}
