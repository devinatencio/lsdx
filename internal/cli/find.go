package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/entry"
	fsx "github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/fuzzy"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
)

type findHit struct {
	path  string
	name  string
	kind  entry.Kind
	score int
}

// newFindCmd exposes the same finder as a subcommand:
//
//	lsdx find Cryptex.dmg /
//	lsdx find '*.dmg' ~/Code --format path
func newFindCmd() *cobra.Command {
	f := &flagValues{
		sort:       "name",
		depth:      0,
		theme:      theme.Default,
		icons:      "auto",
		color:      "auto",
		images:     "auto",
		only:       "all",
		findMode:   "auto",
		findFormat: "long",
		findLimit:  0,
	}
	cmd := &cobra.Command{
		Use:   "find <query> [path...]",
		Short: "recursively find entries by name or path",
		Long: `Recursively find entries under each path (default ".").

By default a query is literal text: it matches any base name containing it
(case-insensitively), with exact, prefix and suffix hits scored highest. A
query containing a slash matches literal text in the root-relative path. Glob
metacharacters (*, ?, [) switch to a glob, so quote them. Use --mode exact for
an exact base name, --mode substring to always match literally, or --mode regex
for a regular expression. Cloud-sync directories are skipped by default because
a blocked provider read cannot be interrupted; --include-cloud opts back in.
Use --ignore (or its --exclude alias) to prune names or paths during the walk.

A query with recognized field terms is a DSL query. Fields are ext:, size:,
mtime:, path: and type:; a leading "-" negates a term, and bare words match the
name or path. Every term must match. For example:

  lsdx find 'ext:go size:>1M -path:vendor type:file'
  lsdx find 'mtime:<7d type:file path:src'

Size uses B, K, M, G and T (binary) and accepts >, >=, <, <= or =. mtime uses
ages such as 30m, 2h, 7d or 2w; mtime:7d means modified within 7 days. type:
accepts file, dir, symlink, socket, fifo and device. Size and mtime metadata is
collected only when the query uses those fields, so a plain name search stays
stat-free. An explicit non-auto --mode (literal, exact, glob, regex or fuzzy)
opts out of the DSL.

Matches stream as they are found; the walk runs to the end unless --limit
caps it. The default output is a long listing with the full absolute path;
use --format path for scripting.`,
		Example: `  lsdx find tar.gz ~/Downloads
  lsdx find tar.gz ~/Downloads --exclude cache
  lsdx find '*.dmg' ~/Code
  lsdx find tar.gz --mode exact
  lsdx find '^linux-.*\.tar\.gz$' --mode regex ~/Downloads
  lsdx find Cryptex.dmg --format path
  lsdx find Cryptex.dmg --mode fuzzy --limit 5
  lsdx find 'ext:go size:>1M -path:vendor type:file'
  lsdx find 'mtime:<7d path:src' --json`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 {
				return usagef("find requires a query and optional paths")
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cfgPath, err := cmd.Flags().GetString("config"); err == nil {
				f.configPath = cfgPath
			}
			if f.findRegexFlag {
				if cmd.Flags().Changed("mode") {
					return usagef("--regex and --mode are mutually exclusive")
				}
				f.findMode = "regex"
			}
			f.find = args[0]
			paths := args[1:]
			cfg, err := loadConfig(f)
			if err != nil {
				return err
			}
			env := detectEnv(cmd, false)
			opts, err := resolve(f, cmd.Flags().Changed, cfg, env, paths)
			if err != nil {
				return err
			}
			if opts.mode != ModeFind {
				return fmt.Errorf("internal: find resolved to %s", opts.mode)
			}
			return runFind(cmd, opts)
		},
	}
	fs := cmd.Flags()
	fs.BoolVarP(&f.all, "all", "a", false, "include hidden entries (find already does)")
	fs.StringArrayVar(&f.ignore, "ignore", nil, "ignore glob (repeatable): base name or root-relative path")
	fs.StringArrayVar(&f.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&f.gitIgnore, "git-ignore", false, "honor .gitignore files from the search root")
	fs.StringVar(&f.only, "only", "all", "result kinds: all, dirs, files")
	fs.IntVar(&f.depth, "depth", 0, "maximum depth (0 = unlimited)")
	fs.StringVar(&f.findMode, "mode", "auto", "matching mode: auto, exact, literal, glob, regex, fuzzy")
	fs.BoolVar(&f.findRegexFlag, "regex", false, "shorthand for --mode regex")
	fs.StringVar(&f.findFormat, "format", "long", "output: long, short, path")
	fs.BoolVar(&f.findFast, "fast", false, "skip common VCS/build/cache directories")
	fs.BoolVar(&f.includeCloud, "include-cloud", false, "include iCloud/cloud-sync directories")
	fs.IntVar(&f.findLimit, "limit", 0, "maximum matches (0 = unlimited)")
	fs.BoolVar(&f.json, "json", false, "machine-readable JSON")
	fs.BoolVarP(&f.print0, "print0", "0", false, "separate output paths with NUL")
	fs.StringVar(&f.theme, "theme", theme.Default, "color theme")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&f.icons, "icons", "auto", "icons: auto, always, never")
	fs.BoolVar(&f.noIcons, "no-icons", false, "disable icons")
	fs.StringVar(&f.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&f.noColor, "no-color", false, "disable color")
	fs.BoolVarP(&f.classify, "classify", "F", false, "append type suffixes")
	fs.BoolVar(&f.noClassify, "no-classify", false, "never append type suffixes")
	fs.StringVar(&f.hyperlink, "hyperlink", "auto", "OSC 8 links: auto, always, never")
	fs.StringVar(&f.timeStyle, "time-style", "default", "long-format timestamps")
	fs.StringVar(&f.metaColor, "meta-color", "theme", "long metadata colors: theme, text")
	fs.BoolVar(&f.fullTime, "full-time", false, "full ISO timestamp")
	fs.BoolVar(&f.noOwner, "no-owner", false, "hide owner/group in long output")
	fs.BoolVarP(&f.numericOwner, "numeric-owner", "n", false, "numeric UID/GID")
	fs.BoolVarP(&f.quiet, "quiet", "q", false, "suppress non-fatal warnings")
	return cmd
}

type findDoc struct {
	SchemaVersion int         `json:"schema_version"`
	Mode          string      `json:"mode"`
	Query         string      `json:"query"`
	Roots         []string    `json:"roots"`
	Truncated     bool        `json:"truncated,omitempty"`
	Matches       []findMatch `json:"matches"`
}

// findFormat selects what a plain --find prints. Long keeps the full absolute
// path as the name and never truncates it, even when the line is wider than the
// terminal; path is the script-friendly raw form.
type findFormat uint8

const (
	findFormatLong findFormat = iota
	findFormatPath
	findFormatShort
)

func parseFindFormat(s string) (findFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "long":
		return findFormatLong, nil
	case "path", "paths":
		return findFormatPath, nil
	case "short", "name":
		return findFormatShort, nil
	default:
		return findFormatLong, fmt.Errorf("find format %q (want long, short or path)", s)
	}
}

func (f findFormat) String() string {
	switch f {
	case findFormatPath:
		return "path"
	case findFormatShort:
		return "short"
	default:
		return "long"
	}
}

type findMatch struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Score int    `json:"score"`
}

// findMode is the query interpretation. Auto treats the query as literal
// text, matching any base name that contains it; a query with glob
// metacharacters is a glob, and a query with a slash matches the
// root-relative path. Regex, exact and fuzzy matching are opt-in.
type findMode uint8

const (
	findAuto findMode = iota
	findExact
	findGlob
	findFuzzy
	findSubstring
	findRegex
)

func parseFindMode(s string) (findMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return findAuto, nil
	case "exact", "name":
		return findExact, nil
	case "glob":
		return findGlob, nil
	case "fuzzy":
		return findFuzzy, nil
	case "substring", "contains", "literal", "fixed":
		return findSubstring, nil
	case "regex", "regexp", "re":
		return findRegex, nil
	default:
		return findAuto, fmt.Errorf("find mode %q (want auto, exact, literal, glob, regex, substring or fuzzy)", s)
	}
}

func (m findMode) String() string {
	switch m {
	case findExact:
		return "exact"
	case findGlob:
		return "glob"
	case findFuzzy:
		return "fuzzy"
	case findSubstring:
		return "literal"
	case findRegex:
		return "regex"
	default:
		return "auto"
	}
}

// match returns a score and whether the entry matches. Exact basenames score
// highest; prefixes and suffixes next; plain contains matches below those.
// Regex matching needs a compiled pattern and is handled by matchFind.
func (m findMode) match(query, name, rel string) (int, bool) {
	switch m {
	case findGlob:
		return globScore(query, name, rel)
	case findExact:
		return exactScore(query, name, rel)
	case findFuzzy:
		return fuzzyScore(query, name, rel)
	case findSubstring:
		return literalScore(query, name, rel)
	case findRegex:
		return 0, false
	default:
		if strings.ContainsAny(query, "*?[") {
			return globScore(query, name, rel)
		}
		return literalScore(query, name, rel)
	}
}

// matchFind applies the resolved mode. Regex is kept out of findMode.match
// because the pattern is compiled once per run, not once per entry.
func (o *runOptions) matchFind(name, rel string) (int, bool) {
	if o.findMode != findRegex {
		return o.findMode.match(o.find, name, rel)
	}
	if o.findRE == nil {
		return 0, false
	}
	if o.findRE.MatchString(name) {
		return 1600, true
	}
	if o.findRE.MatchString(rel) {
		return 1400, true
	}
	return 0, false
}

// exactScore is the strict mode: a bare query matches the base name exactly
// (case-insensitively); a query containing a slash matches the root-relative
// path exactly. Wildcards are handled by globScore.
func exactScore(query, name, rel string) (int, bool) {
	if strings.ContainsAny(query, `/\`) {
		q := strings.TrimPrefix(strings.TrimPrefix(query, "./"), "/")
		r := strings.TrimPrefix(rel, "./")
		if strings.EqualFold(q, r) {
			return 2000, true
		}
		return 0, false
	}
	if strings.EqualFold(query, name) {
		return 2000, true
	}
	return 0, false
}

// literalScore matches the query as literal text: base name by default, or
// the root-relative path when the query contains a slash. Exact, prefix and
// suffix hits score above matches in the middle, which is what makes
// "tar.gz" find "foo.tar.gz" without matching unrelated text.
func literalScore(query, name, rel string) (int, bool) {
	if strings.ContainsAny(query, `/\`) {
		q := strings.TrimPrefix(strings.TrimPrefix(query, "./"), "/")
		return containsScore(q, strings.TrimPrefix(rel, "./"), 1900)
	}
	return containsScore(query, name, 2000)
}

func containsScore(query, s string, exact int) (int, bool) {
	q := strings.ToLower(query)
	hay := strings.ToLower(s)
	idx := strings.Index(hay, q)
	if idx < 0 {
		return 0, false
	}
	switch {
	case idx == 0 && len(hay) == len(q):
		return exact, true
	case idx == 0:
		return exact - 300, true
	case idx+len(q) == len(hay):
		return exact - 400, true
	default:
		score := exact - 900 - idx
		if score < 1 {
			score = 1
		}
		return score, true
	}
}

func globScore(query, name, rel string) (int, bool) {
	switch {
	case globMatch(query, name):
		return 1000, true
	case globMatch(query, rel):
		return 900, true
	default:
		return 0, false
	}
}

func fuzzyScore(query, name, rel string) (int, bool) {
	if score, ok := fuzzy.Score(query, name); ok {
		return score, true
	}
	if score, ok := fuzzy.Score(query, rel); ok {
		return score - 5, true
	}
	return 0, false
}

// runFind searches each target recursively. Matching is name-based, so the walk
// requests no metadata and uses the cheap ReadDir path. Matches stream to
// stdout as they are found; --find-limit stops the walk early, which keeps a
// system-wide query from scanning millions of unrelated entries before
// showing anything.
func runFind(cmd *cobra.Command, o *runOptions) error {
	out := bufio.NewWriterSize(cmd.OutOrStdout(), 64<<10)
	errw := cmd.ErrOrStderr()
	ctx := cmd.Context()

	var progress func(int)
	showing := false
	matches := 0
	current := "."
	rootLabel := ""
	start := time.Now()
	if f := asFile(errw); f != nil && term.IsTTY(f) {
		var last time.Time
		progress = func(n int) {
			if showing || time.Since(last) < 150*time.Millisecond {
				return
			}
			last = time.Now()
			loc := current
			if rootLabel != "" && rootLabel != "." {
				loc = filepath.Join(rootLabel, current)
			}
			loc = text.TruncateLeft(loc, 56)
			extra := ""
			if time.Since(start) > 5*time.Second {
				extra = " · Ctrl-C to stop"
			}
			fmt.Fprintf(errw, "\r\x1b[Ksearching… %d entries · %d matches · %s%s", n, matches, loc, extra)
		}
	}
	clearProgress := func() {
		if progress != nil {
			fmt.Fprint(errw, "\r\x1b[K")
		}
	}

	seen := map[string]struct{}{}
	var hits []findHit
	count := 0
	done := false
	limitHit := false
	var writeErr error

	for _, target := range o.targets {
		if done {
			break
		}
		rootLabel = target
		root := scanRoot(target)
		ignore := append([]string(nil), o.ignore...)
		if o.findFast {
			ignore = append(ignore, fastIgnore...)
		}
		onDir := func(rel string) bool {
			current = rel
			return true
		}
		onEntry := func(e *entry.Entry) bool {
			if !o.only.Allows(e.Kind) {
				return true
			}
			score, ok := 0, false
			if o.findQuery != nil {
				score, ok = o.findQuery.match(e)
			} else {
				score, ok = o.matchFind(e.Name, e.Rel)
			}
			if !ok {
				return true
			}
			p := filepath.Join(root, filepath.FromSlash(e.Rel))
			if _, dup := seen[p]; dup {
				return true
			}
			seen[p] = struct{}{}
			hits = append(hits, findHit{path: p, name: e.Name, kind: e.Kind, score: score})
			count++
			matches++

			if o.findLimit > 0 && count >= o.findLimit {
				done = true
				limitHit = true
			}
			if !o.findJSON {
				if !showing {
					showing = true
					clearProgress()
				}
				if err := o.renderFindHit(hits[len(hits)-1], out); err != nil {
					writeErr = err
					return false
				}
				// Flush so a long walk feels like it is producing results, not
				// buffering them until the very end.
				if err := out.Flush(); err != nil {
					writeErr = err
					return false
				}
			}
			return !done
		}

		snap, err := fsx.Scan(ctx, fsx.Options{
			Root:       target,
			All:        true, // find includes dotfiles; --ignore still applies
			Recursive:  true,
			Depth:      o.depth,
			Needs:      o.needs, // zero for a plain name search; size/mtime for the DSL
			Workers:    o.workers,
			MaxEntries: o.maxEntries,
			Sort:       entry.Sort{Key: entry.SortNone},
			Ignore:     ignore,
			GitIgnore:  o.gitIgnore,
			SkipCloud:  !o.includeCloud,
			Progress:   progress,
			OnEntry:    onEntry,
			OnDir:      onDir,
		})
		clearProgress()
		if writeErr != nil {
			return writeErr
		}
		if err != nil {
			return err
		}
		reportWarnings(errw, snap, o.maxEntries, o.quiet)
	}

	if o.findJSON {
		mode := o.findMode.String()
		if o.findQuery != nil {
			mode = "query"
		}
		doc := findDoc{
			SchemaVersion: render.JSONSchemaVersion,
			Mode:          mode,
			Query:         o.find,
			Roots:         o.targets,
			Truncated:     limitHit,
			Matches:       make([]findMatch, 0, len(hits)),
		}
		for _, h := range hits {
			doc.Matches = append(doc.Matches, findMatch{
				Path:  h.path,
				Name:  h.name,
				Kind:  h.kind.String(),
				Score: h.score,
			})
		}
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(doc); err != nil {
			return err
		}
	} else if limitHit {
		printFindLimit(errw, o.findLimit)
	}
	return out.Flush()
}

// scanRoot returns the directory used to resolve snapshot Rel paths. A file
// target scans one entry whose Rel is its base name, so its parent is the root.
func scanRoot(target string) string {
	abs, err := filepath.Abs(target)
	if err != nil {
		return target
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return filepath.Dir(abs)
	}
	return abs
}

func printFindLimit(errw io.Writer, limit int) {
	noun := "matches"
	if limit == 1 {
		noun = "match"
	}
	fmt.Fprintf(errw, "lsdx: find: stopped after %d %s (raise --find-limit)\n", limit, noun)
}

func globMatch(pattern, s string) bool {
	if ok, _ := path.Match(pattern, s); ok {
		return true
	}
	ok, _ := path.Match(strings.ToLower(pattern), strings.ToLower(s))
	return ok
}

// fastIgnore skips directories that dominate code-tree walks and are rarely
// what a name search wants. It is opt-in with --fast.
var fastIgnore = []string{
	".git", ".hg", ".svn", "node_modules", "target", "dist", "build",
	".venv", "venv", "__pycache__", ".cache", ".next", ".gradle",
}

var findNeeds = entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink

// renderFindHit prints one match using the normal listing renderer. The long
// form keeps the full absolute path and passes width 0, so the path is never
// truncated even when it is wider than the terminal.
func (o *runOptions) renderFindHit(h findHit, out io.Writer) error {
	if o.findFormat == findFormatPath {
		if o.print0 {
			_, err := fmt.Fprintf(out, "%s\x00", h.path)
			return err
		}
		_, err := fmt.Fprintln(out, h.path)
		return err
	}
	layout := "long"
	if o.findFormat == findFormatShort {
		layout = "oneline"
	}
	snap, err := fsx.ScanOne(h.path, findNeeds)
	if err != nil || snap == nil || len(snap.Entries) == 0 {
		// The file vanished between the walk and the stat; still don't lose it.
		if o.print0 {
			_, ferr := fmt.Fprintf(out, "%s\x00", h.path)
			return ferr
		}
		_, ferr := fmt.Fprintln(out, h.path)
		return ferr
	}
	snap.Entries[0].Name = h.path
	snap.Entries[0].Last = true
	r, ok := render.Get(layout)
	if !ok {
		return fmt.Errorf("internal: unknown layout %q", layout)
	}
	return r.Render(out, snap, render.Options{
		Width:        0, // full path: never truncate or drop columns
		Style:        o.style,
		HideOwner:    !o.owner,
		NumericOwner: o.numericOwner,
		Now:          time.Now(),
		Home:         "",
		Root:         snap.Root,
		Hyperlink:    o.hyperlink,
		Classify:     o.classify,
		TimeStyle:    o.timeStyle,
		MetaText:     o.metaText,
		FixedLong:    o.findFormat == findFormatLong,
	})
}
