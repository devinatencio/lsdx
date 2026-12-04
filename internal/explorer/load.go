package explorer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/fs"
)

// dirLoadedMsg is the result of scanning one directory. treeGen and token
// reject results that arrive after the tree was reset or the node was
// reloaded.
type dirLoadedMsg struct {
	treeGen int
	token   int
	path    string
	snap    *entry.Snapshot
	err     error
}

func (m *Model) reload(path string) tea.Cmd {
	del := m.deletePlacementCmd()
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	m.treeGen++
	m.invalidateSearch()
	m.root = &node{
		e:        entry.Entry{Name: filepath.Base(abs), Kind: entry.KindDir},
		path:     abs,
		depth:    -1,
		expanded: true,
	}
	m.nodes = map[string]*node{abs: m.root}
	m.cursor, m.offset = 0, 0
	m.filter, m.filterMode = "", false
	m.preview = previewState{}
	m.loadingCount = 0
	m.statusMsg = ""
	return batchCmds(del, m.loadCmd(m.root))
}

func (m *Model) loadCmd(n *node) tea.Cmd {
	n.token++
	n.loading = true
	m.loadingCount++
	gen, token, path := m.treeGen, n.token, n.path
	prefix, chain := m.ignoreChain(n)
	baseRules := m.baseRules
	gitIgnore := m.opts.GitIgnore
	ctx := m.ctx
	opts := fs.Options{
		Root:       path,
		All:        m.opts.All,
		Depth:      1,
		Needs:      entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink,
		Workers:    m.opts.Workers,
		MaxEntries: m.opts.MaxEntries,
		Sort:       entry.Sort{Key: entry.SortName, DirsFirst: true},
		RulePrefix: prefix,
	}
	return func() tea.Msg {
		// Reading ignore files is I/O, so it stays out of Update. The chain of
		// ancestor directories was captured synchronously above.
		opts.Rules = baseRules
		if gitIgnore {
			for _, d := range chain {
				if data, ok := readIgnoreFile(d.path); ok {
					opts.Rules = opts.Rules.Child(d.base, data)
				}
			}
		}
		snap, err := fs.Scan(ctx, opts)
		return dirLoadedMsg{treeGen: gen, token: token, path: path, snap: snap, err: err}
	}
}

type ignoreDir struct {
	path string
	base string
}

// ignoreChain captures the directories between the explorer root and n without
// touching the filesystem. Their .gitignore files are read in the load
// goroutine, then folded onto the session's root rules.
func (m *Model) ignoreChain(n *node) (string, []ignoreDir) {
	prefix := ""
	if rel, err := filepath.Rel(m.root.path, n.path); err == nil && rel != "." {
		prefix = filepath.ToSlash(rel)
	}
	if !m.opts.GitIgnore || n == nil {
		return prefix, nil
	}
	var stack []*node
	for cur := n; cur != nil; cur = cur.parent {
		stack = append(stack, cur)
	}
	dirs := make([]ignoreDir, 0, len(stack))
	for i := len(stack) - 1; i >= 0; i-- {
		dir := stack[i].path
		base := ""
		if rel, err := filepath.Rel(m.root.path, dir); err == nil && rel != "." {
			base = filepath.ToSlash(rel)
		}
		dirs = append(dirs, ignoreDir{path: dir, base: base})
	}
	return prefix, dirs
}

// readIgnoreFile loads one .gitignore without following a symlink.
func readIgnoreFile(dir string) ([]byte, bool) {
	p := filepath.Join(dir, ".gitignore")
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	return data, true
}

func (m *Model) onDirLoaded(msg dirLoadedMsg) tea.Cmd {
	if msg.treeGen != m.treeGen {
		return nil // stale tree
	}
	n := m.nodes[msg.path]
	if n == nil || n.token != msg.token {
		return nil
	}
	n.loading = false
	if m.loadingCount > 0 {
		m.loadingCount--
	}
	if msg.err != nil {
		m.statusMsg = fmt.Sprintf("cannot read %s: %v", msg.path, msg.err)
		return nil
	}
	m.setChildren(n, msg.snap)
	if msg.snap.WarnCount > 0 {
		m.warnings += msg.snap.WarnCount
		m.statusMsg = fmt.Sprintf("%d unreadable entries", msg.snap.WarnCount)
	}
	if msg.snap.Truncated {
		m.statusMsg = "listing truncated at the entry limit"
	}
	if len(n.children) == 0 && n == m.root {
		m.statusMsg = "empty directory"
	}
	m.clampCursor()
	m.ensureVisible()
	return m.syncPreview()
}

func (m *Model) setChildren(n *node, snap *entry.Snapshot) {
	// Drop any previous subtree mapping; re-expanding a loaded directory keeps
	// its children, so this only runs on first load.
	n.children = make([]*node, 0, len(snap.Entries))
	for i := range snap.Entries {
		e := snap.Entries[i]
		child := &node{
			e:      e,
			path:   filepath.Join(n.path, e.Name),
			parent: n,
			depth:  n.depth + 1,
		}
		n.children = append(n.children, child)
		m.nodes[child.path] = child
	}
	sortChildren(n.children, m.sort)
	n.loaded = true
	n.expanded = true
}

func sortChildren(ns []*node, key entry.SortKey) {
	sort.SliceStable(ns, func(i, j int) bool {
		a, b := ns[i], ns[j]
		ad := a.e.Kind == entry.KindDir
		bd := b.e.Kind == entry.KindDir
		if ad != bd {
			return ad
		}
		if ad {
			// Directory metadata is not recursively known; keep folders in name
			// order under every sort key.
			return entry.Less(&a.e, &b.e, entry.Sort{Key: entry.SortName})
		}
		switch key {
		case entry.SortNone:
			return false
		case entry.SortSize, entry.SortTime:
			// Explorer semantics: largest/newest first.
			return entry.Less(&b.e, &a.e, entry.Sort{Key: key})
		default:
			return entry.Less(&a.e, &b.e, entry.Sort{Key: key})
		}
	})
	for i, n := range ns {
		n.last = i == len(ns)-1
	}
}

func (m *Model) sortAll() {
	for _, n := range m.nodes {
		if len(n.children) > 0 {
			sortChildren(n.children, m.sort)
		}
	}
}

func (m *Model) find(path string) *node { return m.nodes[path] }
