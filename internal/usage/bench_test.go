package usage

import (
	"context"
	"fmt"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func syntheticSnapshot(files int) *entry.Snapshot {
	snap := &entry.Snapshot{Root: "/bench"}
	dirs := 100
	snap.Entries = make([]entry.Entry, 0, files+dirs+1)
	snap.Entries = append(snap.Entries, entry.Entry{Name: "root", Rel: "root", Parent: -1, Depth: 0, Kind: entry.KindDir})
	parent := int32(0)
	for d := 0; d < dirs; d++ {
		name := fmt.Sprintf("d%03d", d)
		idx := int32(len(snap.Entries))
		snap.Entries = append(snap.Entries, entry.Entry{
			Name: name, Rel: name, Parent: parent, Depth: 1, Kind: entry.KindDir,
			Has: entry.NeedSize, Meta: entry.Meta{Size: 4096},
		})
		for i := 0; i < files/dirs; i++ {
			rel := fmt.Sprintf("%s/f%05d.bin", name, i)
			snap.Entries = append(snap.Entries, entry.Entry{
				Name: fmt.Sprintf("f%05d.bin", i), Rel: rel, Parent: idx, Depth: 2, Kind: entry.KindFile,
				Has: allNeeds,
				Meta: entry.Meta{
					Size: int64(100 + i%900), Nlink: 1,
					Dev: 1, Ino: uint64(len(snap.Entries) + 1), Blocks: 8,
				},
			})
		}
	}
	return snap
}

func BenchmarkCompute100k(b *testing.B) {
	snap := syntheticSnapshot(100_000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := Compute(context.Background(), snap, Options{Top: 10})
		if err != nil {
			b.Fatal(err)
		}
		if res.Files != 100_000 {
			b.Fatalf("files=%d", res.Files)
		}
	}
}
