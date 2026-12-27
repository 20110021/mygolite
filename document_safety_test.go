//go:build !js

package mygo

import (
	"io"
	"os"
	"sync"
	"testing"
	"time"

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
