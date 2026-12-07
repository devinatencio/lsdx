package render

import (
	"context"
	"io"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/usage"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

func init() {
	Register(Renderer{
		Name: "tree",
		Needs: func(o Options) entry.Needs {
			n := entry.NeedSize | entry.NeedLink | nameModeNeeds(o)
			if o.Long {
				n |= entry.NeedMode | entry.NeedMtime | entry.NeedOwner
			} else if o.DirSizes {
				// dev/ino/nlink for hardlink dedupe
				n |= entry.NeedOwner
			}
			return n
		},
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderTree(w, snap, o)
		},
	})
}

const (
	treeBranch = "├── "
	treeLast   = "└── "
	treePipe   = "│   "
	treeBlank  = "    "
)

// treePrefixes builds the box-drawing prefix for every entry in one pass.
// Renderers that draw the same hierarchy (tree, visual) share it.
func treePrefixes(snap *entry.Snapshot) []string {
	out := make([]string, len(snap.Entries))
	lastAt := make([]bool, 258)
	var pfx strings.Builder
	for i := range snap.Entries {
		e := &snap.Entries[i]
		d := int(e.Depth)
		if d < 1 || d >= len(lastAt) {
			d = 1
		}
		pfx.Reset()
		for lvl := 1; lvl < d; lvl++ {
			if lastAt[lvl] {
				pfx.WriteString(treeBlank)
			} else {
				pfx.WriteString(treePipe)
			}
		}
		if e.Last {
			pfx.WriteString(treeLast)
		} else {
			pfx.WriteString(treeBranch)
		}
		lastAt[d] = e.Last
		out[i] = pfx.String()
	}
	return out
}

func renderTree(w io.Writer, snap *entry.Snapshot, o Options) error {
	st := o.style()
	em := newEmitter(w, st)
	if err := emitRepoHeader(em, o); err != nil {
		return err
	}
	ln := &line{}
	prefixes := treePrefixes(snap)

	var totals []int64
	var partial []bool
	haveTotals := false
	if o.DirSizes {
		if res, err := usage.Compute(context.Background(), snap, usage.Options{Top: 1}); err == nil {
			totals = res.Totals
			haveTotals = len(totals) == len(snap.Entries)
		}
		partial = partialDirs(snap)
	}
	sizeW := 5
	for i := range snap.Entries {
		if n := displayWidth(treeSize(&snap.Entries[i], totalAt(totals, i), boolAt(partial, i), haveTotals)); n > sizeW {
			sizeW = n
		}
	}

	// Align the size/date columns among siblings, which is where the eye
	// actually compares values. Capped so one long name cannot push a whole
	// branch off the screen.
	iconW := 0
	if st.Icons() {
		iconW = 2
	}
	gitW := 0
	if o.Git != nil {
		gitW = gitMarkerWidth
	}
	nameW := map[int32]int{}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		w := gitW + iconW + displayWidth(quoteName(label(e, o.classifySuffix(st)), o.QuotingStyle))
		if w > nameW[e.Parent] {
			nameW[e.Parent] = w
		}
	}
	for k, v := range nameW {
		if v > 40 {
			nameW[k] = 40
		}
	}

	for i := range snap.Entries {
		e := &snap.Entries[i]
		pfx := prefixes[i]

		ln.reset()
		ln.add(theme.RoleMuted, pfx)

		metaW := 2 + sizeW
		if o.Long {
			metaW += 2 + 12
		}
		markerW := addGitMarker(ln, e, o)
		budget := 0
		if o.Width > 0 {
			budget = o.Width - displayWidth(pfx) - iconW - metaW - markerW
			if o.Long {
				budget -= 11 // mode + space
			}
			if budget < 4 {
				// Drop metadata rather than the file name.
				metaW = 0
				budget = o.Width - displayWidth(pfx) - iconW - markerW
				if o.Long {
					budget -= 11
				}
			}
		}
		if o.Long {
			addMode(ln, e, o)
			ln.add(noRole, " ")
		}
		added := addName(ln, e, st, budget, o.classifySuffix(st), o)
		if padTo := nameW[e.Parent] - gitW; padTo > added && (o.Width == 0 || ln.width()+padTo-added <= o.Width) {
			ln.add(noRole, spaces(padTo-added))
		}

		showMeta := metaW > 0
		switch e.Kind {
		case entry.KindSymlink, entry.KindExternalSymlink, entry.KindBrokenSymlink:
			showMeta = false // the target is more informative than the link's size
		}
		if showMeta {
			ln.add(noRole, "  ")
			sz := treeSize(e, totalAt(totals, i), boolAt(partial, i), haveTotals)
			ln.add(sizeRoleFor(sz, theme.RoleSize), padLeft(sz, sizeW))
			if o.Long {
				ln.add(noRole, "  ")
				ln.add(o.metaRole(theme.RoleDate), stampOf(e, o))
			}
		}
		addTarget(ln, e, o, st)
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// treeSize shows file sizes always, and directory totals only with --sizes.
// A directory at the depth limit shows "…"; ancestors of such a directory use
// a "≥" prefix because their totals are lower bounds.
func treeSize(e *entry.Entry, total int64, partial bool, dirSizes bool) string {
	switch {
	case e.Deleted:
		return "-"
	case e.Kind == entry.KindDir:
		if !dirSizes {
			return "-"
		}
		if e.Unscanned {
			return "…"
		}
		s := humanize.Bytes(total)
		if partial {
			s = "≥" + s
		}
		return s
	case e.Kind == entry.KindSymlink, e.Kind == entry.KindExternalSymlink, e.Kind == entry.KindBrokenSymlink:
		return "-"
	case e.Has&entry.NeedSize == 0:
		return "?"
	default:
		return humanize.Bytes(e.Size())
	}
}

func totalAt(totals []int64, i int) int64 {
	if i < len(totals) {
		return totals[i]
	}
	return 0
}

func boolAt(b []bool, i int) bool {
	if i < len(b) {
		return b[i]
	}
	return false
}

// partialDirs marks directories whose subtree contains an unscanned directory
// or a truncated scan. A reverse pass is enough because children always follow
// their parent in the snapshot.
func partialDirs(snap *entry.Snapshot) []bool {
	partial := make([]bool, len(snap.Entries))
	for i := range snap.Entries {
		if snap.Entries[i].Unscanned {
			partial[i] = true
		}
	}
	for i := len(snap.Entries) - 1; i >= 0; i-- {
		p := snap.Entries[i].Parent
		if p >= 0 && partial[i] {
			partial[p] = true
		}
	}
	if snap.Truncated {
		for i := range snap.Entries {
			if snap.Entries[i].Kind == entry.KindDir {
				partial[i] = true
			}
		}
	}
	return partial
}
