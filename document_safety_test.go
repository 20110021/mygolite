//go:build !js

package mygo

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// What an app changed is never lost to what a document reads or writes at
// the same time.

// A file read again replaces the content and tells the views in one go on
// the main thread, between the edits the user makes there.
func TestDocumentReloadIsOneStep(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	shown := "one"
	d.OnReload(func() { shown = d.Content() })
	reading := make(chan struct{})
	var first sync.Once
	read := ds.kind.read
	ds.kind.read = func(r io.Reader) (any, error) {
		v, err := read(r)
		first.Do(func() { close(reading) })
		return v, err
	}
	if err := os.WriteFile(path, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	looked := make(chan struct{})
	onMain(func() { // a key, while the file is read
		go func() { d.checkDisk(); close(looked) }()
		<-reading
		time.Sleep(20 * time.Millisecond)
		if d.Content() != shown {
			t.Errorf("the document has %q, its views %q", d.Content(), shown)
		}
		shown += "!"
		d.Set(shown)
	})
	wait.For(t, "the look", looked)
	onMain(func() {
		if shown != "one!" || d.Content() != "one!" || !d.HasConflict() {
			t.Errorf("shown %q, content %q, conflict %v", shown, d.Content(), d.HasConflict())
		}
	})
}

// Reverting waits for a write under way without holding up the main thread,
// which that may wait for.
func TestDocumentRevertDuringSave(t *testing.T) {
	writing, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff, Write: func(w io.Writer, s string) error {
		first.Do(func() { close(writing); <-release })
		_, err := io.WriteString(w, s)
		return err
	}})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	d.Set("two")
	saved, reverted := make(chan error, 1), make(chan error, 1)
	go func() { saved <- d.Save() }()
	wait.For(t, "the write", writing)
	go func() { reverted <- d.Revert() }()
	close(release)
	if err := wait.For(t, "the save", saved); err != nil {
		t.Error(err)
	}
	if err := wait.For(t, "the revert", reverted); err != nil {
		t.Error(err)
	}
	if d.Content() != readString(t, path) || d.IsEdited() {
		t.Errorf("content %q, file %q, edited %v", d.Content(), readString(t, path), d.IsEdited())
	}
}

// olderOps has a document's next capture be one taken before.
type olderOps struct {
	docOps
	snap *docSnapshot
}

func (o *olderOps) capture() docSnapshot {
	if s := o.snap; s != nil {
		o.snap = nil
		return *s
	}
	return o.docOps.capture()
}

// A write that comes to the file late does not put older content over newer,
// in the file or in the recovery copy.
func TestDocumentLateWrite(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "v0")
	d, _ := ds.Open(path)
	d.Set("v1")
	old := d.ops.capture()
	d.Set("v2")
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	ops := &olderOps{docOps: d.ops}
	d.ops = ops
	defer func() { d.ops = ops.docOps }()
	for _, op := range []writeOp{writeAutosave, writeSave, writeOverwrite} {
		ops.snap = &old
		if _, err := d.write(path, op); err != nil {
			t.Error(err)
		}
		if got := readString(t, path); got != "v2" || d.IsEdited() {
			t.Errorf("write %d: the file has %q, edited %v", op, got, d.IsEdited())
		}
	}

	d.Set("v3")
	old = ops.capture()
	d.Set("v4")
	if !d.backup() {
		t.Fatal("no recovery copy")
	}
	at := d.backedUpAt()
	ops.snap = &old
	d.backup()
	if d.backedUpAt() != at {
		t.Error("an older recovery copy replaced a newer one")
	}
}

// What is typed while a closing document is saved is saved too.
func TestDocumentEditedWhileClosing(t *testing.T) {
	writing, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	ds := testDocs(t, DocumentsOptions[string]{AutosaveDelay: time.Hour, Write: func(w io.Writer, s string) error {
		first.Do(func() { close(writing); <-release })
		_, err := io.WriteString(w, s)
		return err
	}})
	path := writeTemp(t, "a.txt", "v0")
	d, _ := ds.Open(path)
	d.Set("one")
	d.Close()
	wait.For(t, "the write", writing)
	d.Set("one and more")
	close(release)
	waitFor(t, "the window to close", func() bool { return d.Window() == nil })
	if got := readString(t, path); got != "one and more" {
		t.Errorf("the file has %q", got)
	}
}

// quitCounts counts the quits that go through.
func quitCounts(t *testing.T) chan struct{} {
	quits := make(chan struct{}, 1)
	quitAgain = func() {
		docQuit.resolved = false
		quits <- struct{}{}
	}
	t.Cleanup(func() { quitAgain = func() { App.Quit() } })
	return quits
}

// So it is while the app quits.
func TestDocumentEditedWhileQuitting(t *testing.T) {
	quits := quitCounts(t)
	writing, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	ds := testDocs(t, DocumentsOptions[string]{AutosaveDelay: time.Hour, Write: func(w io.Writer, s string) error {
		first.Do(func() { close(writing); <-release })
		_, err := io.WriteString(w, s)
		return err
	}})
	path := writeTemp(t, "a.txt", "v0")
	d, _ := ds.Open(path)
	d.Set("one")
	onMainValue(fb.QuitRequested)
	wait.For(t, "the write", writing)
	d.Set("one and more")
	close(release)
	wait.For(t, "the quit", quits)
	if got := readString(t, path); got != "one and more" {
		t.Errorf("the file has %q", got)
	}
}

// An app does not quit with a document it could keep nowhere: it asks.
func TestDocumentQuitWithoutRecovery(t *testing.T) {
	quits := quitCounts(t)
	ds := testDocs(t, DocumentsOptions[string]{AutosaveDelay: time.Hour})
	d := ds.New()
	d.Set("kept nowhere")
	App.SetPath(PathUserData, writeTemp(t, "blocked", "not a directory"))
	asked := answer("Cancel")
	if onMainValue(fb.QuitRequested) {
		t.Fatal("quit at once")
	}
	waitFor(t, "the question", func() bool { return len(asked.all()) == 1 })
	waitFor(t, "the quit to end", func() bool { return onMainValue(func() bool { return !docQuit.running }) })
	select {
	case <-quits:
		t.Fatal("quit after Cancel")
	default:
	}
	if d.Window() == nil || d.Content() != "kept nowhere" {
		t.Error("the document is gone")
	}
}

// linked returns a file that is written in place: one with another hard
// link, or on Windows, which replaces such files, one in a directory that
// takes no new files.
func linked(t *testing.T, content string) string {
	path := writeTemp(t, "a.txt", content)
	if runtime.GOOS == "windows" {
		// *S-1-1-0 is everyone, and WD the right to create files.
		dir := filepath.Dir(path)
		if out, err := exec.Command("icacls", dir, "/deny", "*S-1-1-0:(WD)").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Cleanup(func() { exec.Command("icacls", dir, "/remove:d", "*S-1-1-0").Run() })
		if f, err := createSibling(path); !errors.Is(err, fs.ErrPermission) {
			if err == nil {
				f.Close()
			}
			t.Fatalf("the directory takes new files: %v", err)
		}
		return path
	}
	if err := os.Link(path, filepath.Join(filepath.Dir(path), "b.txt")); err != nil {
		t.Skip(err)
	}
	return path
}

// A write in place that fails leaves the file what it was.
func TestDocumentWriteInPlaceFails(t *testing.T) {
	const was = "the whole old text"
	full := errors.New("disk full")
	path := linked(t, was)
	_, err := writeFileSafely(path, func(w io.Writer) error { io.WriteString(w, "new"); return full }, nil, nil)
	if !errors.Is(err, full) || readString(t, path) != was {
		t.Errorf("%v, the file has %q", err, readString(t, path))
	}

	// On its way into the file.
	put := putInPlace
	defer func() { putInPlace = put }()
	n := 0
	putInPlace = func(f *os.File, b []byte) error {
		if n++; n > 1 {
			return put(f, b)
		}
		f.WriteAt(b[:3], 0)
		return full
	}
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(path)
	d.Set("new")
	if _, err := d.write(path, writeAutosave); !errors.Is(err, full) || readString(t, path) != was {
		t.Errorf("%v, the file has %q", err, readString(t, path))
	}
	if d.backedUpAt() == 0 || !d.IsEdited() {
		t.Error("no recovery copy of what could not be written")
	}
	// The document knows the file it put back for its own.
	if err := d.Save(); err != nil || readString(t, path) != "new" || d.IsEdited() || d.backedUpAt() != 0 {
		t.Errorf("saved again: %v, the file has %q", err, readString(t, path))
	}
}

// A file is not written in place without a copy of what goes there.
func TestDocumentWriteInPlaceNeedsRecovery(t *testing.T) {
	path := linked(t, "old")
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(path)
	d.Set("new")
	App.SetPath(PathUserData, writeTemp(t, "blocked", "not a directory"))
	if _, err := d.write(path, writeAutosave); err == nil || readString(t, path) != "old" {
		t.Errorf("%v, the file has %q", err, readString(t, path))
	}
}

// A file another app changes while a document is written is not replaced.
func TestDocumentChangedWhileWriting(t *testing.T) {
	var path string
	var once sync.Once
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff, Write: func(w io.Writer, s string) error {
		once.Do(func() { os.WriteFile(path, []byte("theirs, meanwhile"), 0o644) })
		_, err := io.WriteString(w, s)
		return err
	}})
	path = writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	d.Set("mine")
	if _, err := d.write(path, writeAutosave); !errors.Is(err, ErrDocumentChanged) || !d.HasConflict() {
		t.Errorf("%v, conflict %v", err, d.HasConflict())
	}
	if got := readString(t, path); got != "theirs, meanwhile" {
		t.Errorf("the file has %q", got)
	}
}

// Reverting discards what was changed before it, not what is typed while the
// file is read.
func TestDocumentEditDuringRevert(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	d.Set("two")
	read := ds.kind.read
	ds.kind.read = func(r io.Reader) (any, error) {
		d.Set("two, typed")
		return read(r)
	}
	if err := d.Revert(); !errors.Is(err, ErrCanceled) {
		t.Errorf("reverted: %v", err)
	}
	if d.Content() != "two, typed" || !d.IsEdited() || d.HasConflict() {
		t.Errorf("content %q, edited %v, conflict %v", d.Content(), d.IsEdited(), d.HasConflict())
	}
	ds.kind.read = read
	if err := d.Revert(); err != nil || d.Content() != "one" || d.IsEdited() {
		t.Errorf("reverted: %v, content %q, edited %v", err, d.Content(), d.IsEdited())
	}
}

// Reverted on the main thread, which goes on with its events meanwhile, a
// document can be saved by one of them.
func TestDocumentSaveDuringRevert(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	d.Set("two")
	read := ds.kind.read
	var first sync.Once
	saving, saved, reverted := make(chan struct{}), make(chan error, 1), make(chan error, 1)
	ds.kind.read = func(r io.Reader) (any, error) {
		first.Do(func() {
			postMain(func() { close(saving); saved <- d.Save() })
			<-saving
		})
		return read(r)
	}
	postMain(func() { reverted <- d.Revert() })
	if err := wait.For(t, "the save", saved); err != nil {
		t.Error(err)
	}
	if err := wait.For(t, "the revert", reverted); err != nil {
		t.Error(err)
	}
	if got := readString(t, path); d.Content() != got || d.IsEdited() {
		t.Errorf("content %q, file %q, edited %v", d.Content(), got, d.IsEdited())
	}
}

// A Save As that comes late writes what the document has by then.
func TestDocumentLateSaveAs(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "v0")
	d, _ := ds.Open(path)
	ops := &olderOps{docOps: d.ops}
	d.ops = ops
	defer func() { d.ops = ops.docOps }()
	for _, target := range []string{path, filepath.Join(t.TempDir(), "b.txt")} {
		d.Set("v1")
		old := ops.capture()
		d.Set("v2")
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		ops.snap = &old
		if err := d.SaveAs(target); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, target); got != "v2" || d.IsEdited() || d.Path() != target {
			t.Errorf("%s has %q, edited %v, the document is %s", target, got, d.IsEdited(), d.Path())
		}
	}
}

// recoveryCopy returns what the recovery copy of d has.
func recoveryCopy(t *testing.T, d *Document[string]) string {
	t.Helper()
	return readString(t, filepath.Join(d.kind.recovery.dir, d.id))
}

// A late write in place keeps the newer recovery copy there is.
func TestDocumentLateWriteInPlace(t *testing.T) {
	path := linked(t, "v0")
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(path)
	d.Set("v1")
	old := d.ops.capture()
	d.Set("v2")
	if !d.backup() {
		t.Fatal("no recovery copy")
	}
	ops := &olderOps{docOps: d.ops, snap: &old}
	d.ops = ops
	defer func() { d.ops = ops.docOps }()
	if _, err := d.write(path, writeSave); err != nil {
		t.Fatal(err)
	}
	if got := recoveryCopy(t, d); got != "v2" || !d.IsEdited() {
		t.Errorf("the recovery copy has %q, edited %v", got, d.IsEdited())
	}
}

// Removing a recovery copy of no use leaves one made since.
func TestDocumentLateRemove(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(writeTemp(t, "a.txt", "v0"))
	d.Set("v1")
	d.backup()
	if err := d.Revert(); err != nil {
		t.Fatal(err)
	}
	d.Set("v2")
	if !d.backup() {
		t.Fatal("no recovery copy")
	}
	d.kind.recovery.remove(&d.docBase) // the revert's, late
	if got := recoveryCopy(t, d); got != "v2" || d.backedUpAt() == 0 {
		t.Errorf("the recovery copy has %q", got)
	}
}

// Not saving is of the changes there were.
func TestDocumentEditAfterDiscard(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d := ds.New()
	d.Set("one")
	d.discard()
	if d.unsaved() || d.unkept() {
		t.Error("discarded, and still to save")
	}
	d.Set("one and more")
	if !d.unsaved() || !d.unkept() {
		t.Error("edited since, and not to save")
	}
	onMain(d.Window().destroy)
	docWork.Wait()
	if got := recoveryCopy(t, d); got != "one and more" {
		t.Errorf("the recovery copy has %q", got)
	}
}

// What is edited once the documents are taken care of, before the quit
// starts again, is taken care of too.
func TestDocumentEditBeforeQuittingAgain(t *testing.T) {
	quits := quitCounts(t)
	ds := testDocs(t, DocumentsOptions[string]{AutosaveDelay: time.Hour})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	d.Set("two")
	onMain(func() {
		docQuit.resolved = true
		e := &QuitEvent{}
		documentsBeforeQuit(e)
		if !e.DefaultPrevented() {
			t.Error("quit at once")
		}
	})
	wait.For(t, "the quit", quits)
	if got := readString(t, path); got != "two" {
		t.Errorf("the file has %q", got)
	}

	// The OS ends the session right then.
	d.Set("three")
	onMain(func() {
		docQuit.resolved = true
		documentsBeforeQuit(&QuitEvent{SessionEnding: true})
		docQuit.resolved = false
	})
	if got := readString(t, path); got != "three" {
		t.Errorf("the file has %q", got)
	}
}

// Documents to ask about are all asked about, in their order, whether they
// are not saved in place or can't be.
func TestDocumentQuitAsksInOrder(t *testing.T) {
	broken := testDocs(t, DocumentsOptions[string]{AutosaveDelay: time.Hour, AskOnQuit: true, Write: func(io.Writer, string) error { return errors.New("broken") }})
	off := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff, AskOnQuit: true, Types: []DocumentType{{Name: "Other", Extensions: []string{"other"}}}})
	var docs []*docBase
	for range 4 {
		a, err := broken.Open(writeTemp(t, "a.txt", "one"))
		if err != nil {
			t.Fatal(err)
		}
		a.Set("two")
		b := off.New()
		b.Set("two")
		docs = append(docs, &a.docBase, &b.docBase)
	}
	for range 20 {
		if got := documentsToAsk(docs); !slices.Equal(got, docs) {
			t.Fatalf("asks about %d of %d documents, or in another order", len(got), len(docs))
		}
	}
}

// Contents that can't be put back are kept elsewhere.
func TestDocumentPuttingBackFails(t *testing.T) {
	path := linked(t, "the whole old text")
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(path)
	d.Set("new")
	full := errors.New("disk full")
	put := putInPlace
	defer func() { putInPlace = put }()
	putInPlace = func(f *os.File, b []byte) error { f.Truncate(2); return full }
	data, _ := App.Path(PathUserData)
	for i, save := range []func(){
		func() { d.saveOrShow() },
		func() { d.SaveAnyway() },
		func() { d.kind.autosave = AutosaveInPlace; d.persist() },
	} {
		putInPlace = put
		os.WriteFile(path, []byte("the whole old text"), 0o644)
		if err := d.Revert(); err != nil {
			t.Fatal(err)
		}
		d.Set("new")
		putInPlace = func(f *os.File, b []byte) error { f.Truncate(2); return full }
		var said []string
		onMain(func() {
			fb.OnMessageBox = func(o *platform.MessageBoxOptions) platform.MessageBoxResult {
				said = append(said, o.Detail)
				return platform.MessageBoxResult{}
			}
		})
		save()
		kept, _ := filepath.Glob(filepath.Join(data, "Rescued", "*a.txt"))
		if len(kept) != 1 || readString(t, kept[0]) != "the whole old text" || !d.IsEdited() {
			t.Fatalf("%d: kept %q, edited %v", i, kept, d.IsEdited())
		}
		if want := "disk full\n\n" + menuMessages().DocumentRescued(kept[0]); !slices.Equal(said, []string{want}) {
			t.Errorf("%d: said %q, want %q", i, said, want)
		}
		os.Remove(kept[0])
	}
}

// Writing over another app's changes that fails leaves them another app's.
func TestDocumentOverwriteFails(t *testing.T) {
	path := linked(t, "one")
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(path)
	d.Set("mine")
	os.WriteFile(path, []byte("theirs"), 0o644)
	d.checkDisk()
	put := putInPlace
	defer func() { putInPlace = put }()
	n := 0
	putInPlace = func(f *os.File, b []byte) error {
		if n++; n == 1 {
			return errors.New("disk full")
		}
		return put(f, b)
	}
	if err := d.SaveAnyway(); err == nil {
		t.Fatal("no error")
	}
	if _, err := d.write(path, writeSave); !errors.Is(err, ErrDocumentChanged) || !d.HasConflict() {
		t.Errorf("then saved: %v, conflict %v", err, d.HasConflict())
	}
	if got := readString(t, path); got != "theirs" {
		t.Errorf("the file has %q", got)
	}
}

// A rename seen late is not of the file the document is by then, or was
// written again.
func TestDocumentLateRename(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "one")
	d, _ := ds.Open(path)
	renamed := filepath.Join(filepath.Dir(path), "b.txt")
	os.WriteFile(renamed, []byte("one"), 0o644)
	d.moved(path, renamed)
	if got := d.Path(); got != path {
		t.Errorf("the document is %s, though its file is there", got)
	}
	os.Remove(path)
	other := filepath.Join(filepath.Dir(path), "c.txt")
	if err := d.SaveAs(other); err != nil {
		t.Fatal(err)
	}
	d.moved(path, renamed)
	if got := d.Path(); got != other {
		t.Errorf("the document is %s, not what it was saved as", got)
	}
}

// keptPath returns the file that the recovery copy of d is of, if there is a
// copy.
func keptPath(d *Document[string]) (path string, ok bool) {
	r := d.kind.recovery
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[d.id]
	return e.Path, ok
}

// A copy of what a revert discarded goes, though the document was edited
// again: a crash would bring it back.
func TestDocumentRevertDropsRecovery(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(writeTemp(t, "a.txt", "one"))
	d.Set("discarded")
	if !d.backup() {
		t.Fatal("no recovery copy")
	}
	d.OnReload(func() { d.Set("one, typed at once") })
	if err := d.Revert(); err != nil {
		t.Fatal(err)
	}
	if _, ok := keptPath(d); ok || d.backedUpAt() != 0 || !d.IsEdited() {
		t.Errorf("a recovery copy %v, edited %v", ok, d.IsEdited())
	}
}

// Nor does a copy stay for the file a document was, once it is another: it
// would be written over that.
func TestDocumentSaveAsMovesRecovery(t *testing.T) {
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	d, _ := ds.Open(writeTemp(t, "a.txt", "v0"))
	d.Set("v1")
	target := linked(t, "other")
	put := putInPlace
	defer func() { putInPlace = put }()
	putInPlace = func(f *os.File, b []byte) error {
		d.Set("v2") // as it is written
		return put(f, b)
	}
	if err := d.SaveAs(target); err != nil {
		t.Fatal(err)
	}
	if path, ok := keptPath(d); ok || !d.IsEdited() {
		t.Errorf("a recovery copy %v, of %s, edited %v", ok, path, d.IsEdited())
	}

	// One with newer content becomes the new file's.
	old := d.ops.capture()
	d.Set("v3")
	if !d.backup() {
		t.Fatal("no recovery copy")
	}
	ops := &olderOps{docOps: d.ops, snap: &old}
	d.ops = ops
	defer func() { d.ops = ops.docOps }()
	target = filepath.Join(t.TempDir(), "c.txt")
	if err := d.SaveAs(target); err != nil {
		t.Fatal(err)
	}
	if path, ok := keptPath(d); !ok || path != target || recoveryCopy(t, d) != "v3" {
		t.Errorf("a recovery copy %v, of %s", ok, path)
	}
}
