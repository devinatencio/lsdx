// Package entry defines the domain model shared by every LSDX feature:
// filesystem entries, the snapshot produced by a scan, and sort order.
//
// It intentionally has no dependencies on rendering, the CLI, or the TUI so
// that scanning, decoration, and presentation stay independent.
package entry

import (
	"fmt"
	"io/fs"
	"time"
)

// Kind describes what a directory entry is. Symlinks are classified further
// than io/fs does so that a listing can distinguish a link that points outside
// the scanned tree from a genuinely broken one without second-guessing the
// scanner.
type Kind uint8

const (
	KindUnknown Kind = iota
	KindFile
	KindDir
	KindSymlink
	KindBrokenSymlink
	KindExternalSymlink
	KindSocket
	KindFIFO
	KindDevice
	KindCharDevice
)

// String returns the stable lower-case name used in --json output.
func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDir:
		return "dir"
	case KindSymlink:
		return "symlink"
	case KindBrokenSymlink:
		return "broken-symlink"
	case KindExternalSymlink:
		return "external-symlink"
	case KindSocket:
		return "socket"
	case KindFIFO:
		return "fifo"
	case KindDevice:
		return "device"
	case KindCharDevice:
		return "char-device"
	default:
		return "unknown"
	}
}

// KindOf classifies a mode without any syscall. Note that ModeSymlink only
// tells us that something is a link, never whether its target exists.
func KindOf(m fs.FileMode) Kind {
	switch {
	case m&fs.ModeSymlink != 0:
		return KindSymlink
	case m.IsDir():
		return KindDir
	case m&fs.ModeSocket != 0:
		return KindSocket
	case m&fs.ModeNamedPipe != 0:
		return KindFIFO
	case m&fs.ModeDevice != 0 && m&fs.ModeCharDevice != 0:
		return KindCharDevice
	case m&fs.ModeDevice != 0:
		return KindDevice
	case m.IsRegular():
		return KindFile
	default:
		return KindUnknown
	}
}

// Needs is a bitmask of the metadata a renderer intends to use. The scanner
// uses it to avoid stat calls that no one will read, which is what keeps the
// default listing comparable to ls on cold caches.
type Needs uint16

const (
	NeedSize Needs = 1 << iota
	NeedMode
	NeedMtime
	NeedOwner
	NeedBlocks
	NeedLink // resolve symlink targets and their kind
)

// Any reports whether n and x share at least one bit.
func (n Needs) Any(x Needs) bool { return n&x != 0 }

// Meta is populated by the scanner. A field is only meaningful when the
// corresponding bit is set in Entry.Has.
type Meta struct {
	Size      int64
	Mode      fs.FileMode
	ModTime   time.Time
	Atime     time.Time
	Ctime     time.Time
	BirthTime time.Time
	Nlink     uint32
	UID       uint32
	GID       uint32
	Dev       uint64
	Ino       uint64
	Blocks    int64 // allocated 512-byte blocks, -1 when unknown
	LinkTo    string
}

// Entry is one row of a scan. Rel is the slash-separated path relative to the
// snapshot root and is unique within a snapshot; Parent indexes into
// Snapshot.Entries (-1 for direct children of the root).
type Entry struct {
	Name   string
	Rel    string
	Parent int32
	Depth  uint8
	Kind   Kind
	Last   bool // last child of its parent; used by tree renderers
	// Unscanned marks a directory whose contents are unknown, not empty:
	// either it sits at the scan depth limit or it could not be read.
	Unscanned bool
	// Deleted marks a synthesized row for a path git reports as removed.
	Deleted bool
	Meta    Meta
	Has     Needs
	Err     error
}

// Size returns the entry size when known, or 0.
func (e *Entry) Size() int64 {
	if e.Has&NeedSize != 0 {
		return e.Meta.Size
	}
	return 0
}

// Warning is a non-fatal problem encountered while scanning. Warnings are
// reported once on stderr and never abort a listing.
type Warning struct {
	Path string
	Op   string
	Err  error
}

func (w Warning) String() string {
	if w.Path == "" {
		return fmt.Sprintf("%s: %v", w.Op, w.Err)
	}
	return fmt.Sprintf("%s: %s: %v", w.Op, w.Path, w.Err)
}

// Snapshot is the immutable result of scanning one root.
type Snapshot struct {
	Root      string
	Entries   []Entry
	Warns     []Warning
	WarnCount int // total warnings, including those beyond the stored cap
	Truncated bool
	IsFile    bool // the target was a file, not a directory
}

// AddWarn records a warning, keeping the slice bounded so that a scan of an
// unreadable tree cannot grow without limit.
func (s *Snapshot) AddWarn(w Warning) {
	s.WarnCount++
	if len(s.Warns) < maxWarnings {
		s.Warns = append(s.Warns, w)
	}
}

const maxWarnings = 100

// Counts returns the number of directories and non-directories in the
// snapshot (excluding none: every entry is counted once).
func (s *Snapshot) Counts() (dirs, files int) {
	for i := range s.Entries {
		if s.Entries[i].Kind == KindDir {
			dirs++
		} else {
			files++
		}
	}
	return dirs, files
}

// Dirs is the number of directories in the snapshot.
func (s *Snapshot) Dirs() int {
	d, _ := s.Counts()
	return d
}

// Files is the number of non-directory entries in the snapshot.
func (s *Snapshot) Files() int {
	_, f := s.Counts()
	return f
}

// TotalSize is the sum of known sizes. Directory sizes are their inode sizes,
// not recursive totals (that is the usage package's job).
func (s *Snapshot) TotalSize() int64 {
	var n int64
	for i := range s.Entries {
		n += s.Entries[i].Size()
	}
	return n
}

// Totals is an aggregate over an entry's subtree. For a directory it excludes
// the directory's own inode size; for a file it is the file's size.
type Totals struct {
	Size  int64
	Files int
	Dirs  int
}

// Subtree aggregates sizes and counts bottom-up. Because the scanner appends
// every entry after its parent, iterating backwards guarantees children are
// complete before they are folded into their parent.
func (s *Snapshot) Subtree() []Totals {
	t := make([]Totals, len(s.Entries))
	for i := range s.Entries {
		e := &s.Entries[i]
		if e.Kind == KindDir {
			t[i].Dirs = 1
			continue
		}
		t[i].Files = 1
		t[i].Size = e.Size()
	}
	for i := len(s.Entries) - 1; i >= 0; i-- {
		p := s.Entries[i].Parent
		if p < 0 || int(p) >= len(t) {
			continue
		}
		t[p].Size += t[i].Size
		t[p].Files += t[i].Files
		t[p].Dirs += t[i].Dirs
	}
	return t
}

// ApparentSize is the sum of the sizes of non-directory entries.
func (s *Snapshot) ApparentSize() int64 {
	var n int64
	for i := range s.Entries {
		if s.Entries[i].Kind != KindDir {
			n += s.Entries[i].Size()
		}
	}
	return n
}

// Children returns the indices of the direct children of parent (-1 for root
// children) in storage order.
func (s *Snapshot) Children(parent int32) []int32 {
	var out []int32
	for i := range s.Entries {
		if s.Entries[i].Parent == parent {
			out = append(out, int32(i))
		}
	}
	return out
}
