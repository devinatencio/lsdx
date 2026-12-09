package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/entry"
	fsx "github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/purge"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/trash"
	"github.com/devinatencio/lsdx/internal/usage"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

const trashPreviewLimit = 20

type trashHit struct {
	path  string
	rel   string
	kind  entry.Kind
	score int
	size  int64
}

// newTrashCmd exposes the same query language as find, but moves matches into
// a managed trash instead of printing them. Dry-run is the default.
func newTrashCmd() *cobra.Command {
	f := &flagValues{
		sort:       "name",
		depth:      0,
		theme:      theme.Default,
		icons:      "auto",
		color:      "auto",
		images:     "auto",
		only:       "files",
		findMode:   "auto",
		findFormat: "long",
		findLimit:  0,
	}
	var yes, list, empty, force, purgeMode bool
	var restore string
	cmd := &cobra.Command{
		Use:   "trash <query> [path...]",
		Short: "move matching files to a restorable trash",
		Long: `Move files that match a query into a managed, restorable trash.

By default this is a dry run: it prints the matches and their total size and
changes nothing. Pass --yes to move them. Nothing is permanently deleted by
the trash operation itself; sessions can be listed with --list and restored
with --restore <id|last>. Use --empty --yes to permanently remove all sessions.

An existing path can be trashed directly:
  lsdx trash ./scripts.tar
Otherwise the first argument is a query and the remaining arguments are roots.

Use --purge to skip the trash and delete matches permanently. --purge is a dry
run unless --yes is also given. Purging cannot be undone and is refused at the
filesystem root and at $HOME.

The query language is the same as "lsdx find": literal, glob, regex, or the
DSL (ext:, size:, mtime:, path:, type:, with - to negate). Trash defaults to
non-directory entries, skips .git, and requires --force to run at $HOME.`,
		Example: `  lsdx trash ./scripts.tar
  lsdx trash 'size:>1G' ~/Code
  lsdx trash 'ext:log mtime:>30d' --yes .
  lsdx trash ./scripts.tar --purge --yes
  lsdx trash --list
  lsdx trash --restore last
  lsdx trash --empty
  lsdx trash --empty --yes`,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cfgPath, err := cmd.Flags().GetString("config"); err == nil {
				f.configPath = cfgPath
			}
			if list || restore != "" || empty {
				if len(args) > 0 {
					return usagef("--list, --restore and --empty do not take a query")
				}
				if purgeMode {
					return usagef("--purge cannot be combined with --list, --restore or --empty")
				}
				if empty && (list || restore != "") {
					return usagef("--empty cannot be combined with --list or --restore")
				}
				if yes && !empty {
					return usagef("--yes applies only when trashing matches or emptying the trash")
				}
				if empty {
					return runTrashEmpty(cmd, f, yes)
				}
				if list && restore != "" {
					return usagef("--list and --restore are mutually exclusive")
				}
				return runTrashAdmin(cmd, f, restore)
			}
			if len(args) == 0 {
				return usagef("trash requires a query, a path, or --list/--restore")
			}
			if len(args) == 1 {
				// `trash /path/to/file` is a direct move, not a query that
				// happens to look like a path.
				if _, err := os.Lstat(args[0]); err == nil {
					return runTrashDirect(cmd, f, args[0], yes, force, purgeMode)
				}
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
			if !cmd.Flags().Changed("only") {
				opts.only = fsx.OnlyFiles
			}
			if !f.all {
				opts.ignore = appendUnique(opts.ignore, ".git")
			}
			// The preview reports real sizes, including subtree totals for
			// directories. Owner carries dev/ino/nlink for hardlink dedupe.
			opts.needs |= entry.NeedSize | entry.NeedOwner
			return runTrash(cmd, opts, yes, force, purgeMode)
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&f.findMode, "mode", "auto", "matching mode: auto, exact, literal, glob, regex, fuzzy")
	fs.BoolVar(&f.findRegexFlag, "regex", false, "shorthand for --mode regex")
	fs.StringArrayVar(&f.ignore, "ignore", nil, "ignore glob (repeatable): base name or root-relative path")
	fs.StringArrayVar(&f.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&f.gitIgnore, "git-ignore", false, "honor .gitignore files from the search root")
	fs.StringVar(&f.only, "only", "files", "match kinds: files, dirs, all")
	fs.IntVar(&f.depth, "depth", 0, "maximum depth (0 = unlimited)")
	fs.BoolVar(&f.findFast, "fast", false, "skip common VCS/build/cache directories")
	fs.BoolVar(&f.includeCloud, "include-cloud", false, "include iCloud/cloud-sync directories")
	fs.IntVar(&f.findLimit, "limit", 0, "maximum matches (0 = unlimited)")
	fs.BoolVar(&f.json, "json", false, "machine-readable output")
	fs.BoolVarP(&f.quiet, "quiet", "q", false, "suppress non-fatal warnings")
	fs.StringVar(&f.theme, "theme", theme.Default, "color theme (list with: lsdx themes)")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&f.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&f.noColor, "no-color", false, "disable color (same as --color=never)")
	fs.BoolVar(&f.all, "all", false, "include .git entries (other hidden entries are always scanned)")
	fs.BoolVar(&yes, "yes", false, "move the matches (default is a dry run)")
	fs.BoolVar(&purgeMode, "purge", false, "permanently delete matches instead of trashing them (requires --yes)")
	fs.BoolVar(&force, "force", false, "allow trashing from the home directory")
	fs.BoolVar(&list, "list", false, "list trash sessions")
	fs.BoolVar(&empty, "empty", false, "permanently delete every session (requires --yes)")
	fs.StringVar(&restore, "restore", "", "restore a session by id or 'last'")
	return cmd
}

func runTrash(cmd *cobra.Command, o *runOptions, yes, force, purgeMode bool) error {
	ctx := cmd.Context()
	errw := cmd.ErrOrStderr()

	if purgeMode {
		if err := checkPurgeRoots(o.targets); err != nil {
			return err
		}
	} else if err := checkTrashRoots(o.targets, force); err != nil {
		return err
	}
	hits, err := collectTrashHits(ctx, o, errw)
	if err != nil {
		return err
	}
	return runTrashHits(cmd, o, hits, yes, purgeMode)
}

// runTrashHits owns the dry-run preview and the move so both query mode and
// direct-path mode behave identically.
func runTrashHits(cmd *cobra.Command, o *runOptions, hits []trashHit, yes, purgeMode bool) error {
	out := cmd.OutOrStdout()
	errw := cmd.ErrOrStderr()
	hits = pruneNestedHits(hits)
	sortTrashHits(hits)
	var total int64
	for _, h := range hits {
		total += h.size
	}
	if len(hits) == 0 {
		if o.findJSON {
			return writeTrashJSON(out, o, nil, 0, !yes, nil, purgeMode, nil)
		}
		msg := "no matches"
		if purgeMode {
			msg = "no matches to purge"
		}
		fmt.Fprintln(out, o.style.Paint(theme.RoleOwner, msg))
		return nil
	}
	if !yes {
		if o.findJSON {
			return writeTrashJSON(out, o, hits, total, true, nil, purgeMode, nil)
		}
		if purgeMode {
			return printPurgePreview(out, o, hits, total)
		}
		return printTrashPreview(out, o, hits, total)
	}

	if purgeMode {
		items := make([]purge.Item, len(hits))
		for i, h := range hits {
			items[i] = purge.Item{Path: h.path, Size: h.size}
		}
		removed, failures := purge.All(items)
		var removedTotal int64
		kindByPath := make(map[string]entry.Kind, len(hits))
		for _, h := range hits {
			kindByPath[h.path] = h.kind
		}
		removedHits := make([]trashHit, len(removed))
		for i, r := range removed {
			removedHits[i] = trashHit{path: r.Path, size: r.Size, kind: kindByPath[r.Path]}
			removedTotal += r.Size
		}
		if o.findJSON {
			if err := writeTrashJSON(out, o, removedHits, removedTotal, false, nil, true, failures); err != nil {
				return err
			}
		} else {
			printPurgeDone(out, o, removedHits, removedTotal)
		}
		for _, f := range failures {
			fmt.Fprintf(errw, "lsx purge: %s: %v\n", f.Path, f.Err)
		}
		if len(failures) > 0 {
			return fmt.Errorf("purge: %d path(s) could not be removed", len(failures))
		}
		return nil
	}

	paths := make([]trash.Candidate, len(hits))
	for i, h := range hits {
		paths[i] = trash.Candidate{Path: h.path, Size: h.size}
	}
	session, err := trash.Move(paths, trash.Meta{Roots: o.targets, Query: o.find})
	if err != nil {
		return err
	}
	if o.findJSON {
		return writeTrashJSON(out, o, hits, total, false, session, false, nil)
	}
	return printTrashDone(out, o, session, hits)
}

// runTrashDirect handles `lsx trash /path/to/file` without a query.
func runTrashDirect(cmd *cobra.Command, f *flagValues, path string, yes, force, purgeMode bool) error {
	cfg, err := loadConfig(f)
	if err != nil {
		return err
	}
	env := detectEnv(cmd, false)
	o, err := resolve(f, cmd.Flags().Changed, cfg, env, nil)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	o.targets = []string{abs}
	o.find = ""
	if purgeMode {
		if err := checkPurgeRoots(o.targets); err != nil {
			return err
		}
	} else if err := checkTrashRoots(o.targets, force); err != nil {
		return err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	hit := trashHit{path: abs, rel: filepath.Base(abs), kind: entry.KindOf(info.Mode())}
	if info.IsDir() {
		size, err := trashTreeSize(cmd.Context(), abs, o)
		if err != nil {
			return err
		}
		hit.size = size
	} else {
		hit.size = info.Size()
	}
	return runTrashHits(cmd, o, []trashHit{hit}, yes, purgeMode)
}

func trashTreeSize(ctx context.Context, root string, o *runOptions) (int64, error) {
	snap, err := fsx.Scan(ctx, fsx.Options{
		Root:       root,
		All:        true,
		Recursive:  true,
		Needs:      entry.NeedSize | entry.NeedOwner,
		Workers:    o.workers,
		MaxEntries: o.maxEntries,
		Sort:       entry.Sort{Key: entry.SortNone},
	})
	if err != nil {
		return 0, err
	}
	res, err := usage.Compute(ctx, snap, usage.Options{})
	if err != nil {
		return 0, err
	}
	return res.Total, nil
}

func collectTrashHits(ctx context.Context, o *runOptions, errw io.Writer) ([]trashHit, error) {
	var hits []trashHit
	seen := map[string]struct{}{}
	limitHit := false
	trashDir, _ := trash.Dir()
	var progress func(int)
	start := time.Now()
	if f := asFile(errw); f != nil && term.IsTTY(f) {
		var last time.Time
		progress = func(n int) {
			if time.Since(last) < 150*time.Millisecond {
				return
			}
			last = time.Now()
			extra := ""
			if time.Since(start) > 5*time.Second {
				extra = " · Ctrl-C to stop"
			}
			fmt.Fprintf(errw, "\r\x1b[Kscanning… %d entries · %d matches%s", n, len(hits), extra)
		}
	}
	clearProgress := func() {
		if progress != nil {
			fmt.Fprint(errw, "\r\x1b[K")
		}
	}

	for _, target := range o.targets {
		root := scanRoot(target)
		ignore := append([]string(nil), o.ignore...)
		if o.findFast {
			ignore = append(ignore, fastIgnore...)
		}
		if trashDir != "" {
			if rel, err := filepath.Rel(root, trashDir); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				ignore = append(ignore, filepath.ToSlash(rel))
			}
		}
		before := len(hits)
		snap, err := fsx.Scan(ctx, fsx.Options{
			Root:       target,
			All:        true, // hidden entries are part of the search
			Recursive:  true,
			Depth:      o.depth,
			Needs:      o.needs,
			Workers:    o.workers,
			MaxEntries: o.maxEntries,
			Sort:       entry.Sort{Key: entry.SortNone},
			Ignore:     ignore,
			GitIgnore:  o.gitIgnore,
			Only:       fsx.OnlyAll, // recurse; o.only filters matches above
			SkipCloud:  !o.includeCloud,
			Progress:   progress,
			OnEntry: func(e *entry.Entry) bool {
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
				hits = append(hits, trashHit{path: p, rel: e.Rel, kind: e.Kind, score: score})
				if o.findLimit > 0 && len(hits) >= o.findLimit {
					limitHit = true
					return false
				}
				return true
			},
		})
		clearProgress()
		if err != nil {
			return nil, err
		}
		reportWarnings(errw, snap, o.maxEntries, o.quiet)
		if len(hits) > before {
			if err := assignTrashSizes(ctx, snap, hits[before:]); err != nil {
				return nil, err
			}
		}
		if o.findLimit > 0 && len(hits) >= o.findLimit {
			break
		}
	}
	if limitHit {
		fmt.Fprintf(errw, "lsdx: trash: stopped after %d matches (raise --limit)\n", o.findLimit)
	}
	return hits, nil
}

// assignTrashSizes fills in an exact byte total for each hit. Files use their
// own size; directories use the subtree total, with hardlinks counted once.
func assignTrashSizes(ctx context.Context, snap *entry.Snapshot, hits []trashHit) error {
	res, err := usage.Compute(ctx, snap, usage.Options{})
	if err != nil {
		return err
	}
	index := make(map[string]int, len(snap.Entries))
	for i := range snap.Entries {
		index[snap.Entries[i].Rel] = i
	}
	for i := range hits {
		if j, ok := index[hits[i].rel]; ok {
			hits[i].size = res.Totals[j]
		}
	}
	return nil
}

// pruneNestedHits removes a match when an ancestor is already selected. Moving
// a selected directory also moves everything under it.
func pruneNestedHits(hits []trashHit) []trashHit {
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		di := strings.Count(hits[i].path, string(filepath.Separator))
		dj := strings.Count(hits[j].path, string(filepath.Separator))
		if di != dj {
			return di < dj
		}
		return hits[i].path < hits[j].path
	})
	kept := hits[:0]
	for _, h := range hits {
		nested := false
		for _, k := range kept {
			if pathInside(h.path, k.path) {
				nested = true
				break
			}
		}
		if !nested {
			kept = append(kept, h)
		}
	}
	return kept
}

func sortTrashHits(hits []trashHit) {
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].size != hits[j].size {
			return hits[i].size > hits[j].size
		}
		return hits[i].path < hits[j].path
	})
}

func pathInside(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func printTrashPreview(out io.Writer, o *runOptions, hits []trashHit, total int64) error {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s\n",
		st.Paint(theme.RoleHeader, "WOULD TRASH"),
		st.Paint(theme.RoleFile, trashCountLabel(hits)),
		st.Paint(theme.RoleSize, humanize.Bytes(total)))

	shown := len(hits)
	if shown > trashPreviewLimit {
		shown = trashPreviewLimit
	}
	sizeW := 4
	for _, h := range hits[:shown] {
		if n := len(humanize.Bytes(h.size)); n > sizeW {
			sizeW = n
		}
	}
	for _, h := range hits[:shown] {
		name, role := h.path, theme.RoleFile
		switch h.kind {
		case entry.KindDir:
			name += "/"
			role = theme.RoleDirType
		case entry.KindSymlink:
			role = theme.RoleSymlink
		}
		fmt.Fprintf(out, "  %s  %s\n",
			st.Paint(theme.RoleSize, fmt.Sprintf("%*s", sizeW, humanize.Bytes(h.size))),
			st.Paint(role, name))
	}
	if len(hits) > shown {
		fmt.Fprintf(out, "  %s\n", st.Paint(theme.RoleMuted,
			fmt.Sprintf("… and %s more", humanize.Count(int64(len(hits)-shown)))))
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, st.Paint(theme.RolePerm, "Re-run with --yes to move them to the trash."))
	return nil
}

func printTrashDone(out io.Writer, o *runOptions, s *trash.Session, hits []trashHit) error {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s\n",
		st.Paint(theme.RoleHeader, "TRASHED"),
		st.Paint(theme.RoleFile, trashCountLabel(hits)),
		st.Paint(theme.RoleSize, humanize.Bytes(s.Total)))
	fmt.Fprintf(out, "%s %s\n",
		st.Paint(theme.RoleMuted, "session"),
		st.Paint(theme.RoleFile, s.ID))
	fmt.Fprintf(out, "%s %s\n",
		st.Paint(theme.RoleMuted, "restore with"),
		st.Paint(theme.RoleFile, "lsdx trash --restore "+s.ID))
	return nil
}

func printPurgePreview(out io.Writer, o *runOptions, hits []trashHit, total int64) error {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s\n",
		st.Paint(theme.RoleBroken, "WOULD PURGE"),
		st.Paint(theme.RoleFile, trashCountLabel(hits)),
		st.Paint(theme.RoleSize, humanize.Bytes(total)))

	shown := len(hits)
	if shown > trashPreviewLimit {
		shown = trashPreviewLimit
	}
	sizeW := 4
	for _, h := range hits[:shown] {
		if n := len(humanize.Bytes(h.size)); n > sizeW {
			sizeW = n
		}
	}
	for _, h := range hits[:shown] {
		name, role := h.path, theme.RoleFile
		switch h.kind {
		case entry.KindDir:
			name += "/"
			role = theme.RoleDirType
		case entry.KindSymlink:
			role = theme.RoleSymlink
		}
		fmt.Fprintf(out, "  %s  %s\n",
			st.Paint(theme.RoleSize, fmt.Sprintf("%*s", sizeW, humanize.Bytes(h.size))),
			st.Paint(role, name))
	}
	if len(hits) > shown {
		fmt.Fprintf(out, "  %s\n", st.Paint(theme.RoleMuted,
			fmt.Sprintf("… and %s more", humanize.Count(int64(len(hits)-shown)))))
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, st.Paint(theme.RoleWarn, "This permanently deletes them. Re-run with --purge --yes."))
	return nil
}

func printPurgeDone(out io.Writer, o *runOptions, removed []trashHit, total int64) {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s\n",
		st.Paint(theme.RoleBroken, "PURGED"),
		st.Paint(theme.RoleFile, trashCountLabel(removed)),
		st.Paint(theme.RoleSize, humanize.Bytes(total)))
}

func checkPurgeRoots(targets []string) error {
	home, _ := os.UserHomeDir()
	trashDir, _ := trash.Dir()
	for _, target := range targets {
		abs, err := filepath.Abs(target)
		if err != nil {
			continue
		}
		if abs == string(filepath.Separator) {
			return usagef("refusing to purge from the filesystem root; run inside a subdirectory")
		}
		if home != "" && abs == home {
			return usagef("refusing to purge from %s; run inside a subdirectory", home)
		}
		if trashDir != "" && (abs == trashDir || pathInside(abs, trashDir)) {
			return usagef("refusing to purge the trash directory (%s)", trashDir)
		}
	}
	return nil
}

func checkTrashRoots(targets []string, force bool) error {
	home, _ := os.UserHomeDir()
	trashDir, _ := trash.Dir()
	for _, target := range targets {
		abs, err := filepath.Abs(target)
		if err != nil {
			continue
		}
		if abs == string(filepath.Separator) {
			return usagef("refusing to trash from the filesystem root; run inside a subdirectory")
		}
		if home != "" && abs == home && !force {
			return usagef("refusing to trash from %s without --force", home)
		}
		if trashDir != "" && (abs == trashDir || pathInside(abs, trashDir)) {
			return usagef("refusing to scan the trash directory (%s)", trashDir)
		}
	}
	return nil
}

func runTrashEmpty(cmd *cobra.Command, f *flagValues, yes bool) error {
	cfg, err := loadConfig(f)
	if err != nil {
		return err
	}
	env := detectEnv(cmd, false)
	opts, err := resolve(f, cmd.Flags().Changed, cfg, env, nil)
	if err != nil {
		return err
	}
	sessions, err := trash.List()
	if err != nil {
		return err
	}
	if sessions == nil {
		sessions = []trash.Session{}
	}
	var items int
	var total int64
	for _, s := range sessions {
		items += s.Items
		total += s.Total
	}
	out := cmd.OutOrStdout()
	if len(sessions) == 0 {
		if f.json {
			return writeJSON(out, trashEmptyDoc{SchemaVersion: render.JSONSchemaVersion, DryRun: !yes, Sessions: sessions})
		}
		fmt.Fprintln(out, opts.style.Paint(theme.RoleOwner, "trash is empty"))
		return nil
	}
	if !yes {
		if f.json {
			return writeJSON(out, trashEmptyDoc{
				SchemaVersion: render.JSONSchemaVersion, DryRun: true,
				Sessions: sessions, Items: items, Total: total,
			})
		}
		return printTrashEmptyPreview(out, opts, sessions, items, total)
	}
	if err := checkEmptyTrashDir(); err != nil {
		return err
	}
	if err := trash.Empty(); err != nil {
		return err
	}
	if f.json {
		return writeJSON(out, trashEmptyDoc{
			SchemaVersion: render.JSONSchemaVersion, DryRun: false,
			Sessions: sessions, Items: items, Total: total, Emptied: true,
		})
	}
	return printTrashEmptyDone(out, opts, sessions, items, total)
}

type trashEmptyDoc struct {
	SchemaVersion int             `json:"schema_version"`
	DryRun        bool            `json:"dry_run"`
	Sessions      []trash.Session `json:"sessions"`
	Items         int             `json:"items"`
	Total         int64           `json:"total"`
	Emptied       bool            `json:"emptied,omitempty"`
}

func checkEmptyTrashDir() error {
	dir, err := trash.Dir()
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if abs == string(filepath.Separator) {
		return usagef("refusing to empty the filesystem root")
	}
	if home, _ := os.UserHomeDir(); home != "" && abs == home {
		return usagef("refusing to use the home directory as the trash directory")
	}
	return nil
}

func printTrashEmptyPreview(out io.Writer, o *runOptions, sessions []trash.Session, items int, total int64) error {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s · %s\n",
		st.Paint(theme.RoleHeader, "WOULD EMPTY TRASH"),
		st.Paint(theme.RoleFile, countNoun(len(sessions), "session")),
		st.Paint(theme.RoleFile, countNoun(items, "item")),
		st.Paint(theme.RoleSize, humanize.Bytes(total)))
	shown := len(sessions)
	if shown > 10 {
		shown = 10
	}
	for _, s := range sessions[:shown] {
		fmt.Fprintf(out, "  %s  %s  %s  %s\n",
			st.Paint(theme.RoleFile, s.ID),
			st.Paint(theme.RoleMuted, s.Created.Local().Format("2006-01-02 15:04")),
			st.Paint(theme.RoleMuted, countNoun(s.Items, "item")),
			st.Paint(theme.RoleSize, humanize.Bytes(s.Total)))
	}
	if len(sessions) > shown {
		fmt.Fprintf(out, "  %s\n", st.Paint(theme.RoleMuted,
			fmt.Sprintf("… and %s more", countNoun(len(sessions)-shown, "session"))))
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, st.Paint(theme.RoleWarn, "Re-run with --empty --yes to permanently delete them."))
	return nil
}

func printTrashEmptyDone(out io.Writer, o *runOptions, sessions []trash.Session, items int, total int64) error {
	st := o.style
	fmt.Fprintf(out, "%s %s · %s · %s\n",
		st.Paint(theme.RoleHeader, "EMPTIED TRASH"),
		st.Paint(theme.RoleFile, countNoun(len(sessions), "session")),
		st.Paint(theme.RoleFile, countNoun(items, "item")),
		st.Paint(theme.RoleSize, humanize.Bytes(total)))
	return nil
}

func runTrashAdmin(cmd *cobra.Command, f *flagValues, restore string) error {
	cfg, err := loadConfig(f)
	if err != nil {
		return err
	}
	env := detectEnv(cmd, false)
	opts, err := resolve(f, cmd.Flags().Changed, cfg, env, nil)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()

	if restore != "" {
		session, err := trash.Restore(restore)
		if err != nil {
			return err
		}
		if f.json {
			doc := struct {
				SchemaVersion int            `json:"schema_version"`
				Session       *trash.Session `json:"session"`
			}{render.JSONSchemaVersion, session}
			return writeJSON(out, doc)
		}
		fmt.Fprintf(out, "%s %s · %s\n",
			opts.style.Paint(theme.RoleHeader, "RESTORED"),
			opts.style.Paint(theme.RoleFile, countNoun(session.Items, "item")),
			opts.style.Paint(theme.RoleSize, humanize.Bytes(session.Total)))
		fmt.Fprintf(out, "%s %s\n",
			opts.style.Paint(theme.RoleMuted, "session"),
			opts.style.Paint(theme.RoleFile, session.ID))
		return nil
	}

	sessions, err := trash.List()
	if err != nil {
		return err
	}
	if f.json {
		doc := struct {
			SchemaVersion int             `json:"schema_version"`
			Sessions      []trash.Session `json:"sessions"`
		}{render.JSONSchemaVersion, sessions}
		return writeJSON(out, doc)
	}
	if len(sessions) == 0 {
		fmt.Fprintln(out, opts.style.Paint(theme.RoleOwner, "no trash sessions"))
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tCREATED\tITEMS\tSIZE\tQUERY")
	for _, s := range sessions {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			s.ID, s.Created.Local().Format("2006-01-02 15:04"),
			humanize.Count(int64(s.Items)), humanize.Bytes(s.Total), s.Query)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, opts.style.Paint(theme.RolePerm, "restore with: lsdx trash --restore <id|last>"))
	return nil
}

func writeTrashJSON(w io.Writer, o *runOptions, hits []trashHit, total int64, dryRun bool, session *trash.Session, purged bool, failures []purge.Failure) error {
	doc := struct {
		SchemaVersion int               `json:"schema_version"`
		DryRun        bool              `json:"dry_run"`
		Purged        bool              `json:"purged,omitempty"`
		Query         string            `json:"query,omitempty"`
		Roots         []string          `json:"roots,omitempty"`
		Items         int               `json:"items"`
		Total         int64             `json:"total"`
		Session       string            `json:"session,omitempty"`
		Entries       []trashEntryDoc   `json:"entries"`
		Failures      []trashFailureDoc `json:"failures,omitempty"`
	}{
		SchemaVersion: render.JSONSchemaVersion,
		DryRun:        dryRun,
		Purged:        purged,
		Query:         o.find,
		Roots:         o.targets,
		Items:         len(hits),
		Total:         total,
	}
	for _, h := range hits {
		doc.Entries = append(doc.Entries, trashEntryDoc{Path: h.path, Size: h.size, Kind: h.kind.String()})
	}
	for _, f := range failures {
		doc.Failures = append(doc.Failures, trashFailureDoc{Path: f.Path, Error: f.Err.Error()})
	}
	if session != nil {
		doc.Session = session.ID
		doc.Items = session.Items
		doc.Total = session.Total
	}
	return writeJSON(w, doc)
}

type trashFailureDoc struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

type trashEntryDoc struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Kind string `json:"kind"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func countNoun(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return humanize.Count(int64(n)) + " " + word + "s"
}

// trashCountLabel describes matches by kind: files, directories, or a mix.
func trashCountLabel(hits []trashHit) string {
	dirs, files := 0, 0
	for _, h := range hits {
		if h.kind == entry.KindDir {
			dirs++
		} else {
			files++
		}
	}
	switch {
	case dirs == 0:
		return countNoun(files, "file")
	case files == 0:
		return countNoun(dirs, "dir")
	default:
		return countNoun(len(hits), "item")
	}
}

func appendUnique(items []string, v string) []string {
	for _, item := range items {
		if item == v {
			return items
		}
	}
	return append(items, v)
}
