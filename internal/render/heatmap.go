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
	st := o.style()
	em := newEmitter(w, st)

	path := displayPath(snap.Root, o.Home)
	if o.Width > 0 {
		path = truncate(path, o.Width)
	}
	head := &line{}
	head.add(theme.RoleHeader, path)
	if err := em.emit(head); err != nil {
		return err
	}

	sizeText := humanize.Bytes(u.Total)
	if u.Partial {
		sizeText = "≥ " + sizeText
	}
	summary := fmt.Sprintf("%s · %s · %s",
		countLabel(u.Files, "file"), countLabel(u.Dirs, "directory"), sizeText)
	if u.Allocated {
		summary += " · allocated"
	} else {
		summary += " · apparent"
	}
	if o.GitExcluded {
		summary += " · .git excluded"
	}
	if o.Depth > 0 {
		summary += fmt.Sprintf(" · depth %d", o.Depth)
	}
	if o.Width > 0 {
		summary = truncate(summary, o.Width)
	}
	stats := &line{}
	stats.add(theme.RoleMuted, summary)
	if err := em.emit(stats); err != nil {
		return err
	}

	sepW := o.Width
	if sepW <= 0 {
		sepW = 48
	}
	if sepW > 72 {
		sepW = 72
	}
	sep := &line{}
	sep.add(theme.RoleMuted, strings.Repeat("─", sepW))
	if err := em.emit(sep); err != nil {
		return err
	}

	if len(u.Largest) > 0 {
		if err := em.emit(&line{}); err != nil {
			return err
		}
		if err := emitSection(em, "LARGEST DIRECTORIES", u.Dirs, len(u.Largest), true, u); err != nil {
			return err
		}
		if err := renderUsageRows(em, st, u.Largest, true, u, o); err != nil {
			return err
		}
	}
	if len(u.LargestF) > 0 {
		if err := em.emit(&line{}); err != nil {
			return err
		}
		if err := emitSection(em, "LARGEST FILES", u.Files, len(u.LargestF), false, u); err != nil {
			return err
		}
		if err := renderUsageRows(em, st, u.LargestF, false, u, o); err != nil {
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

func emitSection(em *emitter, title string, total, shown int, dirs bool, u *usage.Result) error {
	l := &line{}
	l.add(theme.RoleHeader, title)
	switch {
	case dirs && !u.Nested && u.DirRoots > 0 && total > u.DirRoots:
		// Pruning folded nested directories into their ancestors; say so
		// instead of claiming a top-N limit that does not exist.
		var head string
		if shown < u.DirRoots {
			head = fmt.Sprintf("top %d of %d top-level", shown, u.DirRoots)
		} else {
			head = fmt.Sprintf("%d top-level", shown)
		}
		l.add(theme.RoleMuted, fmt.Sprintf("  %s · %d nested omitted", head, total-u.DirRoots))
	case shown < total:
		l.add(theme.RoleMuted, fmt.Sprintf("  top %d of %d", shown, total))
	}
	return em.emit(l)
}

func renderUsageRows(em *emitter, st *theme.Style, items []usage.Item, dirs bool, u *usage.Result, o Options) error {
	sizeStrs := make([]string, len(items))
	sizeW := 4
	var scale int64
	for i, it := range items {
		s := humanize.Bytes(it.Size)
		if it.Unscanned {
			s = "≥" + s
		}
		sizeStrs[i] = s
		if n := displayWidth(s); n > sizeW {
			sizeW = n
		}
		if it.Size > scale {
			scale = it.Size
		}
	}
	barW := heatBarWidth(o.Width)
	showPct := o.Width == 0 || o.Width >= 60
	metaW := sizeW
	if barW > 0 {
		metaW += 2 + barW
	}
	if showPct {
		metaW += 1 + 4
	}

	ln := &line{}
	for i, it := range items {
		ln.reset()
		name := it.Rel
		if dirs {
			name += "/"
		}
		role := theme.RoleFile
		if dirs {
			role = theme.RoleDirType
		}
		if o.Width > 0 {
			budget := o.Width - metaW - 2
			if budget < 6 {
				budget = 6
			}
			ln.add(role, truncateLeft(name, budget))
			pad := o.Width - metaW - ln.width()
			if pad < 2 {
				pad = 2
			}
			ln.add(noRole, spaces(pad))
		} else {
			ln.add(role, name)
			ln.add(noRole, "  ")
		}
		ln.add(theme.RoleSize, padLeft(sizeStrs[i], sizeW))
		if barW > 0 {
			ln.add(noRole, "  ")
			// Bars compare rows inside this ranking; the percentage is the
			// share of the whole tree, so both are readable at once.
			addBar(ln, it.Size, scale, barW, it.Unscanned)
		}
		if showPct {
			pct := 0
			if u.Total > 0 {
				pct = int(float64(it.Size)/float64(u.Total)*100 + 0.5)
			}
			if pct > 100 {
				pct = 100
			}
			ln.add(theme.RoleMuted, " "+padLeft(strconv.Itoa(pct)+"%", 4))
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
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
