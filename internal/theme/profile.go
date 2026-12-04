package theme

import (
	"fmt"
	"strconv"
	"strings"
)

// Profile is the color capability of the output terminal.
type Profile uint8

const (
	NoColor Profile = iota
	ANSI16
	ANSI256
	TrueColor
)

func (p Profile) String() string {
	switch p {
	case ANSI16:
		return "ansi16"
	case ANSI256:
		return "ansi256"
	case TrueColor:
		return "truecolor"
	default:
		return "none"
	}
}

// Env is the subset of the process environment that affects presentation.
type Env struct {
	TTY         bool
	TERM        string
	ColorTerm   string
	TermProgram string
	VTEVersion  string
	Lang        string
	NoColor     bool
}

// Mode is the tri-state spelling used by --color and --icons.
type Mode uint8

const (
	Auto Mode = iota
	Always
	Never
)

// ParseMode accepts auto, always, never (and "true"/"false" for convenience).
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto", "":
		return Auto, nil
	case "always", "true", "yes", "on":
		return Always, nil
	case "never", "false", "no", "off":
		return Never, nil
	}
	return Auto, fmt.Errorf("invalid mode %q (want auto, always, never)", s)
}

func (m Mode) String() string {
	switch m {
	case Always:
		return "always"
	case Never:
		return "never"
	default:
		return "auto"
	}
}

// DetectProfile resolves the color profile. Forced color implies at least
// 256 colors; unforced color requires a TTY and honors NO_COLOR.
func DetectProfile(e Env, mode Mode) Profile {
	if mode == Never || (mode == Auto && (e.NoColor || !e.TTY)) {
		return NoColor
	}
	if mode == Auto && e.TERM == "dumb" {
		return NoColor
	}
	if strings.Contains(strings.ToLower(e.ColorTerm), "truecolor") ||
		strings.Contains(strings.ToLower(e.ColorTerm), "24bit") ||
		strings.Contains(strings.ToLower(e.TERM), "direct") {
		return TrueColor
	}
	if strings.Contains(strings.ToLower(e.TERM), "256") {
		return ANSI256
	}
	if mode == Always {
		// Color was explicitly requested on a terminal we know nothing about.
		return ANSI256
	}
	return ANSI16
}

// DetectIcons decides whether to emit Nerd Font glyphs. A patched font cannot
// be detected, so "auto" means: interactive, UTF-8 locale, not a dumb or Linux
// console. Users can always force the decision.
func DetectIcons(e Env, mode Mode) bool {
	switch mode {
	case Always:
		return true
	case Never:
		return false
	}
	if !e.TTY || !isUTF8(e.Lang) {
		return false
	}
	switch strings.ToLower(e.TERM) {
	case "dumb", "linux":
		return false
	}
	return true
}

// DetectHyperlinks resolves --hyperlink. Auto is conservative: only terminals
// known to implement OSC 8 get links, so a pipe or an unknown emulator never
// receives escape sequences it might print literally.
func DetectHyperlinks(e Env, mode Mode) bool {
	switch mode {
	case Always:
		return true
	case Never:
		return false
	}
	if !e.TTY {
		return false
	}
	switch strings.ToLower(e.TERM) {
	case "", "dumb", "linux":
		return false
	}
	if e.VTEVersion != "" {
		return true
	}
	switch strings.ToLower(e.TermProgram) {
	case "iterm.app", "wezterm", "ghostty", "vscode", "hyper", "kitty":
		return true
	}
	term := strings.ToLower(e.TERM)
	for _, known := range []string{"kitty", "wezterm", "ghostty", "foot", "alacritty", "contour", "rio", "xterm-ghostty"} {
		if strings.Contains(term, known) {
			return true
		}
	}
	return false
}

func isUTF8(lang string) bool {
	l := strings.ToLower(lang)
	return strings.Contains(l, "utf-8") || strings.Contains(l, "utf8") || l == ""
}

// IsUTF8 exposes the locale heuristic for doctor output.
func IsUTF8(lang string) bool { return isUTF8(lang) }

// Style is a resolved palette: one SGR prefix per role for one profile.
type Style struct {
	profile Profile
	theme   *Theme
	prefix  map[Role]string
	icons   bool
}

// NewStyle precomputes escape sequences once. Rendering never formats colors.
func NewStyle(t *Theme, p Profile, useIcons bool) *Style {
	s := &Style{profile: p, theme: t, icons: useIcons, prefix: make(map[Role]string, len(styleRoles))}
	if p == NoColor {
		return s
	}
	for _, r := range styleRoles {
		s.prefix[r] = s.sequence(t.Color(r))
	}
	return s
}

// Theme returns the resolved theme.
func (s *Style) Theme() *Theme { return s.theme }

// Profile returns the resolved color profile.
func (s *Style) Profile() Profile { return s.profile }

// Icons reports whether glyphs are enabled.
func (s *Style) Icons() bool { return s.icons }

// Prefix returns the SGR sequence for r, or "" when color is disabled.
func (s *Style) Prefix(r Role) string { return s.prefix[r] }

// Reset returns the SGR reset sequence.
func (s *Style) Reset() string {
	if s.profile == NoColor {
		return ""
	}
	return "\x1b[0m"
}

// Paint wraps text in r's style. It is the convenience form for headers and
// low-volume output; the renderer writes prefixes directly in its hot path.
func (s *Style) Paint(r Role, text string) string {
	p := s.prefix[r]
	if p == "" {
		return text
	}
	return p + text + "\x1b[0m"
}

func (s *Style) sequence(c Color) string {
	var b strings.Builder
	b.WriteString("\x1b[")
	first := true
	for _, a := range []struct {
		attr Attr
		code string
	}{{Bold, "1"}, {Dim, "2"}, {Italic, "3"}, {Underline, "4"}} {
		if c.Attr&a.attr != 0 {
			if !first {
				b.WriteByte(';')
			}
			b.WriteString(a.code)
			first = false
		}
	}
	if !first {
		b.WriteByte(';')
	}
	switch s.profile {
	case TrueColor:
		b.WriteString("38;2;")
		b.WriteString(strconv.Itoa(int(c.R)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.G)))
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(int(c.B)))
	case ANSI256:
		b.WriteString("38;5;")
		b.WriteString(strconv.Itoa(to256(c)))
	case ANSI16:
		n := to16(c)
		if n < 8 {
			b.WriteString(strconv.Itoa(30 + n))
		} else {
			b.WriteString(strconv.Itoa(90 + n - 8))
		}
	}
	b.WriteByte('m')
	return b.String()
}

// to256 maps sRGB to the xterm 256-color palette using the standard cube plus
// grayscale ramp.
func to256(c Color) int {
	r, g, b := int(c.R), int(c.G), int(c.B)
	if r == g && g == b {
		if r > 238 {
			return 231
		}
		return 232 + (r-8)/10
	}
	q := func(v int) int {
		switch {
		case v < 48:
			return 0
		case v < 115:
			return 1
		default:
			n := (v - 35) / 40
			if n > 5 {
				n = 5
			}
			return n
		}
	}
	return 16 + 36*q(r) + 6*q(g) + q(b)
}

// base16 is the classic xterm palette used for nearest-color matching.
var base16 = [16][3]uint8{
	{0x00, 0x00, 0x00}, {0xcd, 0x00, 0x00}, {0x00, 0xcd, 0x00}, {0xcd, 0xcd, 0x00},
	{0x00, 0x00, 0xee}, {0xcd, 0x00, 0xcd}, {0x00, 0xcd, 0xcd}, {0xe5, 0xe5, 0xe5},
	{0x7f, 0x7f, 0x7f}, {0xff, 0x00, 0x00}, {0x00, 0xff, 0x00}, {0xff, 0xff, 0x00},
	{0x5c, 0x5c, 0xff}, {0xff, 0x00, 0xff}, {0x00, 0xff, 0xff}, {0xff, 0xff, 0xff},
}

func to16(c Color) int {
	best, bestDist := 0, 1<<30
	for i, p := range base16 {
		dr := int(c.R) - int(p[0])
		dg := int(c.G) - int(p[1])
		db := int(c.B) - int(p[2])
		d := 3*dr*dr + 6*dg*dg + db*db // approximate perceptual weighting
		if d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}
