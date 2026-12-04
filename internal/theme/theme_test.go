package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestBuiltinsLoadAndValidate(t *testing.T) {
	all := All()
	if len(all) < 10 {
		t.Fatalf("expected 10 built-in themes, got %d", len(all))
	}
	if all[0].ID != Default {
		t.Fatalf("default theme should sort first, got %q", all[0].ID)
	}
	for _, th := range all {
		if th.Name == "" || th.Description == "" {
			t.Errorf("theme %q lacks metadata", th.ID)
		}
		for _, r := range requiredRoles {
			if _, ok := th.Roles[r]; !ok {
				t.Errorf("theme %q missing role %q", th.ID, r)
			}
		}
	}
}

func TestGetAcceptsSlugAndDisplayName(t *testing.T) {
	for _, name := range []string{"tokyo-night", "Tokyo Night", "TOKYO-NIGHT", "  tokyo night  "} {
		th, err := Get(name)
		if err != nil {
			t.Fatalf("Get(%q): %v", name, err)
		}
		if th.ID != "tokyo-night" {
			t.Fatalf("Get(%q) resolved to %q", name, th.ID)
		}
	}
	if _, err := Get("nope"); err == nil {
		t.Fatal("expected error for unknown theme")
	}
}

func TestDetectProfile(t *testing.T) {
	cases := []struct {
		name string
		env  Env
		mode Mode
		want Profile
	}{
		{"pipe", Env{TTY: false}, Auto, NoColor},
		{"no-color-env", Env{TTY: true, NoColor: true, TERM: "xterm-256color"}, Auto, NoColor},
		{"dumb", Env{TTY: true, TERM: "dumb"}, Auto, NoColor},
		{"256", Env{TTY: true, TERM: "xterm-256color"}, Auto, ANSI256},
		{"truecolor", Env{TTY: true, TERM: "xterm-256color", ColorTerm: "truecolor"}, Auto, TrueColor},
		{"16", Env{TTY: true, TERM: "xterm"}, Auto, ANSI16},
		{"forced-pipe", Env{TTY: false, TERM: "xterm"}, Always, ANSI256},
		{"forced-truecolor-pipe", Env{TTY: false, ColorTerm: "24bit"}, Always, TrueColor},
		{"never", Env{TTY: true, ColorTerm: "truecolor"}, Never, NoColor},
	}
	for _, tc := range cases {
		if got := DetectProfile(tc.env, tc.mode); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestDetectIcons(t *testing.T) {
	utf8 := "en_US.UTF-8"
	cases := []struct {
		name string
		env  Env
		mode Mode
		want bool
	}{
		{"auto-tty", Env{TTY: true, TERM: "xterm-256color", Lang: utf8}, Auto, true},
		{"auto-pipe", Env{TTY: false, Lang: utf8}, Auto, false},
		{"auto-c-locale", Env{TTY: true, TERM: "xterm", Lang: "C"}, Auto, false},
		{"auto-linux-console", Env{TTY: true, TERM: "linux", Lang: utf8}, Auto, false},
		{"always", Env{TTY: false, Lang: "C"}, Always, true},
		{"never", Env{TTY: true, Lang: utf8}, Never, false},
	}
	for _, tc := range cases {
		if got := DetectIcons(tc.env, tc.mode); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestSequenceTrueColor(t *testing.T) {
	th, err := Get(Default)
	if err != nil {
		t.Fatal(err)
	}
	st := NewStyle(th, TrueColor, false)
	if got, want := st.Prefix(RoleDir), "\x1b[1;38;2;122;162;247m"; got != want {
		t.Errorf("dir prefix=%q want %q", got, want)
	}
	if got := st.Paint(RoleDir, "src"); got != "\x1b[1;38;2;122;162;247msrc\x1b[0m" {
		t.Errorf("Paint=%q", got)
	}
	if st.Reset() != "\x1b[0m" {
		t.Errorf("Reset=%q", st.Reset())
	}
}

func TestNoColorIsSilent(t *testing.T) {
	th, _ := Get(Default)
	st := NewStyle(th, NoColor, true)
	if got := st.Prefix(RoleDir); got != "" {
		t.Errorf("prefix should be empty, got %q", got)
	}
	if got := st.Paint(RoleDir, "src"); got != "src" {
		t.Errorf("Paint=%q", got)
	}
	if got := st.Reset(); got != "" {
		t.Errorf("Reset=%q", got)
	}
}

func TestColorDowngrade(t *testing.T) {
	for _, tc := range []struct {
		c    Color
		c256 int
		c16  int
	}{
		{Color{R: 255, G: 0, B: 0}, 196, 9},
		{Color{R: 0, G: 0, B: 0}, 232, 0},
		{Color{R: 255, G: 255, B: 255}, 231, 15},
		{Color{R: 128, G: 128, B: 128}, 244, 8},
		{Color{R: 0, G: 205, B: 0}, 40, 2},
	} {
		if got := to256(tc.c); got != tc.c256 {
			t.Errorf("to256(%v)=%d want %d", tc.c.Hex(), got, tc.c256)
		}
		if got := to16(tc.c); got != tc.c16 {
			t.Errorf("to16(%v)=%d want %d", tc.c.Hex(), got, tc.c16)
		}
	}
	st := NewStyle(mustTheme(t), ANSI16, false)
	if got := st.Prefix(RoleFile); !strings.HasPrefix(got, "\x1b[") || !strings.HasSuffix(got, "m") {
		t.Errorf("bad 16-color sequence %q", got)
	}
}

func TestParseMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Mode
		err  bool
	}{
		{"auto", Auto, false},
		{"ALWAYS", Always, false},
		{"never", Never, false},
		{"yes", Always, false},
		{"off", Never, false},
		{"sometimes", Auto, true},
	} {
		got, err := ParseMode(tc.in)
		if (err != nil) != tc.err {
			t.Errorf("ParseMode(%q) err=%v want err=%v", tc.in, err, tc.err)
			continue
		}
		if !tc.err && got != tc.want {
			t.Errorf("ParseMode(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}

func TestColorParse(t *testing.T) {
	var c Color
	if err := c.UnmarshalYAML(scalar("#7aa2f7 bold")); err != nil {
		t.Fatal(err)
	}
	if c.Hex() != "#7aa2f7" || c.Attr&Bold == 0 {
		t.Fatalf("parsed %+v", c)
	}
	if err := c.UnmarshalYAML(scalar("blue")); err == nil {
		t.Fatal("expected error for non-hex color")
	}
	if err := c.UnmarshalYAML(scalar("#123456 sparkle")); err == nil {
		t.Fatal("expected error for unknown attribute")
	}
}

func TestDetectHyperlinks(t *testing.T) {
	base := Env{TTY: true, TERM: "xterm-256color"}
	if DetectHyperlinks(base, Auto) {
		t.Fatal("plain xterm should not be auto-enabled")
	}
	if !DetectHyperlinks(Env{TTY: true, TERM: "xterm-256color", TermProgram: "iTerm.app"}, Auto) {
		t.Fatal("iTerm2 should auto-enable")
	}
	if !DetectHyperlinks(Env{TTY: true, TERM: "xterm-256color", VTEVersion: "7000"}, Auto) {
		t.Fatal("VTE should auto-enable")
	}
	if DetectHyperlinks(Env{TTY: false, TERM: "xterm-kitty"}, Auto) {
		t.Fatal("pipes must not get links")
	}
	if !DetectHyperlinks(Env{TTY: false, TERM: "dumb"}, Always) {
		t.Fatal("always must override the terminal check")
	}
	if DetectHyperlinks(Env{TTY: true, TERM: "xterm-kitty"}, Never) {
		t.Fatal("never must win")
	}
}

func TestCustomThemeLoading(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	themeDir := filepath.Join(dir, "lsdx", "themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := themeFS.ReadFile("themes/minimal.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(themeDir, "mytheme.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	th, err := Get("mytheme")
	if err != nil {
		t.Fatal(err)
	}
	if !th.Custom || th.ID != "mytheme" || th.Color(RoleFile).Hex() == "" {
		t.Fatalf("custom theme=%+v", th)
	}
	th, err = Get(path)
	if err != nil || !th.Custom {
		t.Fatalf("path lookup: %+v %v", th, err)
	}

	loaded, errs := LoadDir(themeDir)
	if len(loaded) != 1 || len(errs) != 0 {
		t.Fatalf("LoadDir=%d errs=%v", len(loaded), errs)
	}
	display, errs := Display(themeDir)
	if len(errs) != 0 {
		t.Fatalf("Display errs=%v", errs)
	}
	found := false
	for _, t := range display {
		if t.ID == "mytheme" && t.Custom {
			found = true
		}
	}
	if !found {
		t.Fatal("custom theme missing from Display")
	}
}

func TestCustomThemeOverridesBuiltin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	themeDir := filepath.Join(dir, "lsdx", "themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := themeFS.ReadFile("themes/minimal.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, Default+".yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := Get(Default)
	if err != nil {
		t.Fatal(err)
	}
	if !th.Custom {
		t.Fatal("user theme should override the built-in with the same id")
	}
}

func TestInvalidThemeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.yaml")
	if err := os.WriteFile(path, []byte("name: Broken\nroles:\n  file: \"#ffffff\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("missing roles should fail")
	}
	if err := os.WriteFile(path, []byte("name: Broken\nunknown: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("unknown keys should fail")
	}
}

func TestOptionalRoleFallback(t *testing.T) {
	file := Color{R: 1, G: 2, B: 3}
	dir := Color{R: 4, G: 5, B: 6}
	th := &Theme{Roles: map[Role]Color{RoleFile: file, RoleDir: dir}}
	for _, r := range optionalRoles {
		want := file
		if r == RoleDirType {
			want = dir
		}
		if got := th.Color(r).Hex(); got != want.Hex() {
			t.Errorf("%s fallback=%s want %s", r, got, want.Hex())
		}
	}
	built := mustTheme(t)
	if built.Color(RoleCode).Hex() == built.Color(RoleFile).Hex() {
		t.Fatal("built-in theme should define a code color")
	}
	if built.Color(RoleDirType).Hex() != built.Color(RoleDir).Hex() {
		t.Fatal("built-in theme should align dir_type with dir so directory names match the leading `d`")
	}
}

func TestAttrNames(t *testing.T) {
	c := Color{Attr: Bold | Dim}
	got := c.AttrNames()
	want := []string{"bold", "dim"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("AttrNames=%v want %v", got, want)
	}
	if names := (Color{}).AttrNames(); names != nil {
		t.Fatalf("no attributes should be nil, got %v", names)
	}
}

func mustTheme(t *testing.T) *Theme {
	t.Helper()
	th, err := Get(Default)
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func scalar(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: v}
}
