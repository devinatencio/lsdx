// Package theme owns LSDX's visual language: role-based palettes loaded from
// embedded YAML, terminal capability profiles, and escape-sequence generation.
//
// Themes are data. Every role carries a true-color value; the 256- and 16-color
// variants are derived deterministically, so there is exactly one place where
// color downgrade can go wrong.
package theme

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Role is a semantic slot rather than a color. Renderers ask for a role, never
// for "blue".
type Role string

const (
	RoleFile         Role = "file"
	RoleDir          Role = "dir"
	RoleExec         Role = "exec"
	RoleSymlink      Role = "symlink"
	RoleBroken       Role = "broken"
	RoleFIFO         Role = "fifo"
	RoleSocket       Role = "socket"
	RoleDevice       Role = "device"
	RolePerm         Role = "perm"
	RoleOwner        Role = "owner"
	RoleSize         Role = "size"
	RoleSizeWarm     Role = "size_warm"
	RoleSizeHot      Role = "size_hot"
	RoleDate         Role = "date"
	RoleIcon         Role = "icon"
	RoleMuted        Role = "muted"
	RoleHeader       Role = "header"
	RoleWarn         Role = "warn"
	RoleGitClean     Role = "git_clean"
	RoleGitModified  Role = "git_modified"
	RoleGitUntracked Role = "git_untracked"
	RoleGitDeleted   Role = "git_deleted"
	RoleHeat1        Role = "heat1"
	RoleHeat2        Role = "heat2"
	RoleHeat3        Role = "heat3"
	RoleHeat4        Role = "heat4"
	RoleHeat5        Role = "heat5"

	// Optional semantic file-type roles. Themes that omit them fall back to
	// RoleFile, so user themes do not need to list them.
	RoleCode     Role = "code"
	RoleConfig   Role = "config"
	RoleArchive  Role = "archive"
	RoleMedia    Role = "media"
	RoleDocument Role = "document"
	RoleBinary   Role = "binary"
	// RoleDirType colors the leading `d` in a long-view mode string. It is
	// optional and falls back to RoleDir, so themes can either let the type
	// character match directory names or give it its own accent.
	RoleDirType Role = "dir_type"
)

var requiredRoles = []Role{
	RoleFile, RoleDir, RoleExec, RoleSymlink, RoleBroken, RoleFIFO, RoleSocket,
	RoleDevice, RolePerm, RoleOwner, RoleSize, RoleSizeWarm, RoleSizeHot, RoleDate, RoleIcon,
	RoleMuted, RoleHeader, RoleWarn, RoleGitClean, RoleGitModified, RoleGitUntracked,
	RoleGitDeleted, RoleHeat1, RoleHeat2, RoleHeat3, RoleHeat4, RoleHeat5,
}

var optionalRoles = []Role{
	RoleCode, RoleConfig, RoleArchive, RoleMedia, RoleDocument, RoleBinary,
	RoleDirType,
}

// contrastRoles are text roles checked for legibility against the terminal
// background. Heat roles are excluded: they are decorative bar-fill colors in
// --heatmap output, not text, so near-black heat1 on a dark theme is intended.
var contrastRoles = []Role{
	RoleFile, RoleDir, RoleExec, RoleSymlink, RoleBroken, RoleFIFO, RoleSocket,
	RoleDevice, RolePerm, RoleOwner, RoleSize, RoleSizeWarm, RoleSizeHot, RoleDate, RoleIcon,
	RoleMuted, RoleHeader, RoleWarn, RoleGitClean, RoleGitModified, RoleGitUntracked,
	RoleGitDeleted,
}

// styleRoles is the full set precomputed by NewStyle. Optional roles resolve
// through Theme.Color's RoleFile fallback when a theme omits them.
var styleRoles = func() []Role {
	out := make([]Role, 0, len(requiredRoles)+len(optionalRoles))
	out = append(out, requiredRoles...)
	out = append(out, optionalRoles...)
	return out
}()

// Attr is an SGR text attribute mask.
type Attr uint8

const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Underline
)

var attrNames = map[string]Attr{
	"bold":      Bold,
	"dim":       Dim,
	"italic":    Italic,
	"underline": Underline,
}

// Color is an sRGB color with optional text attributes.
type Color struct {
	R, G, B uint8
	Attr    Attr
}

// Hex returns the canonical "#rrggbb" form.
func (c Color) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// AttrNames returns the text attributes in a stable order. Used by machine
// readable theme output; the TUI only needs the prefix.
func (c Color) AttrNames() []string {
	if c.Attr == 0 {
		return nil
	}
	var out []string
	for _, p := range []struct {
		attr Attr
		name string
	}{
		{Bold, "bold"},
		{Dim, "dim"},
		{Italic, "italic"},
		{Underline, "underline"},
	} {
		if c.Attr&p.attr != 0 {
			out = append(out, p.name)
		}
	}
	return out
}

// UnmarshalYAML accepts "#rrggbb" optionally followed by attribute words:
//
//	dir:  "#7aa2f7 bold"
//	file: "#c0caf5"
func (c *Color) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: color must be a string", node.Line)
	}
	fields := strings.Fields(node.Value)
	if len(fields) == 0 {
		return fmt.Errorf("line %d: empty color", node.Line)
	}
	hex := fields[0]
	if !strings.HasPrefix(hex, "#") || len(hex) != 7 {
		return fmt.Errorf("line %d: color %q must be #rrggbb", node.Line, hex)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return fmt.Errorf("line %d: color %q must be #rrggbb", node.Line, hex)
	}
	c.R = uint8(v >> 16)
	c.G = uint8(v >> 8)
	c.B = uint8(v)
	for _, f := range fields[1:] {
		a, ok := attrNames[strings.ToLower(f)]
		if !ok {
			return fmt.Errorf("line %d: unknown attribute %q", node.Line, f)
		}
		c.Attr |= a
	}
	return nil
}

// Theme is a named, validated palette.
type Theme struct {
	ID          string         `yaml:"-"`
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Roles       map[Role]Color `yaml:"roles"`
	Source      string         `yaml:"-"`
	Custom      bool           `yaml:"-"`
	// MissingOptional lists optional roles the theme does not define; they fall
	// back to RoleFile (or RoleDir, for dir_type). Only populated for themes
	// loaded from files (user themes and explicit paths).
	MissingOptional []Role `yaml:"-"`
}

// Color returns the color for r. Optional roles fall back to the base file
// color, except dir_type, which falls back to the directory color so the mode
// string's `d` still reads as a directory in older custom themes.
func (t *Theme) Color(r Role) Color {
	if c, ok := t.Roles[r]; ok {
		return c
	}
	if r == RoleDirType {
		return t.Roles[RoleDir]
	}
	return t.Roles[RoleFile]
}

// missingOptionalRoles lists optional roles this theme does not define. They
// fall back to RoleFile (dir_type falls back to RoleDir via Color).
func (t *Theme) missingOptionalRoles() []Role {
	var out []Role
	for _, r := range optionalRoles {
		if _, ok := t.Roles[r]; !ok {
			out = append(out, r)
		}
	}
	return out
}

// relativeLuminance returns the WCAG 2.1 relative luminance of the color.
func (c Color) relativeLuminance() float64 {
	s := func(v float64) float64 {
		v /= 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*s(float64(c.R)) + 0.7152*s(float64(c.G)) + 0.0722*s(float64(c.B))
}

// contrastRatio returns the WCAG contrast ratio between two colors (1:1 to
// 21:1). Higher is more readable.
func contrastRatio(a, b Color) float64 {
	l1 := a.relativeLuminance()
	l2 := b.relativeLuminance()
	if l1 > l2 {
		return (l1 + 0.05) / (l2 + 0.05)
	}
	return (l2 + 0.05) / (l1 + 0.05)
}

// ContrastWarnings reports required text roles whose color is hard to read on
// the theme's presumed background: below 3:1 contrast against black for dark
// themes, or against white for light themes (darkness is derived from the
// RoleFile luminance).
func (t *Theme) ContrastWarnings() []string {
	var out []string
	fileColor := t.Color(RoleFile)
	bg := Color{R: 0, G: 0, B: 0}
	bgName := "black"
	// A bright RoleFile means light text on a dark background (check vs black);
	// a dark RoleFile means dark text on a light background (check vs white).
	if fileColor.relativeLuminance() < 0.5 {
		bg = Color{R: 255, G: 255, B: 255}
		bgName = "white"
	}
	for _, r := range contrastRoles {
		c := t.Color(r)
		cr := contrastRatio(c, bg)
		if cr < 3.0 {
			out = append(out, fmt.Sprintf("role %q color %s has %.2f:1 contrast on %s (below 3:1)", r, c.Hex(), cr, bgName))
		}
	}
	return out
}

// StyleRoles returns every role precomputed by NewStyle, in order.
func StyleRoles() []Role {
	out := make([]Role, len(styleRoles))
	copy(out, styleRoles)
	return out
}

// FallbackRole returns the role that r falls back to when undefined.
func (t *Theme) FallbackRole(r Role) Role {
	if r == RoleDirType {
		return RoleDir
	}
	return RoleFile
}

//go:embed themes/*.yaml
var themeFS embed.FS

// Default is the theme used when neither config nor flags name one.
const Default = "tokyo-night"

var (
	builtin     map[string]*Theme
	builtinOnce bool
)

func loadBuiltins() {
	if builtinOnce {
		return
	}
	builtinOnce = true
	builtin = map[string]*Theme{}
	entries, err := fs.ReadDir(themeFS, "themes")
	if err != nil {
		panic("theme: embedded themes unreadable: " + err.Error())
	}
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".yaml") {
			continue
		}
		path := "themes/" + de.Name()
		data, err := themeFS.ReadFile(path)
		if err != nil {
			panic("theme: " + path + ": " + err.Error())
		}
		var t Theme
		if err := yaml.Unmarshal(data, &t); err != nil {
			panic("theme: " + path + ": " + err.Error())
		}
		t.Source = path
		t.ID = strings.TrimSuffix(de.Name(), ".yaml")
		if err := t.validate(); err != nil {
			panic("theme: " + path + ": " + err.Error())
		}
		builtin[t.ID] = &t
	}
}

func (t *Theme) validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("theme has no name")
	}
	var missing []string
	for _, r := range requiredRoles {
		if _, ok := t.Roles[r]; !ok {
			missing = append(missing, string(r))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("theme %q missing roles: %s", t.Name, strings.Join(missing, ", "))
	}
	return nil
}

// Get resolves a theme by slug ("tokyo-night"), display name ("Tokyo Night"),
// a path to a YAML file, or a user theme ID. User themes in
// $XDG_CONFIG_HOME/lsdx/themes override built-ins with the same ID.
func Get(name string) (*Theme, error) {
	loadBuiltins()
	spec := strings.TrimSpace(name)
	if spec == "" {
		spec = Default
	}
	if looksLikePath(spec) {
		return LoadFile(spec)
	}
	key := strings.ToLower(spec)
	if dir, err := UserDir(); err == nil {
		for _, ext := range []string{".yaml", ".yml"} {
			p := filepath.Join(dir, key+ext)
			if _, statErr := os.Stat(p); statErr == nil {
				return LoadFile(p)
			}
		}
	}
	if t, ok := builtin[key]; ok {
		return t, nil
	}
	for _, t := range builtin {
		if strings.EqualFold(t.Name, key) {
			return t, nil
		}
	}
	return nil, fmt.Errorf("unknown theme %q (available: %s)", name, strings.Join(Names(), ", "))
}

// UserDir returns $XDG_CONFIG_HOME/lsdx/themes, falling back to
// ~/.config/lsdx/themes (matching the config file location on every platform).
func UserDir() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "lsdx", "themes"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate theme directory: %w", err)
	}
	return filepath.Join(home, ".config", "lsdx", "themes"), nil
}

func looksLikePath(s string) bool {
	l := strings.ToLower(s)
	return strings.ContainsAny(s, `/\`) || strings.HasSuffix(l, ".yaml") || strings.HasSuffix(l, ".yml")
}

// LoadFile reads and validates one theme file. Unknown keys are errors, not
// silently ignored, so a typo in a role name fails loudly.
func LoadFile(path string) (*Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("theme %s: %w", path, err)
	}
	var t Theme
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("theme %s: %w", path, err)
	}
	t.Source = path
	base := filepath.Base(path)
	t.ID = strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
	if t.ID == "" {
		t.ID = "custom"
	}
	t.Custom = true
	if err := t.validate(); err != nil {
		return nil, fmt.Errorf("theme %s: %w", path, err)
	}
	t.MissingOptional = t.missingOptionalRoles()
	return &t, nil
}

// LoadDir loads every *.yaml / *.yml file in dir. Missing directories are not
// an error. Invalid files are returned separately so a broken theme does not
// hide the rest of the list.
func LoadDir(dir string) ([]*Theme, []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{fmt.Errorf("theme directory %s: %w", dir, err)}
	}
	var out []*Theme
	var errs []error
	seen := map[string]string{}
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		l := strings.ToLower(de.Name())
		if !strings.HasSuffix(l, ".yaml") && !strings.HasSuffix(l, ".yml") {
			continue
		}
		t, err := LoadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if prev, ok := seen[t.ID]; ok {
			errs = append(errs, fmt.Errorf("theme %s: duplicate id %q (also %s)", t.Source, t.ID, prev))
			continue
		}
		seen[t.ID] = t.Source
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, errs
}

// Display returns built-ins merged with user themes from dir. A user theme
// replaces a built-in with the same ID; the default theme stays first.
func Display(dir string) ([]*Theme, []error) {
	custom, errs := LoadDir(dir)
	byID := map[string]*Theme{}
	for _, t := range All() {
		byID[t.ID] = t
	}
	for _, t := range custom {
		byID[t.ID] = t
	}
	out := make([]*Theme, 0, len(byID))
	for _, t := range byID {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].ID == Default) != (out[j].ID == Default) {
			return out[i].ID == Default
		}
		return out[i].ID < out[j].ID
	})
	return out, errs
}

// Names returns the built-in theme slugs, sorted, with the default first.
func Names() []string {
	loadBuiltins()
	out := make([]string, 0, len(builtin))
	for id := range builtin {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i] == Default) != (out[j] == Default) {
			return out[i] == Default
		}
		return out[i] < out[j]
	})
	return out
}

// All returns every built-in theme, default first.
func All() []*Theme {
	loadBuiltins()
	out := make([]*Theme, 0, len(builtin))
	for _, t := range builtin {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].ID == Default) != (out[j].ID == Default) {
			return out[i].ID == Default
		}
		return out[i].ID < out[j].ID
	})
	return out
}
