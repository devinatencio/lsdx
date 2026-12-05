package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// PDFMaxBytes bounds the copy handed to an external PDF renderer.
	PDFMaxBytes = 48 << 20
	// ExternalTimeout is generous for one page but short enough that a wedged
	// file provider cannot freeze the UI.
	ExternalTimeout = 4 * time.Second
)

// LoadPDF copies the PDF through an os.Root anchored at rootPath, verifies its
// header and asks an external renderer for one page.
func LoadPDF(ctx context.Context, rootPath, path string, page int) (image.Image, error) {
	dir, err := os.MkdirTemp("", "lsdx-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "input.pdf")
	if err := CopyFile(rootPath, path, input, PDFMaxBytes); err != nil {
		return nil, err
	}
	return loadPDFFromCopy(ctx, input, dir, page)
}

// LoadPDFFile is LoadPDF for a path the caller named explicitly.
func LoadPDFFile(ctx context.Context, path string, page int) (image.Image, error) {
	dir, err := os.MkdirTemp("", "lsdx-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "input.pdf")
	if err := copyFilePath(path, input, PDFMaxBytes); err != nil {
		return nil, err
	}
	return loadPDFFromCopy(ctx, input, dir, page)
}

func loadPDFFromCopy(ctx context.Context, input, dir string, page int) (image.Image, error) {
	if err := CheckPDFHeader(input); err != nil {
		return nil, err
	}
	out, err := renderPDF(ctx, input, dir, page)
	if err != nil {
		return nil, err
	}
	return DecodeImageFile(out)
}

func CheckPDFHeader(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// The PDF spec permits leading bytes before %PDF- (within the first KiB).
	buf := make([]byte, 1024)
	n, _ := io.ReadFull(f, buf)
	if !bytes.Contains(buf[:n], []byte("%PDF-")) {
		return fmt.Errorf("not a PDF")
	}
	return nil
}

// CopyFile opens path through an os.Root anchored at rootPath, checks that it
// is a regular file within max, and copies it to dst.
func CopyFile(rootPath, path, dst string, max int64) error {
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
	return copyReader(f, dst, max)
}

func copyFilePath(path, dst string, max int64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return copyReader(f, dst, max)
}

func copyReader(f *os.File, dst string, max int64) error {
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

// renderPDF tries native macOS first for page one, then poppler/mupdf. Page
// selection requires poppler or mutool because sips/qlmanage only thumbnail
// the first page.
func renderPDF(ctx context.Context, input, dir string, page int) (string, error) {
	if page < 1 {
		page = 1
	}
	var attempts []externalAttempt
	add := func(tool, out string, args ...string) {
		attempts = append(attempts, externalAttempt{tool: tool, out: out, args: args})
	}

	if runtime.GOOS == "darwin" && page == 1 {
		sipsOut := filepath.Join(dir, "sips.png")
		add("sips", sipsOut, "-s", "format", "png", input, "--out", sipsOut)
		add("qlmanage", input+".png", "-t", "-s", "1400", "-o", dir, input)
	}
	pageArg := strconv.Itoa(page)
	pdftoppmOut := filepath.Join(dir, "pdftoppm.png")
	add("pdftoppm", pdftoppmOut,
		"-png", "-f", pageArg, "-l", pageArg, "-singlefile", "-scale-to", "1400",
		input, filepath.Join(dir, "pdftoppm"))
	pdftocairoOut := filepath.Join(dir, "pdftocairo.png")
	add("pdftocairo", pdftocairoOut,
		"-png", "-f", pageArg, "-l", pageArg, "-singlefile", "-scale-to", "1400",
		input, filepath.Join(dir, "pdftocairo"))
	mutoolOut := filepath.Join(dir, "mutool.png")
	add("mutool", mutoolOut, "draw", "-o", mutoolOut, "-r", "144", input, pageArg)

	var lastErr error
	found := false
	for _, a := range attempts {
		if _, err := exec.LookPath(a.tool); err != nil {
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
		if page > 1 {
			return "", errors.New("PDF page selection needs pdftoppm (poppler) or mutool")
		}
		return "", errors.New("PDF preview needs sips/qlmanage (macOS) or pdftoppm (poppler)")
	}
	if lastErr == nil {
		lastErr = errors.New("PDF preview failed")
	}
	return "", lastErr
}

// convertImage rasterizes the first frame of an image with a system converter.
func convertImage(input, output string) error {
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
		if _, err := exec.LookPath(a.tool); err != nil {
			continue
		}
		found = true
		if err := runExternal(context.Background(), a.tool, a.args...); err != nil {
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
	path, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, ExternalTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	configureProcess(cmd)
	cmd.WaitDelay = time.Second
	var stderr cappedBuffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out after %s", name, ExternalTimeout)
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
