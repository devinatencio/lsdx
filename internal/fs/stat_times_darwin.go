//go:build darwin

package fs

import (
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/devinatencio/lsdx/internal/entry"
)

// statTimes fills the change, access and birth timestamps Darwin exposes through
// stat(2). All are read-only metadata; they are collected with the same call.
func statTimes(st *unix.Stat_t, m *entry.Meta) {
	m.Atime = time.Unix(st.Atim.Sec, st.Atim.Nsec)
	m.Ctime = time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
	m.BirthTime = time.Unix(st.Btim.Sec, st.Btim.Nsec)
}

// statTimesSys is statTimes for a standard-library syscall.Stat_t.
func statTimesSys(st *syscall.Stat_t, m *entry.Meta) {
	m.Atime = time.Unix(st.Atimespec.Sec, st.Atimespec.Nsec)
	m.Ctime = time.Unix(st.Ctimespec.Sec, st.Ctimespec.Nsec)
	m.BirthTime = time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
}
