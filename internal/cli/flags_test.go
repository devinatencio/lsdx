package cli

import (
	"testing"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/explorer"
	fsx "github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
)

func baseFlags() *flagValues {
	return &flagValues{
		sort:   "name",
		depth:  4,
		theme:  theme.Default,
		icons:  "auto",
		color:  "auto",
		images: "auto",
	}
}

func changedSet(names ...string) func(string) bool {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return func(n string) bool { return set[n] }
}

func ttyEnv() term.Env {
	return term.Env{
		TTY: true, Width: 100, Height: 40,
		TERM: "xterm-256color", ColorTerm: "truecolor", Lang: "en_US.UTF-8",
	}
}

func pipeEnv() term.Env {
	return term.Env{TTY: false, Width: 80, Height: 24, TERM: "xterm-256color"}
}

func TestResolveDefaults(t *testing.T) {
	o, err := resolve(baseFlags(), changedSet(), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeGrid || o.layout != "grid" {
		t.Fatalf("mode=%v layout=%q", o.mode, o.layout)
	}
	if o.depth != 1 {
		t.Fatalf("flat listing depth=%d want 1", o.depth)
	}
	if o.width != 100 {
		t.Fatalf("width=%d", o.width)
	}
	if len(o.targets) != 1 || o.targets[0] != "." {
		t.Fatalf("targets=%v", o.targets)
	}
	if o.needs&entry.NeedLink == 0 {
		t.Fatal("grid should resolve link targets")
	}
	if o.needs&entry.NeedMode == 0 {
		t.Fatal("colored grid should collect modes to color executables")
	}
	piped, err := resolve(baseFlags(), changedSet(), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if piped.needs&entry.NeedMode != 0 {
		t.Fatal("piped grid should not collect modes")
	}
}

func TestResolvePager(t *testing.T) {
	// Default: never (ls-like), even on a TTY.
	o, err := resolve(baseFlags(), changedSet(), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pager != theme.Never {
		t.Fatalf("default pager=%v want never", o.pager)
	}

	// Config can opt in to auto.
	cfg := config.Defaults()
	cfg.Listing.Pager = config.PagerAuto
	o, err = resolve(baseFlags(), changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pager != theme.Auto {
		t.Fatalf("config pager=%v want auto", o.pager)
	}

	// An explicit flag wins over the config.
	f := baseFlags()
	f.pager = config.PagerAlways
	o, err = resolve(f, changedSet("pager"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pager != theme.Always {
		t.Fatalf("flag pager=%v want always", o.pager)
	}

	// --no-pager forces never even when the config says auto.
	f = baseFlags()
	f.noPager = true
	o, err = resolve(f, changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pager != theme.Never {
		t.Fatalf("--no-pager pager=%v want never", o.pager)
	}

	// --no-pager and --pager are mutually exclusive.
	f = baseFlags()
	f.noPager = true
	f.pager = config.PagerAlways
	if _, err := resolve(f, changedSet("pager"), cfg, ttyEnv(), nil); err == nil {
		t.Fatal("expected --no-pager/--pager conflict")
	}
}

func TestResolveTree(t *testing.T) {
	f := baseFlags()
	f.tree = true
	o, err := resolve(f, changedSet("tree"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeTree || o.depth != 4 {
		t.Fatalf("mode=%v depth=%d", o.mode, o.depth)
	}
	if o.needs&entry.NeedSize == 0 {
		t.Fatal("tree needs sizes")
	}

	f = baseFlags()
	f.tree = true
	f.depth = 0
	o, err = resolve(f, changedSet("tree", "depth"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.depth != 0 {
		t.Fatalf("--depth 0 should mean unlimited, got %d", o.depth)
	}
}

func TestResolveDepthRequiresTree(t *testing.T) {
	f := baseFlags()
	f.depth = 2
	if _, err := resolve(f, changedSet("depth"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("expected error")
	} else if !IsUsage(err) {
		t.Fatalf("want usage error, got %v", err)
	}
}

func TestResolveConflicts(t *testing.T) {
	f := baseFlags()
	f.tree = true
	f.oneline = true
	if _, err := resolve(f, changedSet(), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("tree+oneline should conflict")
	}

	f = baseFlags()
	f.heatmap = true
	f.git = true
	if _, err := resolve(f, changedSet(), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("heatmap+git should conflict")
	}
}

func TestResolveInteractive(t *testing.T) {
	f := baseFlags()
	f.interactive = true
	o, err := resolve(f, changedSet("interactive"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeInteractive || o.layout != "interactive" {
		t.Fatalf("mode=%v layout=%q", o.mode, o.layout)
	}
	if o.needs != 0 {
		t.Fatalf("interactive should not prescan: needs=%b", o.needs)
	}
	if o.images != explorer.ImagesAuto {
		t.Fatalf("default images=%v", o.images)
	}
	if len(o.targets) != 1 {
		t.Fatalf("targets=%v", o.targets)
	}

	if _, err := resolve(f, changedSet("interactive"), config.Defaults(), ttyEnv(), []string{"a", "b"}); err == nil {
		t.Fatal("multiple paths should be rejected")
	}

	f = baseFlags()
	f.interactive = true
	f.images = "kitty"
	o, err = resolve(f, changedSet("interactive", "images"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.images != explorer.ImagesKitty {
		t.Fatalf("images=%v", o.images)
	}

	f.images = "sixel"
	o, err = resolve(f, changedSet("interactive", "images"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.images != explorer.ImagesSixel {
		t.Fatalf("images=%v", o.images)
	}

	f.images = "bogus"
	if _, err := resolve(f, changedSet("interactive", "images"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("invalid image mode should fail")
	}

	f = baseFlags()
	f.images = "kitty"
	if _, err := resolve(f, changedSet("images"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("--images without --interactive should fail")
	}

	f = baseFlags()
	f.interactive = true
	f.pdfPreview = "auto"
	o, err = resolve(f, changedSet("interactive", "pdf-preview"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pdfPreview != explorer.PDFAuto {
		t.Fatalf("pdfPreview=%v", o.pdfPreview)
	}

	cfg := config.Defaults()
	cfg.Preview.PDF = config.PDFAuto
	f = baseFlags()
	f.interactive = true
	o, err = resolve(f, changedSet("interactive"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.pdfPreview != explorer.PDFAuto {
		t.Fatalf("config pdfPreview=%v", o.pdfPreview)
	}

	f.pdfPreview = "bogus"
	if _, err := resolve(f, changedSet("interactive", "pdf-preview"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("invalid PDF preview mode should fail")
	}

	f = baseFlags()
	f.pdfPreview = "auto"
	if _, err := resolve(f, changedSet("pdf-preview"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("--pdf-preview without --interactive should fail")
	}

	for _, tc := range []struct {
		name string
		mut  func(*flagValues)
	}{
		{"interactive+tree", func(f *flagValues) { f.tree = true }},
		{"interactive+json", func(f *flagValues) { f.json = true }},
		{"interactive+heatmap", func(f *flagValues) { f.heatmap = true }},
		{"interactive+git", func(f *flagValues) { f.git = true }},
		{"interactive+depth", func(f *flagValues) { f.depth = 2 }},
	} {
		f := baseFlags()
		f.interactive = true
		tc.mut(f)
		if _, err := resolve(f, changedSet("interactive", "depth"), config.Defaults(), ttyEnv(), nil); err == nil {
			t.Errorf("%s: expected usage error", tc.name)
		} else if !IsUsage(err) {
			t.Errorf("%s: not a usage error: %v", tc.name, err)
		}
	}
}

func TestResolveGit(t *testing.T) {
	f := baseFlags()
	f.git = true
	o, err := resolve(f, changedSet("git"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.git || o.mode != ModeGrid {
		t.Fatalf("git=%v mode=%v", o.git, o.mode)
	}

	f.json = true
	o, err = resolve(f, changedSet("git", "json"), config.Defaults(), ttyEnv(), []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	if !o.git || o.mode != ModeJSON {
		t.Fatalf("git+json should coexist: git=%v mode=%v", o.git, o.mode)
	}

	cfg := config.Defaults()
	cfg.Git.Enabled = false
	if _, err := resolve(f, changedSet("git", "json"), cfg, ttyEnv(), nil); err == nil {
		t.Fatal("disabled git config should reject --git")
	} else if !IsUsage(err) {
		t.Fatalf("want usage error, got %v", err)
	}
}

func TestResolveInteractiveIgnoresConfigViews(t *testing.T) {
	cfg := config.Defaults()
	cfg.Listing.Tree = true
	cfg.Listing.Visual = true
	cfg.Listing.Smart = true
	cfg.Listing.Mime = true
	f := baseFlags()
	f.interactive = true
	o, err := resolve(f, changedSet("interactive"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeInteractive {
		t.Fatalf("mode=%v", o.mode)
	}
}

func TestResolveNumericOwner(t *testing.T) {
	f := baseFlags()
	f.numericOwner = true
	o, err := resolve(f, changedSet("numeric-owner"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.numericOwner || o.mode != ModeLong {
		t.Fatalf("numeric=%v mode=%v", o.numericOwner, o.mode)
	}

	cfg := config.Defaults()
	cfg.Listing.NumericOwner = true
	f = baseFlags()
	o, err = resolve(f, changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.numericOwner || o.mode != ModeLong {
		t.Fatalf("config numeric not applied: numeric=%v mode=%v", o.numericOwner, o.mode)
	}
}

func TestResolveSizePresentation(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*flagValues)
	}{
		{"size-color", func(f *flagValues) { f.sizeColor = true }},
		{"bars", func(f *flagValues) { f.bars = true }},
	} {
		f := baseFlags()
		tc.mut(f)
		o, err := resolve(f, changedSet(tc.name), config.Defaults(), ttyEnv(), nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if o.mode != ModeLong {
			t.Fatalf("%s: mode=%v want long", tc.name, o.mode)
		}
	}
	cfg := config.Defaults()
	cfg.Listing.Bars = true
	cfg.Listing.SizeColor = true
	f := baseFlags()
	o, err := resolve(f, changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeLong || !o.bars || !o.sizeColor {
		t.Fatalf("config not applied: mode=%v bars=%v color=%v", o.mode, o.bars, o.sizeColor)
	}

	// Explicit false overrides a true config default.
	f = baseFlags()
	o, err = resolve(f, changedSet("bars", "size-color"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.bars || o.sizeColor {
		t.Fatalf("explicit false did not override config: bars=%v color=%v", o.bars, o.sizeColor)
	}

	f = baseFlags()
	f.sizeColor = true
	f.tree = true
	if _, err := resolve(f, changedSet("size-color"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("--size-color with --tree should be rejected")
	}
	f = baseFlags()
	f.bars = true
	f.json = true
	if _, err := resolve(f, changedSet("bars"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("--bars with --json should be rejected")
	}
}

func TestResolveVisual(t *testing.T) {
	f := baseFlags()
	f.visual = true
	f.depth = 2
	o, err := resolve(f, changedSet("visual", "depth"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeVisual || o.layout != "visual" || o.depth != 2 {
		t.Fatalf("mode=%v layout=%q depth=%d", o.mode, o.layout, o.depth)
	}
	if o.needs&entry.NeedSize == 0 || o.needs&entry.NeedLink == 0 {
		t.Fatalf("visual needs size and link resolution: %b", o.needs)
	}
}

func TestResolveSmart(t *testing.T) {
	f := baseFlags()
	f.smart = true
	o, err := resolve(f, changedSet("smart"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeSmart || o.mime {
		t.Fatalf("mode=%v mime=%v", o.mode, o.mime)
	}
	if o.needs&entry.NeedMode == 0 || o.needs&entry.NeedSize == 0 {
		t.Fatalf("smart needs long metadata: %b", o.needs)
	}

	f = baseFlags()
	f.smart = true
	f.mime = true
	o, err = resolve(f, changedSet("smart", "mime"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.mime {
		t.Fatal("--mime not propagated")
	}
}

func TestResolveViewConflicts(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*flagValues)
	}{
		{"visual+smart", func(f *flagValues) { f.visual, f.smart = true, true }},
		{"visual+long", func(f *flagValues) { f.visual, f.long = true, true }},
		{"visual+oneline", func(f *flagValues) { f.visual, f.oneline = true, true }},
		{"smart+tree", func(f *flagValues) { f.smart, f.tree = true, true }},
		{"smart+oneline", func(f *flagValues) { f.smart, f.oneline = true, true }},
		{"mime alone", func(f *flagValues) { f.mime = true }},
		{"depth flat", func(f *flagValues) { f.depth = 3 }},
	}
	for _, tc := range cases {
		f := baseFlags()
		tc.mut(f)
		changed := changedSet("depth", "mime")
		if _, err := resolve(f, changed, config.Defaults(), ttyEnv(), nil); err == nil {
			t.Errorf("%s: expected a usage error", tc.name)
		} else if !IsUsage(err) {
			t.Errorf("%s: not a usage error: %v", tc.name, err)
		}
	}
}

func TestResolveHeatmap(t *testing.T) {
	f := baseFlags()
	f.heatmap = true
	f.top = 5
	o, err := resolve(f, changedSet("heatmap", "top"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeHeatmap || o.layout != "heatmap" {
		t.Fatalf("mode=%v layout=%q", o.mode, o.layout)
	}
	if o.depth != 0 {
		t.Fatalf("heatmap should default to unlimited depth, got %d", o.depth)
	}
	if o.top != 5 || o.allocated || o.nested {
		t.Fatalf("top=%d allocated=%v nested=%v", o.top, o.allocated, o.nested)
	}
	for _, need := range []entry.Needs{entry.NeedSize, entry.NeedOwner, entry.NeedBlocks} {
		if o.needs&need == 0 {
			t.Fatalf("heatmap needs %b: %b", need, o.needs)
		}
	}

	f.depth = 2
	f.allocated = true
	f.nested = true
	o, err = resolve(f, changedSet("heatmap", "top", "depth", "allocated", "nested"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.depth != 2 || !o.allocated || !o.nested {
		t.Fatalf("depth=%d allocated=%v nested=%v", o.depth, o.allocated, o.nested)
	}

	cfg := config.Defaults()
	cfg.Heatmap.Top = 3
	cfg.Heatmap.Allocated = true
	f = baseFlags()
	f.heatmap = true
	o, err = resolve(f, changedSet("heatmap"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.top != 3 || !o.allocated {
		t.Fatalf("config heatmap not applied: top=%d allocated=%v", o.top, o.allocated)
	}
}

func TestResolveHeatmapConflicts(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*flagValues)
	}{
		{"heatmap+tree", func(f *flagValues) { f.heatmap, f.tree = true, true }},
		{"heatmap+long", func(f *flagValues) { f.heatmap, f.long = true, true }},
		{"heatmap+visual", func(f *flagValues) { f.heatmap, f.visual = true, true }},
		{"heatmap+git", func(f *flagValues) { f.heatmap, f.git = true, true }},
		{"allocated alone", func(f *flagValues) { f.allocated = true }},
		{"top alone", func(f *flagValues) { f.top = 4 }},
		{"nested alone", func(f *flagValues) { f.nested = true }},
	}
	for _, tc := range cases {
		f := baseFlags()
		tc.mut(f)
		if _, err := resolve(f, changedSet("top"), config.Defaults(), ttyEnv(), nil); err == nil {
			t.Errorf("%s: expected a usage error", tc.name)
		} else if !IsUsage(err) {
			t.Errorf("%s: not a usage error: %v", tc.name, err)
		}
	}
}

func TestResolveJSON(t *testing.T) {
	f := baseFlags()
	f.json = true
	o, err := resolve(f, changedSet(), config.Defaults(), ttyEnv(), []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeJSON {
		t.Fatalf("mode=%v", o.mode)
	}
	o, err = resolve(f, changedSet(), config.Defaults(), ttyEnv(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("json with multiple paths should resolve: %v", err)
	}
	if o.mode != ModeJSON || len(o.targets) != 2 {
		t.Fatalf("multi-path json: mode=%v targets=%v", o.mode, o.targets)
	}

	f = baseFlags()
	f.json = true
	f.tree = true
	o, err = resolve(f, changedSet(), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeJSON {
		t.Fatalf("json should win over tree, got %v", o.mode)
	}
}

func TestResolveHeatmapJSON(t *testing.T) {
	f := baseFlags()
	f.heatmap, f.json = true, true
	o, err := resolve(f, changedSet("heatmap", "json"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeHeatmapJSON || o.layout != "heatmap-json" {
		t.Fatalf("mode=%v layout=%q", o.mode, o.layout)
	}
	if o.depth != 0 {
		t.Fatalf("heatmap json should default to unlimited depth, got %d", o.depth)
	}
}

func TestConfigPrecedence(t *testing.T) {
	cfg := config.Defaults()
	cfg.Listing.Tree = true
	cfg.Listing.Sort = "size"
	cfg.Listing.All = true
	cfg.Theme = "dracula"
	cfg.Listing.Depth = 2

	f := baseFlags()
	o, err := resolve(f, changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeTree || o.depth != 2 || o.sort.Key != entry.SortSize || !o.all {
		t.Fatalf("config not applied: mode=%v depth=%d sort=%v all=%v", o.mode, o.depth, o.sort.Key, o.all)
	}
	if o.style.Theme().ID != "dracula" {
		t.Fatalf("theme=%q", o.style.Theme().ID)
	}

	f = baseFlags()
	f.theme = "cyberpunk"
	f.sort = "name"
	f.depth = 1
	o, err = resolve(f, changedSet("theme", "sort", "depth"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.style.Theme().ID != "cyberpunk" || o.sort.Key != entry.SortName || o.depth != 1 {
		t.Fatalf("flags did not override config: %+v", o)
	}
}

func TestColorPrecedence(t *testing.T) {
	cfg := config.Defaults()

	env := ttyEnv()
	env.NoColor = true
	o, err := resolve(baseFlags(), changedSet(), cfg, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.profile != theme.NoColor {
		t.Fatalf("NO_COLOR ignored: %v", o.profile)
	}

	f := baseFlags()
	f.color = "always"
	o, err = resolve(f, changedSet("color"), cfg, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.profile != theme.TrueColor {
		t.Fatalf("--color=always should win over NO_COLOR: %v", o.profile)
	}

	f = baseFlags()
	f.noColor = true
	f.color = "always"
	o, err = resolve(f, changedSet("color"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.profile != theme.NoColor {
		t.Fatalf("--no-color should win: %v", o.profile)
	}
}

func TestIconsAndPipes(t *testing.T) {
	o, err := resolve(baseFlags(), changedSet(), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.style.Icons() {
		t.Fatal("icons should be on for a UTF-8 TTY")
	}
	o, err = resolve(baseFlags(), changedSet(), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.style.Icons() {
		t.Fatal("icons should be off when piped")
	}
	if o.width != 0 {
		t.Fatalf("piped width should be unlimited (0), got %d", o.width)
	}

	f := baseFlags()
	f.width = 72
	o, err = resolve(f, changedSet("width"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.width != 72 {
		t.Fatalf("--width ignored: %d", o.width)
	}
}

func TestLinkTargetsCanBeDisabled(t *testing.T) {
	cfg := config.Defaults()
	cfg.Listing.LinkTargets = false
	o, err := resolve(baseFlags(), changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.needs&entry.NeedLink != 0 {
		t.Fatalf("link resolution should be disabled, needs=%b", o.needs)
	}
}

func TestExplicitZeroWidthMeansAuto(t *testing.T) {
	f := baseFlags()
	f.width = 0
	o, err := resolve(f, changedSet("width"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.width != 100 {
		t.Fatalf("--width 0 on a TTY should use the terminal width, got %d", o.width)
	}
	f = baseFlags()
	f.width = 0
	o, err = resolve(f, changedSet("width"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.width != 0 {
		t.Fatalf("--width 0 when piped stays unlimited, got %d", o.width)
	}
}

func TestTreeSizesNeedsInodeIdentity(t *testing.T) {
	for _, noOwner := range []bool{false, true} {
		f := baseFlags()
		f.tree = true
		f.sizes = true
		f.noOwner = noOwner
		o, err := resolve(f, changedSet("tree", "sizes", "no-owner"), config.Defaults(), ttyEnv(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if o.mode != ModeTree || !o.sizes {
			t.Fatalf("no-owner=%v: mode=%v sizes=%v", noOwner, o.mode, o.sizes)
		}
		// --sizes sums hardlinks once, which needs dev/ino/nlink even when the
		// owner column is hidden.
		if o.needs&entry.NeedOwner == 0 {
			t.Fatalf("no-owner=%v: tree --sizes lost inode identity metadata", noOwner)
		}
	}
}

func TestQuietPrecedence(t *testing.T) {
	cfg := config.Defaults()
	cfg.Quiet = true
	o, err := resolve(baseFlags(), changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.quiet {
		t.Fatal("config quiet should apply")
	}

	// An explicit false wins over the file, like every other boolean.
	o, err = resolve(baseFlags(), changedSet("quiet"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.quiet {
		t.Fatal("--quiet=false should override config quiet")
	}

	f := baseFlags()
	f.quiet = true
	o, err = resolve(f, changedSet("quiet"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.quiet {
		t.Fatal("--quiet should enable quiet")
	}
}

func TestOwnerToggle(t *testing.T) {
	cfg := config.Defaults()
	cfg.Listing.Owner = false
	o, err := resolve(baseFlags(), changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.owner {
		t.Fatal("owner should be off from config")
	}
	f := baseFlags()
	f.noOwner = true
	o, err = resolve(f, changedSet(), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.owner {
		t.Fatal("--no-owner should win")
	}
	f = baseFlags()
	f.long = true
	f.noOwner = true
	o, err = resolve(f, changedSet("long"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.needs&entry.NeedOwner != 0 {
		t.Fatal("--no-owner should not pay for owner metadata")
	}
}

func TestResolveFiltering(t *testing.T) {
	f := baseFlags()
	f.ignore = []string{"node_modules", "*.log"}
	f.gitIgnore = true
	o, err := resolve(f, changedSet("ignore", "git-ignore"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.ignore) != 2 || !o.gitIgnore {
		t.Fatalf("ignore=%v git-ignore=%v", o.ignore, o.gitIgnore)
	}

	f = baseFlags()
	f.ignore = []string{"cache"}
	o, err = resolve(f, changedSet("exclude"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.ignore) != 1 || o.ignore[0] != "cache" {
		t.Fatalf("--exclude alias=%v", o.ignore)
	}

	f = baseFlags()
	f.across = true
	o, err = resolve(f, changedSet("across"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.across {
		t.Fatal("--across not applied")
	}

	cfg := config.Defaults()
	cfg.Listing.Ignore = []string{"dist"}
	cfg.Listing.GitIgnore = true
	cfg.Listing.Only = "dirs"
	f = baseFlags()
	o, err = resolve(f, changedSet(), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.only != fsx.OnlyDirs || !o.gitIgnore || len(o.ignore) != 1 || o.ignore[0] != "dist" {
		t.Fatalf("config not applied: only=%v git=%v ignore=%v", o.only, o.gitIgnore, o.ignore)
	}

	// Explicit flags replace the config list; an explicit false wins for bools.
	f = baseFlags()
	f.ignore = []string{"build"}
	o, err = resolve(f, changedSet("ignore", "git-ignore"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.ignore) != 1 || o.ignore[0] != "build" || o.gitIgnore {
		t.Fatalf("flags did not replace config: ignore=%v git=%v", o.ignore, o.gitIgnore)
	}

	// --only cannot hide directories in recursive or interactive views.
	f = baseFlags()
	f.only = "dirs"
	f.tree = true
	if _, err := resolve(f, changedSet("only", "tree"), config.Defaults(), ttyEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--only with --tree: want usage error, got %v", err)
	}

	// A config-only value must not break an unrelated view.
	cfg = config.Defaults()
	cfg.Listing.Only = "dirs"
	f = baseFlags()
	f.interactive = true
	o, err = resolve(f, changedSet("interactive"), cfg, ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.only != fsx.OnlyAll {
		t.Fatalf("config-only should be ignored in interactive mode, got %v", o.only)
	}

	// Explicit --only with interactive is a usage error.
	f = baseFlags()
	f.only = "files"
	f.interactive = true
	if _, err := resolve(f, changedSet("only", "interactive"), config.Defaults(), ttyEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--only with --interactive: want usage error, got %v", err)
	}

	// Invalid values and patterns fail before scanning.
	for _, mut := range []func(*flagValues){
		func(f *flagValues) { f.only = "symlinks" },
		func(f *flagValues) { f.ignore = []string{"["} },
	} {
		f = baseFlags()
		mut(f)
		if _, err := resolve(f, changedSet("only", "ignore"), config.Defaults(), ttyEnv(), nil); err == nil || !IsUsage(err) {
			t.Fatalf("invalid filter: want usage error, got %v", err)
		}
	}
}

func TestResolveChoose(t *testing.T) {
	f := baseFlags()
	f.choose = true
	o, err := resolve(f, changedSet("choose"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeInteractive || !o.choose {
		t.Fatalf("mode=%v choose=%v", o.mode, o.choose)
	}

	// --choose is a full-screen mode and rejects other views, like --interactive.
	for _, mut := range []func(*flagValues){
		func(f *flagValues) { f.tree = true },
		func(f *flagValues) { f.json = true },
		func(f *flagValues) { f.git = true },
	} {
		f = baseFlags()
		f.choose = true
		mut(f)
		if _, err := resolve(f, changedSet("choose", "tree", "json", "git"), config.Defaults(), ttyEnv(), nil); err == nil || !IsUsage(err) {
			t.Fatalf("--choose with another view: want usage error, got %v", err)
		}
	}
}

func TestResolveParityFlags(t *testing.T) {
	f := baseFlags()
	f.classify = true
	o, err := resolve(f, changedSet("classify"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.classify != theme.Always {
		t.Fatalf("classify=%v", o.classify)
	}

	f = baseFlags()
	f.noClassify = true
	o, err = resolve(f, changedSet("no-classify"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.classify != theme.Never {
		t.Fatalf("classify=%v", o.classify)
	}

	f = baseFlags()
	f.hyperlink = "always"
	o, err = resolve(f, changedSet("hyperlink"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.hyperlink {
		t.Fatal("hyperlink=always should force links")
	}

	f = baseFlags()
	f.long = true
	f.timeStyle = "iso"
	o, err = resolve(f, changedSet("long", "time-style"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.timeStyle.String() != "iso" {
		t.Fatalf("time style=%v", o.timeStyle)
	}

	f = baseFlags()
	f.fullTime = true
	o, err = resolve(f, changedSet("full-time"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeLong || o.timeStyle.String() != "full-iso" {
		t.Fatalf("full time mode=%v style=%v", o.mode, o.timeStyle)
	}

	f = baseFlags()
	f.inode, f.links, f.blocks, f.total = true, true, true, true
	o, err = resolve(f, changedSet("inode", "links", "blocks", "total"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeLong || !o.inode || !o.links || !o.blocks || !o.total {
		t.Fatalf("mode=%v inode=%v links=%v blocks=%v total=%v", o.mode, o.inode, o.links, o.blocks, o.total)
	}

	f = baseFlags()
	f.sort = "type,name"
	o, err = resolve(f, changedSet("sort"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.sort.Keys) != 2 || o.sort.Keys[0] != entry.SortType || o.sort.Keys[1] != entry.SortName {
		t.Fatalf("sort keys=%v", o.sort.Keys)
	}

	// Inode/link columns still need the ownership metadata when the owner
	// column itself is hidden.
	f = baseFlags()
	f.inode = true
	f.noOwner = true
	o, err = resolve(f, changedSet("inode", "no-owner"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.needs&entry.NeedOwner == 0 {
		t.Fatal("--inode --no-owner lost dev/ino metadata")
	}

	// NO_ICONS is a default; an explicit --icons wins.
	cfg := config.Defaults()
	cfg.Icons = "always"
	env := pipeEnv()
	env.NoIcons = true
	f = baseFlags()
	o, err = resolve(f, changedSet(), cfg, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.style.Icons() {
		t.Fatal("NO_ICONS should disable icons from config")
	}
	f = baseFlags()
	f.icons = "always"
	o, err = resolve(f, changedSet("icons"), cfg, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.style.Icons() {
		t.Fatal("--icons=always should override NO_ICONS")
	}

	f = baseFlags()
	f.noIcons = true
	o, err = resolve(f, changedSet("no-icons"), config.Defaults(), ttyEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.style.Icons() {
		t.Fatal("--no-icons should disable icons")
	}

	if _, err := resolve(baseFlags(), changedSet("time-style"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--time-style alone: want usage error, got %v", err)
	}
	f = baseFlags()
	f.tree, f.inode = true, true
	if _, err := resolve(f, changedSet("tree", "inode"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--inode with --tree: want usage error, got %v", err)
	}
	f = baseFlags()
	f.classify, f.noClassify = true, true
	if _, err := resolve(f, changedSet("classify", "no-classify"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--classify --no-classify: want usage error, got %v", err)
	}
}

func TestResolveShortSortFlags(t *testing.T) {
	f := baseFlags()
	f.sortSize = true
	o, err := resolve(f, changedSet("sort-size"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.sort.Key != entry.SortSize || !o.sort.Reverse {
		t.Fatalf("-S: key=%v reverse=%v", o.sort.Key, o.sort.Reverse)
	}

	f = baseFlags()
	f.sortTime = true
	f.accessTime = true
	o, err = resolve(f, changedSet("sort-time", "access-time"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.sort.Key != entry.SortAtime || !o.sort.Reverse {
		t.Fatalf("-tu: key=%v reverse=%v", o.sort.Key, o.sort.Reverse)
	}

	f = baseFlags()
	f.sortTime = true
	f.changeTime = true
	o, err = resolve(f, changedSet("sort-time", "change-time"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.sort.Key != entry.SortCtime || !o.sort.Reverse {
		t.Fatalf("-tc: key=%v reverse=%v", o.sort.Key, o.sort.Reverse)
	}

	// -r flips the ls-style descending default.
	f = baseFlags()
	f.sortSize = true
	f.reverse = true
	o, err = resolve(f, changedSet("sort-size", "reverse"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.sort.Key != entry.SortSize || o.sort.Reverse {
		t.Fatalf("-Sr: key=%v reverse=%v", o.sort.Key, o.sort.Reverse)
	}

	f = baseFlags()
	f.sortSize, f.sortTime = true, true
	if _, err := resolve(f, changedSet("sort-size", "sort-time"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("-S -t: want usage error, got %v", err)
	}

	f = baseFlags()
	f.sortSize = true
	f.sort = "name"
	if _, err := resolve(f, changedSet("sort-size", "sort"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("-S --sort: want usage error, got %v", err)
	}
}

func TestResolveFind(t *testing.T) {
	f := baseFlags()
	f.find = "cryptex"
	f.findLimit = 0
	o, err := resolve(f, changedSet("find"), config.Defaults(), pipeEnv(), []string{"/"})
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeFind || o.find != "cryptex" || o.depth != 0 || o.needs != 0 || o.findLimit != 0 || o.findMode != findAuto || o.findFormat != findFormatLong {
		t.Fatalf("find options: mode=%v find=%q depth=%d needs=%d limit=%d mode=%v format=%v", o.mode, o.find, o.depth, o.needs, o.findLimit, o.findMode, o.findFormat)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.json = true
	o, err = resolve(f, changedSet("find", "json"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.mode != ModeFind || !o.findJSON {
		t.Fatalf("find json: mode=%v json=%v", o.mode, o.findJSON)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.depth = 3
	o, err = resolve(f, changedSet("find", "depth"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.depth != 3 {
		t.Fatalf("find depth=%d", o.depth)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findMode = "fuzzy"
	o, err = resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findMode != findFuzzy {
		t.Fatalf("find mode=%v", o.findMode)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findMode = "substring"
	o, err = resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findMode != findSubstring {
		t.Fatalf("find mode=%v", o.findMode)
	}

	f = baseFlags()
	f.find = `^cryptex.*\.dmg$`
	f.findMode = "regex"
	o, err = resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findMode != findRegex || o.findRE == nil {
		t.Fatalf("find regex mode=%v re=%v", o.findMode, o.findRE)
	}
	if !o.findRE.MatchString("Cryptex.DMG") || o.findRE.MatchString("cryptex.dmg.bak") {
		t.Fatalf("find regex did not compile case-insensitively: %v", o.findRE)
	}

	f = baseFlags()
	f.find = "["
	f.findMode = "regex"
	if _, err := resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("invalid regex: want usage error, got %v", err)
	}

	// The query DSL is opt-in by field and only asks for the metadata it uses.
	f = baseFlags()
	f.find = "ext:go path:src type:file"
	o, err = resolve(f, changedSet("find"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findQuery == nil || o.needs != 0 {
		t.Fatalf("name-only DSL: query=%v needs=%d", o.findQuery, o.needs)
	}
	f = baseFlags()
	f.find = "size:>1M"
	o, err = resolve(f, changedSet("find"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findQuery == nil || o.needs != entry.NeedSize {
		t.Fatalf("size DSL needs=%d", o.needs)
	}
	f = baseFlags()
	f.find = "size:>1K mtime:<7d"
	o, err = resolve(f, changedSet("find"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.needs != entry.NeedSize|entry.NeedMtime {
		t.Fatalf("size+mtime needs=%d", o.needs)
	}
	f = baseFlags()
	f.find = "ext:go"
	f.findMode = "literal"
	o, err = resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findQuery != nil || o.findMode != findSubstring {
		t.Fatalf("literal escape: query=%v mode=%v", o.findQuery, o.findMode)
	}
	f = baseFlags()
	f.find = "size:>1X"
	if _, err := resolve(f, changedSet("find"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("invalid DSL: want usage error, got %v", err)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findFormat = "path"
	o, err = resolve(f, changedSet("find", "find-format"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.findFormat != findFormatPath {
		t.Fatalf("find format=%v", o.findFormat)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findFast = true
	o, err = resolve(f, changedSet("find", "find-fast"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.findFast {
		t.Fatal("find fast not applied")
	}
	f = baseFlags()
	f.findFast = true
	if _, err := resolve(f, changedSet("find-fast"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--find-fast alone: want usage error, got %v", err)
	}
	f = baseFlags()
	f.find = "cryptex"
	f.includeCloud = true
	o, err = resolve(f, changedSet("find", "include-cloud"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.includeCloud {
		t.Fatal("include-cloud not applied")
	}
	// --include-cloud is valid outside find because it governs every recursive
	// scan (heatmap, tree, visual, -R and compare).
	f = baseFlags()
	f.includeCloud = true
	o, err = resolve(f, changedSet("include-cloud"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.includeCloud {
		t.Fatal("include-cloud alone not applied")
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findFormat = "bogus"
	if _, err := resolve(f, changedSet("find", "find-format"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("invalid find format: want usage error, got %v", err)
	}
	f = baseFlags()
	f.findFormat = "path"
	if _, err := resolve(f, changedSet("find-format"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--find-format alone: want usage error, got %v", err)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.findLimit = 100
	f.findMode = "bogus"
	if _, err := resolve(f, changedSet("find", "find-mode"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("invalid find mode: want usage error, got %v", err)
	}
	f = baseFlags()
	f.findMode = "fuzzy"
	if _, err := resolve(f, changedSet("find-mode"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--find-mode alone: want usage error, got %v", err)
	}

	f = baseFlags()
	f.find = "cryptex"
	f.print0 = true
	o, err = resolve(f, changedSet("find", "print0"), config.Defaults(), pipeEnv(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.print0 || o.findFormat != findFormatPath {
		t.Fatalf("print0=%v format=%v", o.print0, o.findFormat)
	}
	f = baseFlags()
	f.find = "cryptex"
	f.print0, f.json = true, true
	if _, err := resolve(f, changedSet("find", "print0", "json"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--print0 --json: want usage error, got %v", err)
	}
	f = baseFlags()
	f.print0 = true
	if _, err := resolve(f, changedSet("print0"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--print0 alone: want usage error, got %v", err)
	}

	for _, mut := range []func(*flagValues){
		func(f *flagValues) { f.find, f.tree = "x", true },
		func(f *flagValues) { f.find, f.long = "x", true },
		func(f *flagValues) { f.find, f.heatmap = "x", true },
		func(f *flagValues) { f.find, f.git = "x", true },
	} {
		f = baseFlags()
		f.find = "x"
		f.findLimit = 100
		mut(f)
		if _, err := resolve(f, changedSet("find", "tree", "long", "heatmap", "git"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
			t.Fatalf("find conflict: want usage error, got %v", err)
		}
	}

	f = baseFlags()
	f.findLimit = 5
	if _, err := resolve(f, changedSet("find-limit"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("--find-limit alone: want usage error, got %v", err)
	}
	f = baseFlags()
	f.find = "x"
	f.findLimit = -1
	if _, err := resolve(f, changedSet("find", "find-limit"), config.Defaults(), pipeEnv(), nil); err == nil || !IsUsage(err) {
		t.Fatalf("negative --find-limit: want usage error, got %v", err)
	}
}

func TestInvalidSort(t *testing.T) {
	f := baseFlags()
	f.sort = "colour"
	if _, err := resolve(f, changedSet("sort"), config.Defaults(), ttyEnv(), nil); err == nil {
		t.Fatal("expected error")
	} else if !IsUsage(err) {
		t.Fatalf("want usage error, got %v", err)
	}
}
