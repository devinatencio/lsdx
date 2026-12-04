package detect

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func benchFixture(b *testing.B, count int, ext string) (*entry.Snapshot, int) {
	b.Helper()
	dir := b.TempDir()
	names := make([]string, count)
	body := []byte("plain text\n")
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("file-%05d%s", i, ext)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			b.Fatal(err)
		}
		names[i] = name
	}
	snap := &entry.Snapshot{Root: dir}
	for _, n := range names {
		snap.Entries = append(snap.Entries, entry.Entry{
			Name: n, Rel: n, Kind: entry.KindFile,
			Has: entry.NeedSize, Meta: entry.Meta{Size: int64(len(body))},
		})
	}
	return snap, count
}

func BenchmarkDetect1kKnownExtensions(b *testing.B) {
	snap, n := benchFixture(b, 1000, ".go")
	opts := Options{ReadContent: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		infos, err := Decorate(context.Background(), snap, opts)
		if err != nil {
			b.Fatal(err)
		}
		if len(infos) != n {
			b.Fatalf("infos=%d", len(infos))
		}
	}
}

func BenchmarkDetect1kUnknownNoMIME(b *testing.B) {
	snap, _ := benchFixture(b, 1000, "")
	opts := Options{ReadContent: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Decorate(context.Background(), snap, opts); err != nil {
			b.Fatal(err)
		}
	}
}
