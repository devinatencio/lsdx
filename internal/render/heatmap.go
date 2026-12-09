package render

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/usage"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

func init() {
	Register(Renderer{
		Name: "heatmap",
		Needs: func(Options) entry.Needs {
			// Owner implies dev/ino/nlink, which hardlink accounting needs.
			return entry.NeedSize | entry.NeedOwner | entry.NeedBlocks
		},
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderHeatmap(w, snap, o)
		},
	})
}

func renderHeatmap(w io.Writer, snap *entry.Snapshot, o Options) error {
	u := o.Usage
	if u == nil {
		return fmt.Errorf("heatmap: usage data missing")
	}
	em := newEmitter(w, o.style())

	path := displayPath(snap.Root, o.Home)
	sizeText := humanize.Bytes(u.Total)
	if u.Partial {
		sizeText = "≥ " + sizeText
	}
	if o.Summary {
		// `du -s` shape: value first so it sorts and pipes cleanly, then path.
		ln := &line{}
		ln.add(theme.RoleSize, sizeText)
		ln.add(noRole, "  ")
		ln.add(theme.RoleFile, path)
		return em.emit(ln)
	}

	accounting := "apparent"
	if u.Allocated {
		accounting = "on disk"
	}
	var scopeParts []string
	if o.GitExcluded {
		scopeParts = append(scopeParts, ".git excluded")
	}
	if o.Depth > 0 {
		scopeParts = append(scopeParts, fmt.Sprintf("depth %d", o.Depth))
	}
	scope := strings.Join(scopeParts, " · ")

	head := &line{}
	if o.Width > 0 {
		path = truncate(path, o.Width)
		switch {
		case scope != "" && displayWidth(path)+2+displayWidth(scope) <= o.Width:
			head.add(theme.RoleHeader, path)
			head.add(noRole, spaces(o.Width-displayWidth(path)-displayWidth(scope)))
			head.add(theme.RoleMuted, scope)
		case scope != "" && displayWidth(scope)+2+20 <= o.Width:
			path = truncate(path, o.Width-displayWidth(scope)-2)
			head.add(theme.RoleHeader, path)
			head.add(noRole, spaces(o.Width-displayWidth(path)-displayWidth(scope)))
			head.add(theme.RoleMuted, scope)
		default:
			head.add(theme.RoleHeader, path)
		}
	} else {
		head.add(theme.RoleHeader, path)
		if scope != "" {
			head.add(noRole, "  ")
			head.add(theme.RoleMuted, scope)
		}
	}
	if err := em.emit(head); err != nil {
		return err
	}

	type part struct {
		text string
		role theme.Role
	}
	parts := []part{
		{"⟨", theme.RoleMuted},
		{" ", noRole},
		{sizeText, theme.RoleSize},
		{" " + accounting, theme.RolePerm},
		{" ", noRole},
		{"⟩", theme.RoleMuted},
		{" · ", theme.RoleMuted},
		{countLabel(u.Files, "file"), theme.RoleFile},
		{" · ", theme.RoleMuted},
		{countLabel(u.Dirs, "dir"), theme.RoleFile},
	}

	plain := ""
	for _, p := range parts {
		plain += p.text
	}
	stats := &line{}
	if o.Width > 0 && displayWidth(plain) > o.Width {
		// On a very narrow terminal, fall back to one truncated run rather
		// than cutting a colored segment mid-word.
		stats.add(theme.RoleFile, truncate(plain, o.Width))
	} else {
		for _, p := range parts {
			stats.add(p.role, p.text)
		}
	}
	if err := em.emit(stats); err != nil {
		return err
	}

	if u.Nested {
		// --nested keeps the old multi-level ranking, duplicates included.
		if len(u.Largest) > 0 {
			if err := em.emit(&line{}); err != nil {
				return err
			}
			if err := renderUsageSection(em, "LARGEST DIRECTORIES", usageHint(u.Dirs, len(u.Largest)), dirRows(u.Largest), u, o, true); err != nil {
				return err
			}
		}
	} else if len(u.Roots) > 0 {
		if err := em.emit(&line{}); err != nil {
			return err
		}
		if err := renderUsageSection(em, "TOP-LEVEL", "", rootRows(u), u, o, true); err != nil {
			return err
		}
	}
	if len(u.LargestF) > 0 && hasNestedFile(u.LargestF) {
		if err := em.emit(&line{}); err != nil {
			return err
		}
		if err := renderUsageSection(em, "LARGEST FILES", usageHint(u.Files, len(u.LargestF)), fileRows(u.LargestF), u, o, false); err != nil {
			return err
		}
	}

	if err := em.emit(&line{}); err != nil {
		return err
	}
	total := &line{}
	total.add(theme.RoleHeader, "TOTAL")
	total.add(noRole, "  ")
	total.add(theme.RoleSize, padLeft(sizeText, 6))
	if err := em.emit(total); err != nil {
		return err
	}
	return nil
}

func usageHint(total, shown int) string {
	if shown >= total {
		return ""
	}
	return fmt.Sprintf("top %d of %d", shown, total)
}

const (
	filesNotApplicable = -1
	filesUnknown       = -2
)

// usageRow is one rendered line in a usage table.
type usageRow struct {
	name    string
	size    int64
	text    string
	files   int
	role    theme.Role
	unknown bool
}

func dirRows(items []usage.Item) []usageRow {
	rows := make([]usageRow, len(items))
	for i, it := range items {
		rows[i] = usageRow{
			name: it.Rel + "/", size: it.Size, text: sizeLabel(it),
			files: fileCount(it), role: theme.RoleDirType, unknown: it.Unscanned,
		}
	}
	return rows
}

func fileRows(items []usage.Item) []usageRow {
	rows := make([]usageRow, len(items))
	for i, it := range items {
		rows[i] = usageRow{
			name: it.Rel, size: it.Size, text: sizeLabel(it),
			files: filesNotApplicable, role: theme.RoleFile, unknown: it.Unscanned,
		}
	}
	return rows
}

func rootRows(u *usage.Result) []usageRow {
	rows := make([]usageRow, 0, len(u.Roots))
	for _, it := range u.Roots {
		name := it.Rel
		role := theme.RoleFile
		files := filesNotApplicable
		if it.Dir {
			name += "/"
			role = theme.RoleDirType
			files = fileCount(it)
		}
		rows = append(rows, usageRow{
			name: name, size: it.Size, text: sizeLabel(it),
			files: files, role: role, unknown: it.Unscanned,
		})
	}
	return rows
}

func fileCount(it usage.Item) int {
	if it.Unscanned {
		return filesUnknown
	}
	return it.Files
}

func countText(n int) string {
	switch n {
	case filesNotApplicable:
		return "—"
	case filesUnknown:
		return "…"
	default:
		return humanize.Count(int64(n))
	}
}

func sizeLabel(it usage.Item) string {
	s := humanize.Bytes(it.Size)
	if it.Unscanned {
		s = "≥" + s
	}
	return s
}

// hasNestedFile reports whether a file ranking contains a file below the root.
// When every ranked file is directly in the scanned directory, the TOP-LEVEL
// table already lists it and a second file section would be a duplicate.
func hasNestedFile(items []usage.Item) bool {
	for _, it := range items {
		if strings.ContainsAny(it.Rel, `/\`) {
			return true
		}
	}
	return false
}

// renderUsageSection lays out a usage table. When showFiles is set, a FILES
// column sits between the size and the bar; it is hidden on narrow terminals
// so the name still has room.
func renderUsageSection(em *emitter, title, hint string, rows []usageRow, u *usage.Result, o Options, showFiles bool) error {
	showFiles = showFiles && (o.Width == 0 || o.Width >= 70)
	if showFiles {
		// A section made only of files has nothing to count.
		anyDir := false
		for _, r := range rows {
			if r.files != filesNotApplicable {
				anyDir = true
				break
			}
		}
		showFiles = anyDir
	}

	sizeW, countW, nameW := 4, 0, 0
	for _, r := range rows {
		if n := displayWidth(r.text); n > sizeW {
			sizeW = n
		}
		if n := displayWidth(r.name); n > nameW {
			nameW = n
		}
		if showFiles {
			if n := displayWidth(countText(r.files)); n > countW {
				countW = n
			}
		}
	}
	if showFiles && countW < 1 {
		countW = 1
	}

	barW := heatBarWidth(o.Width)
	showPct := o.Width == 0 || o.Width >= 60
	metaW := sizeW
	if showFiles {
		metaW += 3 + countW
	}
	if barW > 0 {
		metaW += 2 + barW
	}
	if showPct {
		metaW += 1 + 4
	}

	// Right edges of the FILES and SIZE columns, used to place their headers.
	// SIZE sits next to the bar so it lines up with the file ranking.
	var sizeRight, filesRight int
	if o.Width > 0 {
		sizeRight = o.Width
		if barW > 0 {
			sizeRight -= 2 + barW
		}
		if showPct {
			sizeRight -= 1 + 4
		}
		if showFiles {
			filesRight = sizeRight - sizeW - 3
		}
	} else {
		sizeRight = nameW + 2 + sizeW
		if showFiles {
			filesRight = nameW + 2 + countW
			sizeRight = filesRight + 3 + sizeW
		}
	}
	if err := emitUsageHeader(em, title, hint, sizeRight, filesRight, showFiles); err != nil {
		return err
	}

	ln := &line{}
	for _, r := range rows {
		ln.reset()
		if o.Width > 0 {
			budget := o.Width - metaW - 2
			if budget < 6 {
				budget = 6
			}
			ln.add(r.role, truncateLeft(r.name, budget))
			pad := o.Width - metaW - ln.width()
			if pad < 2 {
				pad = 2
			}
			ln.add(noRole, spaces(pad))
		} else {
			ln.add(r.role, r.name)
			if pad := nameW - displayWidth(r.name) + 2; pad > 0 {
				ln.add(noRole, spaces(pad))
			}
		}
		if showFiles {
			ln.add(theme.RoleOwner, padLeft(countText(r.files), countW))
			ln.add(noRole, "   ")
		}
		ln.add(theme.RoleSize, padLeft(r.text, sizeW))
		if barW > 0 {
			ln.add(noRole, "  ")
			// Bars are share of the whole tree, so every row in every
			// section is directly comparable.
			addShareBar(ln, r.size, u.Total, barW, r.unknown)
		}
		if showPct {
			pct := 0
			if u.Total > 0 {
				pct = int(float64(r.size)/float64(u.Total)*100 + 0.5)
			}
			if pct > 100 {
				pct = 100
			}
			ln.add(theme.RolePerm, " "+padLeft(strconv.Itoa(pct)+"%", 4))
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

func emitUsageHeader(em *emitter, title, hint string, sizeRight, filesRight int, showFiles bool) error {
	l := &line{}
	l.add(theme.RoleHeader, title)
	if hint != "" {
		l.add(theme.RolePerm, "  "+hint)
	}
	place := func(label string, right int) {
		target := right - displayWidth(label)
		if pad := target - l.width(); pad > 2 {
			l.add(noRole, spaces(pad))
		} else {
			l.add(noRole, "  ")
		}
		l.add(theme.RoleHeader, label)
	}
	if showFiles {
		place("FILES", filesRight)
	}
	place("SIZE", sizeRight)
	return em.emit(l)
}

func countLabel(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	if strings.HasSuffix(word, "y") {
		word = word[:len(word)-1] + "ies"
	} else {
		word += "s"
	}
	return humanize.Count(int64(n)) + " " + word
}

func heatBarWidth(w int) int {
	switch {
	case w <= 0:
		return 0
	case w < 50:
		return 0
	case w < 70:
		return 6
	case w < 100:
		return 10
	case w < 130:
		return 14
	default:
		return 18
	}
}
