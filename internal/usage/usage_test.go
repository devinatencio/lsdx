package usage

import (
	"context"
	"errors"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

const allNeeds = entry.NeedSize | entry.NeedOwner | entry.NeedBlocks

func ent(name, rel string, parent int32, kind entry.Kind, size int64, last bool) entry.Entry {
	e := entry.Entry{
		Name: name, Rel: rel, Parent: parent, Depth: 1, Kind: kind, Last: last,
		Has:  allNeeds,
		Meta: entry.Meta{Size: size, Nlink: 1, Dev: 1, Ino: uint64(len(rel) + 1), Blocks: size / 512},
	}
	if kind == entry.KindDir {
		e.Meta.Nlink = 2
	}
	if rel == "a/x" || rel == "a/sub/y" || rel == "a/c" || rel == "d" {
		e.Meta.Blocks = 8 // 4 KiB allocated
	}
	return e
}

func snap() *entry.Snapshot {
	return &entry.Snapshot{
		Root: "/data",
		Entries: []entry.Entry{
			ent("a", "a", -1, entry.KindDir, 96, false),
			ent("x", "a/x", 0, entry.KindFile, 100, false),
			ent("sub", "a/sub", 0, entry.KindDir, 96, false),
			ent("y", "a/sub/y", 2, entry.KindFile, 50, true),
			ent("c", "a/c", 0, entry.KindFile, 40, false),
			ent("d", "d", -1, entry.KindFile, 40, false),
			ent("b", "b", -1, entry.KindFile, 25, false),
			ent("link", "link", -1, entry.KindSymlink, 10, true),
		},
	}
}

func TestComputeTotalsAndHardlinks(t *testing.T) {
	s := snap()
	// c and d are the same inode (hardlink).
	s.Entries[4].Meta.Nlink = 2
	s.Entries[4].Meta.Ino = 99
	s.Entries[5].Meta.Nlink = 2
	s.Entries[5].Meta.Ino = 99

	res, err := Compute(context.Background(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 6 || res.Dirs != 2 {
		t.Fatalf("files=%d dirs=%d", res.Files, res.Dirs)
	}
	if res.Total != 225 {
		t.Fatalf("total=%d want 225 (100+50+40 once+25+10)", res.Total)
	}
	if res.Totals[0] != 190 {
		t.Fatalf("a total=%d want 190", res.Totals[0])
	}
	if res.Totals[2] != 50 {
		t.Fatalf("sub total=%d", res.Totals[2])
	}
	if res.Partial {
		t.Fatal("complete scan marked partial")
	}
	if len(res.Largest) != 1 || res.Largest[0].Rel != "a" || res.Largest[0].Size != 190 {
		t.Fatalf("nested directory should be pruned: %+v", res.Largest)
	}
	// d has size 0 after dedupe, so it is not ranked.
	if len(res.LargestF) != 5 {
		t.Fatalf("largest files=%+v", res.LargestF)
	}
	if res.LargestF[0].Rel != "a/x" || res.LargestF[1].Rel != "a/sub/y" {
		t.Fatalf("file order=%+v", res.LargestF)
	}
	// The complete first level is a (190), b (25) and link (10). d is a
	// zero-size duplicate inode, so it contributes nothing to the report.
	if len(res.Roots) != 3 || res.Roots[0].Rel != "a" || !res.Roots[0].Dir || res.Roots[0].Size != 190 || res.Roots[0].Files != 3 {
		t.Fatalf("roots=%+v", res.Roots)
	}
}

func TestComputePrunesNestedDirectories(t *testing.T) {
	s := &entry.Snapshot{Entries: []entry.Entry{
		ent("a", "a", -1, entry.KindDir, 96, false),
		ent("x", "a/x", 0, entry.KindFile, 100, false),
		ent("sub", "a/sub", 0, entry.KindDir, 96, true),
		ent("y", "a/sub/y", 2, entry.KindFile, 80, true),
		ent("b", "b", -1, entry.KindDir, 96, true),
		ent("z", "b/z", 4, entry.KindFile, 50, true),
	}}
	res, err := Compute(context.Background(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Largest) != 2 || res.Largest[0].Rel != "a" || res.Largest[1].Rel != "b" {
		t.Fatalf("pruned ranking=%+v", res.Largest)
	}
	if res.Largest[0].Size != 180 || res.Largest[1].Size != 50 {
		t.Fatalf("sizes=%+v", res.Largest)
	}
	if res.DirRoots != 2 {
		t.Fatalf("dir roots=%d want 2", res.DirRoots)
	}

	nested, err := Compute(context.Background(), s, Options{Nested: true, Top: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(nested.Largest) != 3 || nested.Largest[1].Rel != "a/sub" {
		t.Fatalf("nested ranking=%+v", nested.Largest)
	}
	if !nested.Nested {
		t.Fatal("nested flag not recorded")
	}
}

func TestComputeAllocated(t *testing.T) {
	res, err := Compute(context.Background(), snap(), Options{Allocated: true})
	if err != nil {
		t.Fatal(err)
	}
	// x, y, c, d use 4 KiB each; d dedupes to 0; y is 8 blocks in the fixture.
	if res.Total != 16384 {
		t.Fatalf("allocated total=%d", res.Total)
	}
	if !res.Allocated {
		t.Fatal("allocated flag not recorded")
	}
}

func TestComputeTop(t *testing.T) {
	res, err := Compute(context.Background(), snap(), Options{Top: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Largest) != 1 || len(res.LargestF) != 1 {
		t.Fatalf("largest=%v files=%v", res.Largest, res.LargestF)
	}
}

func TestComputePartial(t *testing.T) {
	s := snap()
	s.Entries[2].Unscanned = true
	res, err := Compute(context.Background(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Partial {
		t.Fatal("unscanned directory should mark partial")
	}
	s.Truncated = true
	res, _ = Compute(context.Background(), s, Options{})
	if !res.Partial {
		t.Fatal("truncated snapshot should mark partial")
	}
}

func TestComputeSkipsDeleted(t *testing.T) {
	s := snap()
	s.Entries = append(s.Entries, entry.Entry{
		Name: "ghost", Rel: "ghost", Parent: -1, Kind: entry.KindFile, Deleted: true,
		Has: allNeeds, Meta: entry.Meta{Size: 999},
	})
	res, err := Compute(context.Background(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 265 || res.Files != 6 {
		t.Fatalf("deleted ghost counted: total=%d files=%d", res.Total, res.Files)
	}
}

func TestComputeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Compute(ctx, snap(), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestComputeEmpty(t *testing.T) {
	res, err := Compute(context.Background(), &entry.Snapshot{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 0 || len(res.Largest) != 0 || len(res.LargestF) != 0 {
		t.Fatalf("res=%+v", res)
	}
}

func TestComputeTieBreak(t *testing.T) {
	s := &entry.Snapshot{Entries: []entry.Entry{
		ent("b", "b", -1, entry.KindFile, 10, true),
		ent("a", "a", -1, entry.KindFile, 10, false),
	}}
	res, err := Compute(context.Background(), s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.LargestF[0].Rel != "a" || res.LargestF[1].Rel != "b" {
		t.Fatalf("tie order=%+v", res.LargestF)
	}
}
