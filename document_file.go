package mygo

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// fileStamp tells whether a file changed: its modification time and size
// as the document last read or wrote it, as NSDocument and VS Code
// compare them.
type fileStamp struct {
	ModTime int64 `json:"modTime"` // Unix nanoseconds
	Size    int64 `json:"size"`
	// file is the file's identity, by which a document finds the file
	// where another app renamed it (findRenamed). It says nothing of the
	// content, so same ignores it, and recovery doesn't keep it.
	file fileWatchGone
}

func stampOf(info os.FileInfo) fileStamp {
	id, ok := fileWatchIdentity(StatIdentity(info))
	id.typ = info.Mode().Type()
	return fileStamp{ModTime: info.ModTime().UnixNano(), Size: info.Size(), file: fileWatchGone{id, ok}}
}

// same reports whether s and t stamp the same content.
func (s fileStamp) same(t fileStamp) bool { return s.ModTime == t.ModTime && s.Size == t.Size }

// statStamp returns the stamp of the file at path; ok is false when it
// doesn't exist.
func statStamp(path string) (s fileStamp, ok bool, err error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileStamp{}, false, nil
	}
	if err != nil {
		return fileStamp{}, false, err
	}
	return stampOf(info), true, nil
}

// writeOp is why a document is written.
type writeOp int

const (
	writeSave      writeOp = iota // to its file, unless another app changed it
	writeAutosave                 // as writeSave, without asking anything
	writeOverwrite                // to its file, whatever is there
	writeSaveAs                   // to another file, which the document becomes
)

// write writes the document to target. It reports whether it wrote
// anything: a document whose file another app changed is not written
// (ErrDocumentChanged), but marked in conflict.
func (b *docBase) write(target string, op writeOp) (bool, error) {
	wrote, moved, err := b.writeHoldingIO(target, op)
	if !wrote || err != nil {
		return false, err
	}
	// addRecent waits for the main thread, which may wait for io.
	if moved {
		addRecent(target)
		b.watch()
	}
	b.notify()
	return true, nil
}

// writeHoldingIO is the part of write that takes and holds io; moved tells
// that the document became the file at target.
func (b *docBase) writeHoldingIO(target string, op writeOp) (wrote, moved bool, err error) {
	snap := b.ops.capture()
	b.io.Lock()
	defer b.io.Unlock()
	b.mu.Lock()
	if b.closed && op == writeAutosave {
		b.mu.Unlock()
		return false, false, nil
	}
	if op != writeSaveAs {
		if snap.at < b.savedAt {
			// Another write, or a reload, came first with newer content.
			b.mu.Unlock()
			return false, false, nil
		}
		target = b.path // where a rename since moved it
	}
	known, deleted := b.stamp, b.deleted
	own := target == b.path && !b.conflict && !deleted
	b.mu.Unlock()
	if own {
		now, exists, _ := statStamp(target)
		own = exists && now.same(known)
	}
	unchanged := func() error {
		if op != writeSave && op != writeAutosave {
			return nil
		}
		now, exists, err := statStamp(target)
		if err != nil || !exists || now.same(known) && !deleted {
			return err
		}
		b.mu.Lock()
		was := b.conflict
		b.conflict, b.deleted = true, false
		b.mu.Unlock()
		if !was {
			b.notify()
		}
		return ErrDocumentChanged
	}
	if err := unchanged(); err != nil {
		return false, false, err
	}
	stamp, err := writeFileSafely(target, snap.write, unchanged, func() error { return b.keepLocked(snap) })
	if err != nil {
		if own && stamp != (fileStamp{}) {
			b.mu.Lock()
			b.stamp = stamp // what the document knows, put back
			b.mu.Unlock()
		}
		return false, false, err
	}
	b.mu.Lock()
	settle := b.ops.markSaved(snap)
	b.savedAt = snap.at
	b.stamp = stamp
	b.conflict, b.deleted = false, false
	moved = target != b.path
	if moved {
		b.path = target
		b.readOnly = false
	}
	b.dirtySince = time.Time{}
	if b.edited {
		b.dirtySince = time.Now() // edited while it was written
	}
	b.scheduleLocked()
	drop := !b.edited && b.backedUp != 0
	b.mu.Unlock()
	// Equal is the app's and may read the document, so it runs with the
	// lock down — the same rule ImageCache.ask follows (0487c37b).
	if settle != nil && settle() {
		drop = true
	}
	if drop {
		b.kind.recovery.remove(b)
	}
	return true, moved, nil
}

// reload reads b's file again and makes it the content.
func (b *docBase) reload() error {
	for {
		b.io.Lock()
		if done, err := b.reloadLocked(b.Path(), nil); done {
			return err
		}
	}
}

// reloadLocked is reload with io held, which it releases. With at, the
// content is the user's when it changed since that change: the document
// is in conflict instead. It reports false when the document's file was
// written or moved meanwhile, and what was read is of no use.
//
// The main thread, where the user edits the document, replaces the content
// and tells the views in one go: an edit comes before, and is kept, or
// after, to what the file has.
func (b *docBase) reloadLocked(path string, at *uint64) (done bool, err error) {
	b.mu.Lock()
	known := b.stamp
	b.mu.Unlock()
	v, stamp, err := b.kind.readFile(path)
	b.io.Unlock()
	if err != nil {
		return true, err
	}
	readOnly := !fileWritable(path)
	ran, kept, backedUp := false, false, false
	onMain(func() {
		ran = true
		// A write may wait for the main thread, so this doesn't wait for it.
		if !b.io.TryLock() {
			return
		}
		b.mu.Lock()
		switch {
		case b.path != path || b.stamp != known:
			b.mu.Unlock()
			b.io.Unlock()
			return
		case at != nil && b.changes != *at:
			kept = true
			b.conflict, b.deleted = true, false
		default:
			b.ops.replace(v)
			b.stamp = stamp
			b.conflict, b.deleted = false, false
			b.readOnly = readOnly
			b.dirtySince = time.Time{}
			b.scheduleLocked()
			backedUp = b.backedUp != 0
		}
		b.mu.Unlock()
		b.io.Unlock()
		done = true
		if !kept {
			fire(&b.onReload)
		}
	})
	if !ran {
		return true, nil // the app has quit
	}
	if !done {
		return false, nil
	}
	if backedUp {
		b.kind.recovery.remove(b)
	}
	b.notify()
	return true, nil
}

// writeFileSafely writes a file as NSDocument and GIO do: into a new file
// next to it, flushed to the disk, which then replaces it, keeping its
// metadata (Backend.ReplaceFile), so that a crash or a full disk never
// leaves half a file. A symlink's target is replaced, and a file with
// other hard links, or in a directory the user can't create files in, is
// written in place, as GIO does.
//
// unchanged and keep may be nil. unchanged runs right before the file is
// replaced or written over, and keep before it is written in place, to keep
// what goes there elsewhere too, for a crash meanwhile: the file stays as
// it is if either fails. With an error, the stamp is that of a file written
// in place that has its old contents again, or zero.
func writeFileSafely(path string, write func(io.Writer) error, unchanged, keep func() error) (fileStamp, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	info, err := os.Stat(path)
	exists := err == nil
	if exists && fileLinks(info) > 1 {
		return writeFileInPlace(path, write, unchanged, keep)
	}
	tmp, err := createSibling(path)
	if err != nil {
		if exists && errors.Is(err, fs.ErrPermission) {
			return writeFileInPlace(path, write, unchanged, keep)
		}
		return fileStamp{}, err
	}
	name := tmp.Name()
	err = writeAndSync(tmp, write)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && unchanged != nil {
		err = unchanged()
	}
	replacing := err == nil
	if replacing {
		err = backend().ReplaceFile(path, name)
	}
	if err != nil {
		if _, serr := os.Lstat(path); replacing && exists && errors.Is(serr, fs.ErrNotExist) {
			// The system removed the file and could not put the new one in
			// its place (ReplaceFileW's ERROR_UNABLE_TO_MOVE_REPLACEMENT):
			// the sibling is the only copy left, so it stays. One that
			// could not be written holds no contents to keep.
			return fileStamp{}, fmt.Errorf("%w; the new contents are in %s", err, name)
		}
		os.Remove(name)
		return fileStamp{}, err
	}
	s, _, err := statStamp(path)
	return s, err
}

// createSibling creates a hidden file next to path, with the permissions
// new files get (the umask applies).
func createSibling(path string) (*os.File, error) {
	dir, base := filepath.Split(path)
	for range 10 {
		f, err := os.OpenFile(filepath.Join(dir, "."+base+"."+randomText()[:8]+".tmp"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if !errors.Is(err, fs.ErrExist) {
			return f, err
		}
	}
	return nil, errors.New("mygo: cannot create a temporary file next to " + path)
}

// writeFileInPlace writes over the file at path, which keeps its links, or
// puts back what it had if that fails.
func writeFileInPlace(path string, write func(io.Writer) error, unchanged, keep func() error) (fileStamp, error) {
	var b bytes.Buffer
	if err := write(&b); err != nil {
		return fileStamp{}, err
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return fileStamp{}, err
	}
	for _, check := range []func() error{keep, unchanged} {
		if check != nil {
			if err := check(); err != nil {
				return fileStamp{}, err
			}
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fileStamp{}, err
	}
	// What putInPlace has flushed, closing the file loses no more.
	defer f.Close()
	if err = putInPlace(f, b.Bytes()); err != nil {
		if rerr := putInPlace(f, old); rerr != nil {
			rescue(path, old, rerr)
			return fileStamp{}, err
		}
	}
	info, serr := f.Stat()
	if serr != nil {
		return fileStamp{}, cmp.Or(err, serr)
	}
	return stampOf(info), err
}

// putInPlace makes b the contents of f; tests replace it. It writes over
// what f has, and cuts the rest off only once that is on the disk, so that
// one that is full or fails has room to put that back.
var putInPlace = func(f *os.File, b []byte) error {
	if _, err := f.WriteAt(b, 0); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Truncate(int64(len(b))); err != nil {
		return err
	}
	return f.Sync()
}

// rescue keeps the contents that the file at path had and that could not be
// put back, for err, in a file of its own in the app's data.
func rescue(path string, old []byte, err error) {
	data, perr := App.Path(PathUserData)
	if perr == nil {
		dir := filepath.Join(data, "Rescued")
		to := filepath.Join(dir, randomText()[:8]+"-"+filepath.Base(path))
		if perr = os.MkdirAll(dir, 0o700); perr == nil {
			perr = writeAppFile(to, func(w io.Writer) error { _, err := w.Write(old); return err })
		}
		if perr == nil {
			log.Printf("mygo: documents: cannot put back the contents of %s: %v; they are in %s", path, err, to)
			return
		}
	}
	log.Printf("mygo: documents: cannot put back the contents of %s: %v; nor keep them: %v", path, err, perr)
}

func writeAndSync(f *os.File, write func(io.Writer) error) error {
	if err := write(f); err != nil {
		return err
	}
	return f.Sync()
}
