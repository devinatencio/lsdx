package cli

import (
	"strings"
	"testing"
)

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
