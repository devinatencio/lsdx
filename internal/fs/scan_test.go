package fs

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func write(t *testing.T, path, data string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func names(snap *entry.Snapshot) []string {
	out := make([]string, len(snap.Entries))
	for i := range snap.Entries {
		out[i] = snap.Entries[i].Name
	}
	return out
}

func find(t *testing.T, snap *entry.Snapshot, name string) *entry.Entry {
	t.Helper()
	for i := range snap.Entries {
		if snap.Entries[i].Name == name {
			return &snap.Entries[i]
		}
	}
	t.Fatalf("entry %q not found in %v", name, names(snap))
	return nil
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), "abc", 0o644)
	write(t, filepath.Join(root, ".hidden"), "x", 0o644)
	write(t, filepath.Join(root, "dir", "inner.go"), "package x\n", 0o644)
	write(t, filepath.Join(root, "dir", "sub", "deep.txt"), "deep", 0o644)
	symlink(t, "a.txt", filepath.Join(root, "link"))
	symlink(t, "missing", filepath.Join(root, "dead"))
	symlink(t, "/", filepath.Join(root, "outside"))
	write(t, filepath.Join(root, ".git", "config"), "[core]\n", 0o644)
	return root
}

func TestScanBasic(t *testing.T) {
	root := fixture(t)
	snap, err := Scan(context.Background(), Options{
		Root:  root,
		Needs: entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.txt", "dead", "dir", "link", "outside"}
	if got := names(snap); !reflect.DeepEqual(got, want) {
		t.Fatalf("names=%v want %v", got, want)
	}
	if e := find(t, snap, "a.txt"); e.Kind != entry.KindFile || e.Size() != 3 {
		t.Fatalf("a.txt: kind=%v size=%d", e.Kind, e.Size())
	}
	if e := find(t, snap, "link"); e.Kind != entry.KindSymlink || e.Meta.LinkTo != "a.txt" {
		t.Fatalf("link: kind=%v target=%q", e.Kind, e.Meta.LinkTo)
	}
	if e := find(t, snap, "dead"); e.Kind != entry.KindBrokenSymlink || e.Meta.LinkTo != "missing" {
		t.Fatalf("dead: kind=%v target=%q", e.Kind, e.Meta.LinkTo)
	}
	if e := find(t, snap, "outside"); e.Kind != entry.KindExternalSymlink {
		t.Fatalf("outside: kind=%v", e.Kind)
	}
	if e := find(t, snap, "dir"); e.Kind != entry.KindDir {
		t.Fatalf("dir: kind=%v", e.Kind)
	}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Has&entry.NeedOwner == 0 || e.Meta.Nlink == 0 {
			t.Fatalf("%s: owner/nlink not populated (has=%b)", e.Name, e.Has)
		}
		if e.Has&entry.NeedMode == 0 || e.Meta.Mode == 0 {
			t.Fatalf("%s: mode not populated", e.Name)
		}
	}
}

func TestScanAll(t *testing.T) {
	root := fixture(t)
	snap, err := Scan(context.Background(), Options{Root: root, All: true, Recursive: true, Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if find(t, snap, ".hidden").Kind != entry.KindFile {
		t.Fatal(".hidden missing")
	}
	if find(t, snap, ".git").Kind != entry.KindDir {
		t.Fatal(".git missing")
	}
	if got := names(snap)[0]; got != ".git" {
		t.Fatalf("dot entries should sort first, got %q", got)
	}
}

func TestNeedsGating(t *testing.T) {
	root := fixture(t)
	for _, needs := range []entry.Needs{0, entry.NeedSize, entry.NeedSize | entry.NeedMode} {
		snap, err := Scan(context.Background(), Options{Root: root, Needs: needs})
		if err != nil {
			t.Fatal(err)
		}
		for i := range snap.Entries {
			if snap.Entries[i].Has != needs {
				t.Fatalf("needs=%b: %s has=%b", needs, snap.Entries[i].Name, snap.Entries[i].Has)
			}
		}
	}
}

func TestRecursiveDepth(t *testing.T) {
	root := fixture(t)
	base := Options{Root: root, Recursive: true, Needs: entry.NeedSize}

	for _, tc := range []struct {
		depth int
		want  []string
	}{
		{1, []string{"a.txt", "dead", "dir", "link", "outside"}},
		{2, []string{"a.txt", "dead", "dir", "inner.go", "sub", "link", "outside"}},
		{3, []string{"a.txt", "dead", "dir", "inner.go", "sub", "deep.txt", "link", "outside"}},
	} {
		opts := base
		opts.Depth = tc.depth
		snap, err := Scan(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := names(snap); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("depth=%d names=%v want %v", tc.depth, got, tc.want)
		}
	}

	snap, err := Scan(context.Background(), base) // depth 0 = unlimited
	if err != nil {
		t.Fatal(err)
	}
	if find(t, snap, "deep.txt").Depth != 3 {
		t.Fatalf("deep.txt depth=%d", find(t, snap, "deep.txt").Depth)
	}

	dir := find(t, snap, "dir")
	if dir.Last {
		t.Fatal("dir should not be last root child")
	}
	if e := find(t, snap, "outside"); !e.Last {
		t.Fatal("outside should be the last root child")
	}
	if e := find(t, snap, "inner.go"); e.Parent != int32(indexOf(snap, "dir")) {
		t.Fatalf("inner.go parent=%d want %d", e.Parent, indexOf(snap, "dir"))
	}
}

func indexOf(snap *entry.Snapshot, name string) int {
	for i := range snap.Entries {
		if snap.Entries[i].Name == name {
			return i
		}
	}
	return -1
}

func TestMaxEntriesTruncates(t *testing.T) {
	root := fixture(t)
	snap, err := Scan(context.Background(), Options{Root: root, MaxEntries: 2, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 2 || !snap.Truncated {
		t.Fatalf("len=%d truncated=%v", len(snap.Entries), snap.Truncated)
	}
}

func TestSymlinksAreNotFollowed(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "real", "file.txt"), "x", 0o644)
	symlink(t, "real", filepath.Join(root, "alias"))
	symlink(t, ".", filepath.Join(root, "loop"))
	symlink(t, "..", filepath.Join(root, "real", "up"))

	snap, err := Scan(context.Background(), Options{Root: root, Recursive: true, Needs: entry.NeedLink})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range snap.Entries {
		if e.Name == "file.txt" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("file visited %d times, symlink traversal is following links: %v", count, names(snap))
	}
	if e := find(t, snap, "loop"); e.Kind != entry.KindSymlink {
		t.Fatalf("loop kind=%v", e.Kind)
	}
}

func TestPermissionErrorIsWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read anything")
	}
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	mkdir(t, secret)
	write(t, filepath.Join(secret, "file.txt"), "x", 0o644)
	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o755) })

	snap, err := Scan(context.Background(), Options{Root: root, Recursive: true})
	if err != nil {
		t.Fatalf("permission error must not abort: %v", err)
	}
	if len(snap.Warns) == 0 {
		t.Fatal("expected a warning for the unreadable directory")
	}
	secretEntry := find(t, snap, "secret")
	if secretEntry.Kind != entry.KindDir {
		t.Fatal("secret should still be listed")
	}
	if !secretEntry.Unscanned {
		t.Fatal("an unreadable directory must be marked unscanned, not empty")
	}
}

func TestCancellation(t *testing.T) {
	root := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Scan(ctx, Options{Root: root, Recursive: true})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
}

func TestSingleFile(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "solo.sh")
	write(t, p, "#!/bin/sh\n", 0o755)
	snap, err := Scan(context.Background(), Options{Root: p, Needs: entry.NeedSize | entry.NeedMode})
	if err != nil {
		t.Fatal(err)
	}
	if !snap.IsFile || len(snap.Entries) != 1 {
		t.Fatalf("isFile=%v len=%d", snap.IsFile, len(snap.Entries))
	}
	e := snap.Entries[0]
	if e.Name != "solo.sh" || e.Size() != 10 || e.Meta.Mode&0o111 == 0 {
		t.Fatalf("entry=%+v", e)
	}
}

func TestIgnorePatterns(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "keep.txt"), "x", 0o644)
	write(t, filepath.Join(root, "skip.log"), "x", 0o644)
	snap, err := Scan(context.Background(), Options{Root: root, Ignore: []string{"*.log"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(snap); !reflect.DeepEqual(got, []string{"keep.txt"}) {
		t.Fatalf("names=%v", got)
	}
}

func TestDeterministicAcrossWorkers(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 300; i++ {
		write(t, filepath.Join(root, "d", string(rune('a'+i%26)), "f"+itoa(i)+".txt"), "x", 0o644)
	}
	var first []string
	for _, w := range []int{1, 2, 3, 8} {
		snap, err := Scan(context.Background(), Options{Root: root, Recursive: true, Needs: entry.NeedSize, Workers: w})
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(snap.Entries))
		for i := range snap.Entries {
			got[i] = snap.Entries[i].Rel
		}
		if first == nil {
			first = got
			continue
		}
		if !reflect.DeepEqual(first, got) {
			t.Fatalf("workers=%d changed order", w)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestEscapesRoot(t *testing.T) {
	for _, tc := range []struct {
		link, target string
		want         bool
	}{
		{"a", "b", false},
		{"a", "../b", true},
		{"dir/a", "../b", false},
		{"dir/a", "../../b", true},
		{"a", "/etc/passwd", true},
		{"a", "..", true},
	} {
		if got := escapesRoot(tc.link, tc.target); got != tc.want {
			t.Errorf("escapesRoot(%q,%q)=%v want %v", tc.link, tc.target, got, tc.want)
		}
	}
}

func TestUnreadableRootIsError(t *testing.T) {
	_, err := Scan(context.Background(), Options{Root: filepath.Join(t.TempDir(), "nope")})
	if err == nil {
		t.Fatal("expected error for missing root")
	}
}

func TestSortInsideScan(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"c", "a", "b"} {
		write(t, filepath.Join(root, n), "", 0o644)
	}
	snap, err := Scan(context.Background(), Options{Root: root, Sort: entry.Sort{Key: entry.SortName}})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(snap); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("names=%v", got)
	}
	// With sorting disabled the readdir order is preserved; reversing the
	// slice must produce exactly the mirror image, whatever that order is.
	raw, err := Scan(context.Background(), Options{Root: root, Sort: entry.Sort{Key: entry.SortNone}})
	if err != nil {
		t.Fatal(err)
	}
	rev, err := Scan(context.Background(), Options{Root: root, Sort: entry.Sort{Key: entry.SortNone, Reverse: true}})
	if err != nil {
		t.Fatal(err)
	}
	rawNames, revNames := names(raw), names(rev)
	for i := range rawNames {
		if revNames[i] != rawNames[len(rawNames)-1-i] {
			t.Fatalf("reverse raw order=%v, forward=%v", revNames, rawNames)
		}
	}
}

func TestNamesWithNewlinesAndSpaces(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"with space.txt", "new\nline.txt", "unicode-π.txt"} {
		write(t, filepath.Join(root, n), "x", 0o644)
	}
	snap, err := Scan(context.Background(), Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	got := names(snap)
	sort.Strings(got)
	if len(got) != 3 {
		t.Fatalf("names=%v", got)
	}
	if !strings.Contains(strings.Join(got, "|"), "new\nline.txt") {
		t.Fatalf("newline name lost: %v", got)
	}
}

func TestUnscannedDirectories(t *testing.T) {
	root := fixture(t)
	snap, err := Scan(context.Background(), Options{Root: root, Recursive: true, Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if e := find(t, snap, "dir"); !e.Unscanned {
		t.Fatal("dir at the depth limit should be marked unscanned")
	}
	snap, err = Scan(context.Background(), Options{Root: root, Recursive: true, Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if e := find(t, snap, "dir"); e.Unscanned {
		t.Fatal("dir should be expanded at depth 2")
	}
	if e := find(t, snap, "sub"); !e.Unscanned {
		t.Fatal("sub at the depth limit should be marked unscanned")
	}
}

func TestProgressCallback(t *testing.T) {
	root := fixture(t)
	var calls int
	var last int
	snap, err := Scan(context.Background(), Options{
		Root:      root,
		Recursive: true,
		Progress: func(n int) {
			calls++
			last = n
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 {
		t.Fatal("progress was never called")
	}
	if last != len(snap.Entries) {
		t.Fatalf("final progress=%d entries=%d", last, len(snap.Entries))
	}
}
