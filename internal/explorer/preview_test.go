package explorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizePreview(t *testing.T) {
	in := "hi\x1b[31mred\x1b[0m\x07\x00x\u202e done\nnext\tline\r\n"
	out := sanitizePreview(in)
	if strings.Contains(out, "\x1b") {
		t.Fatalf("escape survived: %q", out)
	}
	if strings.Contains(out, "\x07") {
		t.Fatalf("bell survived: %q", out)
	}
	if strings.Contains(out, "\u202e") {
		t.Fatalf("bidi override survived: %q", out)
	}
	if !strings.Contains(out, "hi[31mred") {
		t.Fatalf("text mangled: %q", out)
	}
	if !strings.Contains(out, "done\nnext\tline\n") {
		t.Fatalf("newline/tab handling: %q", out)
	}
	if !strings.Contains(out, "·") {
		t.Fatalf("controls should be visible dots: %q", out)
	}
}

func TestReadPreview(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, binary, truncated, err := readPreview(root, path, 32<<10)
	if err != nil || binary || truncated {
		t.Fatalf("err=%v binary=%v truncated=%v", err, binary, truncated)
	}
	if len(lines) != 2 || lines[0] != "hello" || lines[1] != "world" {
		t.Fatalf("lines=%q", lines)
	}
}

func TestReadPreviewBinary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "bin")
	if err := os.WriteFile(path, []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, binary, _, err := readPreview(root, path, 32<<10)
	if err != nil || !binary || len(lines) != 0 {
		t.Fatalf("binary=%v lines=%d err=%v", binary, len(lines), err)
	}
}

func TestReadPreviewTruncates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "big.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 100)), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, _, truncated, err := readPreview(root, path, 10)
	if err != nil || !truncated {
		t.Fatalf("truncated=%v err=%v", truncated, err)
	}
	if got := len(lines[0]); got != 10 {
		t.Fatalf("line length=%d", got)
	}
}

func TestReadPreviewStripsEscapes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "evil.txt")
	body := "safe\x1b]52;c;aGFjaw==\x07tail\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	lines, _, _, err := readPreview(root, path, 32<<10)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "\x1b") || strings.Contains(joined, "\x07") {
		t.Fatalf("terminal control survived: %q", joined)
	}
}

func TestReadPreviewRefusesOutsideRoot(t *testing.T) {
	root := t.TempDir()
	if _, _, _, err := readPreview(root, "/etc/passwd", 1024); err == nil {
		t.Fatal("expected an error for a path outside the root")
	}
}

func TestReadPreviewRefusesSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, _, err := readPreview(root, link, 1024); err == nil {
		t.Fatal("symlink escaping the root should be refused")
	}
}

func TestReadPreviewDirectory(t *testing.T) {
	root := t.TempDir()
	if _, _, _, err := readPreview(root, root, 1024); err == nil {
		t.Fatal("directory preview should fail")
	}
}
