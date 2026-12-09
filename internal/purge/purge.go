// Package purge permanently removes paths for the explicit `trash --purge`
// command. It is deliberately isolated from the scanner, which never deletes.
package purge

import (
	"os"
)

// Item is one path to remove. Size is the reported size, not used for the
// removal itself.
type Item struct {
	Path string
	Size int64
}

// Failure is one path that could not be removed.
type Failure struct {
	Path string
	Err  error
}

// All removes every item. It continues after failures so one stubborn path
// does not hide the rest of the report. There is no rollback: purge is the
// irreversible counterpart to trash.
func All(items []Item) (removed []Item, failures []Failure) {
	for _, it := range items {
		if err := os.RemoveAll(it.Path); err != nil {
			failures = append(failures, Failure{Path: it.Path, Err: err})
			continue
		}
		removed = append(removed, it)
	}
	return removed, failures
}
