package gitx

import (
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func mk(name, rel string, parent int32, depth int, kind entry.Kind, last bool) entry.Entry {
	return entry.Entry{
		Name: name, Rel: rel, Parent: parent, Depth: uint8(depth), Kind: kind, Last: last,
		Has: entry.NeedSize, Meta: entry.Meta{Size: 10},
	}
}

func applySnap() *entry.Snapshot {
	return &entry.Snapshot{
		Root: "/repo",
		Entries: []entry.Entry{
			mk("README.md", "README.md", -1, 1, entry.KindFile, false),
			mk("src", "src", -1, 1, entry.KindDir, true),
			mk("hello.go", "src/hello.go", 1, 2, entry.KindFile, true),
		},
	}
}

func indexByRel(snap *entry.Snapshot) map[string]entry.Entry {
	m := map[string]entry.Entry{}
	for _, e := range snap.Entries {
		m[e.Rel] = e
	}
	return m
}

func TestApplyStatesAndGhosts(t *testing.T) {
	snap := applySnap()
	res := &Result{
		Repo: Repo{Root: "/repo", Branch: "main"},
		Status: map[string]Code{
			"src/hello.go":  {X: '.', Y: 'M'},
			"src/gone.go":   {X: '.', Y: 'D'},
			"gone-root.txt": {X: 'D', Y: '.'},
		},
	}
	v := Apply(snap, res, entry.Sort{Key: entry.SortName}, true)

	if v.State(&entry.Entry{Rel: "src/hello.go"}) != Modified {
		t.Fatalf("file state=%v", v.State(&entry.Entry{Rel: "src/hello.go"}))
	}
	if v.State(&entry.Entry{Rel: "src", Kind: entry.KindDir}) != Modified {
		t.Fatalf("dir aggregate=%v", v.State(&entry.Entry{Rel: "src", Kind: entry.KindDir}))
	}
	if v.State(&entry.Entry{Rel: "README.md"}) != Clean {
		t.Fatalf("clean file=%v", v.State(&entry.Entry{Rel: "README.md"}))
	}

	byRel := indexByRel(snap)
	for _, rel := range []string{"src/gone.go", "gone-root.txt"} {
		e, ok := byRel[rel]
		if !ok {
			t.Fatalf("ghost %q missing: %v", rel, rels(snap))
		}
		if !e.Deleted || e.Kind != entry.KindFile {
			t.Fatalf("ghost %q = %+v", rel, e)
		}
		if v.State(&e) != Deleted {
			t.Fatalf("ghost state=%v", v.State(&e))
		}
	}

	wantOrder := []string{"gone-root.txt", "README.md", "src", "src/gone.go", "src/hello.go"}
	got := rels(snap)
	for i := range wantOrder {
		if got[i] != wantOrder[i] {
			t.Fatalf("order=%v want %v", got, wantOrder)
		}
	}
	// Parent/Depth/Last must be consistent after insertion.
	if e := byRel["src"]; e.Parent != -1 || !e.Last || e.Depth != 1 {
		t.Fatalf("src=%+v", e)
	}
	if e := byRel["src/gone.go"]; e.Parent != int32(indexOf(snap, "src")) || e.Depth != 2 || e.Last {
		t.Fatalf("ghost child=%+v", e)
	}
	if e := byRel["src/hello.go"]; !e.Last {
		t.Fatalf("hello.go should be last: %+v", e)
	}
}

func TestApplyPrefixFiltersOutside(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/repo/src",
		Entries: []entry.Entry{
			mk("hello.go", "hello.go", -1, 1, entry.KindFile, true),
		},
	}
	res := &Result{
		Repo: Repo{Root: "/repo", Prefix: "src"},
		Status: map[string]Code{
			"src/hello.go": {X: '.', Y: 'M'},
			"README.md":    {X: '.', Y: 'M'}, // outside the listing
			"src/gone.go":  {X: '.', Y: 'D'}, // ghost inside
			"other/gone":   {X: '.', Y: 'D'}, // ghost outside
		},
	}
	v := Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	if v.State(&entry.Entry{Rel: "hello.go"}) != Modified {
		t.Fatal("file state not mapped")
	}
	if _, ok := indexByRel(snap)["README.md"]; ok {
		t.Fatal("outside file leaked")
	}
	byRel := indexByRel(snap)
	if _, ok := byRel["gone.go"]; !ok {
		t.Fatalf("ghost inside missing: %v", rels(snap))
	}
	if _, ok := byRel["other/gone"]; ok {
		t.Fatal("outside ghost leaked")
	}
}

func TestApplyHiddenGhost(t *testing.T) {
	snap := applySnap()
	res := &Result{
		Repo:   Repo{Root: "/repo"},
		Status: map[string]Code{".secret": {X: 'D', Y: '.'}},
	}
	Apply(snap, res, entry.Sort{Key: entry.SortName}, false)
	if _, ok := indexByRel(snap)[".secret"]; ok {
		t.Fatal("hidden ghost should be skipped without --all")
	}

	snap = applySnap()
	Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	if _, ok := indexByRel(snap)[".secret"]; !ok {
		t.Fatal("hidden ghost should appear with --all")
	}
}

func TestApplySkipsUnscannedParent(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/repo",
		Entries: []entry.Entry{
			mk("vendor", "vendor", -1, 1, entry.KindDir, true),
		},
	}
	snap.Entries[0].Unscanned = true
	res := &Result{
		Repo:   Repo{Root: "/repo"},
		Status: map[string]Code{"vendor/gone.go": {X: 'D', Y: '.'}},
	}
	Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	if len(snap.Entries) != 1 {
		t.Fatalf("ghost inserted into unscanned dir: %v", rels(snap))
	}
}

func TestApplyFileTargetNoGhost(t *testing.T) {
	snap := &entry.Snapshot{
		Root:    "/repo",
		IsFile:  true,
		Entries: []entry.Entry{mk("solo.go", "solo.go", -1, 1, entry.KindFile, true)},
	}
	res := &Result{
		Repo:   Repo{Root: "/repo"},
		Status: map[string]Code{"solo.go": {X: '.', Y: 'D'}},
	}
	v := Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	if len(snap.Entries) != 1 {
		t.Fatalf("file target gained a ghost: %v", rels(snap))
	}
	if v.State(&snap.Entries[0]) != Deleted {
		t.Fatal("file target should be marked deleted")
	}
}

func TestApplyUntrackedDirectory(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/repo",
		Entries: []entry.Entry{
			mk("newdir", "newdir", -1, 1, entry.KindDir, false),
			mk("a.txt", "newdir/a.txt", 0, 2, entry.KindFile, true),
			mk("sub", "newdir/sub", 0, 2, entry.KindDir, false),
			mk("b.txt", "newdir/sub/b.txt", 2, 3, entry.KindFile, true),
		},
	}
	// git collapses wholly untracked directories into one record with a slash.
	res := &Result{
		Repo:   Repo{Root: "/repo"},
		Status: map[string]Code{"newdir/": {Untracked: true}},
	}
	v := Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	for _, rel := range []string{"newdir", "newdir/a.txt", "newdir/sub/b.txt"} {
		if got := v.State(&entry.Entry{Rel: rel}); got != Untracked {
			t.Errorf("%s state=%v want untracked", rel, got)
		}
	}
}

func TestApplyConflictAggregates(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/repo",
		Entries: []entry.Entry{
			mk("src", "src", -1, 1, entry.KindDir, false),
			mk("sub", "src/sub", 0, 2, entry.KindDir, true),
		},
	}
	res := &Result{
		Repo:   Repo{Root: "/repo"},
		Status: map[string]Code{"src/sub/x.go": {Unmerged: true}},
	}
	v := Apply(snap, res, entry.Sort{Key: entry.SortName}, true)
	if v.State(&entry.Entry{Rel: "src", Kind: entry.KindDir}) != Conflict ||
		v.State(&entry.Entry{Rel: "src/sub", Kind: entry.KindDir}) != Conflict {
		t.Fatalf("conflict did not aggregate: %+v", v.states)
	}
}

func TestApplyNil(t *testing.T) {
	snap := applySnap()
	before := rels(snap)
	v := Apply(snap, nil, entry.Sort{Key: entry.SortName}, true)
	if v == nil || v.State(&entry.Entry{Rel: "src"}) != Clean {
		t.Fatal("nil result should be a clean view")
	}
	after := rels(snap)
	if len(before) != len(after) {
		t.Fatal("nil result changed the snapshot")
	}
}

func rels(snap *entry.Snapshot) []string {
	out := make([]string, len(snap.Entries))
	for i := range snap.Entries {
		out[i] = snap.Entries[i].Rel
	}
	return out
}

func indexOf(snap *entry.Snapshot, rel string) int {
	for i := range snap.Entries {
		if snap.Entries[i].Rel == rel {
			return i
		}
	}
	return -1
}
