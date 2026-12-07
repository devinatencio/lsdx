package render

import (
	"io"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/icons"
	"github.com/devinatencio/lsdx/internal/theme"
)

func init() {
	Register(Renderer{
		Name:  "grid",
		Needs: func(o Options) entry.Needs { return entry.NeedLink | nameModeNeeds(o) },
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderGrid(w, snap, o)
		},
	})
}

const gridGap = 2

type gridCell struct {
	icon       string
	name       string
	link       string
	marker     string
	markerRole theme.Role
	role       theme.Role
	style      string
	w          int
}

func renderGrid(w io.Writer, snap *entry.Snapshot, o Options) error {
	st := o.style()
	suffix := o.classifySuffix(st)
	cells := make([]gridCell, 0, len(snap.Entries))
	widths := make([]int, 0, len(snap.Entries))
	for i := range snap.Entries {
		e := &snap.Entries[i]
		role, style := nameLook(e, o)
		c := gridCell{name: quoteName(label(e, suffix), o.QuotingStyle), link: o.linkFor(e), role: role, style: style}
		if st.Icons() {
			c.icon = icons.For(e.Kind, e.Name) + " "
		}
		if o.Git != nil {
			state := o.Git.State(e)
			c.marker = state.Symbol() + " "
			c.markerRole = gitRole(state)
		}
		c.w = displayWidth(c.marker) + displayWidth(c.icon) + displayWidth(c.name)
		cells = append(cells, c)
		widths = append(widths, c.w)
	}

	ncols, rows, colW := gridLayout(widths, o.Width, o.Across)
	em := newEmitter(w, st)
	if err := emitRepoHeader(em, o); err != nil {
		return err
	}
	ln := &line{}
	for r := 0; r < rows; r++ {
		ln.reset()
		idxAt := func(c int) int {
			if o.Across {
				return r*ncols + c
			}
			return c*rows + r
		}
		last := -1
		for c := 0; c < ncols; c++ {
			if idxAt(c) < len(cells) {
				last = c
			}
		}
		for c := 0; c <= last; c++ {
			idx := idxAt(c)
			if idx >= len(cells) {
				break
			}
			cell := &cells[idx]
			ln.add(cell.markerRole, cell.marker)
			ln.addStyled(cell.style, cell.role, cell.icon, "")
			ln.addStyled(cell.style, cell.role, cell.name, cell.link)
			if pad := colW[c] - cell.w; pad > 0 {
				ln.add(noRole, spaces(pad))
			}
			if c < last {
				ln.add(noRole, spaces(gridGap))
			}
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// gridLayout chooses the smallest row count that fits width, using the real
// per-column widths. Starting from the widest name (as earlier versions did)
// underestimates how many columns fit when names vary in length.
func gridLayout(widths []int, width int, across bool) (ncols, rows int, colW []int) {
	n := len(widths)
	if n == 0 {
		return 0, 0, nil
	}
	if width <= 0 {
		return 1, n, []int{maxOf(widths)}
	}

	scratch := make([]int, 0, n)
	measure := func(rows int) (int, []int) {
		cols := (n + rows - 1) / rows
		if cap(scratch) < cols {
			scratch = make([]int, cols)
		}
		scratch = scratch[:cols]
		clear(scratch)
		for i, w := range widths {
			c := i / rows
			if across {
				c = i % cols
			}
			if c >= cols {
				c = cols - 1
			}
			if w > scratch[c] {
				scratch[c] = w
			}
		}
		total := gridGap * (cols - 1)
		for _, w := range scratch {
			total += w
		}
		return total, scratch
	}

	lo, hi := 1, n
	bestRows := n
	for lo <= hi {
		mid := (lo + hi) / 2
		if total, _ := measure(mid); total <= width {
			bestRows = mid
			hi = mid - 1
		} else {
			lo = mid + 1
		}
	}
	total, cols := measure(bestRows)
	if total > width {
		// Not even one entry per column fits; emit one column and let the
		// terminal deal with overlong names, like ls does.
		return 1, n, []int{maxOf(widths)}
	}
	return len(cols), bestRows, cols
}

func maxOf(values []int) int {
	m := 1
	for _, v := range values {
		if v > m {
			m = v
		}
	}
	return m
}
