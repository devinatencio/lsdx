package explorer

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/fuzzy"
)

func (m *Model) handleKey(k key) tea.Cmd {
	if k.name == "ctrl+c" {
		return tea.Quit
	}
	if m.help {
		switch k.name {
		case "?", "esc", "enter", "q":
			m.help = false
			if m.imageProto == ImagesSixel {
				m.placement = imagePlacement{}
			}
			return m.placePreviewCmd()
		}
		return nil
	}
	if m.searchMode {
		return m.handleSearchKey(k)
	}
	if m.filterMode {
		return m.handleFilterKey(k)
	}

	switch k.name {
	case "q":
		return tea.Quit
	case "ctrl+f":
		m.filter, m.filterMode = "", false
		m.searchMode = true
		m.search = ""
		m.searchNodes = nil
		m.cursor, m.offset = 0, 0
		return m.startSearchIndex()
	case "H":
		return m.toggleHidden()
	case "f":
		m.cycleKind()
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup":
		m.move(-(m.listHeight() - 1))
	case "pgdown":
		m.move(m.listHeight() - 1)
	case "home", "g":
		m.moveTo(0)
	case "end", "G":
		m.moveTo(len(m.visible()) - 1)
	case "right", "l":
		return m.expand()
	case "left", "h":
		return m.collapse()
	case "enter":
		if m.opts.Choose {
			if len(m.selected) > 0 {
				return m.accept()
			}
			if n := m.current(); n != nil && n.e.Kind != entry.KindDir {
				return m.accept()
			}
		}
		return m.enter()
	case "backspace":
		return m.goUp()
	case " ", "space":
		m.toggleSelect()
	case "a":
		m.selectAll()
	case "c":
		m.selected = map[string]struct{}{}
		m.statusMsg = "selection cleared"
	case "o":
		return m.openCurrent()
	case "e":
		return m.editCurrent()
	case "y":
		return m.copyPaths(copyAbs)
	case "Y":
		return m.copyPaths(copyRel)
	case "ctrl+y":
		return m.copyPaths(copyName)
	case "alt+y":
		return m.copyPaths(copyJSON)
	case "/":
		m.filterMode = true
		m.filter = ""
		m.cursor, m.offset = 0, 0
	case "esc":
		if m.search != "" {
			m.search = ""
			m.searchNodes = nil
			m.searchMode = false
			m.cursor, m.offset = 0, 0
			return m.syncPreview()
		}
		if m.filter != "" {
			m.filter = ""
			m.cursor, m.offset = 0, 0
			return m.syncPreview()
		}
	case "s":
		return m.cycleSort()
	case "p":
		return m.requestPDFPreview()
	case "?":
		m.help = true
	case "r":
		return m.reload(m.root.path)
	case "[":
		if cmd := m.changePDFPage(-1); cmd != nil {
			return cmd
		}
		m.scrollPreview(-5)
	case "]":
		if cmd := m.changePDFPage(1); cmd != nil {
			return cmd
		}
		m.scrollPreview(5)
	case "ctrl+d":
		m.scrollPreview(m.previewPageSize())
	case "ctrl+u":
		m.scrollPreview(-m.previewPageSize())
	case "J":
		m.scrollPreview(1)
	case "K":
		m.scrollPreview(-1)
	}
	return m.syncPreview()
}

func (m *Model) handleFilterKey(k key) tea.Cmd {
	switch k.name {
	case "esc":
		m.filterMode = false
		m.filter = ""
		m.cursor, m.offset = 0, 0
	case "enter":
		m.filterMode = false
	case "backspace":
		r := []rune(m.filter)
		if len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.filter = ""
	default:
		text := k.text
		if text == "" && len(k.name) == 1 {
			text = k.name
		}
		if text != "" && !strings.HasPrefix(k.name, "ctrl+") && !strings.HasPrefix(k.name, "alt+") {
			m.filter += text
		}
	}
	m.cursor, m.offset = 0, 0
	return m.syncPreview()
}

func (m *Model) move(delta int) {
	n := len(m.visible())
	if n == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	m.ensureVisible()
}

func (m *Model) moveTo(i int) {
	n := len(m.visible())
	if n == 0 {
		m.cursor = 0
		return
	}
	if i < 0 {
		i = 0
	}
	if i >= n {
		i = n - 1
	}
	m.cursor = i
	m.ensureVisible()
}

func (m *Model) ensureVisible() {
	h := m.listHeight()
	if h <= 0 {
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) clampCursor() {
	n := len(m.visible())
	if n == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureVisible()
}

func (m *Model) current() *node {
	vis := m.visible()
	if len(vis) == 0 {
		return nil
	}
	if m.cursor >= len(vis) {
		m.cursor = len(vis) - 1
	}
	return vis[m.cursor]
}

// visible returns the flattened tree in display order, the recursive find
// results when a find query is active, or fuzzy matches when a filter is.
func (m *Model) visible() []*node {
	if m.search != "" {
		return m.searchNodes
	}
	if m.filter != "" {
		return m.filtered()
	}
	var out []*node
	var walk func(*node)
	walk = func(n *node) {
		out = append(out, n)
		if n.expanded {
			for _, c := range n.children {
				walk(c)
			}
		}
	}
	for _, c := range m.root.children {
		walk(c)
	}
	return out
}

type hit struct {
	n     *node
	score int
	rel   string
}

func (m *Model) filtered() []*node {
	hits := make([]hit, 0, 64)
	for path, n := range m.nodes {
		if n == m.root {
			continue
		}
		rel, err := filepath.Rel(m.root.path, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if !m.kindFilter.allows(n.e.Kind) {
			continue
		}
		score, ok := fuzzy.Score(m.filter, n.e.Name)
		if !ok {
			score, ok = fuzzy.Score(m.filter, rel)
			if !ok {
				continue
			}
			score -= 5
		}
		hits = append(hits, hit{n: n, score: score, rel: rel})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].rel < hits[j].rel
	})
	out := make([]*node, len(hits))
	for i := range hits {
		out[i] = hits[i].n
	}
	return out
}

func (m *Model) expand() tea.Cmd {
	if m.search != "" {
		if n := m.current(); n != nil && n.e.Kind == entry.KindDir {
			return m.reload(n.path)
		}
		return nil
	}
	n := m.current()
	if n == nil || n.e.Kind != entry.KindDir {
		return nil
	}
	if !n.loaded && !n.loading {
		n.expanded = true
		return m.loadCmd(n)
	}
	if n.loaded && !n.expanded {
		n.expanded = true
	}
	vis := m.visible()
	for i, v := range vis {
		if v == n && i+1 < len(vis) && vis[i+1].parent == n {
			m.cursor = i + 1
			m.ensureVisible()
			break
		}
	}
	return m.syncPreview()
}

func (m *Model) collapse() tea.Cmd {
	if m.search != "" {
		m.search = ""
		m.searchNodes = nil
		m.searchMode = false
		m.cursor, m.offset = 0, 0
		return m.syncPreview()
	}
	n := m.current()
	if n == nil {
		return nil
	}
	if n.e.Kind == entry.KindDir && n.expanded && len(n.children) > 0 {
		n.expanded = false
		m.clampCursor()
		return m.syncPreview()
	}
	if n.parent != nil && n.parent != m.root {
		vis := m.visible()
		for i, v := range vis {
			if v == n.parent {
				m.cursor = i
				m.ensureVisible()
				break
			}
		}
		return m.syncPreview()
	}
	// Already at the top level of this root: left/h goes up a directory, the
	// same destination as backspace.
	if m.root.path != string(filepath.Separator) {
		return m.goUp()
	}
	return nil
}

func (m *Model) enter() tea.Cmd {
	n := m.current()
	if n == nil || n.e.Kind != entry.KindDir {
		return nil
	}
	return m.reload(n.path)
}

func (m *Model) goUp() tea.Cmd {
	parent := filepath.Dir(m.root.path)
	if parent == m.root.path {
		return nil
	}
	return m.reload(parent)
}

func (m *Model) cycleSort() tea.Cmd {
	order := []entry.SortKey{entry.SortName, entry.SortSize, entry.SortTime, entry.SortType}
	next := entry.SortName
	for i, k := range order {
		if m.sort == k {
			next = order[(i+1)%len(order)]
			break
		}
	}
	cur := m.current()
	m.sort = next
	m.sortAll()
	vis := m.visible()
	for i, v := range vis {
		if v == cur {
			m.cursor = i
			break
		}
	}
	m.clampCursor()
	m.statusMsg = "sort: " + sortName(next)
	return m.syncPreview()
}

func sortName(k entry.SortKey) string {
	switch k {
	case entry.SortSize:
		return "size"
	case entry.SortTime:
		return "time"
	case entry.SortType:
		return "type"
	default:
		return "name"
	}
}

func (m *Model) toggleSelect() {
	n := m.current()
	if n == nil {
		return
	}
	if _, ok := m.selected[n.path]; ok {
		delete(m.selected, n.path)
	} else {
		m.selected[n.path] = struct{}{}
	}
	m.move(1)
}

func (m *Model) selectAll() {
	// Select what is visible right now, not the whole loaded tree.
	for _, n := range m.visible() {
		m.selected[n.path] = struct{}{}
	}
	m.statusMsg = fmt.Sprintf("%d selected", len(m.selected))
}

func (m *Model) copyTargets() []string {
	paths := make([]string, 0, len(m.selected))
	if len(m.selected) > 0 {
		for p := range m.selected {
			paths = append(paths, p)
		}
		sort.Strings(paths)
	} else if n := m.current(); n != nil {
		paths = append(paths, n.path)
	}
	return paths
}

type copyFormat uint8

const (
	copyAbs copyFormat = iota
	copyRel
	copyName
	copyJSON
)

// copyPaths copies the selection (or the cursor) through OSC 52. Formats let
// the same selection be pasted as absolute paths, paths relative to the
// explorer root, bare names, or a JSON array.
func (m *Model) copyPaths(format copyFormat) tea.Cmd {
	paths := m.copyTargets()
	if len(paths) == 0 {
		return nil
	}
	blob, label := formatPaths(paths, format, m.root.path)
	if len(blob) > 64<<10 {
		m.statusMsg = "selection too large to copy"
		return nil
	}
	m.statusMsg = fmt.Sprintf("copied %d %s(s)", len(paths), label)
	return tea.Raw(osc52(blob))
}

func formatPaths(paths []string, format copyFormat, root string) (string, string) {
	switch format {
	case copyRel:
		out := make([]string, len(paths))
		for i, p := range paths {
			if rel, err := filepath.Rel(root, p); err == nil {
				out[i] = rel
			} else {
				out[i] = p
			}
		}
		return strings.Join(out, "\n"), "relative path"
	case copyName:
		out := make([]string, len(paths))
		for i, p := range paths {
			out[i] = filepath.Base(p)
		}
		return strings.Join(out, "\n"), "name"
	case copyJSON:
		data, err := json.Marshal(paths)
		if err != nil {
			return strings.Join(paths, "\n"), "path"
		}
		return string(data), "JSON path"
	default:
		return strings.Join(paths, "\n"), "path"
	}
}

// osc52 encodes text for the system clipboard through the terminal. It works
// over SSH, needs no cgo, and writes nothing to disk.
func osc52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
}

func (m *Model) scrollPreview(delta int) {
	if len(m.preview.lines) == 0 {
		return
	}
	m.preview.offset += delta
	maxOffset := len(m.preview.lines) - 1
	if h := m.previewBodyHeight(); h > 0 && len(m.preview.lines) > h {
		maxOffset = len(m.preview.lines) - h
	}
	if m.preview.offset > maxOffset {
		m.preview.offset = maxOffset
	}
	if m.preview.offset < 0 {
		m.preview.offset = 0
	}
}

// previewBodyHeight is the number of rows available below the metadata block.
func (m *Model) previewBodyHeight() int {
	n := m.current()
	if n == nil {
		return 0
	}
	w := m.width
	if w < 1 {
		w = 80
	}
	listW := w * 55 / 100
	previewW := w - listW - 3
	meta := m.metaLines(n, previewW)
	h := m.height - 4 - len(meta) - 1
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) previewPageSize() int {
	h := m.previewBodyHeight()
	if h < 2 {
		return 1
	}
	return h / 2
}

func (m *Model) previewScrollable() bool {
	return len(m.preview.lines) > m.previewBodyHeight()
}
