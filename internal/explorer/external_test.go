package explorer

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/theme"
)

func TestCheckPDFHeader(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pdf")
	if err := os.WriteFile(good, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkPDFHeader(good); err != nil {
		t.Fatalf("valid header: %v", err)
	}
	prefixed := filepath.Join(dir, "prefixed.pdf")
	if err := os.WriteFile(prefixed, []byte("junk\n%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkPDFHeader(prefixed); err != nil {
		t.Fatalf("header within first KiB: %v", err)
	}
	bad := filepath.Join(dir, "bad.pdf")
	if err := os.WriteFile(bad, []byte("not a pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkPDFHeader(bad); err == nil {
		t.Fatal("invalid header accepted")
	}
}

func TestCopyPreviewInputRefusesEscape(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy.pdf")
	if err := copyPreviewInput(root, path, dst, 1024); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "%PDF-1.4\n" {
		t.Fatalf("copy=%q err=%v", got, err)
	}
	if err := copyPreviewInput(root, "/etc/passwd", filepath.Join(t.TempDir(), "x"), 1024); err == nil {
		t.Fatal("outside path was copied")
	}
}

// makePDF builds a tiny single-page PDF with a correct xref table so system
// renderers accept it without repair.
func makePDF() []byte {
	var b bytes.Buffer
	offsets := make([]int, 6)
	obj := func(n int, body string) {
		offsets[n] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	b.WriteString("%PDF-1.4\n")
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	obj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	content := "BT /F1 24 Tf 20 100 Td (Hello PDF) Tj ET"
	obj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))

	xref := b.Len()
	b.WriteString("xref\n0 6\n")
	b.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.Bytes()
}

func TestLoadPDFPreview(t *testing.T) {
	tool := "pdftoppm"
	if runtime.GOOS == "darwin" {
		tool = "sips"
	}
	if _, err := osexec.LookPath(tool); err != nil {
		t.Skipf("%s not installed", tool)
	}
	root := t.TempDir()
	path := filepath.Join(root, "page.pdf")
	if err := os.WriteFile(path, makePDF(), 0o644); err != nil {
		t.Fatal(err)
	}
	img, err := loadPDFPreview(t.Context(), root, path)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil || img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
		t.Fatalf("bad preview bounds: %v", img.Bounds())
	}
}

func TestLoadExternalImagePreview(t *testing.T) {
	root := t.TempDir()
	pngPath := filepath.Join(root, "a.png")
	writePNG(t, pngPath, 4, 4, func(x, y int) color.RGBA {
		return color.RGBA{20, 120, 220, 255}
	})
	tiffPath := filepath.Join(root, "a.tiff")

	var cmd *osexec.Cmd
	switch runtime.GOOS {
	case "darwin":
		if _, err := osexec.LookPath("sips"); err != nil {
			t.Skip("sips not installed")
		}
		cmd = osexec.Command("sips", "-s", "format", "tiff", pngPath, "--out", tiffPath)
	default:
		bin := "magick"
		args := []string{pngPath, tiffPath}
		if _, err := osexec.LookPath(bin); err != nil {
			bin = "convert"
			if _, err := osexec.LookPath(bin); err != nil {
				t.Skip("no image converter installed")
			}
		}
		cmd = osexec.Command(bin, args...)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create tiff: %v: %s", err, out)
	}

	img, err := loadImagePreview(root, tiffPath)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil || img.Bounds().Dx() == 0 {
		t.Fatal("empty external preview")
	}
}

func TestPDFPreviewIsOnDemand(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	load(m, file("doc.pdf"))
	m.cursor = 0

	if cmd := m.syncPreview(); cmd != nil {
		t.Fatal("PDF preview must not run while scrolling")
	}
	if !strings.Contains(m.preview.note, "press p") {
		t.Fatalf("note=%q", m.preview.note)
	}
	if cmd := m.handleKey(key{name: "p"}); cmd == nil {
		t.Fatal("p should start a PDF preview")
	}
	if !m.preview.loading {
		t.Fatal("PDF preview was not marked loading")
	}
}
