package explorer

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/icons"
	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/userlook"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

type segment struct {
	role theme.Role
	text string
}

type row struct {
	segs []segment
}

func (r *row) add(role theme.Role, s string) {
	if s == "" {
		return
	}
	if n := len(r.segs); n > 0 && r.segs[n-1].role == role {
		r.segs[n-1].text += s
		return
	}
	r.segs = append(r.segs, segment{role: role, text: s})
}

func (r *row) width() int {
	n := 0
	for _, s := range r.segs {
		n += text.Width(s.text)
	}
	return n
}

func (r *row) padTo(w int) {
	if n := w - r.width(); n > 0 {
		r.add("", text.Spaces(n))
	}
}

func (r *row) render(st *theme.Style) string {
	var b strings.Builder
	for _, s := range r.segs {
		b.WriteString(st.Paint(s.role, s.text))
	}
	return b.String()
}

func (r *row) finish(st *theme.Style, w int) string {
	r.padTo(w)
	return r.render(st)
}

func (m *Model) listHeight() int {
	h := m.height - 4
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) render() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	bodyH := h - 4
	if bodyH < 1 {
		bodyH = 1
	}
	lines := make([]string, 0, h)
	lines = append(lines, m.headerLine(w), m.separator(w))
	lines = append(lines, m.bodyLines(bodyH, w)...)
	lines = append(lines, m.separator(w), m.statusLine(w))
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m *Model) separator(w int) string {
	return m.style.Paint(theme.RoleMuted, strings.Repeat("─", w))
}

func (m *Model) headerLine(w int) string {
	r := &row{}
	r.add(theme.RoleHeader, "lsdx")
	r.add("", "  ")
	path := displayPath(m.root.path, m.opts.Home)
	var parts []string
	if sel := len(m.selected); sel > 0 {
		parts = append(parts, fmt.Sprintf("%d selected", sel))
	}
	switch {
	case m.search != "":
		parts = append(parts, fmt.Sprintf("find %q", m.search))
	case m.filter != "":
		parts = append(parts, fmt.Sprintf("filter %q", m.filter))
	}
	if m.kindFilter != kindAll {
		parts = append(parts, "type:"+m.kindFilter.String())
	}
	parts = append(parts, fmt.Sprintf("%d items", len(m.visible())))
	right := strings.Join(parts, " · ")
	if m.loadingCount > 0 || m.searchLoading {
		right = "loading · " + right
	}
	rightW := text.Width(right)
	if w < rightW+20 {
		right = ""
		rightW = 0
	}
	budget := w - 7
	if right != "" {
		budget = w - 7 - rightW - 2
	}
	if budget < 4 {
		budget = 4
	}
	r.add(theme.RoleDir, text.Truncate(path, budget))
	if right != "" {
		r.padTo(w - rightW - 1)
		r.add(theme.RoleMuted, right)
	}
	return r.finish(m.style, w)
}

func (m *Model) statusLine(w int) string {
	right := "sort:" + sortName(m.sort)
	if m.kindFilter != kindAll {
		right = "type:" + m.kindFilter.String() + " · " + right
	}
	if sel := len(m.selected); sel > 0 {
		right = fmt.Sprintf("%d selected · %s", sel, right)
	}
	if m.opts.Choose {
		right = "choose · " + right
	}
	rightW := text.Width(right)
	if rightW+12 >= w {
		right = ""
		rightW = 0
	}
	avail := w
	if right != "" {
		avail = w - rightW - 2
	}

	r := &row{}
	switch {
	case m.searchMode:
		r.add(theme.RoleHeader, "find:")
		filterBudget := avail - 5
		if filterBudget < 1 {
			filterBudget = 1
		}
		r.add(theme.RoleFile, text.Truncate(m.search, filterBudget)+"▌")
	case m.filterMode:
		r.add(theme.RoleHeader, "/")
		filterBudget := avail - 2
		if filterBudget < 1 {
			filterBudget = 1
		}
		r.add(theme.RoleFile, text.Truncate(m.filter, filterBudget)+"▌")
	case m.searchLoading:
		r.add(theme.RoleMuted, text.Truncate("indexing…", avail))
	case m.loadingCount > 0:
		r.add(theme.RoleMuted, text.Truncate("scanning…", avail))
	case m.statusMsg != "":
		r.add(theme.RoleMuted, text.Truncate(m.statusMsg, avail))
	default:
		if m.opts.Choose {
			addChooseHints(r, avail)
		} else {
			addHints(r, avail, m.previewScrollable())
		}
	}
	if right != "" {
		r.padTo(w - rightW - 1)
		r.add(theme.RoleMuted, right)
	}
	return r.finish(m.style, w)
}

// addHints paints key names in the accent role and descriptions muted, so the
// shortcuts stand out from the prose. It stops before overflowing the line.
func addHints(r *row, avail int, scrollable bool) {
	hints := []struct{ key, desc string }{
		{"?", "help"},
		{"/", "filter"},
		{"ctrl+f", "find"},
		{"space", "select"},
		{"bksp", "up"},
		{"s", "sort"},
		{"q", "quit"},
	}
	if scrollable {
		hints = append([]struct{ key, desc string }{{"[ ]", "scroll"}}, hints...)
	}
	addHintList(r, avail, hints)
}

func addChooseHints(r *row, avail int) {
	hints := []struct{ key, desc string }{
		{"space", "select"},
		{"enter", "choose"},
		{"ctrl+f", "find"},
		{"?", "help"},
		{"q", "cancel"},
	}
	addHintList(r, avail, hints)
}

func addHintList(r *row, avail int, hints []struct{ key, desc string }) {
	used := 0
	for i, h := range hints {
		sep := 0
		if i > 0 {
			sep = 3 // " · "
		}
		width := sep + text.Width(h.key) + 1 + text.Width(h.desc)
		if used+width > avail {
			break
		}
		if i > 0 {
			r.add(theme.RoleMuted, " · ")
		}
		r.add(theme.RoleHeader, h.key)
		r.add(theme.RoleMuted, " "+h.desc)
		used += width
	}
}

func (m *Model) bodyLines(h, w int) []string {
	if m.help {
		return m.helpLines(h, w)
	}
	showPreview := w >= 96 && h >= 12
	if !showPreview {
		return m.listLines(h, w)
	}
	listW := w * 55 / 100
	previewW := w - listW - 3
	left := m.listLines(h, listW)
	right := m.previewLines(h, previewW)
	sep := m.style.Paint(theme.RoleMuted, " │ ")
	out := make([]string, h)
	for i := 0; i < h; i++ {
		out[i] = left[i] + sep + right[i]
	}
	return out
}

func (m *Model) listLines(h, w int) []string {
	vis := m.visible()
	m.clampCursor()
	out := make([]string, h)
	for i := 0; i < h; i++ {
		idx := m.offset + i
		if idx >= len(vis) {
			// Pad blank rows too: the preview pane is joined to every row, and
			// an unpadded blank would slide the divider to the left.
			out[i] = text.Spaces(w)
			continue
		}
		out[i] = m.listLine(vis[idx], idx, w)
	}
	if len(vis) == 0 && m.loadingCount == 0 {
		msg := "  (empty)"
		switch {
		case m.searchLoading:
			msg = "  indexing…"
		case m.search != "":
			msg = "  (no matches)"
		case m.searchErr != nil:
			msg = "  find unavailable"
		}
		r := &row{}
		r.add(theme.RoleMuted, msg)
		out[0] = r.finish(m.style, w)
	}
	return out
}

func (m *Model) listLine(n *node, idx, w int) string {
	r := &row{}
	if idx == m.cursor {
		r.add(theme.RoleHeader, "› ")
	} else {
		r.add("", "  ")
	}
	if _, ok := m.selected[n.path]; ok {
		r.add(theme.RoleGitUntracked, "● ")
	} else {
		r.add("", "  ")
	}

	name := n.e.Name
	dir := n.e.Kind == entry.KindDir
	flat := m.filter != "" || m.search != ""
	if flat {
		if rel, err := filepath.Rel(m.root.path, n.path); err == nil {
			name = rel
		}
		if dir {
			name += "/"
		}
	} else {
		prefix := m.treePrefix(n)
		maxPrefix := w / 2
		if maxPrefix > 0 && text.Width(prefix) > maxPrefix {
			prefix = text.Truncate(prefix, maxPrefix)
		}
		r.add(theme.RoleMuted, prefix)
	}

	var meta string
	switch {
	case dir && n.loaded:
		meta = fmt.Sprintf("(%d)", len(n.children))
	case dir && n.loading:
		meta = "…"
	case !dir:
		meta = humanize.Bytes(n.e.Size())
	}
	metaW := 0
	if w >= 50 && meta != "" {
		metaW = text.Width(meta) + 2
	}
	if w >= 80 && n.e.Has&entry.NeedMtime != 0 && !dir {
		meta += "  " + humanize.Stamp(n.e.Meta.ModTime, m.now)
		metaW = text.Width(meta) + 2
	}

	if m.style.Icons() {
		r.add(nameRole(&n.e), icons.For(n.e.Kind, n.e.Name)+" ")
	} else if dir && !flat {
		name += "/"
	}
	fixed := r.width()
	budget := w - fixed - metaW
	if budget < 4 {
		metaW = 0
		budget = w - fixed
	}
	if budget < 1 {
		budget = 1
	}
	r.add(nameRole(&n.e), text.Truncate(name, budget))

	if metaW > 0 {
		r.padTo(w - metaW)
		role := theme.RoleSize
		if dir {
			role = theme.RoleMuted
		}
		r.add(role, meta)
	}
	return r.finish(m.style, w)
}

func (m *Model) treePrefix(n *node) string {
	if n.parent == nil {
		return ""
	}
	var stack []*node
	for x := n.parent; x != nil && x != m.root; x = x.parent {
		stack = append(stack, x)
	}
	var b strings.Builder
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].last {
			b.WriteString("   ")
		} else {
			b.WriteString("│  ")
		}
	}
	if n.last {
		b.WriteString("└─ ")
	} else {
		b.WriteString("├─ ")
	}
	return b.String()
}

func (m *Model) previewLines(h, w int) []string {
	out := make([]string, h)
	for i := range out {
		out[i] = text.Spaces(w)
	}
	n := m.current()
	if n == nil {
		return out
	}
	meta := m.metaLines(n, w)
	for i := 0; i < h && i < len(meta); i++ {
		out[i] = meta[i]
	}
	if n.e.Kind != entry.KindFile {
		return out
	}
	if len(meta) >= h {
		return out
	}

	rowIdx := len(meta)
	sep := &row{}
	sep.add(theme.RoleMuted, strings.Repeat("─", w))
	out[rowIdx] = sep.finish(m.style, w)
	rowIdx++

	p := m.preview
	bodyH := h - rowIdx
	if bodyH <= 0 {
		return out
	}
	if p.note != "" {
		msg := &row{}
		msg.add(theme.RoleMuted, p.note)
		out[rowIdx] = msg.finish(m.style, w)
		return out
	}
	if p.img != nil {
		if m.imageProto == ImagesKitty || m.imageProto == ImagesSixel {
			// Both graphics backends paint into these cells: kitty underneath
			// the text, sixel into the grid itself.
			return out
		}
		if bodyH < 2 {
			msg := &row{}
			msg.add(theme.RoleMuted, "not enough space for an image preview")
			out[rowIdx] = msg.finish(m.style, w)
			return out
		}
		if m.preview.imgCache == nil || m.preview.cacheW != w || m.preview.cacheH != bodyH {
			m.preview.imgCache = renderImageLines(p.img, w, bodyH, m.style.Profile())
			m.preview.cacheW, m.preview.cacheH = w, bodyH
		}
		for i, line := range m.preview.imgCache {
			if rowIdx+i >= h {
				break
			}
			out[rowIdx+i] = line
		}
		return out
	}
	switch {
	case p.loading:
		msg := &row{}
		msg.add(theme.RoleMuted, "loading preview…")
		out[rowIdx] = msg.finish(m.style, w)
	case p.err != nil:
		msg := &row{}
		msg.add(theme.RoleMuted, "preview unavailable: "+p.err.Error())
		out[rowIdx] = msg.finish(m.style, w)
	case p.binary:
		msg := &row{}
		msg.add(theme.RoleMuted, "binary file · preview disabled")
		out[rowIdx] = msg.finish(m.style, w)
	case len(p.lines) == 0:
		msg := &row{}
		msg.add(theme.RoleMuted, "empty file")
		out[rowIdx] = msg.finish(m.style, w)
	default:
		start := p.offset
		if start >= len(p.lines) {
			start = 0
		}
		end := start + bodyH
		if end > len(p.lines) {
			end = len(p.lines)
		}
		for i := start; i < end; i++ {
			line := &row{}
			line.add(theme.RoleFile, text.Truncate(p.lines[i], w))
			out[rowIdx] = line.finish(m.style, w)
			rowIdx++
		}
		if p.truncated && rowIdx < h {
			msg := &row{}
			msg.add(theme.RoleMuted, "… truncated")
			out[rowIdx] = msg.finish(m.style, w)
		}
	}
	return out
}

func (m *Model) metaLines(n *node, w int) []string {
	lines := make([]string, 0, 6)
	add := func(role theme.Role, s string) {
		r := &row{}
		r.add(role, text.Truncate(s, w))
		lines = append(lines, r.finish(m.style, w))
	}
	add(theme.RoleHeader, n.e.Name)

	kind := "file"
	if n.e.Kind == entry.KindDir {
		kind = "directory"
	}
	if t, ok := filetype.Lookup(n.e.Name); ok && n.e.Kind != entry.KindDir {
		kind = t.Desc
	}
	add(theme.RoleMuted, kind)

	if n.e.Kind == entry.KindDir {
		if n.loaded {
			add(theme.RoleMuted, fmt.Sprintf("%d items loaded · %s", len(n.children), expandedWord(n.expanded)))
		} else if n.loading {
			add(theme.RoleMuted, "loading…")
		} else {
			add(theme.RoleMuted, "not loaded")
		}
	} else {
		add(theme.RoleSize, humanize.Bytes(n.e.Size()))
		if n.e.Has&entry.NeedMode != 0 {
			add(theme.RolePerm, entry.ModeString(n.e.Meta.Mode))
		}
		if n.e.Has&entry.NeedMtime != 0 {
			add(theme.RoleDate, humanize.Stamp(n.e.Meta.ModTime, m.now))
		}
		if n.e.Has&entry.NeedOwner != 0 {
			add(theme.RoleOwner, userlook.UserName(n.e.Meta.UID)+" · "+userlook.GroupName(n.e.Meta.GID))
		}
		if n.e.Kind == entry.KindSymlink && n.e.Meta.LinkTo != "" {
			add(theme.RoleSymlink, "→ "+n.e.Meta.LinkTo)
		} else if n.e.Kind == entry.KindBrokenSymlink {
			add(theme.RoleBroken, "→ "+n.e.Meta.LinkTo+" (broken)")
		}
	}
	if rel, err := filepath.Rel(m.root.path, n.path); err == nil && rel != "." {
		add(theme.RoleMuted, rel)
	}
	return lines
}

func expandedWord(b bool) string {
	if b {
		return "expanded"
	}
	return "collapsed"
}

func (m *Model) helpLines(h, w int) []string {
	type binding struct{ key, desc string }
	bindings := []binding{
		{"↑/k, ↓/j", "move"},
		{"←/h, →/l", "collapse / go up, expand"},
		{"enter", "open directory as root"},
		{"backspace", "go up one directory"},
		{"space", "select entry"},
		{"a / c", "select all visible / clear"},
		{"o / e", "open in default app / $EDITOR"},
		{"y / Y", "copy absolute / relative paths (OSC 52)"},
		{"ctrl+y/alt+y", "copy names / JSON array"},
		{"ctrl+f", "find across the whole tree"},
		{"f / H", "cycle type filter / toggle hidden"},
		{"/", "fuzzy filter loaded nodes"},
		{"s", "cycle sort: name, size, time, type"},
		{"p", "preview PDF first page"},
		{"[ ]", "scroll preview · previous/next PDF page"},
		{"r", "reload directory"},
		{"?", "toggle this help"},
		{"q, ctrl+c", "quit"},
	}
	if m.opts.Choose {
		bindings = append([]binding{{"enter", "choose file or selection"}}, bindings...)
	}
	out := make([]string, 0, h)
	title := &row{}
	title.add(theme.RoleHeader, "LSDX explorer")
	out = append(out, title.finish(m.style, w))
	for _, b := range bindings {
		if len(out) >= h {
			break
		}
		r := &row{}
		r.add(theme.RoleMuted, "  ")
		r.add(theme.RoleHeader, fmt.Sprintf("%-13s ", b.key))
		budget := w - 16
		if budget < 1 {
			budget = 1
		}
		r.add(theme.RoleFile, text.Truncate(b.desc, budget))
		out = append(out, r.finish(m.style, w))
	}
	for len(out) < h {
		out = append(out, "")
	}
	if len(out) > h {
		out = out[:h]
	}
	return out
}

func nameRole(e *entry.Entry) theme.Role {
	switch e.Kind {
	case entry.KindDir:
		return theme.RoleDirType
	case entry.KindSymlink, entry.KindExternalSymlink:
		return theme.RoleSymlink
	case entry.KindBrokenSymlink:
		return theme.RoleBroken
	case entry.KindSocket:
		return theme.RoleSocket
	case entry.KindFIFO:
		return theme.RoleFIFO
	case entry.KindDevice, entry.KindCharDevice:
		return theme.RoleDevice
	}
	if e.Has&entry.NeedMode != 0 && e.Meta.Mode&0o111 != 0 {
		return theme.RoleExec
	}
	if isBackupName(e.Name) {
		return theme.RoleMuted
	}
	if t, ok := filetype.Lookup(e.Name); ok {
		switch t.Category {
		case filetype.Code:
			return theme.RoleCode
		case filetype.Config, filetype.Lock:
			return theme.RoleConfig
		case filetype.Archive:
			return theme.RoleArchive
		case filetype.Image, filetype.Audio, filetype.Video, filetype.Font:
			return theme.RoleMedia
		case filetype.PDF, filetype.Doc, filetype.Sheet, filetype.Slides:
			return theme.RoleDocument
		case filetype.Binary:
			return theme.RoleBinary
		}
	}
	return theme.RoleFile
}

func isBackupName(name string) bool {
	l := strings.ToLower(name)
	if strings.HasSuffix(l, "~") {
		return true
	}
	for _, suffix := range []string{".bak", ".tmp", ".old", ".orig", ".swp", ".swo", ".save"} {
		if strings.HasSuffix(l, suffix) {
			return true
		}
	}
	return false
}

func displayPath(p, home string) string {
	if home == "" {
		return p
	}
	home = strings.TrimSuffix(home, string(filepath.Separator))
	if p == home {
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if strings.HasPrefix(p, prefix) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func (m *Model) setNow(t time.Time) { m.now = t }
