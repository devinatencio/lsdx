//go:build linux || darwin

package fs

import (
	"io/fs"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/devinatencio/lsdx/internal/entry"
)

// fillTimesFromInfo fills the access, change and birth timestamps from the
// platform stat data carried by info. os.Lstat and os.Stat expose *syscall.Stat_t
// through Sys(), so this covers the non-fstatat and single-file paths.
func fillTimesFromInfo(info fs.FileInfo, m *entry.Meta) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		statTimesSys(st, m)
	}
}

// hasFstatat reports that the platform can stat a directory entry relative to
// an open directory descriptor. That is the fast path: it avoids re-resolving
// every path component through os.Root for each entry.
const hasFstatat = true

// statAt fills meta from a directory-relative lstat. AT_SYMLINK_NOFOLLOW keeps
// the scanner's "never follow links" rule; dirfd is an already-open directory.
func statAt(dirfd int, name string, m *entry.Meta) error {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	m.Size = st.Size
	m.Mode = fileModeFromStat(uint32(st.Mode))
	m.ModTime = time.Unix(st.Mtim.Sec, st.Mtim.Nsec)
	m.Nlink = uint32(st.Nlink)
	m.UID = st.Uid
	m.GID = st.Gid
	m.Dev = uint64(st.Dev)
	m.Ino = st.Ino
	m.Blocks = st.Blocks
	statTimes(&st, m)
	return nil
}

// fileModeFromStat converts a POSIX st_mode to Go's FileMode. Go keeps type
// bits out of the permission word, so they have to be translated explicitly.
func fileModeFromStat(mode uint32) fs.FileMode {
	m := fs.FileMode(mode & 0o777)
	switch mode & 0o170000 { // S_IFMT
	case 0o040000: // S_IFDIR
		m |= fs.ModeDir
	case 0o120000: // S_IFLNK
		m |= fs.ModeSymlink
	case 0o140000: // S_IFSOCK
		m |= fs.ModeSocket
	case 0o010000: // S_IFIFO
		m |= fs.ModeNamedPipe
	case 0o060000: // S_IFBLK
		m |= fs.ModeDevice
	case 0o020000: // S_IFCHR
		m |= fs.ModeDevice | fs.ModeCharDevice
	}
	if mode&0o4000 != 0 {
		m |= fs.ModeSetuid
	}
	if mode&0o2000 != 0 {
		m |= fs.ModeSetgid
	}
	if mode&0o1000 != 0 {
		m |= fs.ModeSticky
	}
	return m
}
