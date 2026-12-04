package entry

import (
	"io/fs"
	"reflect"
	"testing"
	"time"
)

func names(es []Entry) []string {
	out := make([]string, len(es))
	for i := range es {
		out[i] = es[i].Name
	}
	return out
}

func fixtures() []Entry {
	return []Entry{
		{Name: "file10", Kind: KindFile},
		{Name: "file2", Kind: KindFile},
		{Name: "File1", Kind: KindFile},
		{Name: "a1", Kind: KindFile},
		{Name: "a01", Kind: KindFile},
		{Name: "a2", Kind: KindFile},
		{Name: "B", Kind: KindFile},
		{Name: "b", Kind: KindFile},
		{Name: "dir", Kind: KindDir},
	}
}

func TestSortNameNatural(t *testing.T) {
	es := fixtures()
	es = es[:8]
	SortEntries(es, Sort{Key: SortName})
	want := []string{"a1", "a01", "a2", "B", "b", "File1", "file2", "file10"}
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSortReverseKeepsTotalOrder(t *testing.T) {
	es := fixtures()
	es = es[:3]
	SortEntries(es, Sort{Key: SortName, Reverse: true})
	want := []string{"file10", "file2", "File1"}
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSortDirsFirst(t *testing.T) {
	es := fixtures()
	SortEntries(es, Sort{Key: SortName, DirsFirst: true})
	if es[0].Name != "dir" {
		t.Fatalf("directory not first: %v", names(es))
	}
	SortEntries(es, Sort{Key: SortName, DirsFirst: true, Reverse: true})
	if es[len(es)-1].Name != "dir" {
		t.Fatalf("directory not last when reversed: %v", names(es))
	}
}

func TestSortNonePreservesOrder(t *testing.T) {
	es := fixtures()
	want := names(es)
	SortEntries(es, Sort{Key: SortNone})
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("order changed: %v", got)
	}
	SortEntries(es, Sort{Key: SortNone, Reverse: true})
	for i := range want {
		if es[i].Name != want[len(want)-1-i] {
			t.Fatalf("reverse failed: %v", names(es))
		}
	}
}

func TestParseSortKeys(t *testing.T) {
	keys, err := ParseSortKeys("type,size")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != SortType || keys[1] != SortSize {
		t.Fatalf("keys=%v", keys)
	}
	for _, in := range []string{"nope", "type,", ""} {
		if _, err := ParseSortKeys(in); err == nil {
			t.Fatalf("%q: expected an error", in)
		}
	}
	if _, err := ParseSortKey("  CTime "); err != nil {
		t.Fatalf("ctime alias rejected: %v", err)
	}
	if _, err := ParseSortKey("birthtime"); err != nil {
		t.Fatalf("birthtime rejected: %v", err)
	}
}

func TestSortMultipleKeys(t *testing.T) {
	es := []Entry{
		{Name: "b", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 10}},
		{Name: "a", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 10}},
		{Name: "c", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 5}},
	}
	SortEntries(es, Sort{Key: SortSize, Keys: []SortKey{SortSize, SortName}})
	want := []string{"c", "a", "b"}
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSortCtimeAndBirthtime(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	es := []Entry{
		{Name: "mid", Kind: KindFile, Meta: Meta{ModTime: base, Ctime: base.Add(2 * time.Hour)}},
		{Name: "old", Kind: KindFile, Meta: Meta{ModTime: base, Ctime: base.Add(1 * time.Hour)}},
		{Name: "new", Kind: KindFile, Meta: Meta{ModTime: base, Ctime: base.Add(3 * time.Hour)}},
	}
	SortEntries(es, Sort{Key: SortCtime})
	if got := names(es); !reflect.DeepEqual(got, []string{"old", "mid", "new"}) {
		t.Fatalf("ctime order=%v", got)
	}

	es = []Entry{
		{Name: "z", Kind: KindFile, Meta: Meta{ModTime: base.Add(3 * time.Hour)}},
		{Name: "a", Kind: KindFile, Meta: Meta{ModTime: base.Add(1 * time.Hour)}},
		{Name: "m", Kind: KindFile, Meta: Meta{ModTime: base.Add(2 * time.Hour)}},
	}
	// No birth time (Linux): fall back to mtime rather than treating all as equal.
	SortEntries(es, Sort{Key: SortBirthtime})
	if got := names(es); !reflect.DeepEqual(got, []string{"a", "m", "z"}) {
		t.Fatalf("birthtime fallback order=%v", got)
	}
}

func TestSortSizeAndTime(t *testing.T) {
	now := time.Now()
	es := []Entry{
		{Name: "big", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 100, ModTime: now.Add(-2 * time.Hour)}},
		{Name: "small", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 10, ModTime: now}},
		{Name: "tie", Kind: KindFile, Has: NeedSize, Meta: Meta{Size: 100, ModTime: now.Add(-time.Hour)}},
	}
	SortEntries(es, Sort{Key: SortSize})
	want := []string{"small", "big", "tie"} // equal sizes fall back to name
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("size sort: got %v want %v", got, want)
	}
	SortEntries(es, Sort{Key: SortTime})
	want = []string{"big", "tie", "small"}
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("time sort: got %v want %v", got, want)
	}
}

func TestSortExtAndType(t *testing.T) {
	es := []Entry{
		{Name: "z.txt", Kind: KindFile},
		{Name: "dir", Kind: KindDir},
		{Name: "a.go", Kind: KindFile},
		{Name: "noext", Kind: KindFile},
	}
	SortEntries(es, Sort{Key: SortExt})
	want := []string{"dir", "noext", "a.go", "z.txt"}
	if got := names(es); !reflect.DeepEqual(got, want) {
		t.Fatalf("ext sort: got %v want %v", got, want)
	}
	SortEntries(es, Sort{Key: SortType})
	if es[len(es)-1].Kind != KindDir {
		t.Fatalf("dirs should sort after files by kind value: %v", names(es))
	}
}

func TestKindOf(t *testing.T) {
	for _, tc := range []struct {
		mode fs.FileMode
		want Kind
	}{
		{0o644, KindFile},
		{fs.ModeDir | 0o755, KindDir},
		{fs.ModeSymlink | 0o777, KindSymlink},
		{fs.ModeSocket | 0o755, KindSocket},
		{fs.ModeNamedPipe | 0o644, KindFIFO},
		{fs.ModeDevice | 0o644, KindDevice},
		{fs.ModeDevice | fs.ModeCharDevice | 0o644, KindCharDevice},
	} {
		if got := KindOf(tc.mode); got != tc.want {
			t.Errorf("KindOf(%v)=%v want %v", tc.mode, got, tc.want)
		}
	}
}

func TestExtOf(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"a.go", "go"},
		{"a.tar.gz", "gz"},
		{"A.PNG", "png"},
		{".gitignore", ""},
		{"Makefile", ""},
		{"trailing.", ""},
	} {
		if got := Ext(tc.in); got != tc.want {
			t.Errorf("Ext(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestSubtreeAggregates(t *testing.T) {
	snap := &Snapshot{Entries: []Entry{
		{Name: "src", Kind: KindDir, Parent: -1, Depth: 1, Has: NeedSize, Meta: Meta{Size: 4096}},
		{Name: "a.go", Kind: KindFile, Parent: 0, Depth: 2, Has: NeedSize, Meta: Meta{Size: 100}},
		{Name: "sub", Kind: KindDir, Parent: 0, Depth: 2, Has: NeedSize, Meta: Meta{Size: 4096}},
		{Name: "b.txt", Kind: KindFile, Parent: 2, Depth: 3, Has: NeedSize, Meta: Meta{Size: 50}},
		{Name: "top.md", Kind: KindFile, Parent: -1, Depth: 1, Has: NeedSize, Meta: Meta{Size: 25}},
	}}
	tot := snap.Subtree()
	if tot[0].Size != 150 || tot[0].Files != 2 || tot[0].Dirs != 2 {
		t.Fatalf("src totals=%+v", tot[0])
	}
	if tot[2].Size != 50 || tot[2].Files != 1 || tot[2].Dirs != 1 {
		t.Fatalf("sub totals=%+v", tot[2])
	}
	if tot[4].Size != 25 || tot[4].Files != 1 || tot[4].Dirs != 0 {
		t.Fatalf("top totals=%+v", tot[4])
	}
	if snap.ApparentSize() != 175 {
		t.Fatalf("apparent size=%d", snap.ApparentSize())
	}
}
