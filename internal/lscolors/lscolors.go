// Package lscolors parses the LS_COLORS environment variable used by GNU ls.
//
// It translates the two-letter type codes (di, ln, ex, ...) and *.extension
// patterns into raw SGR prefixes. LSDX uses these only for entry names; the
// rest of the listing keeps its theme roles.
package lscolors

import (
	"path"
	"sort"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
)

// Table is a parsed LS_COLORS value.
type Table struct {
	keys     map[string]string // "di", "ln", ... -> SGR prefix
	suffixes []suffix          // ".go", ".tar.gz" -> SGR prefix, longest first
	patterns []pattern
}

type suffix struct {
	ext string
	sgr string
}

type pattern struct {
	glob string
	sgr  string
}

// FromEnv builds a table from the LS_COLORS variable. It returns nil when the
// variable is empty or contains no usable entries.
func FromEnv(getenv func(string) string) *Table {
	return Parse(getenv("LS_COLORS"))
}

// Parse parses one LS_COLORS string. An empty string yields nil.
func Parse(s string) *Table {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	t := &Table{
		keys: make(map[string]string),
	}
	for _, item := range splitUnescaped(s, ':') {
		if item == "" {
			continue
		}
		k, v, ok := splitKeyValue(item)
		if !ok {
			continue
		}
		key := unescape(k)
		sgr := sgrPrefix(unescape(v))
		switch {
		case key == "":
		case strings.HasPrefix(key, "*.") && !strings.ContainsAny(key[2:], "*?["):
			t.suffixes = append(t.suffixes, suffix{ext: strings.ToLower(key[1:]), sgr: sgr})
		case strings.HasPrefix(key, "*"):
			t.patterns = append(t.patterns, pattern{glob: key, sgr: sgr})
		default:
			t.keys[key] = sgr
		}
	}
	// Longest suffix first so ".tar.gz" wins over ".gz".
	sort.Slice(t.suffixes, func(i, j int) bool { return len(t.suffixes[i].ext) > len(t.suffixes[j].ext) })
	if len(t.keys) == 0 && len(t.suffixes) == 0 && len(t.patterns) == 0 {
		return nil
	}
	return t
}

// Lookup returns the SGR prefix for e and whether LS_COLORS classifies it.
// Regular files with no extension match fall back to the `fi` code, mirroring
// GNU ls. An empty prefix with ok=true means "explicitly uncolored".
func (t *Table) Lookup(e *entry.Entry) (string, bool) {
	if t == nil {
		return "", false
	}
	if key := kindKey(e.Kind); key != "" {
		s, ok := t.keys[key]
		return s, ok
	}
	name := strings.ToLower(e.Name)
	for _, sfx := range t.suffixes {
		if strings.HasSuffix(name, sfx.ext) {
			return sfx.sgr, true
		}
	}
	for _, p := range t.patterns {
		if ok, _ := path.Match(p.glob, e.Name); ok {
			return p.sgr, true
		}
	}
	if e.Has&entry.NeedMode != 0 && e.Meta.Mode&0o111 != 0 {
		if s, ok := t.keys["ex"]; ok {
			return s, true
		}
	}
	s, ok := t.keys["fi"]
	return s, ok
}

func kindKey(k entry.Kind) string {
	switch k {
	case entry.KindDir:
		return "di"
	case entry.KindSymlink, entry.KindExternalSymlink:
		return "ln"
	case entry.KindBrokenSymlink:
		return "or"
	case entry.KindSocket:
		return "so"
	case entry.KindFIFO:
		return "pi"
	case entry.KindDevice:
		return "bd"
	case entry.KindCharDevice:
		return "cd"
	}
	return ""
}

// sgrPrefix turns an LS_COLORS value such as "01;34" into an escape prefix.
// Values that are already escape sequences are passed through; "0"/"00" and
// empty values become an explicit no-color prefix.
func sgrPrefix(v string) string {
	if v == "" || v == "0" || v == "00" {
		return ""
	}
	if strings.HasPrefix(v, "\x1b") {
		return v
	}
	return "\x1b[" + v + "m"
}

// splitUnescaped splits s on sep while honoring backslash escapes.
func splitUnescaped(s string, sep byte) []string {
	var out []string
	var b strings.Builder
	esc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case esc:
			b.WriteByte('\\')
			b.WriteByte(c)
			esc = false
		case c == '\\':
			esc = true
		case c == sep:
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}
	if esc {
		b.WriteByte('\\')
	}
	out = append(out, b.String())
	return out
}

// splitKeyValue splits on the first unescaped '='.
func splitKeyValue(s string) (key, val string, ok bool) {
	esc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case esc:
			esc = false
		case c == '\\':
			esc = true
		case c == '=':
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

// unescape resolves the common LS_COLORS backslash escapes.
func unescape(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'e', 'E':
			b.WriteByte('\x1b')
		case 'x':
			// \xHH
			if i+2 < len(s) {
				if v, ok := hexByte(s[i+1], s[i+2]); ok {
					b.WriteByte(v)
					i += 2
					continue
				}
			}
			b.WriteString("\\x")
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '\\':
			b.WriteByte('\\')
		case ':':
			b.WriteByte(':')
		case '=':
			b.WriteByte('=')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func hexByte(a, b byte) (byte, bool) {
	ha, ok1 := hexVal(a)
	hb, ok2 := hexVal(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return ha<<4 | hb, true
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
