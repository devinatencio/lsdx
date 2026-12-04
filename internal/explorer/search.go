package explorer

import (
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/fs"
	"github.com/devinatencio/lsdx/internal/fuzzy"
)

// kindMode is the `f` display filter. It applies to flat result lists (the
// fuzzy filter and recursive find), not to the tree, where hiding directories
// would make navigation ambiguous.
type kindMode uint8

const (
	kindAll kindMode = iota
	kindFiles
	kindDirs
)

func (k kindMode) String() string {
	switch k {
	case kindFiles:
		return "files"
	case kindDirs:
		return "dirs"
	default:
		return "all"
	}
}

func (k kindMode) allows(kind entry.Kind) bool {
	switch k {
	case kindFiles:
		return kind != entry.KindDir
	case kindDirs:
		return kind == entry.KindDir
	default:
		return true
	}
}

// searchEntry is one row of the recursive index. Rel is root-relative; Path is
// absolute and is what selection and preview use.
type searchEntry struct {
	e    entry.Entry
	path string
}

type searchLoadedMsg struct {
	gen       int
	entries   []searchEntry
	truncated bool
	err       error
}

type searchHit struct {
	e     entry.Entry
	path  string
	score int
	rel   string
}

// startSearchIndex walks the explorer root once, on demand. The walk uses the
// same scanner as every other view, so --ignore, --git-ignore, the entry cap
// and cancellation all apply. Results carry a generation so a walk started
// before a root change can be dropped.
func (m *Model) startSearchIndex() tea.Cmd {
	if m.searchIndex != nil || m.searchLoading {
		return nil
	}
	m.searchGen++
	gen := m.searchGen
	m.searchLoading = true
	m.searchErr = nil
	root := m.root.path
	ctx := m.ctx
	opts := fs.Options{
		Root:       root,
		All:        m.opts.All,
		Recursive:  true,
		Depth:      0,
		Needs:      entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedLink,
		Workers:    m.opts.Workers,
		MaxEntries: m.opts.MaxEntries,
		Ignore:     m.opts.Ignore,
		GitIgnore:  m.opts.GitIgnore,
	}
	return func() tea.Msg {
		snap, err := fs.Scan(ctx, opts)
		var entries []searchEntry
		if snap != nil {
			entries = make([]searchEntry, 0, len(snap.Entries))
			for i := range snap.Entries {
				e := snap.Entries[i]
				entries = append(entries, searchEntry{
					e:    e,
					path: filepath.Join(root, filepath.FromSlash(e.Rel)),
				})
			}
		}
		return searchLoadedMsg{gen: gen, entries: entries, truncated: snap != nil && snap.Truncated, err: err}
	}
}

func (m *Model) onSearchLoaded(msg searchLoadedMsg) tea.Cmd {
	if msg.gen != m.searchGen {
		return nil // a reload or retry superseded this walk
	}
	m.searchLoading = false
	m.searchErr = msg.err
	m.searchIndex = msg.entries
	if msg.truncated {
		m.statusMsg = "find index truncated at the entry limit"
	} else if msg.err != nil && len(msg.entries) == 0 {
		m.statusMsg = "find: " + msg.err.Error()
	}
	m.recomputeSearch()
	m.clampCursor()
	return m.syncPreview()
}

// invalidateSearch drops the index and any in-flight walk. Root changes and
// hidden-file toggles call it because root-relative paths and the visible set
// both change.
func (m *Model) invalidateSearch() {
	m.searchGen++
	m.searchIndex = nil
	m.searchNodes = nil
	m.searchLoading = false
	m.searchErr = nil
	m.search = ""
	m.searchMode = false
}

// recomputeSearch rebuilds the flat result list from the in-memory index. It is
// cheap enough to run on every keystroke because it never touches the
// filesystem.
func (m *Model) recomputeSearch() {
	if m.search == "" {
		m.searchNodes = nil
		return
	}
	hits := make([]searchHit, 0, 64)
	for i := range m.searchIndex {
		se := &m.searchIndex[i]
		if !m.kindFilter.allows(se.e.Kind) {
			continue
		}
		score, ok := fuzzy.Score(m.search, se.e.Name)
		if !ok {
			score, ok = fuzzy.Score(m.search, se.e.Rel)
			if !ok {
				continue
			}
			score -= 5
		}
		hits = append(hits, searchHit{e: se.e, path: se.path, score: score, rel: se.e.Rel})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].rel < hits[j].rel
	})
	nodes := make([]*node, len(hits))
	for i := range hits {
		nodes[i] = &node{
			e:     hits[i].e,
			path:  hits[i].path,
			depth: 1,
			last:  i == len(hits)-1,
		}
	}
	m.searchNodes = nodes
	m.cursor, m.offset = 0, 0
}

func (m *Model) handleSearchKey(k key) tea.Cmd {
	switch k.name {
	case "esc":
		m.searchMode = false
		m.search = ""
		m.searchNodes = nil
		m.cursor, m.offset = 0, 0
	case "enter":
		m.searchMode = false
		if m.opts.Choose && len(m.selected) == 0 {
			if n := m.current(); n != nil && n.e.Kind != entry.KindDir {
				return m.accept()
			}
		}
	case "backspace":
		r := []rune(m.search)
		if len(r) > 0 {
			m.search = string(r[:len(r)-1])
		}
		m.recomputeSearch()
	case "ctrl+u":
		m.search = ""
		m.recomputeSearch()
	case "up", "ctrl+p":
		m.move(-1)
	case "down", "ctrl+n":
		m.move(1)
	case "pgup":
		m.move(-(m.listHeight() - 1))
	case "pgdown":
		m.move(m.listHeight() - 1)
	case "home":
		m.moveTo(0)
	case "end":
		m.moveTo(len(m.visible()) - 1)
	default:
		text := k.text
		if text == "" && len(k.name) == 1 {
			text = k.name
		}
		if text != "" && !strings.HasPrefix(k.name, "ctrl+") && !strings.HasPrefix(k.name, "alt+") {
			m.search += text
			m.recomputeSearch()
		}
	}
	return m.syncPreview()
}

// cycleKind advances the flat-list type filter and reports it.
func (m *Model) cycleKind() {
	m.kindFilter = (m.kindFilter + 1) % 3
	m.statusMsg = "type: " + m.kindFilter.String()
	if m.filter != "" {
		m.clampCursor()
	}
	if m.search != "" {
		m.recomputeSearch()
		m.clampCursor()
	}
}

// toggleHidden rescans the current root with dotfiles included or excluded.
// Expansions are lost, which is the honest trade for not keeping stale nodes.
func (m *Model) toggleHidden() tea.Cmd {
	m.opts.All = !m.opts.All
	m.invalidateSearch()
	cmd := m.reload(m.root.path)
	if m.opts.All {
		m.statusMsg = "hidden entries shown"
	} else {
		m.statusMsg = "hidden entries hidden"
	}
	return cmd
}

// accept writes the current selection, or the cursor path, as the choose
// result. It is only reachable when Options.Choose is set.
func (m *Model) accept() tea.Cmd {
	paths := m.copyTargets()
	if len(paths) == 0 {
		return nil
	}
	m.chosen = paths
	return tea.Quit
}
