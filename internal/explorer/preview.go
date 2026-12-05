package explorer

import (
	"context"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/preview"
	"github.com/devinatencio/lsdx/internal/theme"
)

// previewLoadedMsg carries a read-only text preview back to the Update loop.
type previewLoadedMsg struct {
	token     int
	path      string
	lines     []string
	binary    bool
	truncated bool
	err       error
}

// imageLoadedMsg carries a decoded, downsampled image.
type imageLoadedMsg struct {
	token int
	path  string
	img   image.Image
	err   error
	pdf   bool
}

const previewMaxLines = 5000

// syncPreview starts a preview for the current file if one is not already
// loaded (or loading). Images are decoded only on a truecolor terminal; other
// profiles get an explanatory note and can still read the metadata.
func (m *Model) syncPreview() tea.Cmd {
	n := m.current()
	if n == nil || n.e.Kind != entry.KindFile {
		m.clearPreview()
		return nil
	}
	if m.preview.requested && m.preview.path == n.path {
		return nil
	}
	if m.preview.path != "" && m.preview.path != n.path {
		m.cancelPDF()
	}
	if filetype.CategoryOf(n.e.Name) == filetype.Archive {
		return m.startArchivePreview(n)
	}
	if c := filetype.CategoryOf(n.e.Name); c == filetype.Audio || c == filetype.Video {
		return m.startMediaPreview(n)
	}
	if filetype.CategoryOf(n.e.Name) == filetype.PDF {
		if m.pdfPath != n.path {
			m.pdfPath = n.path
			m.pdfPage = 1
		}
		if m.opts.PDFPreview == PDFOff {
			m.cancelPDF()
			m.previewToken++
			m.preview = previewState{
				path: n.path, requested: true,
				note: "PDF preview disabled (preview.pdf: off)",
			}
			return m.deletePlacementCmd()
		}
		if img, ok := m.images[n.path]; ok {
			m.cancelPDF()
			m.previewToken++
			m.preview = previewState{path: n.path, requested: true, img: img}
			return m.placePreviewCmd()
		}
		m.cancelPDF()
		m.previewToken++
		token := m.previewToken
		note := ""
		switch {
		case m.style.Profile() != theme.TrueColor:
			note = "PDF preview needs a truecolor terminal"
		case m.opts.PDFPreview == PDFAuto && m.pdfTooLarge(n):
			note = "PDF · press p to preview (large file)"
		case m.opts.PDFPreview == PDFAuto:
			m.preview = previewState{path: n.path, requested: true, note: "PDF · previewing…"}
			return batchCmds(m.deletePlacementCmd(), tea.Tick(pdfAutoDebounce, func(time.Time) tea.Msg {
				return pdfAutoMsg{token: token, path: n.path}
			}))
		default:
			note = "PDF · press p to preview the first page"
		}
		m.preview = previewState{path: n.path, requested: true, note: note}
		return m.deletePlacementCmd()
	}
	if isImageName(n.e.Name) {
		if img, ok := m.images[n.path]; ok {
			m.previewToken++
			m.preview = previewState{path: n.path, requested: true, img: img}
			return m.placePreviewCmd()
		}
		if m.style.Profile() != theme.TrueColor {
			m.previewToken++
			m.preview = previewState{
				path: n.path, requested: true,
				note: "image preview needs a truecolor terminal",
			}
			return m.deletePlacementCmd()
		}
		return m.startImagePreview(n)
	}
	return m.startTextPreview(n)
}

func (m *Model) startTextPreview(n *node) tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	m.previewToken++
	token := m.previewToken
	m.preview = previewState{path: n.path, loading: true, token: token, requested: true}
	root, path, max := m.root.path, n.path, m.opts.PreviewBytes
	paneWidth := m.width * 45 / 100
	if paneWidth < 20 {
		paneWidth = 80
	}
	cmd := func() tea.Msg {
		if info, ierr := preview.DetectFile(path); ierr == nil && info.Format != "" {
			if source, _, serr := preview.ReadSourceFile(path, preview.SourceMaxBytes); serr == nil {
				var rendered string
				switch info.Format {
				case "json":
					rendered, _ = preview.FormatJSON(source)
				case "yaml":
					rendered, _ = preview.FormatYAML(source)
				case "toml":
					rendered, _ = preview.FormatTOML(source)
				case "csv":
					rendered, _ = preview.RenderCSV(source, previewMaxLines)
				case "markdown":
					rendered, _ = preview.RenderMarkdown(source, paneWidth, theme.NoColor, "minimal")
				}
				if rendered != "" {
					lines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
					truncated := false
					if len(lines) > previewMaxLines {
						lines = lines[:previewMaxLines]
						truncated = true
					}
					return previewLoadedMsg{token: token, path: path, lines: lines, truncated: truncated}
				}
			}
		}
		lines, binary, truncated, err := readPreview(root, path, max)
		return previewLoadedMsg{
			token: token, path: path, lines: lines,
			binary: binary, truncated: truncated, err: err,
		}
	}
	return batchCmds(del, cmd)
}

func (m *Model) startImagePreview(n *node) tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	m.previewToken++
	token := m.previewToken
	m.preview = previewState{path: n.path, loading: true, token: token, requested: true}
	root, path := m.root.path, n.path
	cmd := func() tea.Msg {
		img, err := loadImagePreview(root, path)
		return imageLoadedMsg{token: token, path: path, img: img, err: err}
	}
	return batchCmds(del, cmd)
}

// requestPDFPreview renders page one on demand. PDFs are not parsed while
// scrolling: an external renderer is only started when the user asks for it.
func (m *Model) requestPDFPreview() tea.Cmd {
	n := m.current()
	if n == nil || filetype.CategoryOf(n.e.Name) != filetype.PDF {
		return nil
	}
	if m.opts.PDFPreview == PDFOff {
		m.preview.note = "PDF preview disabled (preview.pdf: off)"
		return nil
	}
	if m.style.Profile() != theme.TrueColor {
		m.preview.note = "PDF preview needs a truecolor terminal"
		return nil
	}
	if m.preview.path == n.path && (m.preview.loading || m.preview.img != nil) {
		return nil
	}
	return m.startPDFPreview(n)
}

func (m *Model) pdfTooLarge(n *node) bool {
	return n.e.Has&entry.NeedSize != 0 && n.e.Meta.Size > pdfAutoMaxBytes
}

func (m *Model) cancelPDF() {
	if m.pdfCancel != nil {
		m.pdfCancel()
		m.pdfCancel = nil
	}
}

func (m *Model) startArchivePreview(n *node) tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	m.previewToken++
	token := m.previewToken
	m.preview = previewState{path: n.path, loading: true, token: token, requested: true}
	root, path := m.root.path, n.path
	cmd := func() tea.Msg {
		lines, truncated, err := preview.ArchiveLines(root, path, previewMaxLines)
		return previewLoadedMsg{token: token, path: path, lines: lines, truncated: truncated, err: err}
	}
	return batchCmds(del, cmd)
}

func (m *Model) startMediaPreview(n *node) tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	m.previewToken++
	token := m.previewToken
	m.preview = previewState{path: n.path, loading: true, token: token, requested: true}
	path := n.path
	cmd := func() tea.Msg {
		info, err := preview.ProbeMedia(context.Background(), path)
		if err != nil {
			return previewLoadedMsg{token: token, path: path, err: err}
		}
		return previewLoadedMsg{token: token, path: path, lines: preview.MediaLines(info)}
	}
	return batchCmds(del, cmd)
}

func (m *Model) startPDFPreview(n *node) tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	m.previewToken++
	token := m.previewToken
	m.preview = previewState{path: n.path, loading: true, token: token, requested: true}
	root, path := m.root.path, n.path
	page := m.pdfPage
	if page < 1 {
		page = 1
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.pdfCancel = cancel
	cmd := func() tea.Msg {
		img, err := preview.LoadPDF(ctx, root, path, page)
		return imageLoadedMsg{token: token, path: path, img: img, err: err, pdf: true}
	}
	return batchCmds(del, cmd)
}

// changePDFPage moves the current PDF preview page. It returns nil when the
// selection is not a PDF with a rendered preview.
func (m *Model) changePDFPage(delta int) tea.Cmd {
	n := m.current()
	if n == nil || filetype.CategoryOf(n.e.Name) != filetype.PDF {
		return nil
	}
	if m.preview.img == nil || m.preview.path != n.path || m.pdfPath != n.path {
		return nil
	}
	page := m.pdfPage + delta
	if page < 1 {
		return nil
	}
	m.pdfPage = page
	return m.startPDFPreview(n)
}

func (m *Model) clearPreview() tea.Cmd {
	m.cancelPDF()
	del := m.deletePlacementCmd()
	if m.preview.path != "" || m.preview.requested {
		m.previewToken++
		m.preview = previewState{}
	}
	return del
}

func (m *Model) onPreviewLoaded(msg previewLoadedMsg) tea.Cmd {
	if msg.token != m.previewToken {
		return nil // stale
	}
	del := m.deletePlacementCmd()
	m.preview.loading = false
	m.preview.path = msg.path
	m.preview.lines = msg.lines
	m.preview.binary = msg.binary
	m.preview.truncated = msg.truncated
	m.preview.err = msg.err
	m.preview.offset = 0
	return del
}

func (m *Model) onImageLoaded(msg imageLoadedMsg) tea.Cmd {
	if msg.token != m.previewToken {
		return nil
	}
	m.preview.loading = false
	if msg.err != nil {
		if msg.pdf {
			m.preview.note = "PDF preview unavailable: " + msg.err.Error()
			return nil
		}
		// PNG/JPEG/GIF are built in; anything else (SVG, WebP, corrupt files)
		// falls back to the text preview.
		if n := m.nodes[msg.path]; n != nil {
			return m.startTextPreview(n)
		}
		m.preview.note = "image preview unavailable: " + msg.err.Error()
		return nil
	}
	m.preview.img = msg.img
	m.preview.note = ""
	m.preview.offset = 0
	m.cacheImage(msg.path, msg.img)
	return m.placePreviewCmd()
}

// cacheImage keeps the last few decoded images so moving through a folder of
// screenshots does not re-decode on every visit. 1024px thumbnails are about
// 4 MiB each, so six entries cap the cache at ~24 MiB.
func (m *Model) cacheImage(path string, img image.Image) {
	const limit = 6
	if _, ok := m.images[path]; !ok {
		m.imageOrder = append(m.imageOrder, path)
	}
	m.images[path] = img
	for len(m.imageOrder) > limit {
		old := m.imageOrder[0]
		m.imageOrder = m.imageOrder[1:]
		delete(m.images, old)
	}
}

// readPreview reads at most max bytes through an os.Root anchored at the
// explorer root, so a preview can never escape the tree it is showing.
func readPreview(rootPath, path string, max int) ([]string, bool, bool, error) {
	res, err := preview.ReadText(rootPath, path, preview.TextOptions{
		MaxBytes: max,
		MaxLines: previewMaxLines,
	})
	return res.Lines, res.Binary, res.Truncated, err
}

func sanitizePreview(s string) string { return preview.SanitizeText(s) }
