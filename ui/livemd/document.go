package livemd

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Document is the Markdown source an Editor edits, its selection and its
// history of undo. What reads it in a binding follows it.
//
// Offsets are runes of the text as edited, in which a line ends with \n
// however the file writes it. Use a Document on the main thread, as
// signals are.
type Document struct {
	text   source
	format format

	anchor, caret int
	version       uint64
	// selVersion counts the changes of the selection made by the
	// document's methods, which the editor then takes.
	selVersion uint64
	// reloaded is the version the last Reload made.
	reloaded uint64

	undo, redo []undoStep
	lastEdit   time.Time
	coalesce   bool // typing may join the last step
	// join makes the next edit join the last step, whenever it was made:
	// an input method's commit joins the deletion of the selection its
	// composition replaced.
	join bool
	// indent is how its paragraphs start, and plain says it is no Markdown.
	indent Indent
	plain  bool
	// log is what changed since the versions the editor and the parser
	// last saw.
	log []change

	// md is text parsed, as of mdVersion, when it was mdText.
	md        *parser.Document
	mdVersion uint64
	mdText    source

	// counted is what Count last counted.
	countedOf countKey
	counted   Count

	sig   *reactive.Signal[uint64]
	at    docState
	depth int
}

// docState is what of a document its readers follow.
type docState struct {
	version, selVersion uint64
	anchor, caret       int
	undo, redo          int
}

func (d *Document) state() docState {
	return docState{d.version, d.selVersion, d.anchor, d.caret, len(d.undo), len(d.redo)}
}

// change says the runes from start to oldEnd became those from start to
// newEnd, at version.
type change struct {
	version               uint64
	start, oldEnd, newEnd int
}

// undoStep is a step of undo: the texts before and after it, which share
// all they did not change, the selections, and the region it changed.
type undoStep struct {
	before, after         source
	selBefore, selAfter   [2]int
	start, oldEnd, newEnd int
}

const (
	maxUndo = 1000
	// undoPause is how long a pause in typing ends a step of undo.
	undoPause = time.Second
)

// clock is the time typing's steps of undo are joined by: the wall
// clock's, or a test's.
var clock = time.Now

// NewDocument returns a document of Markdown source, as a file holds it,
// its caret at the start.
func NewDocument(src string) *Document {
	s, f := readFormat(src)
	return &Document{text: newSource(s), format: f, version: 1}
}

// lock starts a method of the document, and unlock ends it: what reads the
// document hears of what it changed once the outermost ends.
func (d *Document) lock() {
	if d.version == 0 {
		d.version = 1 // the zero value is an empty document
	}
	if d.sig == nil {
		d.sig = reactive.NewSignal(uint64(0)).OwnedWrite()
	}
	if d.depth == 0 {
		d.at = d.state()
	}
	d.depth++
}

func (d *Document) unlock() {
	d.depth--
	if d.depth == 0 && d.state() != d.at {
		d.sig.Set(d.sig.Peek() + 1)
	}
}

// track has the binding running follow the document.
func (d *Document) track() {
	if d.sig == nil {
		d.lock()
		d.unlock()
	}
	d.sig.Get()
}

// Text returns the source as a file holds it: with the line endings and
// the byte order mark of what the document was made of.
func (d *Document) Text() string {
	d.track()
	return d.format.write(d.text.String())
}

// Len returns how many runes the text has.
func (d *Document) Len() int {
	d.track()
	return d.text.Len()
}

// Version counts the changes of the text.
func (d *Document) Version() uint64 {
	d.track()
	return d.version
}

// SetText replaces the source, as when the app opens another file: it is
// not a step of undo, and clears the history. The caret goes to the start.
// Reload is for the same file.
func (d *Document) SetText(src string) {
	d.lock()
	defer d.unlock()
	s, f := readFormat(src)
	old := d.text.Len()
	d.text, d.format = newSource(s), f
	d.undo, d.redo = nil, nil
	d.changed(0, old, d.text.Len())
	d.setSelection(0, 0)
}

// Selection returns the selection: anchor is where it started, caret where
// it ends and the caret is, equal for a caret.
func (d *Document) Selection() (anchor, caret int) {
	d.track()
	return d.anchor, d.caret
}

// SetSelection selects the runes between anchor and caret, or puts the
// caret at caret when they are equal; the editor scrolls it into view.
func (d *Document) SetSelection(anchor, caret int) {
	d.lock()
	defer d.unlock()
	d.setSelection(anchor, caret)
}

func (d *Document) setSelection(anchor, caret int) {
	n := d.text.Len()
	d.anchor, d.caret = max(0, min(anchor, n)), max(0, min(caret, n))
	d.coalesce = false
	d.selVersion++
}

// Replace replaces the runes from start to end with s, as a step of undo,
// and puts the caret after it.
func (d *Document) Replace(start, end int, s string) {
	d.lock()
	defer d.unlock()
	d.replace(start, end, normalizeNewlines(s), false)
	d.selVersion++
}

// replace is Replace for the editor: typing joins the step typing made a
// moment ago.
func (d *Document) replace(start, end int, s string, typing bool) {
	n := d.text.Len()
	start, end = max(0, min(start, end, n)), max(0, min(max(start, end), n))
	if start == end && s == "" {
		return
	}
	now := clock()
	c := change{start: start, oldEnd: end, newEnd: start + utf8.RuneCountInString(s)}
	var step *undoStep
	if len(d.undo) > 0 && (d.join || typing && d.coalesce && now.Sub(d.lastEdit) < undoPause) {
		step = &d.undo[len(d.undo)-1]
		all := composeChanges(change{start: step.start, oldEnd: step.oldEnd, newEnd: step.newEnd}, c)
		step.start, step.oldEnd, step.newEnd = all.start, all.oldEnd, all.newEnd
	} else {
		if len(d.undo) >= maxUndo {
			d.undo[0] = undoStep{}
			d.undo = d.undo[1:]
		}
		d.undo = append(d.undo, undoStep{before: d.text, selBefore: [2]int{d.anchor, d.caret}, start: c.start, oldEnd: c.oldEnd, newEnd: c.newEnd})
		step = &d.undo[len(d.undo)-1]
	}
	d.text = d.text.replace(start, end, s)
	d.changed(c.start, c.oldEnd, c.newEnd)
	d.anchor, d.caret = c.newEnd, c.newEnd
	step.after, step.selAfter = d.text, [2]int{d.anchor, d.caret}
	clear(d.redo)
	d.redo = d.redo[:0]
	d.join = false
	d.coalesce = typing
	d.lastEdit = now
}

// replaceAt is replace that leaves the caret at rune at.
func (d *Document) replaceAt(start, end int, s string, at int, typing bool) {
	d.replace(start, end, s, typing)
	d.anchor, d.caret = at, at
	d.undo[len(d.undo)-1].selAfter = [2]int{at, at}
}

// changed notes that the runes from start to oldEnd became those from start
// to newEnd.
func (d *Document) changed(start, oldEnd, newEnd int) {
	// SetPlain and SetIndent discard the parser before reporting the change.
	if d.md == nil && d.mdVersion != 0 {
		d.mdText, d.mdVersion = source{}, 0
	}
	d.version++
	d.log = append(d.log, change{d.version, start, oldEnd, newEnd})
	if len(d.log) > 256 {
		// Who is further behind reads the whole text again.
		d.log = append(d.log[:0], d.log[len(d.log)-128:]...)
	}
}

// since returns the change from version v to the document's, as one region,
// and whether the log holds all of it.
func (d *Document) since(v uint64) (change, bool) {
	var c change
	found := false
	for _, l := range d.log {
		switch {
		case l.version <= v:
		case !found:
			if l.version != v+1 {
				return change{}, false
			}
			c, found = l, true
		default:
			c = composeChanges(c, l)
		}
	}
	return c, found && c.version == d.version
}

// composeChanges returns the change a then b make together.
func composeChanges(a, b change) change {
	// Map a's new end through b, and b's old end back through a.
	end := a.newEnd
	switch {
	case end > b.start && end < b.oldEnd:
		end = b.newEnd
	case end >= b.oldEnd:
		end += b.newEnd - b.oldEnd
	}
	old := b.oldEnd
	switch {
	case old > a.start && old < a.newEnd:
		old = a.oldEnd
	case old >= a.newEnd:
		old -= a.newEnd - a.oldEnd
	}
	return change{
		version: b.version,
		start:   min(a.start, b.start),
		oldEnd:  max(a.oldEnd, old),
		newEnd:  max(end, b.newEnd),
	}
}

// parsed returns the text parsed, only what changed since the last time
// parsed anew.
func (d *Document) parsed() *parser.Document {
	if d.md == nil {
		d.md = parser.New(d.extensions())
		d.md.Recycle()
		d.md.Set(d.text.String())
	} else if d.mdVersion != d.version {
		if c, ok := d.since(d.mdVersion); ok {
			d.md.Edit(d.mdText.byteOf(c.start), d.mdText.byteOf(c.oldEnd), d.text.sliceString(c.start, c.newEnd))
		} else {
			d.md.Set(d.text.String())
		}
	}
	d.mdVersion, d.mdText = d.version, d.text
	return d.md
}

// CanUndo and CanRedo report whether there is a step to undo or redo.
func (d *Document) CanUndo() bool {
	d.track()
	return len(d.undo) > 0
}

func (d *Document) CanRedo() bool {
	d.track()
	return len(d.redo) > 0
}

// Undo takes back the last step of undo, and Redo the last step undone,
// restoring the text and the selection.
func (d *Document) Undo() {
	d.lock()
	defer d.unlock()
	if s, ok := pop(&d.undo); ok {
		d.text = s.before
		d.changed(s.start, s.newEnd, s.oldEnd)
		d.setSelection(s.selBefore[0], s.selBefore[1])
		d.redo = append(d.redo, s)
	}
}

// takeBack undoes the last step, which leaves nothing to redo.
func (d *Document) takeBack() {
	d.Undo()
	d.lock()
	defer d.unlock()
	clear(d.redo)
	d.redo = d.redo[:0]
}

func (d *Document) Redo() {
	d.lock()
	defer d.unlock()
	if s, ok := pop(&d.redo); ok {
		d.text = s.after
		d.changed(s.start, s.oldEnd, s.newEnd)
		d.setSelection(s.selAfter[0], s.selAfter[1])
		d.undo = append(d.undo, s)
	}
}

func pop(steps *[]undoStep) (undoStep, bool) {
	n := len(*steps)
	if n == 0 {
		return undoStep{}, false
	}
	s := (*steps)[n-1]
	(*steps)[n-1] = undoStep{}
	*steps = (*steps)[:n-1]
	return s, true
}

// BreakUndoCoalescing ends the step typing adds to, as at a save, so that
// what is typed next undoes on its own.
func (d *Document) BreakUndoCoalescing() { d.coalesce = false }
