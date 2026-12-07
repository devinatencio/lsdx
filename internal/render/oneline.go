package render

import (
	"io"

	"github.com/devinatencio/lsdx/internal/entry"
)

func init() {
	Register(Renderer{
		Name:  "oneline",
		Needs: func(o Options) entry.Needs { return entry.NeedLink | nameModeNeeds(o) },
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderOneLine(w, snap, o)
		},
	})
}

func renderOneLine(w io.Writer, snap *entry.Snapshot, o Options) error {
	st := o.style()
	em := newEmitter(w, st)
	if err := emitRepoHeader(em, o); err != nil {
		return err
	}
	ln := &line{}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		ln.reset()
		budget := 0
		if o.Width > 0 {
			budget = o.Width
		}
		addName(ln, e, st, budget, o.classifySuffix(st), o)
		addTarget(ln, e, o, st)
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}
