package term

import (
	"os"
	"testing"
)

func TestDetectWithoutTTY(t *testing.T) {
	t.Setenv("COLUMNS", "132")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	env := Detect(nil)
	if env.TTY {
		t.Fatal("nil file cannot be a TTY")
	}
	if env.Width != 132 {
		t.Fatalf("width=%d want 132", env.Width)
	}
	if env.TERM != "xterm-256color" || env.ColorTerm != "truecolor" || env.NoColor {
		t.Fatalf("env=%+v", env)
	}
}

func TestWidthFallsBack(t *testing.T) {
	t.Setenv("COLUMNS", "")
	if w, _, _ := size(nil); w != 80 {
		t.Fatalf("width=%d want 80", w)
	}
	t.Setenv("COLUMNS", "not-a-number")
	if w, _, _ := size(nil); w != 80 {
		t.Fatalf("invalid COLUMNS: width=%d", w)
	}
	t.Setenv("COLUMNS", "-5")
	if w, _, _ := size(nil); w != 80 {
		t.Fatalf("negative COLUMNS: width=%d", w)
	}
}

func TestLocalePrecedence(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_CTYPE", "en_GB.UTF-8")
	t.Setenv("LANG", "C")
	if got := Locale(); got != "en_GB.UTF-8" {
		t.Fatalf("locale=%q", got)
	}
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if got := Locale(); got != "ja_JP.UTF-8" {
		t.Fatalf("LC_ALL should win, got %q", got)
	}
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_CTYPE", "")
	t.Setenv("LANG", "de_DE.UTF-8")
	if got := Locale(); got != "de_DE.UTF-8" {
		t.Fatalf("LANG fallback=%q", got)
	}
}

func TestNoColorAndIsTTY(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	env := Detect(os.Stdout)
	if !env.NoColor {
		t.Fatal("NO_COLOR not detected")
	}
	if IsTTY(nil) {
		t.Fatal("nil must not be a TTY")
	}
}

func TestWidthNamed(t *testing.T) {
	t.Setenv("COLUMNS", "100")
	if _, h, _ := size(nil); h != 24 {
		t.Fatalf("default height=%d", h)
	}
}

func TestParseWindowSize(t *testing.T) {
	w, h, ok := parseWindowSize([]byte("\x1b[8;40;120t"))
	if !ok || w != 120 || h != 40 {
		t.Fatalf("w=%d h=%d ok=%v", w, h, ok)
	}
	if _, _, ok := parseWindowSize([]byte("nope")); ok {
		t.Fatal("bad response parsed")
	}
}
