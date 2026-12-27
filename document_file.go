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
	wrote, moved, settle, err := b.writeHoldingIO(target, op)
	for err == errLateWrite {
		wrote, moved, settle, err = b.writeHoldingIO(target, op)
	}
	if !wrote || err != nil {
		return false, err
	}
	// Equal is the app's and may read the document, or wait for the main
	// thread, so it runs with no lock held — the same rule ImageCache.ask
	// follows (0487c37b).
	if settle != nil {
		settle()
	}
	b.kind.recovery.remove(b)
	// addRecent waits for the main thread, which may wait for io.
	if moved {
		b.backupMoved()
		addRecent(target)
		b.watch()
	}
	b.notify()
	return true, nil
}

// writeHoldingIO is the part of write that takes and holds io; moved tells
// that the document became the file at target, and settle, unless nil, is
// markSaved's.
func (b *docBase) writeHoldingIO(target string, op writeOp) (wrote, moved bool, settle func() bool, err error) {
	snap := b.ops.capture()
	b.io.Lock()
	defer b.io.Unlock()
	b.mu.Lock()
	if b.closed && op == writeAutosave {
		b.mu.Unlock()
		return false, false, nil, nil
	}
	if snap.at < b.savedAt {
		// Another write, or a reload, came first with newer content.
		b.mu.Unlock()
		if op == writeSaveAs {
			return false, false, nil, errLateWrite // the new file gets it too
		}
		return false, false, nil, nil
	}
	if op != writeSaveAs {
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
		return false, false, nil, err
	}
	stamp, err := writeFileSafely(target, snap.write, unchanged, func() error { return b.keepLocked(snap) })
	if err != nil {
		if own && stamp != (fileStamp{}) {
			b.mu.Lock()
			b.stamp = stamp // what the document knows, put back
			b.mu.Unlock()
		}
		return false, false, nil, err
	}
	b.mu.Lock()
	settle = b.ops.markSaved(snap)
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
	b.mu.Unlock()
	return true, moved, settle, nil
}

// errLateWrite tells that a Save As has older content than was written or
// read since, and is to take it again.
var errLateWrite = errors.New("mygo: the document changed before it was written")

// reload reads b's file again and makes it the content, in place of the
// changes made until now: ErrCanceled tells that the user made others since.
func (b *docBase) reload() error {
	b.mu.Lock()
	at := b.changes
	b.mu.Unlock()
	for {
		// The main thread goes on with its events meanwhile, and one that
		// writes the document waits for io: it must not be held by it.
		r := offMain(func() docRead {
			b.io.Lock()
			return b.readHeld(b.Path())
		})
		switch replaced, stale := b.take(r, at, false); {
		case r.err != nil:
			return r.err
		case stale:
		case !replaced:
			return ErrCanceled
		default:
			return nil
		}
	}
}

// docRead is what a document's file has.
type docRead struct {
	path     string
	content  any
	stamp    fileStamp
	readOnly bool
	// known is the stamp the document had before.
	known fileStamp
	err   error
}

// readHeld reads the file at path with io held, which it releases.
func (b *docBase) readHeld(path string) docRead {
	defer b.io.Unlock()
	r := docRead{path: path}
	b.mu.Lock()
	r.known = b.stamp
	b.mu.Unlock()
	if r.content, r.stamp, r.err = b.kind.readFile(path); r.err == nil {
		r.readOnly = !fileWritable(path)
	}
	return r
}

// take makes r the content, unless the content changed since at: then it
// stays, in conflict if the file was changed by another app. stale tells
// that the document's file was written or moved meanwhile, and r is of no
// use.
//
// The main thread, where the user edits the document, replaces the content
// and tells the views in one go: an edit comes before, and is kept, or
// after, to what the file has.
func (b *docBase) take(r docRead, at uint64, conflict bool) (replaced, stale bool) {
	if r.err != nil {
		return false, false
	}
	onMain(func() { // dropped once the app has quit
		// A write may wait for the main thread, so this doesn't wait for it.
		if stale = !b.io.TryLock(); stale {
			return
		}
		b.mu.Lock()
		switch {
		case b.path != r.path || b.stamp != r.known:
			stale = true
		case b.changes == at:
			replaced = true
			b.ops.replace(r.content)
			b.stamp = r.stamp
			b.conflict, b.deleted = false, false
			b.readOnly = r.readOnly
			b.dirtySince = time.Time{}
			b.scheduleLocked()
		case conflict:
			b.conflict, b.deleted = true, false
		}
		b.mu.Unlock()
		b.io.Unlock()
		if replaced {
			fire(&b.onReload)
		}
	})
	if replaced {
		b.kind.recovery.remove(b)
	}
	if !stale {
		b.notify()
	}
	return replaced, stale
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
	if err = putInPlace(f, b.Bytes()); err != nil {
		if rerr := putInPlace(f, old); rerr != nil {
			f.Close()
			if kept := rescue(path, old, rerr); kept != "" {
				err = &rescuedError{err, kept}
			}
			return fileStamp{}, err
		}
	}
	info, serr := f.Stat()
	// Some file systems tell only now of what they failed to write: the
	// document stays edited then, and keeps its recovery copy.
	if cerr := f.Close(); serr == nil {
		serr = cerr
	}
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
// put back, for err, in a file of its own in the app's data. It returns that
// file, or "" if it can't be written.
func rescue(path string, old []byte, err error) string {
	data, perr := App.Path(PathUserData)
	if perr == nil {
		dir := filepath.Join(data, "Rescued")
		to := filepath.Join(dir, randomText()[:8]+"-"+filepath.Base(path))
		if perr = os.MkdirAll(dir, 0o700); perr == nil {
			perr = writeAppFile(to, func(w io.Writer) error { _, err := w.Write(old); return err })
		}
		if perr == nil {
			log.Printf("mygo: documents: cannot put back the contents of %s: %v; they are in %s", path, err, to)
			return to
		}
	}
	log.Printf("mygo: documents: cannot put back the contents of %s: %v; nor keep them: %v", path, err, perr)
	return ""
}

// rescuedError is why a file could not be written, when what it had is in
// the file at path instead.
type rescuedError struct {
	error
	path string
}

func (e *rescuedError) Unwrap() error { return e.error }

func writeAndSync(f *os.File, write func(io.Writer) error) error {
	if err := write(f); err != nil {
		return err
	}
	return f.Sync()
}
