package explorer

import (
	"fmt"
	"strings"
	"time"
)

// PDFPreviewMode controls when the explorer renders a PDF first page.
type PDFPreviewMode uint8

const (
	// PDFManual shows a hint and waits for the user to press p.
	PDFManual PDFPreviewMode = iota
	// PDFAuto renders small PDFs after a short idle delay.
	PDFAuto
	// PDFOff never renders PDFs.
	PDFOff
)

const (
	pdfAutoDebounce = 200 * time.Millisecond
	pdfAutoMaxBytes = 10 << 20
)

// ParsePDFPreview parses preview.pdf, --pdf-preview and LSDX_PDF_PREVIEW.
func ParsePDFPreview(s string) (PDFPreviewMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "manual", "press", "on-demand":
		return PDFManual, nil
	case "auto":
		return PDFAuto, nil
	case "off", "disabled", "none":
		return PDFOff, nil
	}
	return PDFManual, fmt.Errorf("PDF preview mode %q (want manual, auto or off)", s)
}

func (m PDFPreviewMode) String() string {
	switch m {
	case PDFAuto:
		return "auto"
	case PDFOff:
		return "off"
	default:
		return "manual"
	}
}

// pdfAutoMsg is the debounced follow-up to selecting a PDF in auto mode.
type pdfAutoMsg struct {
	token int
	path  string
}
