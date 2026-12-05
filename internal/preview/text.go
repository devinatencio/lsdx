package preview

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// TextOptions bounds a text preview. StartLine and EndLine are 1-based and
// inclusive; zero means "from the start" / "to the end".
type TextOptions struct {
	MaxBytes  int
	MaxLines  int
	StartLine int
	EndLine   int
}

// TextResult is a sanitised text preview.
type TextResult struct {
	Lines     []string
	Binary    bool
	Truncated bool
}

// ReadText reads a text preview through an os.Root anchored at rootPath.
func ReadText(rootPath, path string, opts TextOptions) (TextResult, error) {
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return TextResult{}, fmt.Errorf("outside the explorer root")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return TextResult{}, err
	}
	defer root.Close()

	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return TextResult{}, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return TextResult{}, err
	}
	if !fi.Mode().IsRegular() {
		return TextResult{}, fmt.Errorf("not a regular file")
	}
	return readTextReader(f, opts)
}

// ReadTextFile reads a text preview from an explicitly named file.
func ReadTextFile(path string, opts TextOptions) (TextResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return TextResult{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return TextResult{}, err
	}
	if !fi.Mode().IsRegular() {
		return TextResult{}, fmt.Errorf("not a regular file")
	}
	return readTextReader(f, opts)
}

func readTextReader(f io.Reader, opts TextOptions) (TextResult, error) {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 32 << 10
	}
	if opts.MaxLines <= 0 {
		opts.MaxLines = 5000
	}
	buf := make([]byte, opts.MaxBytes+1)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	truncated := n > opts.MaxBytes
	if truncated {
		buf = buf[:opts.MaxBytes]
	}
	if len(buf) == 0 {
		return TextResult{}, nil
	}

	sniff := buf
	if len(sniff) > 8192 {
		sniff = sniff[:8192]
	}
	if bytes.IndexByte(sniff, 0) >= 0 {
		return TextResult{Binary: true, Truncated: truncated}, nil
	}

	lines := strings.Split(SanitizeText(string(buf)), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	if opts.StartLine > 1 {
		if opts.StartLine-1 >= len(lines) {
			return TextResult{Truncated: truncated}, nil
		}
		lines = lines[opts.StartLine-1:]
	}
	if opts.EndLine > 0 {
		end := opts.EndLine
		if opts.StartLine > 1 {
			end -= opts.StartLine - 1
		}
		if end <= 0 {
			return TextResult{Truncated: truncated}, nil
		}
		if end < len(lines) {
			lines = lines[:end]
			truncated = true
		}
	}
	if len(lines) > opts.MaxLines {
		lines = lines[:opts.MaxLines]
		truncated = true
	}
	return TextResult{Lines: lines, Truncated: truncated}, nil
}

// SanitizeText makes untrusted file content safe to print. Escape (0x1b) is
// dropped entirely, so a file cannot emit CSI/OSC sequences and hijack the
// terminal; other C0/C1 controls become a visible dot.
func SanitizeText(s string) string {
	s = strings.ToValidUTF8(s, "�")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
			// CRLF input: keep the newline, drop the CR.
		case r == 0x1b:
			// Never pass through an escape introducer.
		case r == 0x7f:
			b.WriteRune('·')
		case r < 0x20:
			b.WriteRune('·')
		case r >= 0x80 && r <= 0x9f:
			b.WriteRune('·')
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			// Bidi overrides can visually reorder the pane.
			b.WriteRune('·')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
