package preview

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectFile(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, pngPath, 4, 4)

	pdfPath := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	textPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(textPath, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(dir, "blob")
	if err := os.WriteFile(binPath, []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]Kind{
		pngPath:  KindImage,
		pdfPath:  KindPDF,
		textPath: KindText,
		binPath:  KindBinary,
	} {
		info, err := DetectFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if info.Kind != want {
			t.Fatalf("%s: kind=%v want %v", path, info.Kind, want)
		}
	}
}
