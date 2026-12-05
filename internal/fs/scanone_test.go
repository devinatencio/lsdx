package fs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func TestScanOneDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := ScanOne(dir, entry.NeedSize|entry.NeedMode|entry.NeedMtime)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 1 {
		t.Fatalf("entries=%d, want the directory itself", len(snap.Entries))
	}
	e := snap.Entries[0]
	if e.Kind != entry.KindDir {
		t.Fatalf("kind=%v", e.Kind)
	}
	if e.Has&entry.NeedMode == 0 || e.Has&entry.NeedSize == 0 {
		t.Fatalf("metadata not filled: %v", e.Has)
	}
}

func TestScanOneFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := ScanOne(path, entry.NeedSize|entry.NeedMode)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 1 {
		t.Fatalf("entries=%d", len(snap.Entries))
	}
	e := snap.Entries[0]
	if e.Kind != entry.KindFile || e.Size() != 5 {
		t.Fatalf("entry=%+v size=%d", e, e.Size())
	}
}
