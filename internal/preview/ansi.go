package preview

import (
	"strings"
	"unicode/utf8"
)

// SanitizeANSI keeps SGR colour sequences and drops every other escape or
// control sequence. It is used for output from external highlighters, which
// may otherwise forward OSC/CSI sequences from a hostile file.
func SanitizeANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == '[' {
				j := i + 2
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
				if j < len(s) && s[j] == 'm' {
					b.WriteString(s[i : j+1])
				}
				i = j + 1
				continue
			}
			// Drop OSC/DCS and any other escape sequence introducer.
			if i+1 < len(s) && (s[i+1] == ']' || s[i+1] == 'P' || s[i+1] == '^' || s[i+1] == '_') {
				j := i + 2
				for j < len(s) {
					if s[j] == 0x07 {
						j++
						break
					}
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						j += 2
						break
					}
					j++
				}
				i = j
				continue
			}
			i++
			if i < len(s) {
				i++
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
		case r == 0x7f:
			b.WriteRune('·')
		case r < 0x20:
			b.WriteRune('·')
		case r >= 0x80 && r <= 0x9f:
			b.WriteRune('·')
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			b.WriteRune('·')
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}
