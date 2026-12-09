// Package fs scans directories into immutable entry.Snapshots.
//
// Design constraints that shape this code:
//
//   - Read-only. No write-capable syscall is made anywhere.
//   - Symlinks are never followed during traversal, and os.Root guarantees a
//     scan cannot escape the listed directory even through crafted links.
//   - Directories are enumerated with ReadDir, which supplies type bits on
//     Linux and macOS; metadata is only fetched when the caller's Needs says it
//     will be rendered.
//   - Parallelism is bounded and every loop is cancellation-aware. Output
//     order never depends on goroutine scheduling.
package fs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/ignore"
	"github.com/devinatencio/lsdx/internal/pool"
)

const (
	maxTraversalDepth = 256
	maxWarnings       = 100
	maxIgnoreBytes    = 1 << 20
)

// Only restricts which entry kinds a flat listing shows.
type Only uint8

const (
	OnlyAll Only = iota
	OnlyDirs
	OnlyFiles
)

// ParseOnly parses the --only / listing.only value.
func ParseOnly(s string) (Only, error) {
	switch s {
	case "", "all":
		return OnlyAll, nil
	case "dirs", "directories":
		return OnlyDirs, nil
	case "files":
		return OnlyFiles, nil
	default:
		return OnlyAll, fmt.Errorf("only: want all, dirs or files")
	}
}

func (o Only) String() string {
	switch o {
	case OnlyDirs:
		return "dirs"
	case OnlyFiles:
		return "files"
	default:
		return "all"
	}
}

func (o Only) keep(k entry.Kind) bool {
	switch o {
	case OnlyDirs:
		return k == entry.KindDir
	case OnlyFiles:
		return k != entry.KindDir
	default:
		return true
	}
}

// Allows reports whether the filter keeps an entry kind. It is used by modes
// such as --find that filter results after the scan.
func (o Only) Allows(k entry.Kind) bool { return o.keep(k) }

// Options controls a scan. Zero values are usable: Root defaults to ".",
// Workers to a small multiple of GOMAXPROCS, MaxEntries to 500k.
type Options struct {
	Root       string
	All        bool // include dotfiles
	Recursive  bool
	Depth      int // 0 = unlimited (hard-capped); 1 = direct children
	Needs      entry.Needs
	Workers    int
	MaxEntries int
	Sort       entry.Sort
	Ignore     []string // glob patterns: base name without a slash, root-relative with one
	GitIgnore  bool     // read .gitignore files from the root and each traversed directory
	Only       Only     // restrict flat listings to directories or files
	// SkipCloud prunes known cloud-sync directories (iCloud Drive, file
	// providers under ~/Library/CloudStorage, Dropbox, Google Drive and
	// OneDrive) during recursive scans. An explicitly supplied cloud root is
	// always scanned.
	SkipCloud bool
	// Rules supplies gitignore rules that were accumulated by a caller that
	// scans directories piecemeal (the explorer). When set, GitIgnore is not
	// consulted for this scan's root; RulePrefix locates the root inside the
	// rule chain.
	Rules      *ignore.Rules
	RulePrefix string
	// Progress, when set, is called with the number of entries scanned so far.
	// It runs on the scanning goroutine and must be cheap.
	Progress func(scanned int)
	// OnEntry, when set, is called for each entry as it is appended. Returning
	// false stops the scan immediately. It runs on the scanning goroutine.
	OnEntry func(*entry.Entry) bool
	// OnDir, when set, is called as each directory is entered. Returning false
	// prunes that directory without reading it. It runs on the scanning
	// goroutine and is intended for progress display and path-based policy.
	OnDir func(rel string) bool
}

// Scan lists opts.Root.
//
// A missing or unreadable root is a returned error. Problems deeper in the
// tree are recorded as warnings and never abort the scan.
func Scan(ctx context.Context, opts Options) (*entry.Snapshot, error) {
	if opts.Root == "" {
		opts.Root = "."
	}
	if opts.MaxEntries == 0 {
		opts.MaxEntries = 500_000
	}
	if opts.Workers <= 0 {
		opts.Workers = defaultWorkers()
	}
	if opts.Depth > maxTraversalDepth {
		opts.Depth = maxTraversalDepth
	}

	abs, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", opts.Root, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return scanSingleFile(abs, info, opts)
	}

	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	rules := opts.Rules
	if rules == nil {
		rules, err = ignore.Root(opts.Ignore)
		if err != nil {
			return nil, err
		}
	}

	s := &scanner{
		opts:        opts,
		root:        root,
		snap:        &entry.Snapshot{Root: abs},
		limit:       opts.Depth,
		gitIgnore:   opts.GitIgnore,
		rulePrefix:  opts.RulePrefix,
		only:        opts.Only,
		skipCloud:   opts.SkipCloud,
		rootIsCloud: opts.SkipCloud && IsCloudPath(abs),
	}
	if s.limit == 0 {
		s.limit = maxTraversalDepth
	}
	if err := s.scanDir(ctx, ".", 1, -1, rules); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return s.snap, err
		}
		return s.snap, err
	}
	if opts.Progress != nil {
		opts.Progress(s.count)
	}
	return s.snap, nil
}

func defaultWorkers() int {
	return pool.DefaultWorkers(runtime.NumCPU())
}

// markUnscanned records that a directory's contents are unknown, whether the
// reason is the depth limit or a failed open/read. Renderers use it to print
// "…" and to mark recursive totals as lower bounds.
func (s *scanner) markUnscanned(parent int32) {
	if parent >= 0 && int(parent) < len(s.snap.Entries) {
		s.snap.Entries[parent].Unscanned = true
	}
}

type scanner struct {
	opts        Options
	root        *os.Root
	snap        *entry.Snapshot
	limit       int
	gitIgnore   bool
	rulePrefix  string
	only        Only
	skipCloud   bool
	rootIsCloud bool
	count       int
	stopped     bool
}

func (s *scanner) scanDir(ctx context.Context, rel string, depth int, parent int32, inherited *ignore.Rules) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.stopped || depth > maxTraversalDepth {
		return nil
	}
	if rel != "." && s.skipCloud && !s.rootIsCloud && IsCloudPath(s.abs(rel)) {
		s.markUnscanned(parent)
		return nil
	}
	if s.opts.OnDir != nil && !s.opts.OnDir(rel) {
		return nil
	}

	f, err := s.root.Open(rootRel(rel))
	if err != nil {
		if parent < 0 {
			return err
		}
		s.markUnscanned(parent)
		s.snap.AddWarn(entry.Warning{Path: s.abs(rel), Op: "open", Err: err})
		return nil
	}
	des, err := f.ReadDir(-1)
	if err != nil {
		_ = f.Close()
		s.markUnscanned(parent)
		s.snap.AddWarn(entry.Warning{Path: s.abs(rel), Op: "read", Err: err})
		return nil
	}
	dirfd := -1
	if hasFstatat {
		dirfd = int(f.Fd())
	}

	rules := inherited
	if s.gitIgnore {
		if data, ok := s.readGitignore(des, rel); ok {
			rules = rules.Child(s.ruleBase(rel), data)
		}
	}

	items := make([]entry.Entry, 0, len(des))
	for _, de := range des {
		name := de.Name()
		if !s.opts.All && strings.HasPrefix(name, ".") {
			continue
		}
		kind := entry.KindOf(de.Type())
		if kind == entry.KindUnknown {
			// Filesystem without d_type (some FUSE/NFS mounts). os.ReadDir
			// reports ^FileMode(0), not 0, so this branch is rare and does not
			// cost a stat on ordinary filesystems.
			if fi, lerr := s.root.Lstat(rootRel(path.Join(rel, name))); lerr == nil {
				kind = entry.KindOf(fi.Mode())
			}
		}
		if rules.Match(s.rulePath(rel, name), kind == entry.KindDir) {
			continue
		}
		if !s.only.keep(kind) {
			continue
		}
		items = append(items, entry.Entry{
			Name:   name,
			Rel:    relPath(rel, name),
			Parent: parent,
			Depth:  uint8(min(depth, 255)),
			Kind:   kind,
		})
	}

	if len(items) > 0 && s.opts.Needs != 0 {
		if err := s.loadMeta(ctx, items, dirfd); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		s.snap.AddWarn(entry.Warning{Path: s.abs(rel), Op: "close", Err: err})
	}
	if s.opts.Sort.Key != entry.SortNone || s.opts.Sort.DirsFirst || s.opts.Sort.Reverse {
		entry.SortEntries(items, s.opts.Sort)
	}

	defer func() {
		if s.opts.Progress != nil {
			s.opts.Progress(s.count)
		}
	}()
	for i := range items {
		if s.stopped {
			return nil
		}
		if s.count >= s.opts.MaxEntries {
			s.snap.Truncated = true
			s.stopped = true
			return nil
		}
		e := &items[i]
		e.Last = i == len(items)-1
		idx := int32(len(s.snap.Entries))
		s.snap.Entries = append(s.snap.Entries, *e)
		s.count++
		if s.opts.OnEntry != nil && !s.opts.OnEntry(&s.snap.Entries[idx]) {
			s.stopped = true
			return nil
		}
		if !s.opts.Recursive || e.Kind != entry.KindDir {
			continue
		}
		if depth >= s.limit {
			s.snap.Entries[idx].Unscanned = true
			continue
		}
		if err := s.scanDir(ctx, e.Rel, depth+1, idx, rules); err != nil {
			return err
		}
	}
	return nil
}

// loadMeta fills items[i].Meta in parallel, respecting Needs. Errors are
// attached to the entry (races with deletion are normal) rather than aborting.
func (s *scanner) loadMeta(ctx context.Context, items []entry.Entry, dirfd int) error {
	needs := s.opts.Needs
	n := len(items)
	err := parallelFor(ctx, s.opts.Workers, n, func(ctx context.Context, i int) error {
		e := &items[i]
		var m entry.Meta
		if hasFstatat && dirfd >= 0 {
			if err := statAt(dirfd, e.Name, &m); err != nil {
				e.Err = err
				return nil
			}
		} else {
			info, err := s.root.Lstat(rootRel(e.Rel))
			if err != nil {
				e.Err = err
				return nil
			}
			m = entry.Meta{Size: info.Size(), Mode: info.Mode(), ModTime: info.ModTime(), Blocks: -1}
			fillStat(info, &m)
			fillTimesFromInfo(info, &m)
		}
		if needs&entry.NeedSize != 0 {
			e.Has |= entry.NeedSize
		}
		if needs&entry.NeedMode != 0 {
			e.Has |= entry.NeedMode
		}
		if needs&entry.NeedMtime != 0 {
			e.Has |= entry.NeedMtime
		}
		if needs&entry.NeedOwner != 0 {
			e.Has |= entry.NeedOwner
		}
		if needs&entry.NeedBlocks != 0 {
			if m.Blocks >= 0 {
				e.Has |= entry.NeedBlocks
			} else {
				m.Blocks = -1
			}
		}
		e.Meta = m
		if e.Kind == entry.KindSymlink && needs&entry.NeedLink != 0 {
			s.resolveLink(e)
		}
		return nil
	})
	return err
}

// resolveLink classifies a symlink without following it for traversal.
func (s *scanner) resolveLink(e *entry.Entry) {
	target, err := s.root.Readlink(rootRel(e.Rel))
	if err != nil {
		e.Err = err
		return
	}
	e.Meta.LinkTo = target
	e.Has |= entry.NeedLink

	if escapesRoot(e.Rel, target) {
		e.Kind = entry.KindExternalSymlink
		return
	}
	if _, err := s.root.Stat(rootRel(e.Rel)); err != nil {
		e.Kind = entry.KindBrokenSymlink
		e.Err = err
	}
}

// readGitignore returns the contents of the directory's .gitignore, if it has
// one. Unreadable or oversized files are silently skipped: a broken ignore file
// must never turn into a listing error.
func (s *scanner) readGitignore(des []fs.DirEntry, rel string) ([]byte, bool) {
	for _, de := range des {
		if de.Name() != ".gitignore" {
			continue
		}
		// Never open a FIFO, socket, device or symlink that happens to be
		// named .gitignore: reading a FIFO would block the scan forever.
		// Info() lstats, so a symlink is rejected before it can be followed.
		info, err := de.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		f, err := s.root.Open(rootRel(relPath(rel, ".gitignore")))
		if err != nil {
			return nil, false
		}
		data, err := io.ReadAll(io.LimitReader(f, maxIgnoreBytes))
		_ = f.Close()
		if err != nil {
			return nil, false
		}
		return data, true
	}
	return nil, false
}

// ruleBase is the slash path of a scanned directory in the rule chain's
// coordinate space.
func (s *scanner) ruleBase(rel string) string {
	if s.rulePrefix == "" {
		return normalizeRuleRel(rel)
	}
	return path.Join(s.rulePrefix, normalizeRuleRel(rel))
}

// rulePath is the path handed to the matcher for one child entry.
func (s *scanner) rulePath(rel, name string) string {
	if s.rulePrefix == "" {
		return relPath(rel, name)
	}
	return path.Join(s.rulePrefix, relPath(rel, name))
}

func normalizeRuleRel(rel string) string {
	if rel == "." || rel == "" {
		return ""
	}
	return rel
}

func (s *scanner) abs(rel string) string {
	if rel == "." {
		return s.snap.Root
	}
	return filepath.Join(s.snap.Root, filepath.FromSlash(rel))
}

// rootRel converts a slash-relative path to what os.Root expects.
func rootRel(rel string) string {
	if rel == "" || rel == "." {
		return "."
	}
	return filepath.FromSlash(rel)
}

func relPath(dir, name string) string {
	if dir == "" || dir == "." {
		return name
	}
	return path.Join(dir, name)
}

// escapesRoot reports whether a link target, resolved relative to the link's
// directory, lexically leaves the scan root. Absolute targets always do.
func escapesRoot(linkRel, target string) bool {
	if path.IsAbs(target) {
		return true
	}
	clean := path.Clean(path.Join(path.Dir(linkRel), target))
	return clean == ".." || strings.HasPrefix(clean, "../")
}

// ScanOne returns a one-entry snapshot for path, even when path is a
// directory. Find uses it to render a match itself instead of the contents of
// a matched directory.
func ScanOne(path string, needs entry.Needs) (*entry.Snapshot, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	return scanSingleFile(abs, info, Options{Needs: needs})
}

// scanSingleFile handles `lsdx path/to/file`. The stat that decided it was a
// file followed symlinks; lstat here so the link itself is what is reported.
func scanSingleFile(abs string, info fs.FileInfo, opts Options) (*entry.Snapshot, error) {
	if linfo, err := os.Lstat(abs); err == nil {
		info = linfo
	}
	name := filepath.Base(abs)
	e := entry.Entry{
		Name:   name,
		Rel:    name,
		Parent: -1,
		Depth:  1,
		Kind:   entry.KindOf(info.Mode()),
		Last:   true,
	}
	if opts.Needs != 0 {
		e.Meta = entry.Meta{
			Size:    info.Size(),
			Mode:    info.Mode(),
			ModTime: info.ModTime(),
			Blocks:  -1,
		}
		fillTimesFromInfo(info, &e.Meta)
		e.Has = entry.NeedSize | entry.NeedMode | entry.NeedMtime
		if opts.Needs&entry.NeedOwner != 0 {
			fillStat(info, &e.Meta)
			e.Has |= entry.NeedOwner
		}
		if opts.Needs&entry.NeedBlocks != 0 {
			if fillStat(info, &e.Meta) {
				e.Has |= entry.NeedBlocks
			}
		}
		if e.Kind == entry.KindSymlink && opts.Needs&entry.NeedLink != 0 {
			if target, err := os.Readlink(abs); err == nil {
				e.Meta.LinkTo = target
				e.Has |= entry.NeedLink
				if path.IsAbs(target) || escapesRoot(name, target) {
					e.Kind = entry.KindExternalSymlink
				} else if _, err := os.Stat(abs); err != nil {
					e.Kind = entry.KindBrokenSymlink
				}
			}
		}
	}
	snap := &entry.Snapshot{Root: filepath.Dir(abs), Entries: []entry.Entry{e}, IsFile: true}
	if opts.OnEntry != nil {
		opts.OnEntry(&snap.Entries[0])
	}
	return snap, nil
}

func parallelFor(ctx context.Context, workers, n int, fn func(context.Context, int) error) error {
	return pool.Run(ctx, workers, n, fn)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
