package gitx

import (
	"path"
	"sort"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
)

// View is the scan-relative, render-ready form of a git Result.
type View struct {
	Repo   Repo
	states map[string]State // scan-relative paths: files and aggregate directories
}

// NewView builds a view directly; used by tests and the interactive explorer.
func NewView(repo Repo, states map[string]State) *View {
	if states == nil {
		states = map[string]State{}
	}
	return &View{Repo: repo, states: states}
}

// State returns the display state for an entry. A nil view is all-clean, which
// keeps renderers free of nil checks.
func (v *View) State(e *entry.Entry) State {
	if v == nil {
		return Clean
	}
	if e.Deleted {
		return Deleted
	}
	if s, ok := v.states[e.Rel]; ok {
		return s
	}
	return Clean
}

// Apply maps repo-relative status onto a snapshot and, when --git is active,
// synthesizes rows for deleted files so removals are visible in the listing.
// It mutates snap.Entries (parent indices are rebuilt) and returns the view.
func Apply(snap *entry.Snapshot, res *Result, so entry.Sort, all bool) *View {
	v := &View{states: map[string]State{}}
	if res == nil {
		return v
	}
	v.Repo = res.Repo

	prefix := ""
	if res.Repo.Prefix != "" {
		prefix = strings.TrimSuffix(res.Repo.Prefix, "/") + "/"
	}
	existing := make(map[string]struct{}, len(snap.Entries))
	for i := range snap.Entries {
		existing[snap.Entries[i].Rel] = struct{}{}
	}

	var ghosts []entry.Entry
	for repoPath, code := range res.Status {
		rel, ok := scanRel(repoPath, prefix)
		if !ok {
			continue
		}
		st := code.State()
		if st == Clean {
			continue
		}
		// With --untracked-files=normal git collapses a wholly untracked
		// directory into one record ending in "/". Every listed descendant
		// inherits that state.
		if strings.HasSuffix(rel, "/") {
			rel = strings.TrimSuffix(rel, "/")
			if rel == "" {
				continue
			}
			v.states[rel] = worse(v.states[rel], st)
			childPrefix := rel + "/"
			for i := range snap.Entries {
				if strings.HasPrefix(snap.Entries[i].Rel, childPrefix) {
					v.states[snap.Entries[i].Rel] = worse(v.states[snap.Entries[i].Rel], st)
				}
			}
		} else {
			v.states[rel] = worse(v.states[rel], st)
		}
		agg := aggregate(st)
		for d := path.Dir(strings.TrimSuffix(rel, "/")); d != "." && d != "/"; d = path.Dir(d) {
			v.states[d] = worse(v.states[d], agg)
		}
		if !code.IsDeleted() || snap.IsFile {
			continue
		}
		if _, ok := existing[rel]; ok {
			continue // still on disk: mark it, do not duplicate it
		}
		if !all && strings.HasPrefix(path.Base(rel), ".") {
			continue
		}
		ghosts = append(ghosts, entry.Entry{
			Name:    path.Base(rel),
			Rel:     rel,
			Kind:    entry.KindFile,
			Deleted: true,
		})
	}
	if len(ghosts) > 0 {
		rebuild(snap, ghosts, so)
	}
	return v
}

// scanRel converts a repo-relative path to a listing-relative one, reporting
// false when the path lies outside the listed directory.
func scanRel(repoPath, prefix string) (string, bool) {
	p := repoPath
	if prefix != "" {
		if !strings.HasPrefix(repoPath, prefix) {
			return "", false
		}
		p = repoPath[len(prefix):]
	}
	p = strings.TrimPrefix(p, "/")
	if p == "" || p == "." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}

// aggregate maps a file state to what its parent directory should show: a
// directory containing a deletion is modified, not deleted.
func aggregate(s State) State {
	switch s {
	case Deleted, Renamed:
		return Modified
	default:
		return s
	}
}

type node struct {
	e    entry.Entry
	kids []*node
}

// rebuild inserts ghost rows into the hierarchy and re-flattens it, fixing
// Parent, Depth and Last. Sibling order is re-applied so the synthesized rows
// land where a sort would put them.
func rebuild(snap *entry.Snapshot, ghosts []entry.Entry, so entry.Sort) {
	nodes := make([]*node, len(snap.Entries))
	for i := range snap.Entries {
		nodes[i] = &node{e: snap.Entries[i]}
	}
	root := &node{}
	byRel := make(map[string]*node, len(nodes))
	for _, n := range nodes {
		byRel[n.e.Rel] = n
		p := n.e.Parent
		if p < 0 || int(p) >= len(nodes) {
			root.kids = append(root.kids, n)
			continue
		}
		parent := nodes[p]
		parent.kids = append(parent.kids, n)
	}

	for _, g := range ghosts {
		parentRel := path.Dir(g.Rel)
		var parent *node
		if parentRel == "." {
			parent = root
		} else {
			parent = byRel[parentRel]
			if parent == nil || parent.e.Kind != entry.KindDir || parent.e.Unscanned {
				continue
			}
		}
		n := &node{e: g}
		parent.kids = append(parent.kids, n)
		byRel[g.Rel] = n
	}

	var order func(n *node)
	order = func(n *node) {
		sort.SliceStable(n.kids, func(i, j int) bool {
			return entry.Less(&n.kids[i].e, &n.kids[j].e, so)
		})
		for _, k := range n.kids {
			order(k)
		}
	}
	order(root)

	out := make([]entry.Entry, 0, len(snap.Entries)+len(ghosts))
	var walk func(n *node, depth int, parent int32, last bool)
	walk = func(n *node, depth int, parent int32, last bool) {
		e := n.e
		if depth > 255 {
			depth = 255
		}
		e.Depth = uint8(depth)
		e.Parent = parent
		e.Last = last
		idx := int32(len(out))
		out = append(out, e)
		for i, k := range n.kids {
			walk(k, depth+1, idx, i == len(n.kids)-1)
		}
	}
	for i, k := range root.kids {
		walk(k, 1, -1, i == len(root.kids)-1)
	}
	snap.Entries = out
}
