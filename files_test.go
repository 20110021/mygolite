//go:build !js

package mygo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBeingReplaced checks how a file of the app is seen while it is
// replaced: the temporary sibling the app leaves next to it says so, and
// no other file does.
func TestBeingReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if beingReplaced(path) {
		t.Error("a file that is not being replaced is being replaced")
	}

	// The sibling writeAppFile leaves next to the file it replaces.
	sibling := filepath.Join(dir, ".state.json.abcdefgh.tmp")
	if err := os.WriteFile(sibling, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !beingReplaced(path) {
		t.Error("a file with a temporary sibling is not being replaced")
	}
	if err := os.Remove(sibling); err != nil {
		t.Fatal(err)
	}

	// The sibling of another file is not this file's.
	other := filepath.Join(dir, ".other.json.abcdefgh.tmp")
	if err := os.WriteFile(other, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if beingReplaced(path) {
		t.Error("a file with another file's temporary sibling is being replaced")
	}

	// A file that is not there is not being replaced either.
	if beingReplaced(filepath.Join(dir, "missing.json")) {
		t.Error("a file that is not there is being replaced")
	}
}

// TestCopyFile checks how a document's file is copied to another place:
// what it holds, that it replaces the file that was there, that it
// leaves no temporary sibling behind, and that a file that is not there
// is an error.
func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(dir, "a.txt")
	to := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(from, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(from, to); err != nil {
		t.Fatalf("copyFile: %v", err)
	}
	got, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Errorf("the copy holds %q, want %q", got, "hello")
	}

	// The copy replaces the file that was there.
	if err := os.WriteFile(from, []byte("world"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(from, to); err != nil {
		t.Fatalf("copyFile: %v", err)
	}
	got, err = os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "world" {
		t.Errorf("the copy holds %q, want %q", got, "world")
	}

	// The temporary sibling the copy writes into is gone.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("the copy left %q behind", e.Name())
		}
	}

	// A file that is not there is an error.
	if err := copyFile(filepath.Join(dir, "missing.txt"), to); err == nil {
		t.Error("copying a file that is not there did not fail")
	}
}

// sameFile reports whether two paths are the same file, as a path that
// passes through a symbolic link is not the same string.
func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	ai, err := os.Stat(a)
	if err != nil {
		t.Errorf("stat %q: %v", a, err)
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		t.Errorf("stat %q: %v", b, err)
		return false
	}
	return os.SameFile(ai, bi)
}
