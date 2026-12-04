package gitx

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkParseStatus1k(b *testing.B) {
	var sb strings.Builder
	for _, rec := range []string{
		"# branch.oid 0123456789abcdef",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +1 -0",
	} {
		sb.WriteString(rec)
		sb.WriteByte(0)
	}
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, "1 .M N... 100644 100644 100644 aaa bbb dir/file-%04d.go", i)
		sb.WriteByte(0)
	}
	data := []byte(sb.String())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		info, statuses, err := parseStatus(data)
		if err != nil || info.branch != "main" || len(statuses) != 1000 {
			b.Fatalf("parse failed: %v %d", err, len(statuses))
		}
	}
}

func BenchmarkCollectSmallRepo(b *testing.B) {
	if _, err := exec.LookPath("git"); err != nil {
		b.Skip("git not installed")
	}
	dir := b.TempDir()
	git := func(args ...string) {
		b.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("config", "user.email", "bench@example.com")
	git("config", "user.name", "Bench")
	for i := 0; i < 20; i++ {
		name := fmt.Sprintf("file-%02d.go", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package x\n"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "init")
	if err := os.WriteFile(filepath.Join(dir, "file-00.go"), []byte("package x // changed\n"), 0o644); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := New() // fresh provider: measures a full rev-parse + status cycle
		if _, err := p.Collect(context.Background(), dir); err != nil {
			b.Fatal(err)
		}
	}
}
