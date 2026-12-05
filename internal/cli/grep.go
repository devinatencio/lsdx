package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/ignore"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/theme"
)

// grepFlags is the curated flag set for `lsx grep`. It is deliberately smaller
// than ripgrep's: each flag maps to a clear, documented intent instead of
// forwarding the whole rg surface.
type grepFlags struct {
	globs        []string
	iglobs       []string
	ignore       []string
	noIgnore     bool
	gitIgnore    bool
	hidden       bool
	fast         bool
	includeCloud bool

	context int
	before  int
	after   int

	ignoreCase    bool
	caseSensitive bool
	smartCase     bool
	fixed         bool

	maxCount int
	depth    int
	limit    int

	json             bool
	print0           bool
	filesWithMatches bool
	count            bool

	theme      string
	color      string
	noColor    bool
	configPath string
}

type grepSubmatch struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type grepMatch struct {
	Path       string         `json:"path"`
	LineNumber int            `json:"line_number"`
	Text       string         `json:"text"`
	Submatches []grepSubmatch `json:"submatches"`
}

type grepContext struct {
	Path       string `json:"path"`
	LineNumber int    `json:"line_number"`
	Text       string `json:"text"`
}

type grepCount struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

type grepDoc struct {
	SchemaVersion int           `json:"schema_version"`
	Query         string        `json:"query"`
	Mode          string        `json:"mode"`
	Case          string        `json:"case"`
	Roots         []string      `json:"roots"`
	Truncated     bool          `json:"truncated,omitempty"`
	Files         []string      `json:"files"`
	Counts        []grepCount   `json:"counts"`
	Matches       []grepMatch   `json:"matches"`
	Context       []grepContext `json:"context"`
}

// rgEvent is the subset of ripgrep's --json event stream that grep consumes.
// The format is stable and documented by ripgrep; keeping a local shape avoids
// depending on rg's internal Go packages.
type rgEvent struct {
	Type string `json:"type"`
	Data struct {
		Path struct {
			Text string `json:"text"`
		} `json:"path"`
		Lines struct {
			Text string `json:"text"`
		} `json:"lines"`
		LineNumber *int `json:"line_number"`
		Submatches []struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"submatches"`
	} `json:"data"`
}

func newGrepCmd() *cobra.Command {
	gf := &grepFlags{
		theme: theme.Default,
		color: "auto",
	}
	cmd := &cobra.Command{
		Use:     "grep <pattern> [path...]",
		Aliases: []string{"rg"},
		Short:   "search file contents with ripgrep",
		Long: `Search file contents under each path (default ".").

grep uses ripgrep (rg) as its engine and prints stable, script-friendly
output. Patterns are regular expressions by default; use --fixed-strings for
literal text. The default output is path:line:text. Context lines use dashes
instead of colons. --files-with-matches prints unique paths, --count prints
one path:count per file, and --print0 emits NUL-terminated paths for xargs -0.

Hidden files are skipped like rg; enable them with --hidden. Ignore files are
honored the way rg honors them: .gitignore in a repository by default, and
anywhere with --git-ignore. --no-ignore disables all ignore files. Cloud-sync
directories are skipped unless --include-cloud is set.

grep exits 0 when it finds a match, 1 when it finds none, and 2 on an error.
It requires the ripgrep executable (rg) on PATH.`,
		Example: `  lsdx grep TODO src
  lsdx grep -i 'func main' --glob '*.go'
  lsdx grep -F 'a.b' --context 2 notes.txt
  lsdx grep 'panic\(' --json
  lsdx grep --files-with-matches --print0 TODO . | xargs -0 ls -l
  lsdx grep -c 'import' --glob '*.go'`,
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			gf.configPath, _ = cmd.Flags().GetString("config")
			return runGrep(cmd, gf, args)
		},
	}
	fs := cmd.Flags()
	fs.StringArrayVarP(&gf.globs, "glob", "g", nil, "include paths matching GLOB (repeatable)")
	fs.StringArrayVar(&gf.iglobs, "iglob", nil, "case-insensitive include glob (repeatable)")
	fs.StringArrayVar(&gf.ignore, "ignore", nil, "exclude paths matching GLOB (repeatable): base name or path")
	fs.StringArrayVar(&gf.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&gf.noIgnore, "no-ignore", false, "do not honor .gitignore, .ignore or global ignore files")
	fs.BoolVar(&gf.gitIgnore, "git-ignore", false, "honor .gitignore even outside a git repository")
	fs.BoolVar(&gf.hidden, "hidden", false, "search hidden files and directories")
	fs.BoolVar(&gf.fast, "fast", false, "skip common VCS/build/cache directories")
	fs.BoolVar(&gf.includeCloud, "include-cloud", false, "include iCloud/cloud-sync directories")
	fs.IntVarP(&gf.context, "context", "C", 0, "print N lines before and after each match")
	fs.IntVarP(&gf.before, "before-context", "B", 0, "print N lines before each match")
	fs.IntVarP(&gf.after, "after-context", "A", 0, "print N lines after each match")
	fs.BoolVarP(&gf.ignoreCase, "ignore-case", "i", false, "match case-insensitively")
	fs.BoolVarP(&gf.caseSensitive, "case-sensitive", "s", false, "match case-sensitively")
	fs.BoolVarP(&gf.smartCase, "smart-case", "S", false, "ignore case unless the pattern has an uppercase letter")
	fs.BoolVarP(&gf.fixed, "fixed-strings", "F", false, "treat the pattern as literal text")
	fs.IntVarP(&gf.maxCount, "max-count", "m", 0, "stop after N matches per file (0 = unlimited)")
	fs.IntVar(&gf.depth, "depth", 0, "maximum directory depth (0 = unlimited)")
	fs.IntVar(&gf.limit, "limit", 0, "maximum matches overall (0 = unlimited)")
	fs.BoolVar(&gf.json, "json", false, "machine-readable JSON")
	fs.BoolVarP(&gf.print0, "print0", "0", false, "print NUL-terminated unique paths (implies --files-with-matches)")
	fs.BoolVarP(&gf.filesWithMatches, "files-with-matches", "l", false, "print only paths that contain a match")
	fs.BoolVarP(&gf.count, "count", "c", false, "print a match count for each file")
	fs.StringVar(&gf.theme, "theme", theme.Default, "color theme")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&gf.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&gf.noColor, "no-color", false, "disable color")
	return cmd
}

func runGrep(cmd *cobra.Command, gf *grepFlags, args []string) error {
	if gf.print0 {
		if gf.json {
			return usagef("--print0 and --json cannot be combined")
		}
		if gf.count {
			return usagef("--print0 and --count cannot be combined")
		}
		gf.filesWithMatches = true
	}
	if gf.count && gf.filesWithMatches {
		return usagef("--count and --files-with-matches cannot be combined")
	}
	if gf.noIgnore && gf.gitIgnore {
		return usagef("--no-ignore and --git-ignore cannot be combined")
	}
	cases := 0
	for _, on := range []bool{gf.ignoreCase, gf.caseSensitive, gf.smartCase} {
		if on {
			cases++
		}
	}
	if cases > 1 {
		return usagef("--ignore-case, --case-sensitive and --smart-case are mutually exclusive")
	}
	if gf.context < 0 || gf.before < 0 || gf.after < 0 {
		return usagef("--context, --before-context and --after-context must be >= 0")
	}
	if gf.maxCount < 0 {
		return usagef("--max-count must be >= 0")
	}
	if gf.depth < 0 {
		return usagef("--depth must be >= 0")
	}
	if gf.limit < 0 {
		return usagef("--limit must be >= 0")
	}

	pattern := args[0]
	roots := args[1:]
	if len(roots) == 0 {
		roots = []string{"."}
	}

	cfg, err := loadConfig(&flagValues{configPath: gf.configPath})
	if err != nil {
		return err
	}
	ignorePatterns := cfg.Listing.Ignore
	if cmd.Flags().Changed("ignore") || cmd.Flags().Changed("exclude") {
		ignorePatterns = gf.ignore
	}
	if err := ignore.Validate(ignorePatterns); err != nil {
		return usagef("%v", err)
	}
	gf.ignore = ignorePatterns
	if gf.noIgnore {
		gf.gitIgnore = false
	} else if !cmd.Flags().Changed("git-ignore") {
		gf.gitIgnore = cfg.Listing.GitIgnore
	}

	rgPath, err := grepRipgrep()
	if err != nil {
		return err
	}

	style, color, err := grepStyle(cmd, gf, cfg)
	if err != nil {
		return err
	}

	rgArgs := buildRipgrepArgs(gf, pattern, roots)
	runCtx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	rg := exec.CommandContext(runCtx, rgPath, rgArgs...)
	stdout, err := rg.StdoutPipe()
	if err != nil {
		return err
	}
	var errBuf bytes.Buffer
	rg.Stderr = &errBuf
	if err := rg.Start(); err != nil {
		return fmt.Errorf("grep: %w", err)
	}

	out := bufio.NewWriterSize(cmd.OutOrStdout(), 64<<10)
	r := &grepRun{
		gf:    gf,
		style: style,
		color: color,
		out:   out,
		doc: grepDoc{
			SchemaVersion: render.JSONSchemaVersion,
			Query:         pattern,
			Mode:          "regex",
			Case:          grepCaseName(gf),
			Roots:         roots,
			Files:         []string{},
			Counts:        []grepCount{},
			Matches:       []grepMatch{},
			Context:       []grepContext{},
		},
		seen:   map[string]bool{},
		counts: map[string]int{},
		limit:  gf.limit,
		cancel: cancel,
	}
	if gf.fixed {
		r.doc.Mode = "fixed"
	}

	dec := json.NewDecoder(stdout)
	readErr := r.consume(dec)
	waitErr := rg.Wait()

	if r.truncated {
		cancel()
	}
	if r.writeErr != nil {
		return r.writeErr
	}

	// rg exits 1 for "no matches" and 2 for a real error. A limit stop kills
	// the process, so its error is expected and must not be reported.
	engineFailed := false
	if waitErr != nil && !r.truncated {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) && ee.ExitCode() == 1 {
			// No matches; the summary below sets the exit status.
		} else if runCtx.Err() != nil && cmd.Context().Err() != nil {
			return cmd.Context().Err()
		} else {
			msg := strings.TrimSpace(errBuf.String())
			if msg != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), msg)
			} else {
				fmt.Fprintln(cmd.ErrOrStderr(), "grep: ripgrep failed")
			}
			engineFailed = true
		}
	}
	if readErr != nil && !r.truncated && !errors.Is(readErr, io.EOF) {
		return fmt.Errorf("grep: %w", readErr)
	}
	if msg := strings.TrimSpace(errBuf.String()); msg != "" && !r.truncated && !engineFailed {
		fmt.Fprintln(cmd.ErrOrStderr(), msg)
	}

	r.flushCounts()
	r.finalize()
	if r.writeErr != nil {
		return r.writeErr
	}
	if r.truncated && !gf.json {
		noun := "matches"
		if gf.limit == 1 {
			noun = "match"
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: grep: stopped after %d %s (raise --limit)\n", gf.limit, noun)
	}

	if gf.json {
		doc := r.doc
		doc.Truncated = r.truncated
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(doc); err != nil {
			return err
		}
	}
	if err := out.Flush(); err != nil {
		return err
	}
	if engineFailed {
		return &SilentExit{Code: 2}
	}
	if r.totalMatches == 0 {
		return &SilentExit{Code: 1}
	}
	return nil
}

func grepRipgrep() (string, error) {
	if override := strings.TrimSpace(os.Getenv("LSDX_RG")); override != "" {
		if path, err := exec.LookPath(override); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("grep requires ripgrep: LSDX_RG=%q was not found on PATH", override)
	}
	path, err := exec.LookPath("rg")
	if err != nil {
		return "", fmt.Errorf("grep requires ripgrep (rg) on PATH; install it with: brew install ripgrep")
	}
	return path, nil
}

func grepStyle(cmd *cobra.Command, gf *grepFlags, cfg config.Config) (*theme.Style, bool, error) {
	themeName := cfg.Theme
	if cmd.Flags().Changed("theme") {
		themeName = gf.theme
	}
	th, err := theme.Get(themeName)
	if err != nil {
		return nil, false, usagef("%v", err)
	}
	colorSpec := cfg.Color
	if cmd.Flags().Changed("color") {
		colorSpec = gf.color
	}
	colorMode, err := theme.ParseMode(colorSpec)
	if err != nil {
		return nil, false, usagef("--color: %v", err)
	}
	if gf.noColor {
		colorMode = theme.Never
	} else if os.Getenv("NO_COLOR") != "" && !cmd.Flags().Changed("color") {
		colorMode = theme.Never
	}
	env := detectEnv(cmd, false)
	profile := theme.DetectProfile(theme.Env{
		TTY:         env.TTY,
		TERM:        env.TERM,
		ColorTerm:   env.ColorTerm,
		TermProgram: env.TermProgram,
		VTEVersion:  env.VTEVersion,
		Lang:        env.Lang,
		NoColor:     env.NoColor,
	}, colorMode)
	return theme.NewStyle(th, profile, false), profile != theme.NoColor, nil
}

func grepCaseName(gf *grepFlags) string {
	switch {
	case gf.ignoreCase:
		return "insensitive"
	case gf.smartCase:
		return "smart"
	default:
		return "sensitive"
	}
}

func buildRipgrepArgs(gf *grepFlags, pattern string, roots []string) []string {
	args := []string{"--json", "--line-number"}
	switch {
	case gf.ignoreCase:
		args = append(args, "--ignore-case")
	case gf.caseSensitive:
		args = append(args, "--case-sensitive")
	case gf.smartCase:
		args = append(args, "--smart-case")
	}
	if gf.fixed {
		args = append(args, "--fixed-strings")
	}
	if gf.hidden {
		args = append(args, "--hidden")
	}
	if gf.noIgnore {
		args = append(args, "--no-ignore")
	} else if gf.gitIgnore {
		args = append(args, "--no-require-git")
	}
	if gf.depth > 0 {
		args = append(args, "--max-depth", strconv.Itoa(gf.depth))
	}
	if gf.maxCount > 0 {
		args = append(args, "--max-count", strconv.Itoa(gf.maxCount))
	} else if gf.filesWithMatches {
		// One match is enough to prove the file matches; this is rg -l.
		args = append(args, "--max-count", "1")
	}
	if gf.context > 0 {
		args = append(args, "--context", strconv.Itoa(gf.context))
	}
	if gf.before > 0 {
		args = append(args, "--before-context", strconv.Itoa(gf.before))
	}
	if gf.after > 0 {
		args = append(args, "--after-context", strconv.Itoa(gf.after))
	}
	for _, g := range gf.globs {
		args = append(args, "--glob", g)
	}
	for _, g := range gf.iglobs {
		args = append(args, "--iglob", g)
	}
	for _, g := range gf.ignore {
		args = append(args, "--glob", "!"+g)
	}
	if gf.fast {
		for _, name := range fastIgnore {
			args = append(args, "--glob", "!**/"+name+"/**")
		}
	}
	if !gf.includeCloud {
		for _, name := range grepCloudIgnore {
			args = append(args, "--glob", "!**/"+name+"/**")
		}
	}
	args = append(args, "--", pattern)
	return append(args, roots...)
}

// grepCloudIgnore mirrors the recursive-scan cloud exclusions. A user can
// search inside one of these directories explicitly, because rg matches globs
// relative to the working directory and the supplied root still descends into
// it in the common cases.
var grepCloudIgnore = []string{
	"Library/Mobile Documents",
	"Library/CloudStorage",
	"Dropbox",
	"Google Drive",
	"OneDrive",
}

// grepRun consumes ripgrep events and writes either text or a JSON document.
type grepRun struct {
	gf    *grepFlags
	style *theme.Style
	color bool
	out   *bufio.Writer
	doc   grepDoc

	seen         map[string]bool
	counts       map[string]int
	countOrder   []string
	totalMatches int
	truncated    bool
	limit        int
	cancel       context.CancelFunc
	writeErr     error
}

func (r *grepRun) consume(dec *json.Decoder) error {
	for {
		var ev rgEvent
		if err := dec.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			if r.truncated {
				return nil
			}
			return err
		}
		switch ev.Type {
		case "match":
			r.onMatch(ev)
		case "context":
			r.onContext(ev)
		case "end":
			r.onEnd(ev)
		}
		if r.writeErr != nil {
			return r.writeErr
		}
		if r.truncated {
			return nil
		}
	}
}

func (r *grepRun) onMatch(ev rgEvent) {
	path := ev.Data.Path.Text
	line := trimLine(ev.Data.Lines.Text)
	lineNo := 0
	if ev.Data.LineNumber != nil {
		lineNo = *ev.Data.LineNumber
	}
	subs := make([]grepSubmatch, 0, len(ev.Data.Submatches))
	for _, sm := range ev.Data.Submatches {
		subs = append(subs, grepSubmatch{Start: sm.Start, End: sm.End})
	}

	if r.gf.filesWithMatches {
		if !r.seen[path] {
			r.seen[path] = true
			if r.gf.json {
				r.doc.Files = append(r.doc.Files, path)
			} else {
				r.writePath(path)
			}
		}
	} else if r.gf.count {
		if r.counts[path] == 0 {
			r.countOrder = append(r.countOrder, path)
		}
		r.counts[path]++
	} else {
		if r.gf.json {
			r.doc.Matches = append(r.doc.Matches, grepMatch{
				Path:       path,
				LineNumber: lineNo,
				Text:       line,
				Submatches: subs,
			})
		} else {
			r.writeLine(path, lineNo, line, subs, true)
		}
	}

	r.totalMatches++
	if r.limit > 0 && r.totalMatches >= r.limit {
		r.truncated = true
		r.cancel()
	}
}

func (r *grepRun) onContext(ev rgEvent) {
	if r.gf.filesWithMatches || r.gf.count {
		return
	}
	path := ev.Data.Path.Text
	line := trimLine(ev.Data.Lines.Text)
	lineNo := 0
	if ev.Data.LineNumber != nil {
		lineNo = *ev.Data.LineNumber
	}
	if r.gf.json {
		r.doc.Context = append(r.doc.Context, grepContext{Path: path, LineNumber: lineNo, Text: line})
		return
	}
	r.writeLine(path, lineNo, line, nil, false)
}

func (r *grepRun) onEnd(ev rgEvent) {
	if !r.gf.count || r.gf.json {
		return
	}
	path := ev.Data.Path.Text
	n := r.counts[path]
	if n == 0 {
		return
	}
	fmt.Fprintf(r.out, "%s:%d\n", path, n)
	r.flushOut()
	delete(r.counts, path)
}

// flushOut records the first write failure (for example EPIPE from `grep |
// head`) and stops ripgrep so the search does not keep running.
func (r *grepRun) flushOut() {
	if err := r.out.Flush(); err != nil && r.writeErr == nil {
		r.writeErr = err
		r.cancel()
	}
}

// flushCounts writes any counts left unflushed when the process stopped early
// (a --limit stop can cancel before ripgrep emits the file's end event).
func (r *grepRun) flushCounts() {
	if !r.gf.count || r.gf.json {
		return
	}
	for _, path := range r.countOrder {
		n := r.counts[path]
		if n == 0 {
			continue
		}
		fmt.Fprintf(r.out, "%s:%d\n", path, n)
		delete(r.counts, path)
	}
	r.flushOut()
}

// finalize fills the JSON count array from the accumulated per-file counts.
func (r *grepRun) finalize() {
	if !r.gf.count || !r.gf.json {
		return
	}
	for _, path := range r.countOrder {
		if n := r.counts[path]; n > 0 {
			r.doc.Counts = append(r.doc.Counts, grepCount{Path: path, Count: n})
		}
	}
}

func (r *grepRun) writePath(path string) {
	if r.gf.print0 {
		r.out.WriteString(path)
		r.out.WriteByte(0)
	} else {
		fmt.Fprintln(r.out, path)
	}
	r.flushOut()
}

func (r *grepRun) writeLine(path string, lineNo int, line string, subs []grepSubmatch, match bool) {
	sep := ":"
	if !match {
		sep = "-"
	}
	if !r.color {
		fmt.Fprintf(r.out, "%s%s%d%s%s\n", path, sep, lineNo, sep, line)
		r.flushOut()
		return
	}
	r.out.WriteString(r.style.Paint(theme.RoleFile, path))
	r.out.WriteString(r.style.Paint(theme.RoleMuted, sep))
	r.out.WriteString(r.style.Paint(theme.RoleMuted, strconv.Itoa(lineNo)))
	r.out.WriteString(r.style.Paint(theme.RoleMuted, sep))
	if match {
		r.out.WriteString(paintSubmatches(line, subs, r.style))
	} else {
		r.out.WriteString(line)
	}
	r.out.WriteByte('\n')
	r.flushOut()
}

func paintSubmatches(s string, subs []grepSubmatch, style *theme.Style) string {
	var b strings.Builder
	last := 0
	for _, sm := range subs {
		if sm.Start < last || sm.Start > sm.End || sm.End > len(s) {
			continue
		}
		b.WriteString(s[last:sm.Start])
		b.WriteString(style.Paint(theme.RoleHeader, s[sm.Start:sm.End]))
		last = sm.End
	}
	b.WriteString(s[last:])
	return b.String()
}

func trimLine(s string) string {
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s
}
