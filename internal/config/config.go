// Package config loads ~/.config/lsdx/config.yaml and merges it with the
// environment. CLI flags are applied last by internal/cli, which is the only
// component that knows which flags were explicitly set.
//
// The loader is deliberately small: one format, strict keys, explicit
// precedence. That is cheaper to start and easier to reason about than a
// general-purpose configuration framework.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/ignore"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

// Config is the on-disk schema.
type Config struct {
	Theme       string      `yaml:"theme"`
	Quiet       bool        `yaml:"quiet"`
	Icons       string      `yaml:"icons"`
	Color       string      `yaml:"color"`
	Listing     Listing     `yaml:"listing"`
	Preview     Preview     `yaml:"preview"`
	Performance Performance `yaml:"performance"`
	Git         Git         `yaml:"git"`
	Heatmap     Heatmap     `yaml:"heatmap"`
}

type Listing struct {
	Long         bool     `yaml:"long"`
	All          bool     `yaml:"all"`
	Tree         bool     `yaml:"tree"`
	Visual       bool     `yaml:"visual"`
	Smart        bool     `yaml:"smart"`
	Mime         bool     `yaml:"mime"`
	Depth        int      `yaml:"depth"`
	Sort         string   `yaml:"sort"`
	DirsFirst    bool     `yaml:"dirs_first"`
	Owner        bool     `yaml:"owner"`
	NumericOwner bool     `yaml:"numeric_owner"`
	SizeColor    bool     `yaml:"size_color"`
	Bars         bool     `yaml:"bars"`
	LinkTargets  bool     `yaml:"link_targets"`
	Ignore       []string `yaml:"ignore"`
	GitIgnore    bool     `yaml:"git_ignore"`
	Only         string   `yaml:"only"`
	Classify     string   `yaml:"classify"`
	Hyperlink    string   `yaml:"hyperlink"`
	TimeStyle    string   `yaml:"time_style"`
	MetaColor    string   `yaml:"meta_color"`
	Pager        string   `yaml:"pager"`
	Inode        bool     `yaml:"inode"`
	Links        bool     `yaml:"links"`
	Blocks       bool     `yaml:"blocks"`
	Total        bool     `yaml:"total"`
}

type Performance struct {
	Workers    int `yaml:"workers"`
	MaxEntries int `yaml:"max_entries"`
}

// Preview controls explorer thumbnail policies.
type Preview struct {
	PDF string `yaml:"pdf"`
}

type Git struct {
	Enabled bool `yaml:"enabled"`
}

type Heatmap struct {
	Top       int  `yaml:"top"`
	Allocated bool `yaml:"allocated"`
}

// Metadata color modes for the long-view columns.
const (
	// MetaColorTheme uses each theme's own perm/owner/size/date roles.
	MetaColorTheme = "theme"
	// MetaColorText renders metadata in the theme's body-text color, so it
	// reads as normal foreground while names keep their semantic colors.
	MetaColorText = "text"
)

// ParseMetaColor normalizes the meta_color setting. "theme" keeps the themed
// metadata colors; "text" (also white/foreground/default) uses the body text
// color. Empty means theme.
func ParseMetaColor(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", MetaColorTheme:
		return MetaColorTheme, nil
	case MetaColorText, "white", "foreground", "default":
		return MetaColorText, nil
	}
	return "", fmt.Errorf("meta color %q (want theme or text)", s)
}

// PDF preview modes for preview.pdf, --pdf-preview and LSDX_PDF_PREVIEW.
const (
	// PDFManual waits for the user to press p in the explorer.
	PDFManual = "manual"
	// PDFAuto renders page one after a short delay for small files.
	PDFAuto = "auto"
	// PDFOff never renders PDF previews.
	PDFOff = "off"
)

// ParsePDFPreview normalizes the PDF preview setting. Empty means manual.
func ParsePDFPreview(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", PDFManual, "press", "on-demand":
		return PDFManual, nil
	case PDFAuto:
		return PDFAuto, nil
	case PDFOff, "disabled", "none":
		return PDFOff, nil
	}
	return "", fmt.Errorf("PDF preview mode %q (want manual, auto or off)", s)
}

// Pager modes for listing.pager, --pager and LSDX_PAGER.
const (
	// PagerNever writes directly; this is the default because an ls-style
	// listing should not take over the screen unless the user asks it to.
	PagerNever = "never"
	// PagerAuto pages only on a terminal when the listing is taller than the
	// screen. Piped output is never paged.
	PagerAuto = "auto"
	// PagerAlways pages regardless of length.
	PagerAlways = "always"
)

// ParsePager normalizes the pager setting. Empty means never.
func ParsePager(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", PagerNever:
		return PagerNever, nil
	case PagerAuto:
		return PagerAuto, nil
	case PagerAlways:
		return PagerAlways, nil
	}
	return "", fmt.Errorf("pager mode %q (want never, auto or always)", s)
}

// Defaults returns the built-in configuration.
func Defaults() Config {
	return Config{
		Theme: theme.Default,
		Icons: "auto",
		Color: "auto",
		Listing: Listing{
			Depth:       4,
			Sort:        "name",
			Owner:       true,
			LinkTargets: true,
			Only:        "all",
			Classify:    "auto",
			Hyperlink:   "auto",
			TimeStyle:   "default",
			MetaColor:   MetaColorTheme,
			Pager:       PagerNever,
		},
		Performance: Performance{
			Workers:    0, // auto
			MaxEntries: 500_000,
		},
		Preview: Preview{PDF: PDFManual},
		Git:     Git{Enabled: true},
		Heatmap: Heatmap{Top: 10},
	}
}

//go:embed default.yaml
var defaultYAML []byte

// DefaultYAML returns the commented template written by `lsdx config init`.
func DefaultYAML() []byte { return defaultYAML }

// DefaultPath returns $XDG_CONFIG_HOME/lsdx/config.yaml, falling back to
// ~/.config on every platform (including macOS, where os.UserConfigDir would
// choose Application Support).
func DefaultPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "lsdx", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate config: %w", err)
	}
	return filepath.Join(home, ".config", "lsdx", "config.yaml"), nil
}

// Load reads path. An empty path means DefaultPath. A missing file is not an
// error: defaults are returned and the resolved path is still reported.
func Load(path string) (Config, string, error) {
	cfg := Defaults()
	resolved := path
	if resolved == "" {
		p, err := DefaultPath()
		if err != nil {
			return cfg, "", err
		}
		resolved = p
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, resolved, nil
		}
		return cfg, resolved, fmt.Errorf("read config %s: %w", resolved, err)
	}
	cfg, err = parse(data)
	if err != nil {
		return Defaults(), resolved, fmt.Errorf("config %s: %w", resolved, err)
	}
	return cfg, resolved, nil
}

// parse decodes and validates one config document, starting from defaults.
func parse(data []byte) (Config, error) {
	cfg := Defaults()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		if hint := unknownFieldHint(err); hint != "" {
			return Defaults(), fmt.Errorf("parse: %w (%s)", err, hint)
		}
		return Defaults(), fmt.Errorf("parse: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Defaults(), err
	}
	return cfg, nil
}

// unknownFieldHint adds an actionable suggestion when strict decoding rejects a
// key. This is almost always version skew: a config written by a newer lsdx (or
// copied from another machine) being read by an older binary.
func unknownFieldHint(err error) string {
	if strings.Contains(err.Error(), "not found in type") {
		return "this config key is not supported by this lsdx build; upgrade lsdx or remove the key"
	}
	return ""
}

// Validate checks enums, ranges, and cross-field consistency.
func (c *Config) Validate() error {
	if c.Theme == "" {
		c.Theme = theme.Default
	}
	if _, err := theme.Get(c.Theme); err != nil {
		return err
	}
	if _, err := theme.ParseMode(c.Icons); err != nil {
		return fmt.Errorf("icons: %w", err)
	}
	if _, err := theme.ParseMode(c.Color); err != nil {
		return fmt.Errorf("color: %w", err)
	}
	if _, err := entry.ParseSortKeys(c.Listing.Sort); err != nil {
		return fmt.Errorf("listing.sort: %w", err)
	}
	if c.Listing.Depth < 0 {
		return fmt.Errorf("listing.depth must be >= 0 (0 means unlimited)")
	}
	if c.Listing.Visual && c.Listing.Smart {
		return fmt.Errorf("listing.visual and listing.smart are different views")
	}
	if c.Listing.Mime && !c.Listing.Smart {
		return fmt.Errorf("listing.mime requires listing.smart")
	}
	if c.Listing.Only == "" {
		c.Listing.Only = "all"
	}
	switch c.Listing.Only {
	case "all", "dirs", "files":
	default:
		return fmt.Errorf("listing.only must be all, dirs or files")
	}
	if err := ignore.Validate(c.Listing.Ignore); err != nil {
		return fmt.Errorf("listing.ignore: %w", err)
	}
	if c.Listing.Classify == "" {
		c.Listing.Classify = "auto"
	}
	if _, err := theme.ParseMode(c.Listing.Classify); err != nil {
		return fmt.Errorf("listing.classify: %w", err)
	}
	if c.Listing.Hyperlink == "" {
		c.Listing.Hyperlink = "auto"
	}
	if _, err := theme.ParseMode(c.Listing.Hyperlink); err != nil {
		return fmt.Errorf("listing.hyperlink: %w", err)
	}
	if c.Listing.TimeStyle == "" {
		c.Listing.TimeStyle = "default"
	}
	if _, err := humanize.ParseTimeStyle(c.Listing.TimeStyle); err != nil {
		return fmt.Errorf("listing.time_style: %w", err)
	}
	if c.Listing.MetaColor == "" {
		c.Listing.MetaColor = MetaColorTheme
	}
	metaColor, err := ParseMetaColor(c.Listing.MetaColor)
	if err != nil {
		return fmt.Errorf("listing.meta_color: %w", err)
	}
	c.Listing.MetaColor = metaColor
	if c.Listing.Pager == "" {
		c.Listing.Pager = PagerNever
	}
	pager, err := ParsePager(c.Listing.Pager)
	if err != nil {
		return fmt.Errorf("listing.pager: %w", err)
	}
	c.Listing.Pager = pager
	if c.Preview.PDF == "" {
		c.Preview.PDF = PDFManual
	}
	pdfPreview, err := ParsePDFPreview(c.Preview.PDF)
	if err != nil {
		return fmt.Errorf("preview.pdf: %w", err)
	}
	c.Preview.PDF = pdfPreview
	if c.Performance.Workers < 0 {
		return fmt.Errorf("performance.workers must be >= 0")
	}
	if c.Performance.MaxEntries <= 0 {
		return fmt.Errorf("performance.max_entries must be > 0")
	}
	if c.Heatmap.Top <= 0 {
		return fmt.Errorf("heatmap.top must be > 0")
	}
	return nil
}

// ApplyEnv overlays LSDX_* variables. getenv is injectable for tests.
func (c *Config) ApplyEnv(getenv func(string) string) error {
	str := func(key string, dst *string) {
		if v := getenv(key); v != "" {
			*dst = v
		}
	}
	boolean := func(key string, dst *bool) error {
		v := getenv(key)
		if v == "" {
			return nil
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s=%q: want true or false", key, v)
		}
		*dst = b
		return nil
	}
	integer := func(key string, dst *int) error {
		v := getenv(key)
		if v == "" {
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("%s=%q: want an integer", key, v)
		}
		*dst = n
		return nil
	}

	str("LSDX_THEME", &c.Theme)
	str("LSDX_ICONS", &c.Icons)
	str("LSDX_COLOR", &c.Color)
	str("LSDX_SORT", &c.Listing.Sort)
	str("LSDX_ONLY", &c.Listing.Only)
	str("LSDX_CLASSIFY", &c.Listing.Classify)
	str("LSDX_HYPERLINK", &c.Listing.Hyperlink)
	str("LSDX_TIME_STYLE", &c.Listing.TimeStyle)
	str("LSDX_META_COLOR", &c.Listing.MetaColor)
	str("LSDX_PAGER", &c.Listing.Pager)
	str("LSDX_PDF_PREVIEW", &c.Preview.PDF)
	if v := getenv("LSDX_IGNORE"); v != "" {
		c.Listing.Ignore = nil
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				c.Listing.Ignore = append(c.Listing.Ignore, p)
			}
		}
	}
	for _, err := range []error{
		boolean("LSDX_QUIET", &c.Quiet),
		boolean("LSDX_ALL", &c.Listing.All),
		boolean("LSDX_LONG", &c.Listing.Long),
		boolean("LSDX_TREE", &c.Listing.Tree),
		boolean("LSDX_VISUAL", &c.Listing.Visual),
		boolean("LSDX_SMART", &c.Listing.Smart),
		boolean("LSDX_MIME", &c.Listing.Mime),
		boolean("LSDX_DIRS_FIRST", &c.Listing.DirsFirst),
		boolean("LSDX_OWNER", &c.Listing.Owner),
		boolean("LSDX_NUMERIC_OWNER", &c.Listing.NumericOwner),
		boolean("LSDX_SIZE_COLOR", &c.Listing.SizeColor),
		boolean("LSDX_BARS", &c.Listing.Bars),
		boolean("LSDX_LINK_TARGETS", &c.Listing.LinkTargets),
		boolean("LSDX_INODE", &c.Listing.Inode),
		boolean("LSDX_LINKS", &c.Listing.Links),
		boolean("LSDX_BLOCKS", &c.Listing.Blocks),
		boolean("LSDX_TOTAL", &c.Listing.Total),
		boolean("LSDX_GIT_IGNORE", &c.Listing.GitIgnore),
		boolean("LSDX_GIT", &c.Git.Enabled),
		boolean("LSDX_HEATMAP_ALLOCATED", &c.Heatmap.Allocated),
		integer("LSDX_HEATMAP_TOP", &c.Heatmap.Top),
		integer("LSDX_DEPTH", &c.Listing.Depth),
		integer("LSDX_WORKERS", &c.Performance.Workers),
		integer("LSDX_MAX_ENTRIES", &c.Performance.MaxEntries),
	} {
		if err != nil {
			return err
		}
	}
	return c.Validate()
}

// Init writes the commented default config. It refuses to overwrite unless
// force is set, and returns the path it wrote.
func Init(path string, force bool) (string, error) {
	if path == "" {
		p, err := DefaultPath()
		if err != nil {
			return "", err
		}
		path = p
	}
	if !force {
		if _, err := os.Stat(path); err == nil {
			return path, fmt.Errorf("%s already exists (use --force to overwrite)", path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return path, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return path, err
	}
	if err := os.WriteFile(path, defaultYAML, 0o644); err != nil {
		return path, err
	}
	return path, nil
}
