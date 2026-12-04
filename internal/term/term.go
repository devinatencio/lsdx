// Package term collects terminal facts. It does not interpret them: color
// policy lives in internal/theme so that there is one place to reason about
// capability downgrade.
package term

import (
	"os"
	"strconv"

	"golang.org/x/term"
)

// Env is a snapshot of the terminal environment, gathered once at startup.
type Env struct {
	TTY         bool
	Width       int
	Height      int
	WidthSource string // ioctl, columns, default
	TERM        string
	ColorTerm   string
	TermProgram string
	VTEVersion  string
	Lang        string
	NoColor     bool
	NoIcons     bool
	LSColors    string
}

// Detect gathers terminal facts for f. Width honors COLUMNS so that pipelines
// and tests can pin a layout deterministically.
func Detect(f *os.File) Env {
	e := Env{
		TTY:         IsTTY(f),
		TERM:        os.Getenv("TERM"),
		ColorTerm:   os.Getenv("COLORTERM"),
		TermProgram: os.Getenv("TERM_PROGRAM"),
		VTEVersion:  os.Getenv("VTE_VERSION"),
		Lang:        Locale(),
		NoColor:     os.Getenv("NO_COLOR") != "",
		NoIcons:     os.Getenv("NO_ICONS") != "",
		LSColors:    os.Getenv("LS_COLORS"),
	}
	e.Width, e.Height, e.WidthSource = size(f)
	return e
}

// IsTTY reports whether f is a terminal.
func IsTTY(f *os.File) bool {
	return f != nil && term.IsTerminal(int(f.Fd()))
}

// Locale resolves the effective locale, most specific first.
func Locale() string {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func size(f *os.File) (w, h int, source string) {
	// The actual terminal wins over $COLUMNS: shells often export a stale
	// COLUMNS value, which made wide terminals render a narrow grid.
	source = "default"
	if f != nil {
		if tw, th, err := term.GetSize(int(f.Fd())); err == nil && tw > 0 {
			w, h = tw, th
			source = "ioctl"
		}
	}
	if w == 0 {
		if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 && n <= 10000 {
			w = n
			source = "columns"
		}
	}
	if w == 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return w, h, source
}
