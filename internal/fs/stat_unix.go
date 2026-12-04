//go:build unix

package fs

import (
	"io/fs"
	"syscall"

	"github.com/devinatencio/lsdx/internal/entry"
)

// fillStat copies Unix-specific stat fields. It reports whether allocated
// blocks are available for this platform and filesystem.
func fillStat(info fs.FileInfo, m *entry.Meta) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		m.Blocks = -1
		return false
	}
	m.Nlink = uint32(st.Nlink)
	m.UID = st.Uid
	m.GID = st.Gid
	m.Dev = uint64(st.Dev)
	m.Ino = st.Ino
	m.Blocks = st.Blocks
	return true
}
