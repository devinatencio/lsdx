package render

import (
	"io"
	"sort"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

// CompareStatus marks how an entry differs between two snapshots.
type CompareStatus byte

const (
	CompareLeftOnly  CompareStatus = '-'
	CompareRightOnly CompareStatus = '+'
	CompareChanged   CompareStatus = '~'
)

// CompareEntry is one difference between the left and right trees.
type CompareEntry struct {
	Rel    string
	Status CompareStatus
	Left   *entry.Entry
	Right  *entry.Entry
}

// Compare returns the differences between two snapshots, keyed by relative
// path. Directories present in both are not reported; files are reported when
// their size or kind differs.
func Compare(left, right *entry.Snapshot) []CompareEntry {
	lm := make(map[string]*entry.Entry, len(left.Entries))
	for i := range left.Entries {
		lm[left.Entries[i].Rel] = &left.Entries[i]
	}
	rm := make(map[string]*entry.Entry, len(right.Entries))
	for i := range right.Entries {
		rm[right.Entries[i].Rel] = &right.Entries[i]
	}

	var out []CompareEntry
	for rel, le := range lm {
		re, ok := rm[rel]
		if !ok {
			out = append(out, CompareEntry{Rel: rel, Status: CompareLeftOnly, Left: le})
			continue
		}
		if le.Kind != re.Kind {
			out = append(out, CompareEntry{Rel: rel, Status: CompareChanged, Left: le, Right: re})
			continue
		}
		if le.Kind != entry.KindDir && le.Size() != re.Size() {
			out = append(out, CompareEntry{Rel: rel, Status: CompareChanged, Left: le, Right: re})
		}
	}
	for rel, re := range rm {
		if _, ok := lm[rel]; !ok {
			out = append(out, CompareEntry{Rel: rel, Status: CompareRightOnly, Right: re})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}

// RenderCompare prints one line per difference: "-" only on the left, "+" only
// on the right, "~" present on both but changed.
func RenderCompare(w io.Writer, diffs []CompareEntry, o Options) error {
	st := o.style()
	em := newEmitter(w, st)
	ln := &line{}
	for _, d := range diffs {
		ln.reset()
		var role theme.Role
		switch d.Status {
		case CompareLeftOnly:
			role = theme.RoleGitDeleted
		case CompareRightOnly:
			role = theme.RoleGitClean
		default:
			role = theme.RoleWarn
		}
		ln.add(role, string(d.Status)+" ")
		e := d.Left
		if e == nil {
			e = d.Right
		}
		nameRolev, style := nameLook(e, o)
		ln.addStyled(style, nameRolev, quoteName(d.Rel, o.QuotingStyle), "")
		if d.Status == CompareChanged && d.Left != nil && d.Right != nil && d.Left.Kind != entry.KindDir {
			ln.add(noRole, "  ")
			ln.add(theme.RoleSize, humanize.Bytes(d.Left.Size()))
			ln.add(theme.RoleMuted, " → ")
			ln.add(theme.RoleSize, humanize.Bytes(d.Right.Size()))
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}
