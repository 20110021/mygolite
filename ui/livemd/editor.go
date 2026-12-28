package livemd

import (
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Options configure an Editor.
type Options struct {
	// Label names the editor to assistive technology; "Markdown" when
	// empty.
	Label string
	// Placeholder shows while the text is empty.
	Placeholder string
	// Font is the family of the text, FontSize its size and LineHeight
	// the height of its lines in ems: what they leave zero takes the
	// window theme's font and size.
	Font       string
	FontSize   float32
	LineHeight float32
	// MaxWidth is the most the lines take, centered in the editor; 0 is
	// all of it. PaddingX is the least room left and right of them, and
	// PaddingY that above and below the text.
	MaxWidth           float32
	PaddingX, PaddingY float32
	// RoomAbove and RoomBelow are how many lines the caret keeps from the
	// top and the bottom of what shows as the user types or moves it with
	// the keys, up to a quarter of the editor's height. The text scrolls
	// up from the bottom by as much at its end.
	RoomAbove, RoomBelow float32
	// FontSizeFunc, if set, returns FontSize instead, and LineCharsFunc
	// how many Chinese characters a line takes at the most instead of
	// MaxWidth, 0 for all there is room for. They are asked again whenever
	// what they read changes: the lines are laid out anew at once, as when
	// the window is resized.
	FontSizeFunc  func() float32
	LineCharsFunc func() int
	// ReadOnly shows the text without letting the user change it: it can be
	// selected and copied, and the keys scroll. ReadOnlyFunc, if set, says so
	// instead, and is asked again whenever what it reads changes.
	ReadOnly     bool
	ReadOnlyFunc func() bool
	// Theme sets how the text looks.
	Theme Theme
	// Motion returns how softly things move, asked as they do; nil is the
	// default.
	Motion func() Motion
	// Search, if set, is a search of the document, whose matches the editor
	// marks while it shows.
	Search *Search
	// SourceFunc, if set, has the editor show the source as it is written
	// while it returns true, of a document that is Markdown all the same.
	SourceFunc func() bool
	// Viewport, if set, is where the document opens, and tells what the
	// editor shows of it.
	Viewport *Viewport
	// CoverFunc, if set, returns how wide and high what floats over the
	// editor's top right corner is, as a panel that searches, or 0. The
	// text goes down as far as shows the match under it, and back once
	// nothing covers it.
	CoverFunc func() (w, h float32)
	// ImageDirFunc, if set, shows the images that have a line of their own
	// as pictures, and returns the directory their addresses start from,
	// or "" for none, where only full paths are found. It is asked again
	// whenever what it reads changes. Images are of the formats the app
	// has package image decode, and never come from the network.
	// ImageErrorFunc returns what shows in place of one that does not
	// load: fs.ErrNotExist for one that is not there, ErrRemoteImage, or
	// why it could not be read; nil shows the error's own words.
	ImageDirFunc   func() string
	ImageErrorFunc func(error) string
	// OnImages, if set, takes the images the user pastes, or drops between
	// two lines, unless the document is plain text.
	OnImages func(Images)
	// OnLink, if set, opens the links of the text, on a click with Cmd held,
	// or Ctrl where that is the key: it gets their addresses as written.
	OnLink func(address string)
	// LinkMenu, if set, puts what there is to do with a link, by its address,
	// at the top of the menu that a right-click on it opens.
	LinkMenu func(m *ui.Menu, address string)
	// OnChange runs after each edit the user makes in the editor, not
	// those the app makes through the document.
	OnChange func()
	// OnType runs as the user types: for each character, each new line, and
	// each step of what an input method composes. Pasting, deleting and
	// moving the caret are not typing.
	OnType func()
	// OnKey is asked about a key pressed in the editor before the editor
	// acts on it: true takes the key.
	OnKey func(key ui.Key, mods ui.Modifiers) bool
}

// editor is the state of an Editor: the text it shows, which follows its
// document, the layouts of the lines it showed and moved through, an input
// method's composition, and what the pointer does.
type editor struct {
	doc  *Document
	opts Options
	c    *ui.Context
	ts   *text.System
	list *ui.ListElement[uint64, uint64]
	el   ui.Element

	look    look
	lookGen uint32
	theme   *ui.Theme

	// text is the text shown, of the document's version. ids name its
	// lines, in order, and are the rows of the list; where finds a line
	// by its id.
	text       source
	version    uint64
	selVersion uint64
	ids        []uint64
	lastID     uint64
	items      *ui.Signal[[]uint64]
	where      map[uint64]int
	// views are those of the lines laid out, and rows those of the lines
	// whose rows are made, by id.
	views map[uint64]*lineView
	rows  map[uint64]*lineView
	width float32 // the rows'
	// lineChars is what LineCharsFunc returned, and char how wide a
	// character is, as of the look charGen.
	lineChars int
	char      float32
	charGen   uint32

	// The selection, as the document has it, and the caret's edge where
	// two places are one offset; the x Up and Down keep.
	anchor, caret int
	affinity      text.Affinity
	desiredX      float32
	hasDesired    bool
	focused       bool
	typed         typed
	reveal        bool // scroll the caret into view
	// revealSoft glides there: the user moved the caret.
	revealSoft bool
	// roomy says that the caret is to have room around it (room.go): the
	// user typed, or moved it with the keys.
	roomy bool
	tail  ui.Element // the row below the last line's
	// freshFrom is the last id before those of the lines that the last edit
	// made, or that came since lines began to turn to code or to text.
	// The lines glide until wayUntil at most, and wayIs says whether code does
	// at wayAt, if wayKnown (codeway.go).
	freshFrom       uint64
	wayUntil, wayAt time.Time
	wayKnown, wayIs bool
	slide           slide
	restyles        []restyled // of the turn being made (restyle.go)
	moves           []moved    // of the turn being made (wrap.go)
	glideLoop       *ui.FrameLoop
	cover           cover
	pics            pictures
	// left are the carets that fade where they were, the last last, and
	// arrived is when the caret came to its line, or zero (flow.go).
	left    []leftCaret
	arrived time.Time
	// grids are the tables', by the lines they start on.
	grids map[uint64]*tableGrid
	// gap is the line that files dragged over the editor would go before,
	// or -1, and dropped the last one.
	gap, dropped int
	// deleted says the last edit took text and put none in its place.
	deleted bool
	// joined says it joined lines, and broke is the line that the text
	// after a line break it put in went to, or 0.
	joined  bool
	broke   uint64
	gliding bool
	// pointing says a right-click is moving the caret, and whole that keys
	// moved it: the picture of an image it goes to shows too. wholeY is
	// where its row was once that was so.
	pointing, whole bool
	wholeY          float32
	glideNew        bool    // no frame of it yet
	glideV          float32 // how fast it goes
	still           bool    // the desktop asks for less motion
	glideFrom       time.Time
	// revealHeld keeps the caret where the list holds it rather than
	// revealing it, after an edit that set the selection.
	revealHeld bool
	// revealAt is the byte of the source whose constructs show their
	// marks: the caret's, or -1 without the focus. It stays while a drag
	// selects, so that the text does not move under the pointer.
	revealAt int
	// revealWrote says that the user has just typed what is before it, as
	// wrote does of the caret, while that and the text stay as they are.
	revealWrote bool
	wrote       typed
	writes      bool // typing changes the text
	// quiet says that the user has done nothing in the text yet: a document
	// opens to be read, without the marks where its caret happens to be.
	quiet bool
	// source says that the source shows (Options.SourceFunc), and readOnly
	// that the user cannot change it, which pager scrolls for the keys.
	source, readOnly bool
	pager            pager

	// An input method's composition at the caret, its caret composeCaret
	// runes in, and composeSelected what it selects in it, in UTF-16
	// units; composeShown is it as the line shows it, its newlines spaces.
	// imeEdit says an input method's edit is under way, from its first
	// marked text to its commit, which imeStep says made a step of undo
	// that the rest of it joins: a selection it replaced (ime.go).
	compose         string
	composeShown    string
	composeCaret    int
	composeSelected ui.TextInputRange
	imeEdit         bool
	imeStep         bool
	// imeCut is the document's version once the composition took the
	// selection's place, for it to come back if nothing is composed after
	// all (takeBack), or 0.
	imeCut uint64

	// over is the cursor for what the pointer is over.
	// pressed is the address of the link pressed to open it, and onMenu that
	// of the one a menu opens on, or "" (link.go).
	over            style.CursorShape
	pressed, onMenu string

	// A drag selecting by runes, words or lines, from where it started.
	dragging  bool
	dragUnit  int
	dragStart [2]int

	// The caret's blink: blinkOn says it shows, blinkCancel stops the
	// timer of the next turn, blinkSince is when it started blinking;
	// active says the window is drawn active.
	blinkOn     bool
	blinkCancel func()
	blinkSince  time.Time
	active      ui.Reader[bool]

	// While a drag holds the pointer past the editor's top or bottom, the
	// text scrolls: dragAt is where the pointer is, and scrollCancel
	// stops the timer of the next step.
	dragAt       ui.Point
	dragLast     time.Time
	scrollCancel func()

	// catchUpCancel stops the timer that lays out the rest of long lines,
	// and inPass says rows are being laid out or painted.
	catchUpCancel func()
	inPass        bool

	// stats counts the lines laid out and painted, for tests.
	stats struct{ laid, painted int }
}

var (
	editorStyle = style.Of(style.Overflow(style.Scroll), style.Grow(1), style.Padding(0), style.MinHeight(40))
	rowStyle    = style.Of(style.Direction(style.Vertical), style.Align(style.Stretch), style.Padding(0))
)

// matchRoom is the most room above and below a match the search goes to.
const matchRoom = 120

// madeEditor is told of each editor made, in tests.
var madeEditor func(ed *editor)

// Editor returns an editor of doc. It has no background or border of its
// own, grows to the room its parent leaves, and scrolls.
func Editor(doc *Document, options ...Options) ui.Element {
	if doc == nil {
		panic("livemd: Editor requires a non-nil Document")
	}
	c := ui.Current()
	ed := &editor{doc: doc, c: c, ts: c.TextSystem(), views: map[uint64]*lineView{}, rows: map[uint64]*lineView{}, revealAt: -1, quiet: true, gap: -1, dropped: -1}
	if len(options) > 0 {
		ed.opts = options[0]
	}
	if f := ed.opts.FontSizeFunc; f != nil {
		ed.opts.FontSize = ui.Untrack(f)
	}
	if f := ed.opts.LineCharsFunc; f != nil {
		ed.lineChars, ed.opts.MaxWidth = ui.Untrack(f), 0
	}
	if f := ed.opts.SourceFunc; f != nil {
		ed.source = ui.Untrack(f)
	}
	if ed.opts.ReadOnlyFunc == nil {
		ro := ed.opts.ReadOnly
		ed.opts.ReadOnlyFunc = func() bool { return ro }
	}
	ed.readOnly = ui.Untrack(ed.opts.ReadOnlyFunc)
	ui.Untrack(ed.setLook) // and again as lines are measured
	if f := ed.opts.ImageDirFunc; f != nil {
		ed.pics.dir = ui.Untrack(f)
	}
	doc.lock()
	doc.unlock()
	ed.text, ed.version, ed.selVersion = doc.text, doc.version, doc.selVersion
	ed.anchor, ed.caret = doc.anchor, doc.caret
	ed.ids = ed.newIDs(ed.text.ParagraphCount())
	ed.freshFrom = ed.lastID
	ed.items = ui.NewSignalFunc(ed.rowIDs(ed.ids), func(a, b []uint64) bool { return false }).OwnedWrite() // synced as the document changes
	ed.list = ui.List(ed.items, func(id uint64) uint64 { return id }, ed.mount).
		EstimatedRowHeight(ed.look.rowHeight()).RowStyle(rowStyle).
		HoldRow(ed.heldLine).
		OnWidth(func(w float32) {
			if w > 0 {
				ed.width = w
				ed.openAt()
			}
		})
	el := ed.list.Element
	ed.el = el
	if v := ed.opts.Viewport; v != nil {
		v.ed = ed
	}
	ed.setOver(style.CursorText)
	label := ed.opts.Label
	if label == "" {
		label = "Markdown"
	}
	el.Role(ui.RoleTextField).Label(label).Access(ed.access)
	// A read-only editor is a client too, which input methods leave
	// (ReadOnly), for the Edit menu's Copy and Select All.
	el.TextInputClient(ed)
	ed.active = c.WindowActive()
	el.Focusable().OnKey(ed.key).OnPointer(ed.pointer).OnPointerMove(ed.hover).OnFocus(func(on bool) {
		ed.focused = on
		if !on {
			ed.stopDrag()
			ed.endCompose()
		}
		ed.restartBlink()
		ed.refresh()
	})
	if ed.opts.OnImages != nil {
		ed.takeImages(el)
	}
	el.ContextMenu(ed.menu)
	el.OnMenuPress(ed.menuPress)
	if madeEditor != nil {
		madeEditor(ed)
	}
	ed.glideLoop, ed.cover.loop, ed.pics.loop = ui.OnFrame(ed.glideStep), ui.OnFrame(ed.coverStep), ui.OnFrame(ed.openStep)
	ed.pager.loop = ui.OnFrame(ed.pageStep)
	// The editor follows its document.
	ui.Effect(func() {
		doc.track()
		if s := ed.opts.Search; s != nil {
			s.gen.Get()
		}
		ui.Untrack(func() struct{} { ed.sync(); return struct{}{} })
	})
	if f := ed.opts.FontSizeFunc; f != nil {
		ui.Watch(f, func(size, _ float32) { ed.setSize(size, ed.lineChars) })
	}
	if f := ed.opts.LineCharsFunc; f != nil {
		ui.Watch(f, func(n, _ int) { ed.setSize(ed.opts.FontSize, n) })
	}
	ui.Watch(ed.opts.ReadOnlyFunc, func(on, _ bool) { ed.setReadOnly(on) })
	if f := ed.opts.SourceFunc; f != nil {
		ui.Watch(f, func(on, _ bool) { ed.setSource(on) })
	}
	if f := ed.opts.CoverFunc; f != nil {
		ui.Watch(func() [2]float32 { w, h := f(); return [2]float32{w, h} }, func(c, _ [2]float32) { ed.setCover(c[0], c[1]) })
	}
	if f := ed.opts.ImageDirFunc; f != nil {
		ui.Watch(f, func(dir, _ string) { ed.setPictureDir(dir) })
	}
	// The caret shows while the window is drawn active.
	ui.Watch(ed.active.Get, func(active, _ bool) {
		if active {
			ed.checkPictures()
		}
		ed.restartBlink()
		ed.refresh()
	})
	ui.OnCleanup(func() {
		ed.stopBlink()
		ed.stopDrag()
		ed.stopCatchUp()
		ed.pics.gone = true
	})
	return el
}

// heldLine returns the caret's line and the top of its visual line in its
// row, which the list keeps still as lines above it change height while
// the editor has the focus. A document just opened keeps what is at the top of
// the view instead, as its pictures load.
func (ed *editor) heldLine() (int, float32, bool) {
	if !ed.focused || ed.quiet || ed.text.Len() < ed.caret {
		return 0, 0, false
	}
	i := ed.caretPara()
	lv := ed.rows[ed.ids[i]]
	if lv == nil || lv.t == nil {
		return i, 0, true
	}
	defer ed.pass()()
	_, y, _ := ed.caretIn(i, lv)
	return i, lv.above + y, true
}

// pass marks that rows are being laid out or painted, until what it
// returns is called.
func (ed *editor) pass() func() {
	was := ed.inPass
	ed.inPass = true
	return func() { ed.inPass = was }
}

// setLook sets how the text looks, from the editor's options and the
// window's theme, and reports whether it changed.
func (ed *editor) setLook() bool {
	t := ed.c.Theme()
	if t == ed.theme && ed.lookGen != 0 {
		return false
	}
	ed.theme = t
	lk := ed.lookOf(t)
	if ed.lookGen != 0 && lk == ed.look {
		return false
	}
	ed.look = lk
	ed.lookGen++
	return true
}

// lookOf returns how the text looks in the window's theme t.
func (ed *editor) lookOf(t *ui.Theme) look {
	lk := look{Theme: ed.opts.Theme.resolve(), family: ed.opts.Font, size: ed.opts.FontSize, lineH: ed.opts.LineHeight}
	if lk.family == "" {
		lk.family = t.Font
	}
	if lk.size <= 0 {
		lk.size = t.FontSize
	}
	if lk.size <= 0 {
		lk.size = 14
	}
	return lk
}

// setSize sets how large the text is and how many characters its lines take,
// and lays them out anew.
func (ed *editor) setSize(font float32, chars int) {
	if font == ed.opts.FontSize && chars == ed.lineChars {
		return
	}
	ed.opts.FontSize, ed.lineChars = font, chars
	ed.look = ed.lookOf(ed.theme)
	ed.lookGen++
	ed.list.EstimatedRowHeight(ed.look.rowHeight())
	if ed.tail.Valid() {
		ed.tail.Relayout()
	}
	ed.slide.id, ed.hasDesired = 0, false // the caret is elsewhere at once
	ed.refresh()
}

// charWidth returns how wide a Chinese character of the text is: a little
// less than the font's size with fonts that close up as they grow.
func (ed *editor) charWidth() float32 {
	if ed.charGen != ed.lookGen {
		const n = 16
		l := ed.ts.Layout(text.Params{Text: strings.Repeat("字", n), Style: ed.look.lineStyle(0), Width: 1e6})
		x, _, _ := l.CaretAt(text.CaretPosition{Index: n})
		if ed.char, ed.charGen = x/n, ed.lookGen; x <= 0 {
			ed.char = ed.look.size
		}
	}
	return ed.char
}

// newIDs returns n ids no line has had.
func (ed *editor) newIDs(n int) []uint64 {
	ids := make([]uint64, n)
	for i := range ids {
		ed.lastID++
		ids[i] = ed.lastID
	}
	return ids
}

// index returns the index of the line of id in the text shown.
func (ed *editor) index(id uint64) (int, bool) {
	if ed.where == nil {
		ed.where = make(map[uint64]int, len(ed.ids))
		for i, x := range ed.ids {
			ed.where[x] = i
		}
	}
	i, ok := ed.where[id]
	return i, ok
}

// mount makes the row of a line, as it comes into view.
func (ed *editor) mount(id uint64, r ui.ListRow) {
	el := r.Element()
	if id == tailID {
		ed.mountTail(el)
		return
	}
	lv := ed.views[id]
	if lv == nil {
		lv = &lineView{id: id, shown: paintKey{caret: -1}}
		ed.views[id] = lv
	}
	lv.el = el
	ed.rows[id] = lv
	ui.OnCleanup(func() {
		if ed.rows[id] == lv {
			delete(ed.rows, id)
			delete(ed.views, id)
		}
		lv.el = ui.Element{}
	})
	el.Measure(func(maxW, maxH float32) (float32, float32) { return ed.measure(id, maxW) })
	el.Draw(func(p *ui.Painter, r ui.Rect) { ed.draw(id, p, r) })
}

// measure lays line id out at width, and returns its size.
func (ed *editor) measure(id uint64, width float32) (float32, float32) {
	defer ed.pass()()
	ed.setLook()
	if width < 1e29 {
		ed.width = width
	}
	i, ok := ed.index(id)
	if !ok {
		return width, 0
	}
	return width, ed.view(i, width).h
}

// sync gets the editor in step with its document: the rows of the lines
// that came or went, the layouts of those that read otherwise, and what
// the selection paints.
func (ed *editor) sync() {
	d := ed.doc
	edited := d.version != ed.version
	if edited {
		old, most := ed.text, ed.mostWay()
		c, ok := d.since(ed.version)
		if ok && rolledChange(old, d.text, c) {
			most = max(most, rolledLines*ed.look.rowHeight()+1)
		}
		defer ed.makeWay(most)()
		if d.reloaded > ed.version && ed.width > 0 {
			// The file is another now: the view stays with its text.
			if top, above, shown := ed.top(); shown {
				was := c
				if !ok {
					was = change{oldEnd: old.Len(), newEnd: d.text.Len()}
				}
				defer func() { ed.showFrom(follow(old, ed.text, was, top), above) }()
			}
		}
		ed.text, ed.version = d.text, d.version
		ed.joined, ed.broke = false, 0
		if !ok {
			ed.setIDs(ed.newIDs(ed.text.ParagraphCount()))
			ed.freshFrom = ed.lastID
		} else {
			ed.moveIDs(old, c)
		}
		ed.deleted = ok && c.newEnd == c.start && c.oldEnd > c.start
		if ed.compose != "" && ed.caret > ed.text.Len() {
			ed.dropCompose()
		}
	}
	if edited || d.anchor != ed.anchor || d.caret != ed.caret {
		// Typing and moves show the caret a whole blink.
		ed.restartBlink()
		ed.slide.typed = edited
	}
	ed.anchor, ed.caret = d.anchor, d.caret
	if d.selVersion != ed.selVersion {
		// The app set the selection, or, with the text, opened another.
		ed.selVersion = d.selVersion
		ed.quiet = ed.quiet && edited && len(d.undo)+len(d.redo) == 0
		ed.affinity = text.Downstream
		ed.hasDesired = false
		ed.dropCompose()
		ed.reveal = true
		// With an edit, as undo's, the list holds the caret's line as the
		// text changes around it.
		ed.revealHeld, ed.roomy = edited, edited
	}
	ed.refresh()
}

func (ed *editor) setIDs(ids []uint64) {
	ed.ids, ed.where = ids, nil
	ed.items.Set(ed.rowIDs(ids))
}

// moveIDs keeps the ids of the lines c, made to the text old, left.
func (ed *editor) moveIDs(old source, c change) {
	if !ed.tinting(ed.c.Now()) {
		ed.freshFrom = ed.lastID
	}
	a := old.paraAt(c.start)
	oldLines, newLines := old.paraAt(c.oldEnd)-a+1, ed.text.paraAt(c.newEnd)-a+1
	ed.joined = newLines == 1 && oldLines > 1 && c.newEnd == c.start
	if oldLines == newLines {
		return
	}
	// The first line keeps its id, but where whole lines came or went
	// before the last one, that keeps its.
	at := a + 1
	if c.start == old.paraStart(a) && c.oldEnd == old.paraStart(a+oldLines-1) && c.newEnd == ed.text.paraStart(a+newLines-1) {
		at = a
	}
	gone, come := oldLines-1, newLines-1
	ids := make([]uint64, 0, len(ed.ids)+come-gone+1) // and rowIDs'
	ids = append(ids, ed.ids[:at]...)
	ids = append(ids, ed.newIDs(come)...)
	if at == a+1 && gone == 0 && come == 1 {
		ed.broke = ed.lastID
	}
	ed.setIDs(append(ids, ed.ids[at+gone:]...))
}

// setRevealAt has the marks at the caret show.
func (ed *editor) setRevealAt() {
	at, hidden := ed.matchHidden()
	ed.revealWrote = false
	switch {
	case hidden:
		ed.revealAt = at
	case !ed.focused || ed.readOnly || ed.quiet:
		ed.revealAt = -1
	case !ed.dragging:
		ed.revealAt = ed.text.byteOf(ed.caret)
		ed.revealWrote = ed.wrote.version == ed.doc.version && ed.wrote.caret == ed.caret
	}
}

// refresh lays out anew the rows that read otherwise, paints those whose
// selection, caret or focus changed, and scrolls the caret into view when
// asked.
func (ed *editor) refresh() {
	ed.setRevealAt()
	if !ed.focused || ed.anchor != ed.caret {
		ed.slide.id = 0 // the caret does not show
	}
	for id, lv := range ed.rows {
		if lv.t == nil || !lv.el.Valid() {
			continue
		}
		i, ok := ed.index(id)
		if !ok {
			continue
		}
		if ed.keyOf(lv, i, lv.key.width) != lv.key {
			lv.el.Relayout()
			continue
		}
		// Once for each look: a row out of view is not painted till it is in
		// it, and would have every frame ask for the next.
		if k := ed.paintKeyOf(i, lv); k != lv.shown && (!lv.asked || k != lv.asks) {
			lv.asked, lv.asks = true, k
			lv.el.Repaint()
		}
	}
	if ed.reveal && ed.width > 0 {
		soft := ed.revealSoft && !ed.dragging
		ed.reveal, ed.revealSoft = false, false
		i := ed.caretPara()
		// Whether the list holds the caret's line, where the last frame
		// showed it.
		held := ed.revealHeld && ed.caretHeld(i)
		ed.revealHeld = false
		if lv := ed.view(i, ed.width); !held {
			y, h := ed.caretPart(i, lv, soft && ed.whole)
			var seen, room float32 // from where, and how high, in all of the view
			if s := ed.searching(); s != nil && s.at() >= 0 {
				// A match shows with some of the text around it.
				around := max(0, min(matchRoom, (ed.el.LayoutBounds().H-h)/3))
				y, h = y-around, h+2*around
				seen, room = y, h
				ed.uncover(i, lv)
			} else {
				seen, room = ed.withRoom(y, h, 0)
				y, h = ed.withRoom(y, h, ed.opts.PaddingY) // of which the list keeps clear
			}
			switch need, ok := ed.outOfView(i, seen, room); {
			case ok && need == 0 && !ed.roomy:
				// A click leaves the text where it is, near an edge too.
			case !soft || !ed.glide(i, seen, room):
				ed.list.Reveal(i, y, h)
			}
		}
	}
	// Views kept for the keys, of lines out of view, go now and then.
	if len(ed.views) > 2*len(ed.rows)+64 {
		for id, lv := range ed.views {
			if ed.rows[id] != lv {
				delete(ed.views, id)
			}
		}
	}
}

// caretHeld reports whether the caret's line, in line i, showed in view in
// the last frame, for the list to hold it.
func (ed *editor) caretHeld(i int) bool {
	lv := ed.rows[ed.ids[i]]
	if !ed.focused || lv == nil || !lv.el.Valid() || lv.t == nil {
		return false
	}
	b, eb := lv.el.LayoutBounds(), ed.el.LayoutBounds()
	_, y, h := ed.caretIn(i, lv)
	top := b.Y + lv.above + y
	return top >= eb.Y && top+h <= eb.Y+eb.H
}

// selection returns the selection, from its start to its end.
func (ed *editor) selection() (int, int) {
	return min(ed.anchor, ed.caret), max(ed.anchor, ed.caret)
}

// caretPara returns the line of the caret.
func (ed *editor) caretPara() int { return ed.text.paraAt(ed.caret) }

// caretIn returns where the caret is in line i's text: in what is
// composed, at the composition's caret.
func (ed *editor) caretIn(i int, lv *lineView) (x, y, h float32) {
	d := lv.display(ed.caret - ed.text.paraStart(i))
	if lv.key.compose != "" {
		d += min(ed.composeCaret, len([]rune(lv.key.compose)))
	}
	return ed.caretAt(lv, d, ed.affinity)
}

// caretAt returns the caret at display rune d of a line.
func (ed *editor) caretAt(lv *lineView, d int, aff text.Affinity) (x, y, h float32) {
	x, y, h = lv.t.caretAt(text.CaretPosition{Index: d, Affinity: aff})
	if h <= 0 {
		_, _, h = ed.ts.Metrics(ed.look.styleOf(lv.info))
	}
	return x, y, h
}

// hit returns the place in the text at p, in the window.
func (ed *editor) hit(p ui.Point) (int, text.Affinity) {
	i, d, aff, ok := ed.hitShown(p)
	if !ok {
		return 0, text.Downstream
	}
	lv, ps := ed.views[ed.ids[i]], ed.text.paraStart(i)
	at := lv.undisplay(d)
	if l, ok := ed.linkAt(p); ok && (lv.key.grid == nil || lv.key.source) {
		at = max(l.start, min(at, l.end)) // on its text, rather than beside it
	}
	return ps + at, aff
}

// hitShown returns the line at p, in the window, and the place in the
// runes it shows there.
func (ed *editor) hitShown(p ui.Point) (int, int, text.Affinity, bool) {
	// The row at p, or the nearest above or below it.
	var best *lineView
	var box ui.Rect
	far := float32(0)
	for _, lv := range ed.rows {
		if !lv.el.Valid() {
			continue
		}
		b := lv.el.LayoutBounds()
		d := max(b.Y-p.Y, p.Y-(b.Y+b.H), 0)
		if best == nil || d < far || d == far && b.Y > box.Y {
			best, box, far = lv, b, d
		}
	}
	if best == nil {
		return 0, 0, text.Downstream, false
	}
	i, ok := ed.index(best.id)
	if !ok {
		return 0, 0, text.Downstream, false
	}
	if best.t == nil {
		ed.view(i, box.W)
	}
	if best.folded() {
		// The room its fence leaves is of the line of code beside it.
		j := i + 1
		if best.info.code == codeClosing {
			j = i - 1
		}
		if lv := ed.rows[ed.ids[j]]; lv != nil && lv.t != nil && lv.info.code == codeBody && lv.el.Valid() {
			i, best, box = j, lv, lv.el.LayoutBounds()
		}
	}
	if best.key.grid != nil && !best.key.source {
		return i, best.gridHit(p.X-box.X-best.left, p.Y-box.Y-best.above), text.Downstream, true
	}
	if best.key.pic != nil && p.Y-box.Y-best.above >= best.textH*best.opened() {
		return i, best.displayLen(), text.Upstream, true // on its picture
	}
	y := min(max(p.Y-box.Y-best.above, 0), max(best.h-best.above-1, 0))
	pos := best.t.positionAt(p.X-box.X-best.left, y)
	return i, pos.Index, pos.Affinity, true
}

// setSel selects from anchor to caret, as the user did.
func (ed *editor) setSel(anchor, caret int, affinity text.Affinity) {
	d := ed.doc
	n := ed.text.Len()
	anchor, caret = max(0, min(anchor, n)), max(0, min(caret, n))
	d.lock()
	if d.anchor != anchor || d.caret != caret {
		d.anchor, d.caret = anchor, caret
		d.coalesce = false
	}
	d.unlock()
	ed.anchor, ed.caret, ed.affinity = anchor, caret, affinity
	ed.quiet = false
	ed.slide.typed, ed.typed, ed.wrote = false, typed{}, typed{}
	ed.reveal, ed.revealSoft, ed.whole = true, true, !ed.dragging && !ed.pointing
	ed.roomy = ed.whole
	ed.restartBlink()
	ed.refresh()
}

// placeCaret puts the caret, before the user types at it, where it shows: a
// heading that has just opened has it after its marks, which are hidden.
func (ed *editor) placeCaret() {
	if !ed.quiet || ed.anchor != ed.caret {
		return
	}
	p := ed.caretPara()
	ps := ed.text.paraStart(p)
	if lv := ed.view(p, ed.layWidth()); !lv.key.folds {
		if i := ps + lv.undisplay(lv.display(ed.caret-ps)); i != ed.caret {
			ed.setSel(i, i, ed.affinity)
		}
	}
}

// moveTo puts the caret at i, extending the selection or not.
func (ed *editor) moveTo(i int, affinity text.Affinity, extend bool) {
	anchor := i
	if extend {
		anchor = ed.anchor
	}
	ed.setSel(anchor, i, affinity)
}

// access tells assistive technology the editor's text and selection.
func (ed *editor) access(n *platform.AccessNode) {
	ed.sync()
	n.Value = ed.text.String()
	n.SelStart, n.SelEnd = ed.selection()
	n.States |= platform.AccessMultiline
	if ed.readOnly {
		n.States |= platform.AccessReadOnly
	}
	if ed.text.Len() == 0 {
		n.Placeholder = ed.opts.Placeholder
	}
}
