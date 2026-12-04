package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateAliasName(t *testing.T) {
	for _, name := range []string{"lsx", "ll", "l.s", "ls_2", "A-x"} {
		if err := validateAliasName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "lsdx", "-x", "a/b", "a b"} {
		if err := validateAliasName(name); err == nil {
			t.Errorf("%q: expected an error", name)
		}
	}
}

func TestAliasLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions")
	}
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "lsdx")
	if err := os.WriteFile(target, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	dest, created, err := installAlias("lsx", dir, target, false)
	if err != nil || !created {
		t.Fatalf("install: %s %v %v", dest, created, err)
	}
	if to, err := filepath.EvalSymlinks(dest); err != nil || !sameFile(to, target) {
		t.Fatalf("link target=%q err=%v", to, err)
	}
	if _, created, err := installAlias("lsx", dir, target, false); err != nil || created {
		t.Fatalf("duplicate install should be idempotent: %v %v", created, err)
	}

	names, err := listAliases(dir, target)
	if err != nil || len(names) != 1 || names[0] != "lsx" {
		t.Fatalf("list=%v err=%v", names, err)
	}

	// An unrelated file blocks replacement unless --force is used.
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := installAlias("lsx", dir, target, false); err == nil {
		t.Fatal("expected a refusal to overwrite")
	}
	if _, created, err := installAlias("lsx", dir, target, true); err != nil || !created {
		t.Fatalf("forced install: %v %v", created, err)
	}

	if _, removed, err := removeAlias("lsx", dir, target, false); err != nil || !removed {
		t.Fatalf("remove: %v %v", removed, err)
	}
	if _, removed, err := removeAlias("lsx", dir, target, false); err != nil || removed {
		t.Fatalf("remove missing: %v %v", removed, err)
	}
}

func TestAliasDir(t *testing.T) {
	t.Setenv("XDG_BIN_HOME", "/tmp/bin")
	if dir, err := aliasDir(); err != nil || dir != "/tmp/bin" {
		t.Fatalf("dir=%q err=%v", dir, err)
	}
}
