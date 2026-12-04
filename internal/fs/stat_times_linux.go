//go:build linux

package fs

import (
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/devinatencio/lsdx/internal/entry"
)

// statTimes fills the access and inode change time. Linux's plain stat(2) has no
// birth time; entry sorting falls back to mtime when it is absent.
func statTimes(st *unix.Stat_t, m *entry.Meta) {
	m.Atime = time.Unix(st.Atim.Sec, st.Atim.Nsec)
	m.Ctime = time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
}

// statTimesSys is statTimes for a standard-library syscall.Stat_t.
func statTimesSys(st *syscall.Stat_t, m *entry.Meta) {
	m.Atime = time.Unix(st.Atim.Sec, st.Atim.Nsec)
	m.Ctime = time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
}
