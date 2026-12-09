package trash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (src string) {
	t.Helper()
	t.Setenv("LSDX_TRASH_DIR", t.TempDir())
	src = t.TempDir()
	return src
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMoveListRestore(t *testing.T) {
	src := setup(t)
	a := filepath.Join(src, "a file.txt")
	b := filepath.Join(src, "nested", "b\nfile.txt")
	writeFile(t, a, "alpha")
	writeFile(t, b, "beta")

	session, err := Move([]Candidate{{Path: a, Size: 5}, {Path: b, Size: 4}}, Meta{
		Roots: []string{src},
		Query: "ext:txt",
	})
	if err != nil {
		t.Fatal(err)
	}
	if session.Items != 2 || session.Total != 9 || session.ID == "" {
		t.Fatalf("session=%+v", session)
	}
	for _, p := range []string{a, b} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", p, err)
		}
	}

	sessions, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != session.ID {
		t.Fatalf("list=%+v", sessions)
	}

	restored, err := Restore("last")
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != session.ID || restored.Items != 2 {
		t.Fatalf("restored=%+v", restored)
	}
	for path, want := range map[string]string{a: "alpha", b: "beta"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("%s=%q want %q", path, got, want)
		}
	}
	sessions, err = List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Fatalf("session still listed: %+v", sessions)
	}
}

func TestRestoreRefusesCollision(t *testing.T) {
	src := setup(t)
	path := filepath.Join(src, "file.txt")
	writeFile(t, path, "old")

	session, err := Move([]Candidate{{Path: path, Size: 3}}, Meta{})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, "new")

	if _, err := Restore(session.ID); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("restore collision: %v", err)
	}
	// The trashed copy and the session must still be there.
	if _, err := os.Stat(filepath.Join(mustDir(t), "sessions", session.ID, "manifest.json")); err != nil {
		t.Fatalf("session removed after failed restore: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Fatalf("collision overwritten: %q %v", got, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(session.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "old" {
		t.Fatalf("restored=%q %v", got, err)
	}
}

func TestMoveRollsBackOnFailure(t *testing.T) {
	src := setup(t)
	good := filepath.Join(src, "good.txt")
	writeFile(t, good, "keep")
	missing := filepath.Join(src, "missing.txt")

	if _, err := Move([]Candidate{{Path: good, Size: 4}, {Path: missing}}, Meta{}); err == nil {
		t.Fatal("expected an error")
	}
	if got, err := os.ReadFile(good); err != nil || string(got) != "keep" {
		t.Fatalf("rollback failed: %q %v", got, err)
	}
	sessions, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Fatalf("failed session left behind: %+v", sessions)
	}
}

func TestEmpty(t *testing.T) {
	src := setup(t)
	path := filepath.Join(src, "file.txt")
	writeFile(t, path, "gone")

	if _, err := Move([]Candidate{{Path: path, Size: 4}}, Meta{}); err != nil {
		t.Fatal(err)
	}
	if err := Empty(); err != nil {
		t.Fatal(err)
	}
	sessions, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Fatalf("sessions remain after empty: %+v", sessions)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("empty should not restore the file: %v", err)
	}
}

func TestRollbackKeepsStrandedFiles(t *testing.T) {
	src := setup(t)
	original := filepath.Join(src, "gone", "file.txt")
	writeFile(t, original, "keep me")

	sessionDir := t.TempDir()
	dest := filepath.Join(sessionDir, "files", "0001-file.txt")
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, dest); err != nil {
		t.Fatal(err)
	}
	// Make the original parent disappear so rollback cannot put the file back.
	if err := os.RemoveAll(filepath.Join(src, "gone")); err != nil {
		t.Fatal(err)
	}

	stranded := rollback(sessionDir, []Entry{{
		Original: original,
		Trashed:  "files/0001-file.txt",
		Size:     7,
	}})
	if len(stranded) != 1 {
		t.Fatalf("stranded=%+v", stranded)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("rollback deleted the stranded file: %v", err)
	}
	if _, err := os.Stat(sessionDir); err != nil {
		t.Fatalf("rollback removed the session directory: %v", err)
	}
}

func TestRestoreInvalidID(t *testing.T) {
	setup(t)
	if _, err := Restore("../escape"); err == nil {
		t.Fatal("path traversal id accepted")
	}
}

func mustDir(t *testing.T) string {
	t.Helper()
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
