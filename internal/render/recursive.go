package render

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
)

// RenderRecursive writes a GNU `ls -R` style listing: the root's direct
// children with no header, then each subdirectory prefixed by a `<path>:`
// header, separated by blank lines. The flat layout named by layout (grid,
// oneline, long or smart) renders each directory's own entries, so columns are
// sized per directory exactly like `ls -R`.
//
// displayRoot is the path the user passed; subdirectory headers are built from
// it so an absolute argument yields absolute headers and a relative one stays
// relative.
func RenderRecursive(w io.Writer, snap *entry.Snapshot, o Options, layout, displayRoot string) error {
	r, ok := Get(layout)
	if !ok {
		return fmt.Errorf("internal: unknown layout %q", layout)
	}

	// Group direct children by their parent index. Snapshot entries are stored
	// pre-order, so a directory's descendants already follow it in order.
	children := make(map[int32][]entry.Entry, len(snap.Entries))
	for _, e := range snap.Entries {
		children[e.Parent] = append(children[e.Parent], e)
	}

	renderKids := func(kids []entry.Entry) error {
		if len(kids) == 0 {
			return nil
		}
		return r.Render(w, &entry.Snapshot{Root: snap.Root, Entries: kids}, o)
	}

	// Root section: no header, mirroring `ls -R <dir>`.
	if err := renderKids(children[-1]); err != nil {
		return err
	}

	st := o.style()
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Kind != entry.KindDir || e.Unscanned {
			continue
		}
		header := filepath.Join(displayRoot, filepath.FromSlash(e.Rel)) + ":"
		if _, err := fmt.Fprintf(w, "\n%s\n", st.Paint(theme.RoleHeader, header)); err != nil {
			return err
		}
		if err := renderKids(children[int32(i)]); err != nil {
			return err
		}
	}
	return nil
}
