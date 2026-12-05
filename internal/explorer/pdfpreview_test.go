package explorer

import (
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/theme"
)

func truecolorModel(t *testing.T) *Model {
	t.Helper()
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	return m
}

func TestParsePDFPreview(t *testing.T) {
	for in, want := range map[string]PDFPreviewMode{
		"":          PDFManual,
		"manual":    PDFManual,
		"press":     PDFManual,
		"on-demand": PDFManual,
		"AUTO":      PDFAuto,
		"off":       PDFOff,
		"none":      PDFOff,
	} {
		got, err := ParsePDFPreview(in)
		if err != nil || got != want {
			t.Errorf("ParsePDFPreview(%q)=%v,%v want %v", in, got, err, want)
		}
	}
	if _, err := ParsePDFPreview("sometimes"); err == nil {
		t.Fatal("expected an error for an unknown mode")
	}
}

func TestPDFPreviewAuto(t *testing.T) {
	m := truecolorModel(t)
	m.opts.PDFPreview = PDFAuto
	load(m, file("doc.pdf", 100))
	m.cursor = 0

	cmd := m.syncPreview()
	if cmd == nil {
		t.Fatal("auto mode should schedule a preview")
	}
	if !strings.Contains(m.preview.note, "previewing") {
		t.Fatalf("note=%q", m.preview.note)
	}
	msg := cmd()
	if _, ok := msg.(pdfAutoMsg); !ok {
		t.Fatalf("debounce message=%T", msg)
	}
	_, next := m.Update(msg)
	if !m.preview.loading {
		t.Fatal("debounced preview did not start loading")
	}
	if next == nil {
		t.Fatal("preview start returned no command")
	}
	m.cancelPDF()
}

func TestPDFPreviewAutoSkipsLargeFile(t *testing.T) {
	m := truecolorModel(t)
	m.opts.PDFPreview = PDFAuto
	load(m, file("big.pdf", pdfAutoMaxBytes+1))
	m.cursor = 0

	if cmd := m.syncPreview(); cmd != nil {
		t.Fatal("large file should not auto-preview")
	}
	if !strings.Contains(m.preview.note, "large file") {
		t.Fatalf("note=%q", m.preview.note)
	}
}

func TestPDFPageNavigation(t *testing.T) {
	m := truecolorModel(t)
	m.opts.PDFPreview = PDFManual
	load(m, file("doc.pdf"))
	m.cursor = 0
	m.preview = previewState{path: "/root/doc.pdf", requested: true, img: smallImage(8, 8)}
	m.pdfPath, m.pdfPage = "/root/doc.pdf", 1

	if cmd := m.changePDFPage(1); cmd == nil {
		t.Fatal("next page returned no command")
	}
	if m.pdfPage != 2 {
		t.Fatalf("page=%d", m.pdfPage)
	}
	if cmd := m.changePDFPage(-5); cmd != nil {
		t.Fatal("below page 1 should not navigate")
	}
	m.cancelPDF()
}

func TestPDFPreviewOff(t *testing.T) {
	m := truecolorModel(t)
	m.opts.PDFPreview = PDFOff
	load(m, file("doc.pdf", 100))
	m.cursor = 0

	m.syncPreview()
	if !strings.Contains(m.preview.note, "disabled") {
		t.Fatalf("note=%q", m.preview.note)
	}
	if cmd := m.handleKey(key{name: "p"}); cmd != nil {
		t.Fatal("p must not render when preview.pdf is off")
	}
}
