package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/explorer"
	fsx "github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/ignore"
	"github.com/devinatencio/lsdx/internal/lscolors"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

// Mode is the resolved output layout. Flags that merely decorate a listing
// (sort, color, depth) are not modes.
type Mode string

const (
	ModeGrid        Mode = "grid"
	ModeOneLine     Mode = "oneline"
	ModeLong        Mode = "long"
	ModeTree        Mode = "tree"
	ModeVisual      Mode = "visual"
	ModeSmart       Mode = "smart"
	ModeHeatmap     Mode = "heatmap"
	ModeHeatmapJSON Mode = "heatmap-json"
	ModeInteractive Mode = "interactive"
	ModeJSON        Mode = "json"
	ModeFind        Mode = "find"
	ModeCompare     Mode = "compare"
)

// timeField selects which timestamp long views display.
type timeField uint8

const (
	TimeMod timeField = iota
	TimeAccess
	TimeChange
	TimeBirth
)

// quotingStyle controls how filenames are rendered when they contain
// special characters.
type quotingStyle uint8

const (
	QuoteLiteral quotingStyle = iota
	QuoteShell
	QuoteShellEscape
	QuoteCEscape
	QuoteEscape
)

func parseQuotingStyle(s string) (quotingStyle, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "literal", "none":
		return QuoteLiteral, nil
	case "shell":
		return QuoteShell, nil
	case "shell-escape", "shell-escapes":
		return QuoteShellEscape, nil
	case "c":
		return QuoteCEscape, nil
	case "escape":
		return QuoteEscape, nil
	}
	return QuoteLiteral, fmt.Errorf("unknown quoting style %q (want literal, shell, shell-escape, c, escape)", s)
}

// isJSON reports whether the mode's output is a JSON document (and therefore
// may be wrapped in sections for multiple targets).
func (m Mode) isJSON() bool {
	return m == ModeJSON || m == ModeHeatmapJSON
}

// flagValues is the raw command line. Precedence is applied in resolve.
type flagValues struct {
	quiet         bool
	human         bool
	all           bool
	long          bool
	tree          bool
	recursive     bool
	oneline       bool
	across        bool
	reverse       bool
	sortSize      bool
	sortTime      bool
	json          bool
	print0        bool
	mime          bool
	noColor       bool
	noOwner       bool
	numericOwner  bool
	sizeColor     bool
	sizeSI        bool
	sizeBlock     string
	sizeBlockK    bool
	bars          bool
	sizes         bool
	allocated     bool
	apparent      bool
	summary       bool
	nested        bool
	top           int
	dirsFirst     bool
	only          string
	gitIgnore     bool
	ignore        []string
	choose        bool
	classify      bool
	noClassify    bool
	quotingStyle  string
	hyperlink     string
	timeStyle     string
	metaColor     string
	fullTime      bool
	inode         bool
	links         bool
	blocks        bool
	total         bool
	noIcons       bool
	find          string
	findLimit     int
	findMode      string
	findFormat    string
	findFast      bool
	includeCloud  bool
	findRegexFlag bool

	sort  string
	depth int
	width int

	theme      string
	icons      string
	color      string
	images     string
	pdfPreview string
	lsColors   string
	pager      string
	noPager    bool
	watch      bool

	watchInterval time.Duration
	compare       bool

	accessTime bool
	changeTime bool

	configPath string

	// Recognized but scheduled for later phases.
	visual      bool
	smart       bool
	git         bool
	heatmap     bool
	interactive bool
}

func registerFlags(cmd *cobra.Command, f *flagValues) {
	fs := cmd.Flags()
	fs.BoolVarP(&f.all, "all", "a", false, "include entries whose name starts with a dot")
	fs.BoolVarP(&f.long, "long", "l", false, "long format: permissions, owner, size, time")
	fs.BoolVarP(&f.tree, "tree", "T", false, "recursive tree view")
	fs.BoolVarP(&f.recursive, "recursive", "R", false, "recursive flat listing (not a tree)")
	fs.BoolVarP(&f.oneline, "oneline", "1", false, "one entry per line")
	fs.BoolVarP(&f.reverse, "reverse", "r", false, "reverse the sort order")
	fs.BoolVarP(&f.across, "across", "x", false, "grid: fill rows left-to-right (ls -x)")
	fs.BoolVarP(&f.sortSize, "sort-size", "S", false, "sort by size, largest first (like ls -S)")
	fs.BoolVarP(&f.sortTime, "sort-time", "t", false, "sort by modification time, newest first (like ls -t)")
	fs.BoolVar(&f.json, "json", false, "machine-readable JSON output")
	fs.BoolVarP(&f.print0, "print0", "0", false, "separate output paths with NUL (find, choose)")
	fs.BoolVar(&f.mime, "mime", false, "show MIME types instead of descriptions (with --smart)")
	fs.BoolVar(&f.noColor, "no-color", false, "disable color (same as --color=never)")
	fs.BoolVar(&f.noOwner, "no-owner", false, "hide owner/group columns in long views")
	fs.BoolVarP(&f.numericOwner, "numeric-owner", "n", false, "show numeric UID/GID instead of names (implies --long)")
	fs.BoolVar(&f.sizeColor, "size-color", false, "paint sizes relative to the largest file (implies --long)")
	fs.BoolVar(&f.sizeSI, "si", false, "use SI (powers of 1000) units for sizes (implies --long)")
	fs.StringVar(&f.sizeBlock, "block-size", "", "print sizes in units of SIZE (e.g. 1K, 1M, 1024) (implies --long)")
	fs.BoolVarP(&f.sizeBlockK, "kblock", "k", false, "print sizes in 1024-byte blocks (same as --block-size=1K)")
	_ = fs.MarkHidden("kblock")
	fs.BoolVar(&f.bars, "bars", false, "show six-cell size bars in long views (implies --long)")
	fs.BoolVar(&f.sizes, "sizes", false, "tree: show directory subtree sizes")
	fs.BoolVarP(&f.quiet, "quiet", "q", false, "suppress non-fatal warnings")
	fs.BoolVarP(&f.human, "human-readable", "h", false, "human-readable sizes (default; accepted for ls compatibility)")
	fs.BoolVar(&f.dirsFirst, "dirs-first", false, "list directories before files")
	fs.BoolVar(&f.dirsFirst, "group-directories-first", false, "alias for --dirs-first")
	fs.BoolVarP(&f.classify, "classify", "F", false, "append type suffixes (/ @ = |)")
	fs.BoolVar(&f.noClassify, "no-classify", false, "never append type suffixes")
	fs.BoolVar(&f.noIcons, "no-icons", false, "disable icons (same as --icons=never)")
	fs.StringVar(&f.hyperlink, "hyperlink", "auto", "OSC 8 links: auto, always, never")
	fs.StringVar(&f.timeStyle, "time-style", "default", "time format: default, iso, long-iso, full-iso, long, relative, +FORMAT")
	fs.BoolVar(&f.fullTime, "full-time", false, "full ISO timestamp (same as --time-style=full-iso)")
	fs.BoolVarP(&f.all, "almost-all", "A", false, "include entries whose name starts with a dot, except . and ..")
	fs.BoolVarP(&f.accessTime, "access-time", "u", false, "show access time instead of modification time (implies --long)")
	fs.BoolVarP(&f.changeTime, "change-time", "c", false, "show change time instead of modification time (implies --long)")
	fs.StringVar(&f.metaColor, "meta-color", "theme", "long metadata colors: theme, text")
	fs.StringVar(&f.quotingStyle, "quoting-style", "literal", "quoting style for names: literal, shell, shell-escape, c, escape")
	fs.BoolVarP(&f.inode, "inode", "i", false, "print inode numbers (implies --long)")
	fs.BoolVar(&f.links, "links", false, "print link counts (implies --long)")
	fs.BoolVar(&f.blocks, "blocks", false, "print allocated 512-byte blocks (implies --long)")
	fs.BoolVar(&f.total, "total", false, "print a per-section total (implies --long)")
	fs.BoolVar(&f.allocated, "allocated", false, "heatmap: count allocated blocks instead of apparent size")
	fs.IntVar(&f.top, "top", 10, "heatmap: rows in the largest-files ranking")
	fs.BoolVar(&f.nested, "nested", false, "heatmap: keep nested directories instead of pruning them")
	fs.StringArrayVar(&f.ignore, "ignore", nil, "ignore glob (repeatable): base name or root-relative path")
	fs.StringArrayVar(&f.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&f.gitIgnore, "git-ignore", false, "honor .gitignore files from the listing root (read-only)")
	fs.StringVar(&f.only, "only", "all", "flat listings: all, dirs, files")

	fs.StringVar(&f.sort, "sort", "name", "sort keys, comma-separated: name, size, time, ctime, birthtime, type, ext, none")
	fs.IntVar(&f.depth, "depth", 4, "maximum tree depth (0 = unlimited)")
	fs.IntVar(&f.width, "width", 0, "output width in columns (0 = auto)")

	fs.StringVar(&f.theme, "theme", theme.Default, "color theme (list with: lsdx themes)")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&f.icons, "icons", "auto", "icons: auto, always, never")
	fs.StringVar(&f.color, "color", "auto", "color: auto, always, never")
	fs.StringVar(&f.images, "images", "auto", "explorer images: auto (default), blocks, kitty, sixel")
	fs.StringVar(&f.pdfPreview, "pdf-preview", "manual", "PDF previews in the explorer: manual, auto, off")
	fs.StringVar(&f.lsColors, "ls-colors", "auto", "use LS_COLORS for name colors: auto, always, never")
	fs.StringVar(&f.pager, "pager", "never", "page long output through $PAGER: never, auto, always")
	fs.BoolVar(&f.noPager, "no-pager", false, "disable paging (same as --pager=never)")
	fs.BoolVar(&f.watch, "watch", false, "re-list when the directory changes (Ctrl+C to stop)")
	fs.DurationVar(&f.watchInterval, "watch-interval", time.Second, "poll interval for --watch")
	fs.BoolVar(&f.compare, "compare", false, "compare two directory trees (requires two paths)")

	fs.BoolVar(&f.visual, "visual", false, "living directory overview with totals and bars")
	fs.BoolVar(&f.smart, "smart", false, "long view plus detected file types")
	fs.BoolVar(&f.git, "git", false, "show git status markers and branch")
	fs.BoolVar(&f.heatmap, "heatmap", false, "disk usage heatmap")
	fs.BoolVar(&f.interactive, "interactive", false, "full-screen interactive explorer")
	fs.BoolVar(&f.choose, "choose", false, "interactive picker: print chosen paths to stdout")
	fs.StringVar(&f.find, "find", "", "find entries by name/path under each path")
	fs.IntVar(&f.findLimit, "find-limit", 0, "maximum find matches (0 = unlimited)")
	fs.StringVar(&f.findMode, "find-mode", "auto", "find matching: auto, exact, literal, glob, regex, fuzzy")
	fs.StringVar(&f.findFormat, "find-format", "long", "find output: long, short, path")
	fs.BoolVar(&f.findFast, "find-fast", false, "find: skip common VCS/build/cache directories")
	fs.BoolVar(&f.includeCloud, "include-cloud", false, "include iCloud/cloud-sync directories in recursive scans")
	fs.BoolVar(&f.includeCloud, "find-cloud", false, "alias for --include-cloud")
	_ = fs.MarkHidden("find-cloud")

	cmd.PersistentFlags().StringVar(&f.configPath, "config", "", "config file (default: ~/.config/lsdx/config.yaml)")
}

// runOptions is fully resolved and immutable for the duration of a listing.
type runOptions struct {
	targets       []string
	quiet         bool
	mode          Mode
	layout        string
	width         int
	all           bool
	long          bool
	recursive     bool
	depth         int
	sort          entry.Sort
	needs         entry.Needs
	style         *theme.Style
	profile       theme.Profile
	workers       int
	maxEntries    int
	owner         bool
	numericOwner  bool
	sizeColor     bool
	sizeSI        bool
	sizeBlock     int64
	bars          bool
	sizes         bool
	mime          bool
	git           bool
	allocated     bool
	apparent      bool
	summary       bool
	nested        bool
	top           int
	images        explorer.ImagesMode
	pdfPreview    explorer.PDFPreviewMode
	ignore        []string
	gitIgnore     bool
	only          fsx.Only
	choose        bool
	print0        bool
	smart         bool
	across        bool
	classify      theme.Mode
	hyperlink     bool
	timeStyle     humanize.TimeStyle
	timeField     timeField
	metaText      bool
	quotingStyle  quotingStyle
	lsColors      *lscolors.Table
	pager         theme.Mode
	watch         bool
	watchInterval time.Duration
	compare       bool
	inode         bool
	links         bool
	blocks        bool
	total         bool
	find          string
	findLimit     int
	findJSON      bool
	findMode      findMode
	findRE        *regexp.Regexp
	findQuery     *queryDSL
	findFormat    findFormat
	findFast      bool
	includeCloud  bool
}

func resolve(f *flagValues, changed func(string) bool, cfg config.Config, env term.Env, targets []string) (*runOptions, error) {
	numericOwner := cfg.Listing.NumericOwner
	if changed("numeric-owner") {
		numericOwner = f.numericOwner
	}
	sizeColor := cfg.Listing.SizeColor
	if changed("size-color") {
		sizeColor = f.sizeColor
	}
	bars := cfg.Listing.Bars
	if changed("bars") {
		bars = f.bars
	}
	sizeBlock := int64(0)
	if f.sizeBlockK {
		sizeBlock = 1024
	}
	if f.sizeBlock != "" {
		parsed, err := parseBlockSize(f.sizeBlock)
		if err != nil {
			return nil, usagef("--block-size: %v", err)
		}
		sizeBlock = parsed
	}
	sizeSI := f.sizeSI
	if sizeSI && sizeBlock > 0 {
		return nil, usagef("--si and --block-size are mutually exclusive")
	}
	quiet := cfg.Quiet
	if changed("quiet") {
		quiet = f.quiet
	}
	ignorePatterns := cfg.Listing.Ignore
	if changed("ignore") || changed("exclude") {
		ignorePatterns = f.ignore
	}
	if err := ignore.Validate(ignorePatterns); err != nil {
		return nil, usagef("%v", err)
	}
	gitIgnore := cfg.Listing.GitIgnore
	if changed("git-ignore") {
		gitIgnore = f.gitIgnore
	}
	onlyName := cfg.Listing.Only
	if onlyName == "" {
		onlyName = "all"
	}
	if changed("only") {
		onlyName = f.only
	}
	only, err := fsx.ParseOnly(onlyName)
	if err != nil {
		return nil, usagef("--only: %v", err)
	}
	classifySpec := cfg.Listing.Classify
	if classifySpec == "" {
		classifySpec = "auto"
	}
	if changed("classify") && f.classify {
		classifySpec = "always"
	}
	if changed("no-classify") && f.noClassify {
		classifySpec = "never"
	}
	classify, err := theme.ParseMode(classifySpec)
	if err != nil {
		return nil, usagef("--classify: %v", err)
	}
	timeSpec := cfg.Listing.TimeStyle
	if timeSpec == "" {
		timeSpec = "default"
	}
	if changed("time-style") {
		timeSpec = f.timeStyle
	}
	if f.fullTime {
		timeSpec = "full-iso"
	}
	timeStyle, err := humanize.ParseTimeStyle(timeSpec)
	if err != nil {
		return nil, usagef("--time-style: %v", err)
	}
	metaSpec := cfg.Listing.MetaColor
	if metaSpec == "" {
		metaSpec = config.MetaColorTheme
	}
	if changed("meta-color") {
		metaSpec = f.metaColor
	}
	metaColor, err := config.ParseMetaColor(metaSpec)
	if err != nil {
		return nil, usagef("--meta-color: %v", err)
	}
	metaText := metaColor == config.MetaColorText
	tree := f.tree || cfg.Listing.Tree
	inode := f.inode || cfg.Listing.Inode
	links := f.links || cfg.Listing.Links
	blocks := f.blocks || cfg.Listing.Blocks
	total := f.total || cfg.Listing.Total
	long := f.long || cfg.Listing.Long || numericOwner || sizeColor || bars || inode || links || blocks || total || f.fullTime || sizeBlock > 0 || sizeSI || f.accessTime || f.changeTime
	visual := f.visual || cfg.Listing.Visual
	smart := f.smart || cfg.Listing.Smart
	mime := f.mime || cfg.Listing.Mime
	interactive := f.interactive || f.choose
	gitStatus := f.git
	if gitStatus && !cfg.Git.Enabled {
		return nil, usagef("--git is disabled by git.enabled in the configuration")
	}
	if interactive {
		// The explorer is its own view: configuration defaults for tree/long/
		// visual/smart must not leak into mode resolution.
		tree, long, visual, smart, mime = f.tree, f.long, f.visual, f.smart, f.mime
	}

	// Conflicts are checked against explicit flags, so a default set in the
	// config file cannot make an unrelated invocation fail.
	switch {
	case f.visual && f.smart:
		return nil, usagef("--visual and --smart are different views")
	case f.classify && f.noClassify:
		return nil, usagef("--classify and --no-classify are mutually exclusive")
	case f.noIcons && changed("icons"):
		return nil, usagef("--no-icons and --icons are mutually exclusive")
	case f.noPager && changed("pager"):
		return nil, usagef("--no-pager and --pager are mutually exclusive")
	case (f.inode || f.links || f.blocks || f.total) && (f.tree || f.visual || f.oneline || f.heatmap || f.json || interactive):
		return nil, usagef("--inode, --links, --blocks and --total apply to long or smart views")
	case f.find != "" && (interactive || f.tree || f.visual || f.heatmap || f.long || f.oneline || f.smart || f.git || f.mime || f.sizes || f.bars || f.sizeColor || f.inode || f.links || f.blocks || f.total):
		return nil, usagef("--find is its own output; drop the other view and layout flags")
	case (changed("time-style") || f.fullTime) && (f.tree || f.visual || f.oneline || f.heatmap || f.json || interactive):
		return nil, usagef("--time-style and --full-time require --long or --smart")
	case f.visual && f.long:
		return nil, usagef("--visual already shows sizes and counts; drop --long")
	case f.visual && f.oneline:
		return nil, usagef("--visual and --oneline are mutually exclusive")
	case f.smart && f.tree:
		return nil, usagef("--smart is a flat view; use it with --long or on its own")
	case f.smart && f.oneline:
		return nil, usagef("--smart and --oneline are mutually exclusive")
	case f.tree && f.oneline:
		return nil, usagef("--tree and --oneline are mutually exclusive")
	case f.recursive && f.tree:
		return nil, usagef("--recursive and --tree are mutually exclusive; --tree is already recursive")
	case f.heatmap && (f.tree || f.long || f.oneline || f.visual || f.smart):
		return nil, usagef("--heatmap is a view of its own; drop the other layout flags")
	case f.heatmap && f.git:
		return nil, usagef("--git markers do not apply to aggregated disk usage")
	case (f.sizeColor || f.bars) && (f.tree || f.visual || f.heatmap || f.json || interactive):
		return nil, usagef("--size-color and --bars apply to long or smart views")
	case (sizeBlock > 0 || sizeSI) && (f.tree || f.visual || f.heatmap || f.json || interactive):
		return nil, usagef("--block-size, -k and --si apply to long or smart views")
	case interactive && (f.tree || f.long || f.oneline || f.json || f.visual || f.smart || f.heatmap || f.git):
		return nil, usagef("--interactive is a full-screen view; drop the other view flags")
	}
	if interactive && changed("depth") {
		return nil, usagef("--depth does not apply to --interactive")
	}
	imagesMode, err := explorer.ParseImages(f.images)
	if err != nil {
		return nil, usagef("--images: %v", err)
	}
	if changed("images") && !interactive {
		return nil, usagef("--images requires --interactive")
	}
	pdfPreviewSpec := cfg.Preview.PDF
	if changed("pdf-preview") {
		pdfPreviewSpec = f.pdfPreview
	}
	pdfPreviewMode, err := explorer.ParsePDFPreview(pdfPreviewSpec)
	if err != nil {
		return nil, usagef("--pdf-preview: %v", err)
	}
	if changed("pdf-preview") && !interactive {
		return nil, usagef("--pdf-preview requires --interactive")
	}
	if f.allocated && !f.heatmap {
		return nil, usagef("--allocated requires --heatmap")
	}
	if f.apparent && !f.heatmap {
		return nil, usagef("--apparent requires --heatmap or du")
	}
	if f.summary && !f.heatmap {
		return nil, usagef("--summary requires --heatmap or du")
	}
	if f.summary && f.json {
		return nil, usagef("--summary and --json are mutually exclusive")
	}
	if changed("top") && !f.heatmap {
		return nil, usagef("--top requires --heatmap")
	}
	if changed("find-limit") && f.find == "" {
		return nil, usagef("--find-limit requires --find")
	}
	if f.findLimit < 0 {
		return nil, usagef("--find-limit must be >= 0 (0 means unlimited)")
	}
	if changed("find-mode") && f.find == "" {
		return nil, usagef("--find-mode requires --find")
	}
	findMatchMode, err := parseFindMode(f.findMode)
	if err != nil {
		return nil, usagef("--find-mode: %v", err)
	}
	var findRE *regexp.Regexp
	if findMatchMode == findRegex {
		re, rerr := regexp.Compile("(?i)" + f.find)
		if rerr != nil {
			return nil, usagef("find mode regex: %v", rerr)
		}
		findRE = re
	}
	var findQuery *queryDSL
	if findMatchMode == findAuto && f.find != "" {
		findQuery, err = parseQueryDSL(f.find)
		if err != nil {
			return nil, usagef("find query: %v", err)
		}
	}
	if changed("find-format") && f.find == "" {
		return nil, usagef("--find-format requires --find")
	}
	if changed("find-fast") && f.find == "" {
		return nil, usagef("--find-fast requires --find")
	}
	findOutput, err := parseFindFormat(f.findFormat)
	if err != nil {
		return nil, usagef("--find-format: %v", err)
	}
	if f.print0 && f.find == "" && !f.choose {
		return nil, usagef("--print0 requires --find or --choose")
	}
	if f.print0 && f.find != "" && f.json {
		return nil, usagef("--print0 and --json cannot be combined")
	}
	if f.print0 && f.find != "" {
		findOutput = findFormatPath
	}
	if f.nested && !f.heatmap {
		return nil, usagef("--nested requires --heatmap")
	}
	if mime && !smart {
		return nil, usagef("--mime requires --smart")
	}

	var mode Mode
	switch {
	case f.compare:
		mode = ModeCompare
	case interactive:
		mode = ModeInteractive
	case f.find != "":
		mode = ModeFind
	case f.heatmap && f.json:
		mode = ModeHeatmapJSON
	case f.json:
		mode = ModeJSON
	case visual:
		mode = ModeVisual
	case f.heatmap:
		mode = ModeHeatmap
	case tree:
		mode = ModeTree
	case smart:
		mode = ModeSmart
	case long:
		mode = ModeLong
	case f.oneline:
		mode = ModeOneLine
	default:
		mode = ModeGrid
	}
	if mime && mode != ModeSmart {
		return nil, usagef("--mime requires --smart")
	}
	if f.recursive && mode != ModeGrid && mode != ModeOneLine && mode != ModeLong && mode != ModeSmart {
		return nil, usagef("--recursive applies to flat listings (default, --oneline, --long, --smart)")
	}
	if f.compare {
		if len(targets) != 2 {
			return nil, usagef("--compare requires exactly two paths")
		}
		if f.json || f.tree || f.visual || f.heatmap || f.smart || f.long || f.oneline || f.interactive || f.find != "" || f.recursive {
			return nil, usagef("--compare is its own view; drop the other view and layout flags")
		}
	}
	if f.watch {
		if f.compare {
			return nil, usagef("--watch and --compare are mutually exclusive")
		}
		if len(targets) > 1 {
			return nil, usagef("--watch accepts a single path")
		}
		if mode == ModeInteractive || mode == ModeFind {
			return nil, usagef("--watch applies to listing views, not --interactive or --find")
		}
	}
	// -u selects access time, -c selects change time; default is modification time.
	timeField := TimeMod
	switch {
	case f.accessTime && f.changeTime:
		return nil, usagef("-u and -c are mutually exclusive")
	case f.accessTime:
		timeField = TimeAccess
	case f.changeTime:
		timeField = TimeChange
	}
	if timeField != TimeMod && mode != ModeLong && mode != ModeSmart &&
		!(mode == ModeFind && findOutput == findFormatLong) {
		return nil, usagef("-u and -c require --long, --smart or --find-format=long")
	}

	quotingStyle, err := parseQuotingStyle(f.quotingStyle)
	if err != nil {
		return nil, usagef("--quoting-style: %v", err)
	}
	if f.sizes && mode != ModeTree {
		return nil, usagef("--sizes requires --tree")
	}
	if (changed("inode") || changed("links") || changed("blocks") || changed("total")) &&
		mode != ModeLong && mode != ModeSmart {
		return nil, usagef("--inode, --links, --blocks and --total require --long or --smart")
	}
	if (changed("time-style") || f.fullTime) && mode != ModeLong && mode != ModeSmart &&
		!(mode == ModeFind && findOutput == findFormatLong) {
		return nil, usagef("--time-style and --full-time require --long, --smart or --find-format=long")
	}
	if only != fsx.OnlyAll && (mode == ModeTree || mode == ModeVisual || mode == ModeHeatmap || mode == ModeHeatmapJSON || mode == ModeInteractive || mode == ModeCompare) {
		if changed("only") {
			return nil, usagef("--only applies to flat listings; recursive and interactive views need every directory")
		}
		// A value from the configuration must not break an unrelated view.
		only = fsx.OnlyAll
	}

	recursive := mode == ModeTree || mode == ModeVisual || mode == ModeHeatmap || mode == ModeHeatmapJSON || mode == ModeFind || mode == ModeCompare || f.recursive
	depth := cfg.Listing.Depth
	if (mode == ModeHeatmap || mode == ModeHeatmapJSON || mode == ModeFind || mode == ModeCompare || f.recursive) && !changed("depth") {
		depth = 0 // recursive searches are complete unless the user limits them
	}
	if changed("depth") {
		if !recursive {
			return nil, usagef("--depth requires --tree, --visual, --recursive or --heatmap")
		}
		depth = f.depth
	}
	if depth < 0 {
		return nil, usagef("--depth must be >= 0 (0 means unlimited)")
	}
	if !recursive {
		depth = 1
	}

	if f.sortSize && f.sortTime {
		return nil, usagef("-S and -t are mutually exclusive")
	}
	if (f.sortSize || f.sortTime) && changed("sort") {
		return nil, usagef("-S/-t cannot be combined with --sort")
	}
	sortName := cfg.Listing.Sort
	if changed("sort") {
		sortName = f.sort
	}
	switch {
	case f.sortSize:
		sortName = "size"
	case f.sortTime:
		switch {
		case f.accessTime:
			sortName = "atime"
		case f.changeTime:
			sortName = "ctime"
		default:
			sortName = "time"
		}
	}
	keys, err := entry.ParseSortKeys(sortName)
	if err != nil {
		return nil, usagef("%v", err)
	}
	reverse := f.reverse
	if f.sortSize || f.sortTime {
		// ls -S and ls -t sort largest/newest first; -r flips that.
		reverse = !reverse
	}
	so := entry.Sort{Key: keys[0], Keys: keys, Reverse: reverse, DirsFirst: f.dirsFirst || cfg.Listing.DirsFirst}

	width := 0
	switch {
	case changed("width") && f.width < 0:
		return nil, usagef("--width must be >= 0")
	case changed("width") && f.width > 0:
		width = f.width
	case env.TTY:
		width = env.Width
	}
	owner := cfg.Listing.Owner && !f.noOwner
	allocated := f.allocated || ((mode == ModeHeatmap || mode == ModeHeatmapJSON) && cfg.Heatmap.Allocated)
	if f.apparent {
		// du's default is allocated blocks; --apparent opts out explicitly.
		allocated = false
	}
	top := cfg.Heatmap.Top
	if changed("top") {
		top = f.top
	}
	if top <= 0 {
		return nil, usagef("--top must be > 0")
	}

	colorMode := theme.Auto
	spec := cfg.Color
	if changed("color") {
		spec = f.color
	}
	colorMode, err = theme.ParseMode(spec)
	if err != nil {
		return nil, usagef("--color: %v", err)
	}
	if f.noColor {
		colorMode = theme.Never
	} else if env.NoColor && !changed("color") {
		// NO_COLOR is a default, not an override: --color=always still wins.
		colorMode = theme.Never
	}

	iconSpec := cfg.Icons
	if changed("icons") {
		iconSpec = f.icons
	} else if env.NoIcons || f.noIcons {
		// NO_ICONS is a default, not an override: --icons=always still wins.
		iconSpec = "never"
	}
	iconMode, err := theme.ParseMode(iconSpec)
	if err != nil {
		return nil, usagef("--icons: %v", err)
	}

	themeName := cfg.Theme
	if changed("theme") {
		themeName = f.theme
	}
	th, err := theme.Get(themeName)
	if err != nil {
		return nil, usagef("%v", err)
	}

	tenv := theme.Env{
		TTY:         env.TTY,
		TERM:        env.TERM,
		ColorTerm:   env.ColorTerm,
		TermProgram: env.TermProgram,
		VTEVersion:  env.VTEVersion,
		Lang:        env.Lang,
		NoColor:     env.NoColor,
	}
	profile := theme.DetectProfile(tenv, colorMode)
	useIcons := theme.DetectIcons(tenv, iconMode)
	style := theme.NewStyle(th, profile, useIcons)

	linkSpec := cfg.Listing.Hyperlink
	if linkSpec == "" {
		linkSpec = "auto"
	}
	if changed("hyperlink") {
		linkSpec = f.hyperlink
	}
	linkMode, err := theme.ParseMode(linkSpec)
	if err != nil {
		return nil, usagef("--hyperlink: %v", err)
	}
	hyperlink := theme.DetectHyperlinks(tenv, linkMode)

	lsMode, err := theme.ParseMode(f.lsColors)
	if err != nil {
		return nil, usagef("--ls-colors: %v", err)
	}
	var lsTable *lscolors.Table
	if lsMode != theme.Never && env.LSColors != "" {
		lsTable = lscolors.Parse(env.LSColors)
	}
	pagerSpec := cfg.Listing.Pager
	if changed("pager") {
		pagerSpec = f.pager
	}
	if f.noPager {
		pagerSpec = config.PagerNever
	}
	pagerMode, err := theme.ParseMode(pagerSpec)
	if err != nil {
		return nil, usagef("--pager: %v", err)
	}
	// --ls-colors=auto honors the variable; --ls-colors=always is the same
	// (there is nothing to force when the variable is unset).
	_ = lsMode

	layout := string(mode)
	var needs entry.Needs
	if mode == ModeFind {
		// Names and kinds are enough for a plain find; the query DSL asks for
		// size or mtime only when a term uses them.
		if findQuery != nil {
			needs = findQuery.needs
		}
	} else if mode == ModeCompare {
		// Compare needs sizes and kinds for both trees.
		needs = entry.NeedSize | entry.NeedMode
	} else if mode != ModeInteractive {
		r, ok := render.Get(layout)
		if !ok {
			return nil, fmt.Errorf("internal: unknown layout %q", layout)
		}
		ropts := render.Options{
			Width:     width,
			Style:     style,
			LSColors:  lsTable,
			Long:      long,
			DirSizes:  f.sizes,
			Inode:     inode,
			Links:     links,
			Blocks:    blocks,
			Total:     total,
			TimeStyle: timeStyle,
			Hyperlink: hyperlink,
			Classify:  classify,
		}
		needs = r.Needs(ropts)
		for _, k := range keys {
			switch k {
			case entry.SortSize:
				needs |= entry.NeedSize
			case entry.SortTime, entry.SortCtime, entry.SortBirthtime, entry.SortAtime:
				needs |= entry.NeedMtime
			}
		}
	}
	if !cfg.Listing.LinkTargets {
		needs &^= entry.NeedLink
	}
	if !owner && mode != ModeHeatmap && mode != ModeHeatmapJSON && !(mode == ModeTree && f.sizes) && !inode && !links {
		// Heatmap, tree --sizes, --inode and --links need dev/ino/nlink even
		// when the owner column is hidden.
		needs &^= entry.NeedOwner
	}

	if len(targets) == 0 {
		targets = []string{"."}
	}
	if mode == ModeInteractive && len(targets) > 1 {
		return nil, usagef("--interactive accepts a single path")
	}

	return &runOptions{
		targets:       targets,
		quiet:         quiet,
		mode:          mode,
		layout:        layout,
		width:         width,
		all:           f.all || cfg.Listing.All,
		long:          long,
		recursive:     f.recursive,
		depth:         depth,
		sort:          so,
		needs:         needs,
		style:         style,
		profile:       profile,
		workers:       cfg.Performance.Workers,
		maxEntries:    cfg.Performance.MaxEntries,
		owner:         owner,
		numericOwner:  numericOwner,
		sizeColor:     sizeColor,
		sizeSI:        sizeSI,
		sizeBlock:     sizeBlock,
		bars:          bars,
		metaText:      metaText,
		timeField:     timeField,
		quotingStyle:  quotingStyle,
		lsColors:      lsTable,
		pager:         pagerMode,
		watch:         f.watch,
		watchInterval: f.watchInterval,
		compare:       f.compare,
		sizes:         f.sizes,
		mime:          mime,
		git:           gitStatus,
		allocated:     allocated,
		apparent:      f.apparent,
		summary:       f.summary,
		nested:        f.nested,
		top:           top,
		images:        imagesMode,
		pdfPreview:    pdfPreviewMode,
		ignore:        ignorePatterns,
		gitIgnore:     gitIgnore,
		only:          only,
		choose:        f.choose,
		print0:        f.print0,
		smart:         smart,
		across:        f.across,
		classify:      classify,
		hyperlink:     hyperlink,
		timeStyle:     timeStyle,
		inode:         inode,
		links:         links,
		blocks:        blocks,
		total:         total,
		find:          f.find,
		findLimit:     f.findLimit,
		findJSON:      f.json,
		findMode:      findMatchMode,
		findRE:        findRE,
		findQuery:     findQuery,
		findFormat:    findOutput,
		findFast:      f.findFast,
		includeCloud:  f.includeCloud,
	}, nil
}

// parseBlockSize parses a block-size specification like "1K", "1M", "1024",
// "1G" and returns the size in bytes.
func parseBlockSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty block size")
	}
	multiplier := int64(1)
	switch s[len(s)-1] {
	case 'K', 'k':
		multiplier = 1024
		s = s[:len(s)-1]
	case 'M', 'm':
		multiplier = 1024 * 1024
		s = s[:len(s)-1]
	case 'G', 'g':
		multiplier = 1024 * 1024 * 1024
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid block size %q", s)
	}
	return n * multiplier, nil
}
