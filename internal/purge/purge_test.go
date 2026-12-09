package purge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAllRemovesFilesAndDirectories(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(dir, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "sub", "leaf"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	removed, failures := All([]Item{{Path: file, Size: 1}, {Path: tree, Size: 1}})
	if len(failures) != 0 || len(removed) != 2 {
		t.Fatalf("removed=%v failures=%v", removed, failures)
	}
	for _, p := range []string{file, tree} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", p, err)
		}
	}
}

func TestAllKeepsGoingAfterFailure(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok")
	if err := os.WriteFile(ok, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A path under a regular file cannot be removed, so it fails while the
	// valid path still gets removed.
	bad := filepath.Join(ok, "impossible")

	removed, failures := All([]Item{{Path: bad}, {Path: ok}})
	if len(failures) != 1 || failures[0].Path != bad {
		t.Fatalf("failures=%v", failures)
	}
	if len(removed) != 1 || removed[0].Path != ok {
		t.Fatalf("removed=%v", removed)
	}
	if _, err := os.Lstat(ok); !os.IsNotExist(err) {
		t.Fatalf("valid path not removed: %v", err)
	}
}
