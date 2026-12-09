// Package usage computes recursive disk usage from a scanned snapshot.
//
// It never touches the filesystem: the scanner already collected sizes, block
// counts, link counts and inode identities. That keeps "one walk per listing"
// true and makes the arithmetic testable without fixtures.
//
// Rules:
//
//   - Symlinks are not followed; their own size counts.
//   - A hardlinked file counts once per scan, keyed by (dev, ino), matching du.
//   - Allocated mode uses st_blocks*512 when available, otherwise falls back to
//     the apparent size.
//   - Directory inodes are not counted; totals are sums of file bytes.
//   - Directory rankings omit a directory when an ancestor is already ranked,
//     so a subtree's bytes are never shown two or three times.
//   - Ghost rows synthesized by git integration are not on disk and are skipped.
package usage

import (
	"container/heap"
	"context"
	"path"
	"sort"

	"github.com/devinatencio/lsdx/internal/entry"
)

// DefaultTop is how many entries each ranking keeps.
const DefaultTop = 10

// Options controls the accounting, not the scan.
type Options struct {
	Allocated bool // use st_blocks*512 instead of apparent size
	Top       int  // ranking depth; <=0 means DefaultTop
	Nested    bool // keep nested directories instead of pruning descendants
}

// Item is one row in a ranking. Size is the entry's own size for files and the
// subtree sum for directories. Files is the number of non-directory entries in
// the subtree; it is only meaningful for directories.
type Item struct {
	Rel       string
	Size      int64
	Files     int
	Dir       bool
	Unscanned bool
}

// Result is the computed usage for one snapshot.
type Result struct {
	Total     int64
	Files     int
	Dirs      int
	Allocated bool
	Nested    bool
	Partial   bool // depth-limited or truncated: totals are lower bounds
	DirRoots  int  // distinct top-level directory subtrees (before Top truncation)
	Totals    []int64
	Largest   []Item // directories, largest first
	LargestF  []Item // files, largest first

	// Roots is the complete first level of the tree: every immediate child of
	// the scan root with a non-zero contribution, directories and files
	// together, largest first.
	Roots []Item
}

// Compute aggregates sizes bottom-up. Because the scanner appends every entry
// after its parent, iterating backwards completes children before they are
// folded into their parent.
func Compute(ctx context.Context, snap *entry.Snapshot, opts Options) (*Result, error) {
	top := opts.Top
	if top <= 0 {
		top = DefaultTop
	}
	n := len(snap.Entries)
	res := &Result{
		Allocated: opts.Allocated,
		Nested:    opts.Nested,
		Totals:    make([]int64, n),
		Partial:   snap.Truncated,
	}
	if n == 0 {
		return res, nil
	}

	counts := make([]int, n)
	seen := make(map[inode]struct{})
	for i := range snap.Entries {
		if i&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		e := &snap.Entries[i]
		if e.Deleted {
			continue
		}
		if e.Kind == entry.KindDir {
			res.Dirs++
			if e.Unscanned {
				res.Partial = true
			}
			continue
		}
		res.Files++
		counts[i] = 1
		size := selfSize(e, opts.Allocated)
		if e.Kind == entry.KindFile && e.Meta.Nlink > 1 && e.Has&entry.NeedOwner != 0 {
			key := inode{dev: e.Meta.Dev, ino: e.Meta.Ino}
			if _, ok := seen[key]; ok {
				size = 0
			} else {
				seen[key] = struct{}{}
			}
		}
		res.Totals[i] = size
	}

	for i := n - 1; i >= 0; i-- {
		p := snap.Entries[i].Parent
		if p >= 0 && int(p) < n {
			res.Totals[p] += res.Totals[i]
			counts[p] += counts[i]
		}
	}
	for i := range snap.Entries {
		if snap.Entries[i].Parent < 0 {
			res.Total += res.Totals[i]
		}
	}

	files := newCollector(top)
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if res.Totals[i] <= 0 {
			continue
		}
		if e.Kind != entry.KindDir && !e.Deleted {
			files.add(Item{Rel: e.Rel, Size: res.Totals[i]})
		}
	}
	res.Largest, res.DirRoots = rankDirectories(snap, res.Totals, counts, top, opts.Nested)
	res.LargestF = files.items()
	res.Roots = rankRoots(snap, res.Totals, counts)
	return res, nil
}

type inode struct {
	dev, ino uint64
}

func selfSize(e *entry.Entry, allocated bool) int64 {
	if allocated && e.Has&entry.NeedBlocks != 0 && e.Meta.Blocks >= 0 {
		return e.Meta.Blocks * 512
	}
	if e.Has&entry.NeedSize != 0 {
		return e.Meta.Size
	}
	return 0
}

// rankDirectories returns the largest directories, omitting a directory when
// one of its ancestors is already ranked. Subtree totals mean every ancestor
// of a large folder reports the same bytes; without this filter the top list
// can show the same space three or four times. The largest ancestor always
// sorts first, so one pass is enough.
func rankDirectories(snap *entry.Snapshot, totals []int64, counts []int, top int, nested bool) ([]Item, int) {
	cands := make([]Item, 0, 64)
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Kind == entry.KindDir && e.Rel != "" && totals[i] > 0 {
			cands = append(cands, Item{Rel: e.Rel, Size: totals[i], Files: counts[i], Dir: true, Unscanned: e.Unscanned})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return better(cands[i], cands[j]) })
	if nested {
		if len(cands) > top {
			cands = cands[:top]
		}
		return cands, len(cands)
	}
	out := make([]Item, 0, top)
	kept := make(map[string]struct{}, top)
	roots := 0
	for _, it := range cands {
		if hasRankedAncestor(it.Rel, kept) {
			continue
		}
		roots++
		kept[it.Rel] = struct{}{}
		if len(out) < top {
			out = append(out, it)
		}
	}
	return out, roots
}

// rankRoots returns every immediate child of the scan root with a non-zero
// contribution, largest first. Totals already handle hardlink dedupe.
func rankRoots(snap *entry.Snapshot, totals []int64, counts []int) []Item {
	roots := make([]Item, 0, 16)
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Parent >= 0 || e.Deleted || totals[i] <= 0 {
			continue
		}
		roots = append(roots, Item{Rel: e.Rel, Size: totals[i], Files: counts[i], Dir: e.Kind == entry.KindDir, Unscanned: e.Unscanned})
	}
	sort.SliceStable(roots, func(i, j int) bool { return better(roots[i], roots[j]) })
	return roots
}

func hasRankedAncestor(rel string, kept map[string]struct{}) bool {
	for p := path.Dir(rel); p != "." && p != "/"; p = path.Dir(p) {
		if _, ok := kept[p]; ok {
			return true
		}
	}
	return false
}

// collector keeps only the top N items with a min-heap, so memory stays
// proportional to the ranking, not to the tree.
type collector struct {
	top int
	h   itemHeap
}

func newCollector(top int) *collector { return &collector{top: top} }

func (c *collector) add(it Item) {
	if it.Size <= 0 || c.top <= 0 {
		return
	}
	if len(c.h) < c.top {
		heap.Push(&c.h, it)
		return
	}
	if better(it, c.h[0]) {
		heap.Pop(&c.h)
		heap.Push(&c.h, it)
	}
}

func (c *collector) items() []Item {
	out := make([]Item, len(c.h))
	copy(out, c.h)
	sort.SliceStable(out, func(i, j int) bool { return better(out[i], out[j]) })
	return out
}

func better(a, b Item) bool {
	if a.Size != b.Size {
		return a.Size > b.Size
	}
	return a.Rel < b.Rel
}

// itemHeap is a min-heap by "worst first": smallest size, and for ties the
// lexicographically larger path is evicted first.
type itemHeap []Item

func (h itemHeap) Len() int { return len(h) }
func (h itemHeap) Less(i, j int) bool {
	if h[i].Size != h[j].Size {
		return h[i].Size < h[j].Size
	}
	return h[i].Rel > h[j].Rel
}
func (h itemHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *itemHeap) Push(x any)   { *h = append(*h, x.(Item)) }
func (h *itemHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}
