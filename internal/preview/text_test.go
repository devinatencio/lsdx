package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadTextFileRange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ReadTextFile(path, TextOptions{StartLine: 2, EndLine: 3, MaxLines: 10, MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 2 || res.Lines[0] != "two" || res.Lines[1] != "three" {
		t.Fatalf("lines=%q", res.Lines)
	}
	if res.Binary {
		t.Fatal("text marked binary")
	}
}

func TestReadTextFileMaxLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("1\n2\n3\n4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ReadTextFile(path, TextOptions{MaxLines: 2, MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 2 || !res.Truncated {
		t.Fatalf("lines=%d truncated=%v", len(res.Lines), res.Truncated)
	}
}

func TestReadTextFileBinary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bin")
	if err := os.WriteFile(path, []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ReadTextFile(path, TextOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Binary || len(res.Lines) != 0 {
		t.Fatalf("binary=%v lines=%d", res.Binary, len(res.Lines))
	}
}

func TestReadTextRefusesEscape(t *testing.T) {
	root := t.TempDir()
	if _, err := ReadText(root, "/etc/passwd", TextOptions{}); err == nil {
		t.Fatal("outside path accepted")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink("/etc/passwd", link); err == nil {
		if _, err := ReadText(root, link, TextOptions{}); err == nil {
			t.Fatal("symlink escape accepted")
		}
	}
}

func TestSanitizeText(t *testing.T) {
	in := "hi\x1b[31mred\x1b[0m\x07\x00x\u202e done\nnext\tline\r\n"
	out := SanitizeText(in)
	if strings.Contains(out, "\x1b") || strings.Contains(out, "\x07") || strings.Contains(out, "\u202e") {
		t.Fatalf("control survived: %q", out)
	}
	if !strings.Contains(out, "done\nnext\tline\n") {
		t.Fatalf("text mangled: %q", out)
	}
}

func TestSanitizeANSI(t *testing.T) {
	in := "\x1b[31mred\x1b[0m \x1b]8;;https://x\x07link\x1b]8;;\x07\x07"
	out := SanitizeANSI(in)
	if !strings.Contains(out, "\x1b[31m") || !strings.Contains(out, "\x1b[0m") {
		t.Fatalf("SGR missing: %q", out)
	}
	if strings.Contains(out, "]8") || strings.Contains(out, "\x07") {
		t.Fatalf("OSC survived: %q", out)
	}
	if !strings.Contains(out, "red") || !strings.Contains(out, "link") {
		t.Fatalf("text missing: %q", out)
	}
}
