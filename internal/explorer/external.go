package explorer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// pdfMaxBytes bounds the copy handed to an external PDF renderer. The
	// explorer only ever renders page one, so a huge file buys nothing.
	pdfMaxBytes = 48 << 20
	// externalTimeout is generous for one page but short enough that a wedged
	// file provider cannot freeze the TUI.
	externalTimeout = 4 * time.Second
)

// loadPDFPreview copies the PDF through the explorer's os.Root, verifies its
// header and asks an external renderer for a first-page PNG.
func loadPDFPreview(ctx context.Context, rootPath, path string) (image.Image, error) {
	dir, err := os.MkdirTemp("", "lsdx-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "input.pdf")
	if err := copyPreviewInput(rootPath, path, input, pdfMaxBytes); err != nil {
		return nil, err
	}
	if err := checkPDFHeader(input); err != nil {
		return nil, err
	}
	out, err := renderPDF(ctx, input, dir)
	if err != nil {
		return nil, err
	}
	return decodePreviewImage(out)
}

// loadExternalImagePreview is the fallback for image formats the Go standard
// library cannot decode (HEIC, WebP, TIFF, SVG, camera RAW, ...). It converts
// one frame to PNG with a system tool and then feeds the normal preview path.
func loadExternalImagePreview(rootPath, path string) (image.Image, error) {
	dir, err := os.MkdirTemp("", "lsdx-img-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		ext = ".img"
	}
	input := filepath.Join(dir, "input"+ext)
	if err := copyPreviewInput(rootPath, path, input, imageMaxBytes); err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "preview.png")
	if err := convertImage(context.Background(), input, out); err != nil {
		return nil, err
	}
	return decodePreviewImage(out)
}

func checkPDFHeader(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// The PDF spec permits leading bytes before %PDF- (within the first
	// kilobyte); accept the magic anywhere in that window.
	buf := make([]byte, 1024)
	n, _ := io.ReadFull(f, buf)
	if !bytes.Contains(buf[:n], []byte("%PDF-")) {
		return fmt.Errorf("not a PDF")
	}
	return nil
}

// copyPreviewInput opens path through an os.Root anchored at rootPath, checks
// that it is a regular file within the size limit, and copies it to dst. The
// renderer therefore never receives a path that could escape the explorer root.
func copyPreviewInput(rootPath, path, dst string, max int64) error {
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("outside the explorer root")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}
	defer root.Close()

	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	if fi.Size() > max {
		return fmt.Errorf("file too large (%s)", humanBytes(fi.Size()))
	}

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(f, max+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > max {
		return fmt.Errorf("file too large")
	}
	return nil
}

type externalAttempt struct {
	tool string
	out  string
	args []string
}

// renderPDF tries native macOS first, then common poppler/mupdf tools. A tool
// that exists but fails (encrypted PDF, unsupported feature) falls through to
// the next one so one broken renderer does not disable the feature.
func renderPDF(ctx context.Context, input, dir string) (string, error) {
	var attempts []externalAttempt
	add := func(tool, out string, args ...string) {
		attempts = append(attempts, externalAttempt{tool: tool, out: out, args: args})
	}

	if runtime.GOOS == "darwin" {
		sipsOut := filepath.Join(dir, "sips.png")
		add("sips", sipsOut, "-s", "format", "png", input, "--out", sipsOut)
		add("qlmanage", input+".png", "-t", "-s", "1400", "-o", dir, input)
	}
	pdftoppmOut := filepath.Join(dir, "pdftoppm.png")
	add("pdftoppm", pdftoppmOut,
		"-png", "-f", "1", "-l", "1", "-singlefile", "-scale-to", "1400",
		input, filepath.Join(dir, "pdftoppm"))
	pdftocairoOut := filepath.Join(dir, "pdftocairo.png")
	add("pdftocairo", pdftocairoOut,
		"-png", "-f", "1", "-l", "1", "-singlefile", "-scale-to", "1400",
		input, filepath.Join(dir, "pdftocairo"))
	mutoolOut := filepath.Join(dir, "mutool.png")
	add("mutool", mutoolOut, "draw", "-o", mutoolOut, "-r", "144", input, "1")

	var lastErr error
	found := false
	for _, a := range attempts {
		if _, err := osexec.LookPath(a.tool); err != nil {
			continue
		}
		found = true
		if err := runExternal(ctx, a.tool, a.args...); err != nil {
			lastErr = err
			continue
		}
		if fi, err := os.Stat(a.out); err == nil && fi.Size() > 0 {
			return a.out, nil
		}
		lastErr = fmt.Errorf("%s produced no output", a.tool)
	}
	if !found {
		return "", errors.New("PDF preview needs sips/qlmanage (macOS) or pdftoppm (poppler)")
	}
	if lastErr == nil {
		lastErr = errors.New("PDF preview failed")
	}
	return "", lastErr
}

// convertImage rasterizes the first frame of an image with whichever system
// converter is available. On macOS sips covers HEIC, TIFF, BMP and most other
// formats; ImageMagick and rsvg-convert fill in on Linux.
func convertImage(ctx context.Context, input, output string) error {
	var attempts []externalAttempt
	add := func(tool string, args ...string) {
		attempts = append(attempts, externalAttempt{tool: tool, out: output, args: args})
	}

	if runtime.GOOS == "darwin" {
		add("sips", "-s", "format", "png", input, "--out", output)
	}
	add("rsvg-convert", "-o", output, input)
	add("heif-convert", input, output)
	add("dwebp", input, "-o", output)
	add("magick", input+"[0]", "-resize", "1600x1600>", output)
	add("convert", input+"[0]", "-resize", "1600x1600>", output)

	var lastErr error
	found := false
	for _, a := range attempts {
		if _, err := osexec.LookPath(a.tool); err != nil {
			continue
		}
		found = true
		if err := runExternal(ctx, a.tool, a.args...); err != nil {
			lastErr = err
			continue
		}
		if fi, err := os.Stat(output); err == nil && fi.Size() > 0 {
			return nil
		}
		lastErr = fmt.Errorf("%s produced no output", a.tool)
	}
	if !found {
		return errors.New("image preview needs sips (macOS), ImageMagick, rsvg-convert or dwebp")
	}
	if lastErr == nil {
		lastErr = errors.New("image preview failed")
	}
	return lastErr
}

func runExternal(parent context.Context, name string, args ...string) error {
	path, err := osexec.LookPath(name)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, externalTimeout)
	defer cancel()

	cmd := osexec.CommandContext(ctx, path, args...)
	configureProcess(cmd)
	cmd.WaitDelay = time.Second
	var stderr cappedBuffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out after %s", name, externalTimeout)
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%s: %v: %s", name, runErr, msg)
		}
		return fmt.Errorf("%s: %w", name, runErr)
	}
	return nil
}

// cappedBuffer keeps renderer diagnostics small; stderr is untrusted output.
type cappedBuffer struct {
	buf bytes.Buffer
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	const max = 4096
	n := len(p)
	if b.buf.Len() < max {
		room := max - b.buf.Len()
		if len(p) > room {
			p = p[:room]
		}
		b.buf.Write(p)
	}
	return n, nil
}

func (b *cappedBuffer) String() string { return b.buf.String() }
