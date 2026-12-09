package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPurgeRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSDX_TRASH_DIR", t.TempDir())
	if err := checkPurgeRoots([]string{"/"}); err == nil {
		t.Fatal("filesystem root should be refused")
	}
	if err := checkPurgeRoots([]string{home}); err == nil {
		t.Fatal("home directory should be refused")
	}
	if err := checkPurgeRoots([]string{filepath.Join(home, "sub")}); err != nil {
		t.Fatalf("subdirectory should be allowed: %v", err)
	}
}

func TestCheckEmptyTrashDir(t *testing.T) {
	t.Setenv("LSDX_TRASH_DIR", "/")
	if err := checkEmptyTrashDir(); err == nil {
		t.Fatal("filesystem root trash dir should be refused")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSDX_TRASH_DIR", home)
	if err := checkEmptyTrashDir(); err == nil {
		t.Fatal("home as trash dir should be refused")
	}
}

func TestCheckTrashRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSDX_TRASH_DIR", t.TempDir())

	err := checkTrashRoots([]string{home}, false)
	if err == nil || !strings.Contains(err.Error(), "without --force") {
		t.Fatalf("home guard: %v", err)
	}
	if err := checkTrashRoots([]string{home}, true); err != nil {
		t.Fatalf("home with --force: %v", err)
	}
	if err := checkTrashRoots([]string{"/"}, true); err == nil {
		t.Fatal("filesystem root should always be refused")
	}
}
