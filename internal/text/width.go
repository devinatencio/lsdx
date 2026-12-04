package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text measurement is intentionally local. github.com/charmbracelet/x/ansi
// adds ~11 ms of package initialization on macOS (grapheme tables), which is
// larger than the entire startup budget for a directory lister. Everything we
// measure here is plain text: escape sequences are added by the emitter after
// layout, so no ANSI parsing is required.

// Width returns the terminal cell width of plain text.
func Width(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return slowWidth(s)
		}
	}
	return len(s)
}

func slowWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}

// runeWidth approximates wcwidth: combining marks and format characters take
// no cell, East Asian wide/fullwidth and emoji take two, everything else one.
func RuneWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x20, r >= 0x7f && r < 0xa0:
		return 0
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		return 0
	case isWide(r):
		return 2
	}
	return 1
}

// isWide covers Unicode East Asian Wide/Fullwidth blocks plus the emoji planes
// terminals render double-width.
func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f, // Hangul Jamo
		r >= 0x2e80 && r <= 0x303e, // CJK radicals, Kangxi
		r >= 0x3041 && r <= 0x33ff, // Hiragana..CJK compatibility
		r >= 0x3400 && r <= 0x4dbf, // CJK ext A
		r >= 0x4e00 && r <= 0x9fff, // CJK unified
		r >= 0xa000 && r <= 0xa4cf, // Yi
		r >= 0xac00 && r <= 0xd7a3, // Hangul syllables
		r >= 0xf900 && r <= 0xfaff, // CJK compatibility ideographs
		r >= 0xfe10 && r <= 0xfe19,
		r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60, // fullwidth forms
		r >= 0xffe0 && r <= 0xffe6,
		r >= 0x1f300 && r <= 0x1f64f, // emoji
		r >= 0x1f900 && r <= 0x1f9ff,
		r >= 0x1fa70 && r <= 0x1faff,
		r >= 0x20000 && r <= 0x3fffd: // CJK ext B+
		return true
	}
	return false
}

// Truncate shortens plain text to w cells, appending an ellipsis when it cuts.
func Truncate(s string, w int) string {
	if w <= 0 || Width(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := RuneWidth(r)
		if used+rw > w-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	b.WriteString("…")
	return b.String()
}

// TruncateLeft shortens s to w cells by dropping the beginning and keeping the
// leaf, which is what matters for deep paths.
func TruncateLeft(s string, w int) string {
	if w <= 0 || Width(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	used := Width(s)
	i := 0
	for i < len(s) && used > w-1 {
		r, size := utf8.DecodeRuneInString(s[i:])
		used -= RuneWidth(r)
		i += size
	}
	return "…" + s[i:]
}
