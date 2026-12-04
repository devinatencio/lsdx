//go:build linux || darwin

package fs

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

// TestFstatatMatchesLstat verifies the fast path against the authoritative
// os.Lstat result for every entry type, including a symlink (which must not be
// followed) and a directory.
func TestFstatatMatchesLstat(t *testing.T) {
	if !hasFstatat {
		t.Skip("fstatat not used on this platform")
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "plain.txt"), "hello", 0o644)
	write(t, filepath.Join(root, "run.sh"), "#!/bin/sh\n", 0o755)
	mkdir(t, filepath.Join(root, "dir"))
	symlink(t, "plain.txt", filepath.Join(root, "link"))

	snap, err := Scan(context.Background(), Options{
		Root: root,
		Needs: entry.NeedSize | entry.NeedMode | entry.NeedMtime |
			entry.NeedOwner | entry.NeedBlocks | entry.NeedLink,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 4 {
		t.Fatalf("entries=%d", len(snap.Entries))
	}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		info, err := os.Lstat(filepath.Join(root, e.Name))
		if err != nil {
			t.Fatal(err)
		}
		if e.Meta.Size != info.Size() {
			t.Errorf("%s size=%d want %d", e.Name, e.Meta.Size, info.Size())
		}
		if e.Meta.Mode != info.Mode() {
			t.Errorf("%s mode=%v want %v", e.Name, e.Meta.Mode, info.Mode())
		}
		if !e.Meta.ModTime.Equal(info.ModTime()) {
			t.Errorf("%s mtime=%v want %v", e.Name, e.Meta.ModTime, info.ModTime())
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			t.Fatalf("%s: no syscall stat", e.Name)
		}
		if e.Meta.UID != st.Uid || e.Meta.GID != st.Gid {
			t.Errorf("%s uid/gid=%d/%d want %d/%d", e.Name, e.Meta.UID, e.Meta.GID, st.Uid, st.Gid)
		}
		if e.Meta.Nlink != uint32(st.Nlink) {
			t.Errorf("%s nlink=%d want %d", e.Name, e.Meta.Nlink, st.Nlink)
		}
		if e.Meta.Dev != uint64(st.Dev) || e.Meta.Ino != st.Ino {
			t.Errorf("%s dev/ino=%d/%d want %d/%d", e.Name, e.Meta.Dev, e.Meta.Ino, st.Dev, st.Ino)
		}
		if e.Has&entry.NeedBlocks != 0 && e.Meta.Blocks != st.Blocks {
			t.Errorf("%s blocks=%d want %d", e.Name, e.Meta.Blocks, st.Blocks)
		}
		switch e.Name {
		case "run.sh":
			if e.Meta.Mode&0o111 == 0 || e.Kind != entry.KindFile {
				t.Errorf("executable mode/kind wrong: %v %v", e.Meta.Mode, e.Kind)
			}
		case "dir":
			if e.Kind != entry.KindDir || !e.Meta.Mode.IsDir() {
				t.Errorf("dir kind/mode wrong: %v %v", e.Kind, e.Meta.Mode)
			}
		case "link":
			if e.Kind != entry.KindSymlink || e.Meta.LinkTo != "plain.txt" {
				t.Errorf("link kind/target wrong: %v %q", e.Kind, e.Meta.LinkTo)
			}
		}
	}
}

func TestFileModeFromStat(t *testing.T) {
	for _, tc := range []struct {
		mode uint32
		dir  bool
		link bool
		sock bool
		fifo bool
		dev  bool
		char bool
		set  uint32
	}{
		{0o100644, false, false, false, false, false, false, 0},
		{0o040755, true, false, false, false, false, false, 0},
		{0o120777, false, true, false, false, false, false, 0},
		{0o140600, false, false, true, false, false, false, 0},
		{0o010600, false, false, false, true, false, false, 0},
		{0o060600, false, false, false, false, true, false, 0},
		{0o020600, false, false, false, false, true, true, 0},
		{0o104755, false, false, false, false, false, false, 0o4000},
		{0o102755, false, false, false, false, false, false, 0o2000},
		{0o041777, true, false, false, false, false, false, 0o1000},
	} {
		m := fileModeFromStat(tc.mode)
		if m.IsDir() != tc.dir || m&fs.ModeSymlink != 0 != tc.link ||
			m&fs.ModeSocket != 0 != tc.sock || m&fs.ModeNamedPipe != 0 != tc.fifo ||
			m&fs.ModeDevice != 0 != tc.dev || m&fs.ModeCharDevice != 0 != tc.char {
			t.Errorf("mode %o -> %v type mismatch", tc.mode, m)
		}
		if tc.set == 0o4000 && m&fs.ModeSetuid == 0 {
			t.Errorf("mode %o lost setuid: %v", tc.mode, m)
		}
		if tc.set == 0o2000 && m&fs.ModeSetgid == 0 {
			t.Errorf("mode %o lost setgid: %v", tc.mode, m)
		}
		if tc.set == 0o1000 && m&fs.ModeSticky == 0 {
			t.Errorf("mode %o lost sticky: %v", tc.mode, m)
		}
		if m.Perm() != fs.FileMode(tc.mode&0o777) {
			t.Errorf("mode %o perms=%o", tc.mode, m.Perm())
		}
	}
}
