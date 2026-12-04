package render

import (
	"fmt"
	"io"
	"io/fs"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
)

func synthetic(n int) *entry.Snapshot {
	snap := &entry.Snapshot{Root: "/bench"}
	snap.Entries = make([]entry.Entry, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("file-%06d.go", i)
		kind := entry.KindFile
		if i%16 == 0 {
			name = fmt.Sprintf("dir-%05d", i)
			kind = entry.KindDir
		}
		e := entry.Entry{
			Name: name, Rel: name, Parent: -1, Depth: 1, Kind: kind,
			Has: allNeeds,
			Meta: entry.Meta{
				Size: int64(i) * 1024, Mode: 0o644, ModTime: testTime,
				Nlink: 1, UID: 1000, GID: 1000,
			},
		}
		if kind == entry.KindDir {
			e.Meta.Mode = 0o755 | fs.ModeDir
		}
		snap.Entries = append(snap.Entries, e)
	}
	return snap
}

func benchOptions(tb testing.TB, width int) Options {
	tb.Helper()
	th, err := theme.Get(theme.Default)
	if err != nil {
		tb.Fatal(err)
	}
	return Options{
		Width:     width,
		Style:     theme.NewStyle(th, theme.TrueColor, true),
		Now:       testTime,
		UserName:  func(uint32) string { return "dev" },
		GroupName: func(uint32) string { return "staff" },
	}
}

func BenchmarkGrid100k(b *testing.B) {
	snap := synthetic(100_000)
	o := benchOptions(b, 120)
	r, _ := Get("grid")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(io.Discard, snap, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLong10k(b *testing.B) {
	snap := synthetic(10_000)
	o := benchOptions(b, 120)
	r, _ := Get("long")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(io.Discard, snap, o); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTree100k(b *testing.B) {
	snap := synthetic(100_000)
	o := benchOptions(b, 120)
	r, _ := Get("tree")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(io.Discard, snap, o); err != nil {
			b.Fatal(err)
		}
	}
}
