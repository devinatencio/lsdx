package fs

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/ignore"
)

func rels(snap *entry.Snapshot) []string {
	out := make([]string, len(snap.Entries))
	for i := range snap.Entries {
		out[i] = snap.Entries[i].Rel
	}
	return out
}

func scanFiltered(t *testing.T, root string, opts Options) *entry.Snapshot {
	t.Helper()
	opts.Root = root
	snap, err := Scan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestIgnoreBaseNameAnyDepth(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "keep.txt"), "k", 0o644)
	write(t, filepath.Join(root, "node_modules", "a.js"), "a", 0o644)
	write(t, filepath.Join(root, "src", "node_modules", "b.js"), "b", 0o644)

	snap := scanFiltered(t, root, Options{Recursive: true, Ignore: []string{"node_modules"}})
	want := []string{"keep.txt", "src"}
	if got := rels(snap); !reflect.DeepEqual(got, want) {
		t.Fatalf("rels=%v want %v", got, want)
	}
}

func TestIgnorePathPatternIsRooted(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "build", "main.o"), "x", 0o644)
	write(t, filepath.Join(root, "src", "build", "main.o"), "x", 0o644)

	snap := scanFiltered(t, root, Options{Recursive: true, Ignore: []string{"build/*.o"}})
	want := []string{"build", "src", "src/build", "src/build/main.o"}
	if got := rels(snap); !reflect.DeepEqual(got, want) {
		t.Fatalf("rels=%v want %v", got, want)
	}
}

func TestGitIgnoreNestedOverrides(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".gitignore"), "*.log\nbuild/\n!keep.log\n", 0o644)
	write(t, filepath.Join(root, "sub", ".gitignore"), "!secret.log\n", 0o644)
	write(t, filepath.Join(root, "a.log"), "x", 0o644)
	write(t, filepath.Join(root, "keep.log"), "x", 0o644)
	write(t, filepath.Join(root, "build", "out.txt"), "x", 0o644)
	write(t, filepath.Join(root, "sub", "b.log"), "x", 0o644)
	write(t, filepath.Join(root, "sub", "secret.log"), "x", 0o644)
	write(t, filepath.Join(root, "sub", "build", "out.txt"), "x", 0o644)
	write(t, filepath.Join(root, "sub", "keep.txt"), "x", 0o644)

	snap := scanFiltered(t, root, Options{Recursive: true, GitIgnore: true})
	want := []string{"keep.log", "sub", "sub/keep.txt", "sub/secret.log"}
	if got := rels(snap); !reflect.DeepEqual(got, want) {
		t.Fatalf("rels=%v want %v", got, want)
	}
}

func TestGitIgnoreCannotReincludeInsideExcludedDir(t *testing.T) {
	// git does not descend into an excluded directory, so a negation for a
	// child of that directory has no effect. The scanner must match.
	root := t.TempDir()
	write(t, filepath.Join(root, ".gitignore"), "build/\n!build/keep.txt\n", 0o644)
	write(t, filepath.Join(root, "build", "keep.txt"), "x", 0o644)

	snap := scanFiltered(t, root, Options{Recursive: true, GitIgnore: true})
	if len(snap.Entries) != 0 {
		t.Fatalf("expected an empty listing, got %v", rels(snap))
	}
}

func TestGitIgnoreSymlinkIsNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "rules")
	write(t, outside, "*.txt\n", 0o644)
	symlink(t, outside, filepath.Join(root, ".gitignore"))
	write(t, filepath.Join(root, "a.txt"), "x", 0o644)

	snap := scanFiltered(t, root, Options{GitIgnore: true})
	if got := rels(snap); !reflect.DeepEqual(got, []string{"a.txt"}) {
		t.Fatalf("a symlinked .gitignore must not be followed: %v", got)
	}
}

func TestIgnoreRulesWithPrefix(t *testing.T) {
	// The explorer scans one directory at a time and passes rules whose bases
	// are relative to the explorer root.
	root := t.TempDir()
	write(t, filepath.Join(root, "sub", "a.log"), "x", 0o644)
	write(t, filepath.Join(root, "sub", "keep.txt"), "x", 0o644)

	rules, err := ignore.Root([]string{"*.log"})
	if err != nil {
		t.Fatal(err)
	}
	snap := scanFiltered(t, filepath.Join(root, "sub"), Options{
		Depth:      1,
		Rules:      rules,
		RulePrefix: "sub",
	})
	want := []string{"keep.txt"}
	if got := rels(snap); !reflect.DeepEqual(got, want) {
		t.Fatalf("rels=%v want %v", got, want)
	}
}

func TestOnlyDirsAndFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "file.txt"), "x", 0o644)
	mkdir(t, filepath.Join(root, "dir"))

	if got := rels(scanFiltered(t, root, Options{Only: OnlyDirs})); !reflect.DeepEqual(got, []string{"dir"}) {
		t.Fatalf("dirs-only=%v", got)
	}
	if got := rels(scanFiltered(t, root, Options{Only: OnlyFiles})); !reflect.DeepEqual(got, []string{"file.txt"}) {
		t.Fatalf("files-only=%v", got)
	}
}

func TestInvalidIgnorePattern(t *testing.T) {
	root := t.TempDir()
	if _, err := Scan(context.Background(), Options{Root: root, Ignore: []string{"["}}); err == nil {
		t.Fatal("malformed ignore pattern should fail the scan")
	}
}

func TestParseOnly(t *testing.T) {
	for in, want := range map[string]Only{"": OnlyAll, "all": OnlyAll, "dirs": OnlyDirs, "files": OnlyFiles} {
		got, err := ParseOnly(in)
		if err != nil || got != want {
			t.Fatalf("ParseOnly(%q)=%v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseOnly("symlinks"); err == nil {
		t.Fatal("unknown --only value accepted")
	}
}
