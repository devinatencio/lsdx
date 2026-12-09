package render

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

func init() {
	Register(Renderer{
		Name:  "visual",
		Needs: func(o Options) entry.Needs { return entry.NeedSize | entry.NeedLink | nameModeNeeds(o) },
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderVisual(w, snap, o)
		},
	})
}

// renderVisual is the "living directory" view: a header with real totals, then
// a tree whose rows carry size, descendant count and a proportional bar.
func renderVisual(w io.Writer, snap *entry.Snapshot, o Options) error {
	st := o.style()
	em := newEmitter(w, st)
	ln := &line{}

	totals := snap.Subtree()
	dirs, files := snap.Counts()
	total := snap.ApparentSize()

	path := displayPath(snap.Root, o.Home)
	if o.Width > 0 {
		path = truncate(path, o.Width)
	}
	head := &line{}
	head.add(theme.RoleHeader, path)
	if err := em.emit(head); err != nil {
		return err
	}

	partial := false
	for i := range snap.Entries {
		if snap.Entries[i].Unscanned {
			partial = true
			break
		}
	}
	summary := fmt.Sprintf("%s · %s · %s",
		plural(dirs, "directory"), plural(files, "file"), humanize.Bytes(total))
	if partial && o.Depth > 0 {
		summary += fmt.Sprintf(" · depth %d", o.Depth)
	}
	stats := &line{}
	stats.add(theme.RoleMuted, summary)
	if err := em.emit(stats); err != nil {
		return err
	}
	if repo := repoLine(o); repo != nil {
		if err := em.emit(repo); err != nil {
			return err
		}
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
	if err := em.emit(&line{}); err != nil {
		return err
	}

	prefixes := treePrefixes(snap)
	sizeStrs := make([]string, len(snap.Entries))
	countStrs := make([]string, len(snap.Entries))
	sizeW := 4
	countW := 0
	showCounts := o.Width == 0 || o.Width >= 60
	for i := range snap.Entries {
		e := &snap.Entries[i]
		switch {
		case e.Deleted:
			sizeStrs[i] = "-"
		case e.Unscanned:
			sizeStrs[i] = "…"
			countStrs[i] = "…"
		default:
			sizeStrs[i] = humanize.Bytes(totals[i].Size)
			if e.Kind == entry.KindDir {
				countStrs[i] = fmt.Sprintf("(%d)", totals[i].Files)
			}
		}
		if n := displayWidth(sizeStrs[i]); n > sizeW {
			sizeW = n
		}
		if showCounts {
			if n := displayWidth(countStrs[i]); n > countW {
				countW = n
			}
		}
	}
	barW := barWidth(o.Width)

	metaW := sizeW
	if countW > 0 {
		metaW += 1 + countW
	}
	if barW > 0 {
		metaW += 1 + barW
	}

	for i := range snap.Entries {
		e := &snap.Entries[i]
		ln.reset()
		pfx := prefixes[i]
		ln.add(theme.RoleMuted, pfx)

		markerW := addGitMarker(ln, e, o)
		if o.Width > 0 {
			budget := o.Width - displayWidth(pfx) - markerW - metaW - 2
			if budget < 4 {
				budget = 4
			}
			addName(ln, e, st, budget, o.classifySuffix(st), o)
			pad := o.Width - metaW - ln.width()
			if pad < 2 {
				pad = 2
			}
			ln.add(noRole, spaces(pad))
		} else {
			addName(ln, e, st, 0, o.classifySuffix(st), o)
			ln.add(noRole, "  ")
		}

		ln.add(theme.RoleSize, padLeft(sizeStrs[i], sizeW))
		if countW > 0 {
			ln.add(noRole, " ")
			ln.add(theme.RoleMuted, padLeft(countStrs[i], countW))
		}
		if barW > 0 {
			ln.add(noRole, " ")
			// Bars compare within a directory: a 10 KB file in a 20 KB folder is
			// half the bar, even if the whole tree is gigabytes. Top-level rows
			// compare against the listing total.
			denom := total
			if e.Parent >= 0 && int(e.Parent) < len(totals) && totals[e.Parent].Size > 0 {
				denom = totals[e.Parent].Size
			}
			addBar(ln, totals[i].Size, denom, barW, e.Unscanned)
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

func addBar(ln *line, size, total int64, width int, unknown bool) {
	if unknown || size <= 0 || total <= 0 {
		ln.add(theme.RoleMuted, strings.Repeat("░", width))
		return
	}
	ratio := float64(size) / float64(total)
	filled := int(ratio*float64(width) + 0.5)
	if filled < 1 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	ln.add(barRole(ratio), strings.Repeat("█", filled)+strings.Repeat("░", width-filled))
}

// addShareBar draws a bar scaled to the whole tree. Unlike addBar it does not
// force a minimum cell: a 0.2% row really is invisible, which keeps every bar
// in a usage report on the same honest scale.
func addShareBar(ln *line, size, total int64, width int, unknown bool) {
	if unknown || size <= 0 || total <= 0 {
		ln.add(theme.RoleMuted, strings.Repeat("░", width))
		return
	}
	ratio := float64(size) / float64(total)
	filled := int(ratio*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	ln.add(barRole(ratio), strings.Repeat("█", filled)+strings.Repeat("░", width-filled))
}

func barRole(ratio float64) theme.Role {
	switch {
	case ratio >= 0.5:
		return theme.RoleHeat5
	case ratio >= 0.15:
		return theme.RoleHeat4
	case ratio >= 0.03:
		return theme.RoleHeat3
	default:
		return theme.RoleHeat2
	}
}

func barWidth(w int) int {
	switch {
	case w <= 0:
		return 0
	case w < 50:
		return 0
	case w < 80:
		return 6
	case w < 110:
		return 10
	default:
		return 14
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	if strings.HasSuffix(word, "y") {
		word = word[:len(word)-1] + "ies"
	} else {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// displayPath shortens a path under the user's home directory to "~".
func displayPath(p, home string) string {
	if p == "" {
		return "."
	}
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
