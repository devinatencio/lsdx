package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/detect"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/gitx"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/usage"
	"github.com/devinatencio/lsdx/internal/version"
)

// Execute runs the CLI as "lsdx" with explicit streams.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return ExecuteAs(ctx, "lsdx", args, stdout, stderr)
}

// ExecuteAs runs the CLI under program's invoked name. This is what makes a
// user symlink such as ~/.local/bin/lsx show "lsx" in help, --version and
// generated shell completions.
func ExecuteAs(ctx context.Context, program string, args []string, stdout, stderr io.Writer) error {
	name := filepath.Base(strings.TrimSpace(program))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "lsdx"
	}
	name = strings.TrimSuffix(name, ".exe")
	f := &flagValues{}
	root := newRoot(f, stdout, name)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetContext(ctx)
	return root.Execute()
}

const exampleText = `  lsdx                       list the current directory
  lsdx -la                   all entries, long format
  lsdx -lF --time-style=iso  long view with suffixes and ISO dates
  lsdx -li --total            inode column and a section total
  lsdx --tree --depth 3 src  three levels under src
  lsdx --tree --sizes        ...with apparent directory totals
  lsdx --visual --depth 3    totals, counts and proportional bars
  lsdx --smart               detected types, no reads for known extensions
  lsdx --git --tree          git status inside a tree
  lsdx --git-ignore --tree   hide ignored build output
  lsdx --ignore node_modules --heatmap
                             real disk usage without dependencies
  lsdx --heatmap --top 20    where did the disk space go
  lsdx du .                  the same answer, du-style, total first
  lsdx du -s .               one line: just the total
  lsdx / --find Cryptex      find a file anywhere under /
  lsdx find tar.gz ~/Downloads
                             literal search; no *.tar.gz needed
  lsdx find Cryptex.dmg /    same search as a subcommand
  lsdx find 'ext:go size:>1M -path:vendor'
                             query DSL: extension, size and exclusion
  lsdx trash 'size:>1G' ~/Code
                             dry-run: review what would be trashed
  lsdx trash ./scripts.tar   trash one path directly
  lsdx trash 'size:>1G' --yes
                             move matches to a restorable trash
  lsdx trash --list          list trash sessions
  lsdx trash --restore last  restore the newest session
  lsdx trash --empty         dry-run: how much is in the trash
  lsdx trash --empty --yes   permanently delete every session
  lsdx trash ./scripts.tar --purge --yes
                             skip the trash; permanent delete
  lsdx grep TODO src         search file contents with ripgrep
  lsdx grep -i 'func main' --glob '*.go'
                             case-insensitive content search
  lsdx view README.md        preview one text, image or PDF file
  lsdx view --page 2 doc.pdf another PDF page
  lsdx --interactive         browse, filter and preview in a TUI
  lsdx --choose              pick paths; the result is printed to stdout
  lsdx --sort size --reverse largest first
  lsdx --theme cyberpunk     switch palette
  lsdx alias install lsx     create a short user-level command name
  lsdx --json | jq .entries  script against the listing`

func newRoot(f *flagValues, stdout io.Writer, name string) *cobra.Command {
	examples := strings.ReplaceAll(exampleText, "lsdx ", name+" ")
	if name == "lsdx" {
		examples = exampleText
	}
	cmd := &cobra.Command{
		Use:   name + " [path...]",
		Short: "A fast, beautiful directory lister",
		Long: `LSDX lists directories.

With no flags it prints a fast, colorized grid. Every expensive feature is
opt-in and cancellable; the default path never reads file contents, never
follows symlinks, and never consults Git.

Views
  (default)      multi-column grid
  -x, --across   grid: fill rows left-to-right (ls -x)
  --oneline      one entry per line
  --long         permissions, owner, group, size, time
  -n             numeric UID/GID (implies --long)
  -u             long view: show access time instead of modification time
  -c             long view: show change time instead of modification time
  -i, --inode    inode column (implies --long)
  --links        link-count column (implies --long)
  --blocks       allocated-blocks column (implies --long)
  --total        per-section total line (implies --long)
  --time-style   default, iso, long-iso, full-iso, long, relative, +FORMAT
  --full-time    full ISO timestamp (same as --time-style=full-iso)
  --meta-color   long metadata colors: theme or text (normal foreground)
  -F, --classify append type suffixes (/ @ = |)
  --quoting-style how names are quoted: literal, shell, shell-escape, c, escape
  --hyperlink    OSC 8 file links: auto, always, never
  --no-icons     disable icons (same as --icons=never)
  --size-color   paint sizes relative to the largest file
  --block-size S print sizes rounded up to SIZE blocks (e.g. 1K, 1M)
  --si           use SI (powers of 1000) size units
  -h, --human-readable human sizes (default; ls compatibility)
  --bars         six-cell size bars in long views
  --sizes        tree: show directory subtree sizes (apparent, hardlinks once)
  -T, --tree     recursive tree, optional --long metadata
  -S, --sort-size  sort by size, largest first (like ls -S)
  -t, --sort-time  sort by modification time, newest first (like ls -t)
  -R, --recursive recursive flat listing with per-directory sections
  --visual       header totals, aligned sizes and counts, proportional bars
  --smart        long view plus detected file types
  --mime         with --smart, show MIME types instead of descriptions
  --json         stable machine-readable document
  --git          status markers, branch header and deleted rows (any view)
  --heatmap      recursive disk usage: complete top level plus largest files
  --find QUERY   recursive search; prints matching paths
  --find-mode M  auto, exact, literal, glob, regex or fuzzy (default auto)
  --find-format F long listing, short name or raw path (default long)
  --find-fast    skip common VCS/build/cache directories
  --include-cloud include iCloud/cloud-sync directories in recursive scans
  --find-limit N max matches (default unlimited)
  --allocated    with --heatmap, use allocated blocks instead of apparent size
  --top N        with --heatmap, rows kept in the largest-files ranking
  --nested       with --heatmap, include nested directories (repeats bytes)
  --interactive  full-screen explorer with previews and fuzzy filtering
  --choose       interactive picker; chosen paths are printed to stdout
  --images MODE  explorer images: auto (default), blocks, kitty, sixel
  --pdf-preview  explorer PDFs: manual (default), auto, off
  --ls-colors M  name colors from $LS_COLORS: auto, always, never
  --pager M      page long output through $PAGER: never, auto, always
  --no-pager     disable paging (same as --pager=never)
  --watch        re-list when the directory changes (Ctrl+C to stop)
  --compare      compare two directory trees (two paths)
  -q, --quiet    suppress non-fatal warnings (truncation still reported)

Filtering
  --ignore GLOB  hide a name or path (repeatable; "**" crosses directories)
  --git-ignore   also honor .gitignore files from the listing root
  --only KINDS   flat listings: all, dirs, files

Subcommands
  lsdx du [path...]       recursive disk usage, ranked and readable
  lsdx find Q [path...]   find entries by name or path
  lsdx trash Q [path...]  dry-run, then move matches to a restorable trash
  lsdx grep PATTERN [path...]
                          search file contents with ripgrep
  lsdx view FILE          preview text, images, PDFs, archives and media
  lsdx explore [path]     browse, filter and preview in a TUI
  lsdx themes | theme | config | doctor | alias | completion

Configuration is read from ~/.config/lsdx/config.yaml. Flags win over
LSDX_* environment variables, which win over the file, which wins over
defaults.`,
		Example:       examples,
		Version:       version.String(),
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRoot(cmd, f, stdout, args)
		},
	}
	cmd.SetVersionTemplate(name + " {{.Version}}\n")
	// Define --help ourselves so -h can stay free for ls-compatible
	// --human-readable. Cobra only adds its default -h/--help pair when no
	// "help" flag exists.
	cmd.Flags().Bool("help", false, "help for "+name)
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &UsageError{Err: err}
	})
	registerFlags(cmd, f)
	cmd.AddCommand(newThemesCmd(f, stdout))
	cmd.AddCommand(newConfigCmd(f))
	cmd.AddCommand(newDoctorCmd(f))
	cmd.AddCommand(newAliasCmd())
	cmd.AddCommand(newFindCmd())
	cmd.AddCommand(newTrashCmd())
	cmd.AddCommand(newDuCmd())
	cmd.AddCommand(newGrepCmd())
	cmd.AddCommand(newViewCmd())
	cmd.AddCommand(newThemeCmd(f))
	cmd.AddCommand(newExploreCmd(stdout))
	cmd.AddCommand(newLigSpecCmd())
	return cmd
}

func runRoot(cmd *cobra.Command, f *flagValues, stdout io.Writer, args []string) error {
	cfg, err := loadConfig(f)
	if err != nil {
		return err
	}
	env := detectEnv(cmd, f.choose)
	opts, err := resolve(f, cmd.Flags().Changed, cfg, env, args)
	if err != nil {
		return err
	}
	if opts.mode == ModeFind {
		return runFind(cmd, opts)
	}
	if opts.mode == ModeCompare {
		return runCompare(cmd, opts)
	}
	if opts.mode == ModeInteractive {
		return runExplorer(cmd, opts)
	}
	return runList(cmd, opts)
}

func loadConfig(f *flagValues) (config.Config, error) {
	cfg, _, err := config.Load(f.configPath)
	if err != nil {
		return cfg, &UsageError{Err: err}
	}
	if err := cfg.ApplyEnv(os.Getenv); err != nil {
		return cfg, &UsageError{Err: err}
	}
	return cfg, nil
}

func runList(cmd *cobra.Command, o *runOptions) error {
	ctx := cmd.Context()
	stdout := cmd.OutOrStdout()
	errw := cmd.ErrOrStderr()

	if o.watch {
		return runWatch(ctx, o, stdout, errw)
	}
	if o.pager != theme.Never {
		var buf bytes.Buffer
		if err := runListTo(ctx, o, &buf, errw); err != nil {
			return err
		}
		if o.pager == theme.Auto && !shouldPage(stdout, buf.Bytes()) {
			_, err := stdout.Write(buf.Bytes())
			return err
		}
		return pageThrough(stdout, buf.Bytes())
	}
	return runListTo(ctx, o, stdout, errw)
}

// runListTo renders every target to stdout. It is shared by the normal path,
// the pager (which buffers first) and --watch (which loops).
func runListTo(ctx context.Context, o *runOptions, stdout io.Writer, errw io.Writer) error {
	r, ok := render.Get(o.layout)
	if !ok {
		return fmt.Errorf("internal: unknown layout %q", o.layout)
	}
	home, _ := os.UserHomeDir()

	out := bufio.NewWriterSize(stdout, 64<<10)
	multi := len(o.targets) > 1
	jsonMulti := multi && o.mode.isJSON()
	heatmapMode := o.mode == ModeHeatmap || o.mode == ModeHeatmapJSON
	var sections [][]byte

	var gitProvider *gitx.Provider
	if o.git {
		gitProvider = gitx.New()
	}
	warned := map[string]bool{}
	warnGit := func(err error) {
		if err == nil || o.quiet || errors.Is(err, context.Canceled) {
			return
		}
		var msg string
		switch {
		case errors.Is(err, gitx.ErrNotRepo):
			msg = "not a git repository; --git ignored"
		case errors.Is(err, gitx.ErrNoGit):
			msg = "git executable not found; --git ignored"
		case errors.Is(err, gitx.ErrTimeout):
			msg = "git status timed out; --git ignored"
		default:
			msg = fmt.Sprintf("git: %v", err)
		}
		if !warned[msg] {
			warned[msg] = true
			fmt.Fprintf(errw, "lsdx: warning: %s\n", msg)
		}
	}

	for i, target := range o.targets {
		var gitCh <-chan gitOutcome
		if gitProvider != nil {
			gitCh = collectGit(ctx, gitProvider, target)
		}
		var progress func(int)
		if heatmapMode {
			if f := asFile(errw); f != nil && term.IsTTY(f) {
				var last time.Time
				progress = func(n int) {
					if time.Since(last) < 120*time.Millisecond {
						return
					}
					last = time.Now()
					fmt.Fprintf(errw, "\r\x1b[Kscanning… %d entries", n)
				}
			}
		}
		clearProgress := func() {
			if progress != nil {
				fmt.Fprint(errw, "\r\x1b[K")
				progress = nil
			}
		}
		ignore := append([]string(nil), o.ignore...)
		excludedGit := false
		if heatmapMode && !o.all {
			ignore = append(ignore, ".git")
			if _, statErr := os.Stat(filepath.Join(target, ".git")); statErr == nil {
				excludedGit = true
			}
		}
		snap, err := fs.Scan(ctx, fs.Options{
			Root:       target,
			All:        o.all || heatmapMode,
			Ignore:     ignore,
			GitIgnore:  o.gitIgnore,
			Only:       o.only,
			Recursive:  o.mode == ModeTree || o.mode == ModeVisual || heatmapMode || o.recursive,
			Depth:      o.depth,
			Needs:      o.needs,
			Workers:    o.workers,
			MaxEntries: o.maxEntries,
			Sort:       o.sort,
			SkipCloud:  !o.includeCloud,
			Progress:   progress,
		})
		clearProgress()
		if err != nil {
			_ = out.Flush()
			return err
		}
		var gitView *gitx.View
		if gitCh != nil {
			res := <-gitCh
			if res.err != nil {
				warnGit(res.err)
			} else {
				gitView = gitx.Apply(snap, res.result, o.sort, o.all)
			}
		}

		var infos map[string]detect.Info
		if o.mode == ModeSmart || (o.mode == ModeJSON && o.smart) {
			infos, err = detect.Decorate(ctx, snap, detect.Options{
				Workers:     o.workers,
				ReadContent: true,
				MaxBytes:    512,
			})
			if err != nil {
				_ = out.Flush()
				return err
			}
		}
		var using *usage.Result
		if heatmapMode {
			using, err = usage.Compute(ctx, snap, usage.Options{Allocated: o.allocated, Top: o.top, Nested: o.nested})
			if err != nil {
				_ = out.Flush()
				return err
			}
		}
		ropts := render.Options{
			Width:        o.width,
			Across:       o.across,
			Style:        o.style,
			Long:         o.mode == ModeTree && o.long,
			HideOwner:    !o.owner,
			NumericOwner: o.numericOwner,
			SizeColor:    o.sizeColor,
			SizeSI:       o.sizeSI,
			SizeBlock:    o.sizeBlock,
			Bars:         o.bars,
			DirSizes:     o.sizes,
			Now:          time.Now(),
			Detect:       infos,
			Mime:         o.mime,
			Home:         home,
			Depth:        o.depth,
			Git:          gitView,
			Usage:        using,
			GitExcluded:  excludedGit,
			Top:          o.top,
			Summary:      o.summary,
			Classify:     o.classify,
			Hyperlink:    o.hyperlink,
			TimeField:    render.TimeField(o.timeField),
			QuotingStyle: render.QuotingStyle(o.quotingStyle),
			LSColors:     o.lsColors,
			Root:         snap.Root,
			Inode:        o.inode,
			Links:        o.links,
			Blocks:       o.blocks,
			Total:        o.total,
			TimeStyle:    o.timeStyle,
			MetaText:     o.metaText,
		}
		reportWarnings(errw, snap, o.maxEntries, o.quiet)
		var dest io.Writer = out
		var buf bytes.Buffer
		if jsonMulti {
			dest = &buf
		} else if multi && !snap.IsFile {
			if i > 0 {
				fmt.Fprintln(out)
			}
			fmt.Fprintf(out, "%s:\n", o.style.Paint(theme.RoleHeader, target))
		}
		if o.recursive && !snap.IsFile {
			if err := render.RenderRecursive(dest, snap, ropts, o.layout, target); err != nil {
				_ = out.Flush()
				return err
			}
		} else if err := r.Render(dest, snap, ropts); err != nil {
			_ = out.Flush()
			return err
		}
		if jsonMulti {
			sections = append(sections, append([]byte(nil), buf.Bytes()...))
		}
	}
	if jsonMulti {
		if err := render.WriteJSONSections(out, sections); err != nil {
			_ = out.Flush()
			return err
		}
	}
	return out.Flush()
}

// runCompare scans two directory trees and prints how they differ.
func runCompare(cmd *cobra.Command, o *runOptions) error {
	ctx := cmd.Context()
	errw := cmd.ErrOrStderr()
	var snaps [2]*entry.Snapshot
	for i, target := range o.targets {
		snap, err := fs.Scan(ctx, fs.Options{
			Root:       target,
			All:        o.all,
			Ignore:     o.ignore,
			GitIgnore:  o.gitIgnore,
			Recursive:  true,
			Depth:      o.depth,
			Needs:      o.needs,
			Workers:    o.workers,
			MaxEntries: o.maxEntries,
			Sort:       o.sort,
			SkipCloud:  !o.includeCloud,
		})
		if err != nil {
			return err
		}
		reportWarnings(errw, snap, o.maxEntries, o.quiet)
		snaps[i] = snap
	}

	out := bufio.NewWriter(cmd.OutOrStdout())
	ropts := render.Options{
		Style:        o.style,
		LSColors:     o.lsColors,
		QuotingStyle: render.QuotingStyle(o.quotingStyle),
	}
	if err := render.RenderCompare(out, render.Compare(snaps[0], snaps[1]), ropts); err != nil {
		return err
	}
	return out.Flush()
}

type gitOutcome struct {
	result *gitx.Result
	err    error
}

// collectGit starts status collection before the scan so its latency overlaps
// with filesystem work. The channel is buffered: if the scan fails we return
// without draining, and the goroutine still exits.
func collectGit(ctx context.Context, p *gitx.Provider, dir string) <-chan gitOutcome {
	ch := make(chan gitOutcome, 1)
	go func() {
		res, err := p.Collect(ctx, dir)
		ch <- gitOutcome{result: res, err: err}
	}()
	return ch
}

func reportWarnings(w io.Writer, snap *entry.Snapshot, maxEntries int, quiet bool) {
	const shown = 5
	if !quiet && snap.WarnCount > 0 {
		if n, ok := allPermissionDenied(snap); ok {
			noun := "directories"
			if n == 1 {
				noun = "directory"
			}
			fmt.Fprintf(w, "lsdx: warning: %d %s unreadable (permission denied); results may be incomplete\n", n, noun)
		} else {
			for i := 0; i < len(snap.Warns) && i < shown; i++ {
				fmt.Fprintf(w, "lsdx: warning: %s\n", snap.Warns[i])
			}
			if snap.WarnCount > shown {
				fmt.Fprintf(w, "lsdx: warning: %d more\n", snap.WarnCount-shown)
			}
		}
	}
	if snap.Truncated {
		fmt.Fprintf(w, "lsdx: output truncated at %d entries (raise performance.max_entries)\n", maxEntries)
	}
}

// allPermissionDenied reports whether every stored warning is a permission
// error and the whole warning set is stored. Those are the common macOS system
// directories; one line conveys the same information as a screen of paths.
func allPermissionDenied(snap *entry.Snapshot) (int, bool) {
	if len(snap.Warns) == 0 || snap.WarnCount != len(snap.Warns) {
		return 0, false
	}
	for _, warn := range snap.Warns {
		if !errors.Is(warn.Err, os.ErrPermission) {
			return 0, false
		}
	}
	return len(snap.Warns), true
}

// asFile is used for capability detection; a redirected writer cannot report
// terminal capabilities and is treated as a pipe.
func asFile(w io.Writer) *os.File {
	if f, ok := w.(*os.File); ok {
		return f
	}
	return nil
}

// IsUsage reports whether err is an invocation/config problem (exit code 2).
func IsUsage(err error) bool {
	var ue *UsageError
	return errors.As(err, &ue)
}
