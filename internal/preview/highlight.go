package preview

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	chroma "github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/devinatencio/lsdx/internal/theme"
)

// SourceMaxBytes is the default cap for syntax-highlighted source. Lexing a
// huge file is expensive and rarely useful in a preview.
const SourceMaxBytes = 4 << 20

// ReadSourceFile reads up to max bytes of a regular file.
func ReadSourceFile(path string, max int) (string, bool, error) {
	if max <= 0 {
		max = SourceMaxBytes
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", false, err
	}
	if !fi.Mode().IsRegular() {
		return "", false, fmt.Errorf("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	buf := make([]byte, max+1)
	n, _ := ioReadFull(f, buf)
	buf = buf[:n]
	truncated := n > max
	if truncated {
		buf = buf[:max]
	}
	return string(buf), truncated, nil
}

// Highlight tokenises source and returns ANSI terminal output. A missing
// lexer or style falls back to the sanitised source.
func Highlight(source, filename string, profile theme.Profile, themeName string, start, end, maxLines int) string {
	if profile == theme.NoColor || strings.ContainsRune(source, 0) {
		return HighlightPlain(source, start, end, maxLines)
	}
	lexer := lexers.Match(filename)
	if lexer == nil {
		lexer = lexers.Analyse(source)
	}
	if lexer == nil {
		return HighlightPlain(source, start, end, maxLines)
	}
	lexer = chroma.Coalesce(lexer)

	style := styles.Get(styleForTheme(themeName))
	if style == nil {
		style = styles.Fallback
	}
	formatterName := "terminal16m"
	if profile == theme.ANSI256 {
		formatterName = "terminal256"
	}
	formatter := formatters.Get(formatterName)
	if formatter == nil {
		formatter = formatters.TTY16m
	}
	var buf bytes.Buffer
	it, err := lexer.Tokenise(nil, source)
	if err != nil {
		return HighlightPlain(source, start, end, maxLines)
	}
	if err := formatter.Format(&buf, style, it); err != nil {
		return HighlightPlain(source, start, end, maxLines)
	}
	out := SanitizeANSI(buf.String())
	return sliceANSI(out, start, end, maxLines)
}

// HighlightPlain sanitises and slices source without syntax colour.
func HighlightPlain(source string, start, end, maxLines int) string {
	lines := strings.Split(SanitizeText(source), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(selectLines(lines, start, end, maxLines), "\n")
}

// SelectLines applies a 1-based inclusive range and max-line cap.
func SelectLines(lines []string, start, end, maxLines int) []string {
	return selectLines(lines, start, end, maxLines)
}

func selectLines(lines []string, start, end, maxLines int) []string {
	if start > 0 {
		if start-1 >= len(lines) {
			return nil
		}
		lines = lines[start-1:]
	}
	if end > 0 {
		e := end
		if start > 0 {
			e -= start - 1
		}
		if e <= 0 {
			return nil
		}
		if e < len(lines) {
			lines = lines[:e]
		}
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return lines
}

// sliceANSI applies a line range to already-coloured output. Each selected
// line starts with a reset so a truncated multi-line token cannot leak colour
// into the next line.
func sliceANSI(s string, start, end, maxLines int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	lines = selectLines(lines, start, end, maxLines)
	for i, line := range lines {
		lines[i] = "\x1b[0m" + line + "\x1b[0m"
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func styleForTheme(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "tokyo-night":
		return "tokyonight-night"
	case "carbon":
		return "native"
	case "cyberpunk":
		return "monokai"
	case "dracula":
		return "dracula"
	case "catppuccin":
		return "catppuccin-mocha"
	case "minimal", "paper":
		return "github"
	case "gruvbox-dark":
		return "gruvbox"
	case "nord":
		return "nord"
	case "solarized-dark":
		return "solarized-dark"
	default:
		return "tokyonight-night"
	}
}

func ioReadFull(f *os.File, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := f.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
