//go:build !unix

package fs

import (
	"io/fs"

	"github.com/devinatencio/lsdx/internal/entry"
)

// fillStat is the portable fallback: ownership and allocated blocks are not
// available, so callers fall back to sizes.
func fillStat(_ fs.FileInfo, m *entry.Meta) bool {
	m.Blocks = -1
	return false
}
