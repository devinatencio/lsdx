package text

import "strings"

func Spaces(n int) string {
	if n <= 0 {
		return ""
	}
	if n <= 64 {
		const pad = "                                                                "
		return pad[:n]
	}
	return strings.Repeat(" ", n)
}

// padRight pads s to w display cells.
func PadRight(s string, w int) string {
	if n := w - Width(s); n > 0 {
		return s + Spaces(n)
	}
	return s
}

// padLeft right-aligns s in w cells (for numeric columns).
func PadLeft(s string, w int) string {
	if n := w - Width(s); n > 0 {
		return Spaces(n) + s
	}
	return s
}
