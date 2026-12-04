package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func makeTree(b *testing.B, files int) string {
	b.Helper()
	root := b.TempDir()
	for i := 0; i < files; i++ {
		dir := filepath.Join(root, fmt.Sprintf("d%02d", i%32))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%05d.go", i)), []byte("package x\n"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

func BenchmarkScan1kNoMeta(b *testing.B) {
	root := makeTree(b, 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(context.Background(), Options{Root: root, Recursive: true, Depth: 2}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScan1kFullMeta(b *testing.B) {
	root := makeTree(b, 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(context.Background(), Options{
			Root: root, Recursive: true, Depth: 2,
			Needs: entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink,
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScan1kLargeDir(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 1000; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("file-%05d.txt", i)), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Scan(context.Background(), Options{Root: root, Needs: entry.NeedSize}); err != nil {
			b.Fatal(err)
		}
	}
}
