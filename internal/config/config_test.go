package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestDefaultsAreValid(t *testing.T) {
	c := Defaults()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Theme != "tokyo-night" || c.Listing.Depth != 4 || c.Performance.MaxEntries == 0 || c.Heatmap.Top != 10 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.Listing.Pager != PagerNever {
		t.Fatalf("default pager=%q want %q", c.Listing.Pager, PagerNever)
	}
	if c.Preview.PDF != PDFManual {
		t.Fatalf("default pdf preview=%q want %q", c.Preview.PDF, PDFManual)
	}
}

func TestParsePDFPreview(t *testing.T) {
	for in, want := range map[string]string{
		"":          PDFManual,
		"manual":    PDFManual,
		"press":     PDFManual,
		"on-demand": PDFManual,
		"AUTO":      PDFAuto,
		"off":       PDFOff,
		"none":      PDFOff,
	} {
		got, err := ParsePDFPreview(in)
		if err != nil || got != want {
			t.Errorf("ParsePDFPreview(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	if _, err := ParsePDFPreview("sometimes"); err == nil {
		t.Fatal("expected an error for an unknown PDF preview mode")
	}
}

func TestParsePager(t *testing.T) {
	for in, want := range map[string]string{
		"":         PagerNever,
		"never":    PagerNever,
		"AUTO":     PagerAuto,
		" always ": PagerAlways,
	} {
		got, err := ParsePager(in)
		if err != nil || got != want {
			t.Errorf("ParsePager(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	if _, err := ParsePager("sometimes"); err == nil {
		t.Fatal("expected an error for an unknown pager mode")
	}
}

func TestShippedTemplateParses(t *testing.T) {
	var c Config
	dec := yaml.NewDecoder(strings.NewReader(string(DefaultYAML())))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("default.yaml does not parse: %v", err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(DefaultYAML()), "meta_color:") {
		t.Fatal("default template should document listing.meta_color")
	}
	if !strings.Contains(string(DefaultYAML()), "pager:") {
		t.Fatal("default template should document listing.pager")
	}
	if !strings.Contains(string(DefaultYAML()), "pdf:") {
		t.Fatal("default template should document preview.pdf")
	}
	def := Defaults()
	if c.Theme != def.Theme || c.Listing.Depth != def.Listing.Depth || c.Performance.MaxEntries != def.Performance.MaxEntries {
		t.Fatalf("template drifted from Defaults: %+v vs %+v", c, def)
	}
}

func TestLoadMissingFileIsDefaults(t *testing.T) {
	dir := t.TempDir()
	c, path, err := Load(filepath.Join(dir, "absent.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "absent.yaml") {
		t.Fatalf("path=%q", path)
	}
	if c.Theme != Defaults().Theme {
		t.Fatalf("theme=%q", c.Theme)
	}
}

func TestLoadAndOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := `
theme: dracula
icons: never
color: always
listing:
  long: true
  depth: 2
  sort: size,time
  ignore: ["node_modules", "*.log"]
  git_ignore: true
  only: files
  classify: always
  hyperlink: always
  time_style: long-iso
  inode: true
  links: true
  blocks: true
  total: true
performance:
  workers: 3
git:
  enabled: false
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "dracula" || c.Icons != "never" || !c.Listing.Long || c.Listing.Sort != "size,time" || c.Performance.Workers != 3 || c.Git.Enabled {
		t.Fatalf("config=%+v", c)
	}
	if c.Listing.Owner != true || c.Listing.Depth != 2 {
		t.Fatalf("defaults not preserved: %+v", c.Listing)
	}
	if !c.Listing.GitIgnore || c.Listing.Only != "files" || len(c.Listing.Ignore) != 2 {
		t.Fatalf("filter defaults not loaded: %+v", c.Listing)
	}
	if c.Listing.Classify != "always" || c.Listing.Hyperlink != "always" || c.Listing.TimeStyle != "long-iso" ||
		!c.Listing.Inode || !c.Listing.Links || !c.Listing.Blocks || !c.Listing.Total {
		t.Fatalf("parity keys not loaded: %+v", c.Listing)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("them: dracula\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err == nil {
		t.Fatal("expected unknown key error")
	}
}

func TestValidateErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*Config)
	}{
		{"theme", func(c *Config) { c.Theme = "nope" }},
		{"icons", func(c *Config) { c.Icons = "sometimes" }},
		{"color", func(c *Config) { c.Color = "sometimes" }},
		{"sort", func(c *Config) { c.Listing.Sort = "colour" }},
		{"depth", func(c *Config) { c.Listing.Depth = -1 }},
		{"workers", func(c *Config) { c.Performance.Workers = -1 }},
		{"max_entries", func(c *Config) { c.Performance.MaxEntries = 0 }},
		{"visual+smart", func(c *Config) { c.Listing.Visual = true; c.Listing.Smart = true }},
		{"mime-without-smart", func(c *Config) { c.Listing.Mime = true }},
		{"heatmap-top", func(c *Config) { c.Heatmap.Top = 0 }},
		{"only", func(c *Config) { c.Listing.Only = "symlinks" }},
		{"ignore", func(c *Config) { c.Listing.Ignore = []string{"["} }},
		{"classify", func(c *Config) { c.Listing.Classify = "sometimes" }},
		{"hyperlink", func(c *Config) { c.Listing.Hyperlink = "sometimes" }},
		{"time_style", func(c *Config) { c.Listing.TimeStyle = "nope" }},
		{"meta_color", func(c *Config) { c.Listing.MetaColor = "rainbow" }},
		{"pager", func(c *Config) { c.Listing.Pager = "sometimes" }},
		{"preview.pdf", func(c *Config) { c.Preview.PDF = "sometimes" }},
	} {
		c := Defaults()
		tc.mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestApplyEnv(t *testing.T) {
	env := map[string]string{
		"LSDX_THEME":             "cyberpunk",
		"LSDX_QUIET":             "true",
		"LSDX_ALL":               "true",
		"LSDX_SORT":              "time",
		"LSDX_DEPTH":             "6",
		"LSDX_WORKERS":           "2",
		"LSDX_MAX_ENTRIES":       "1000",
		"LSDX_GIT":               "false",
		"LSDX_HEATMAP_TOP":       "4",
		"LSDX_HEATMAP_ALLOCATED": "true",
		"LSDX_NUMERIC_OWNER":     "true",
		"LSDX_SIZE_COLOR":        "true",
		"LSDX_BARS":              "true",
		"LSDX_LINK_TARGETS":      "false",
		"LSDX_IGNORE":            "node_modules, *.log ,build",
		"LSDX_GIT_IGNORE":        "true",
		"LSDX_ONLY":              "dirs",
		"LSDX_CLASSIFY":          "always",
		"LSDX_HYPERLINK":         "always",
		"LSDX_TIME_STYLE":        "iso",
		"LSDX_META_COLOR":        "text",
		"LSDX_PAGER":             "auto",
		"LSDX_PDF_PREVIEW":       "auto",
		"LSDX_INODE":             "true",
		"LSDX_LINKS":             "true",
		"LSDX_BLOCKS":            "true",
		"LSDX_TOTAL":             "true",
	}
	c := Defaults()
	if err := c.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	if c.Theme != "cyberpunk" || !c.Quiet || !c.Listing.All || c.Listing.Sort != "time" || c.Listing.Depth != 6 || c.Performance.Workers != 2 || c.Performance.MaxEntries != 1000 || c.Git.Enabled || c.Heatmap.Top != 4 || !c.Heatmap.Allocated || !c.Listing.NumericOwner ||
		!c.Listing.SizeColor || !c.Listing.Bars || c.Listing.LinkTargets || !c.Listing.GitIgnore || c.Listing.Only != "dirs" ||
		c.Listing.Classify != "always" || c.Listing.Hyperlink != "always" || c.Listing.TimeStyle != "iso" || c.Listing.MetaColor != MetaColorText || c.Listing.Pager != PagerAuto || c.Preview.PDF != PDFAuto ||
		!c.Listing.Inode || !c.Listing.Links || !c.Listing.Blocks || !c.Listing.Total {
		t.Fatalf("env not applied: %+v", c)
	}
	if len(c.Listing.Ignore) != 3 || c.Listing.Ignore[0] != "node_modules" || c.Listing.Ignore[1] != "*.log" || c.Listing.Ignore[2] != "build" {
		t.Fatalf("ignore env=%v", c.Listing.Ignore)
	}
}

func TestApplyEnvRejectsGarbage(t *testing.T) {
	c := Defaults()
	if err := c.ApplyEnv(func(k string) string {
		if k == "LSDX_ALL" {
			return "maybe"
		}
		return ""
	}); err == nil {
		t.Fatal("expected bool parse error")
	}
	c = Defaults()
	if err := c.ApplyEnv(func(k string) string {
		if k == "LSDX_DEPTH" {
			return "deep"
		}
		return ""
	}); err == nil {
		t.Fatal("expected int parse error")
	}
}

func TestProvenance(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("quiet: true\nlisting:\n  sort: size\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"LSDX_THEME": "dracula", "LSDX_DEPTH": "2"}
	if err := cfg.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	values, err := Provenance(cfg, path, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for _, v := range values {
		sources[v.Key] = v.Source
	}
	if sources["quiet"] != "file" || sources["listing.sort"] != "file" {
		t.Fatalf("file sources=%v", sources)
	}
	if sources["theme"] != "env" || sources["listing.depth"] != "env" {
		t.Fatalf("env sources=%v", sources)
	}
	if sources["listing.owner"] != "default" {
		t.Fatalf("default source=%v", sources["listing.owner"])
	}
}

func TestSetTheme(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("# keep this\n\ntheme: tokyo-night # old\nquiet: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := SetTheme(path, "dracula")
	if err != nil {
		t.Fatal(err)
	}
	if old != "tokyo-night" {
		t.Fatalf("old=%q", old)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "# keep this") || !strings.Contains(text, "theme: dracula # old") || !strings.Contains(text, "quiet: true") {
		t.Fatalf("comments or settings lost:\n%s", text)
	}

	// A missing config is created from the commented template.
	missing := filepath.Join(dir, "nested", "config.yaml")
	if _, err := SetTheme(missing, "minimal"); err != nil {
		t.Fatal(err)
	}
	created, err := os.ReadFile(missing)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(created), "theme: minimal") || !strings.Contains(string(created), "# LSDX configuration") {
		t.Fatalf("missing config template:\n%s", created)
	}

	// Invalid themes never touch the file.
	before := text
	if _, err := SetTheme(path, "not-a-theme"); err == nil {
		t.Fatal("expected an invalid theme error")
	}
	after, _ := os.ReadFile(path)
	if string(after) != before {
		t.Fatal("invalid theme changed the file")
	}
}

func TestInit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.yaml")
	got, err := Init(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Fatalf("path=%q", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme: tokyo-night") {
		t.Fatalf("template missing: %s", data)
	}
	if _, err := Init(path, false); err == nil {
		t.Fatal("expected refusal to overwrite")
	}
	if _, err := Init(path, true); err != nil {
		t.Fatalf("force overwrite failed: %v", err)
	}
}
