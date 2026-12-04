package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/gitx"
)

func gitView() *gitx.View {
	return gitx.NewView(gitx.Repo{
		Root:   "/fixture",
		Branch: "main",
		Ahead:  2,
		Behind: 1,
	}, map[string]gitx.State{
		"src":         gitx.Modified,
		"main.go":     gitx.Modified,
		"src/main.go": gitx.Modified,
		"run.sh":      gitx.Clean,
		"src/run.sh":  gitx.Clean,
		"link":        gitx.Untracked,
		"dead":        gitx.Clean,
		"docs":        gitx.Staged,
		"old.go":      gitx.Renamed,
		"legacy.go":   gitx.Deleted,
	})
}

func TestLongGitMarkers(t *testing.T) {
	o := opts(t, 200)
	o.Git = gitView()
	got := render(t, "long", flatSnap(), o)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if lines[0] != "main ↑2 ↓1" {
		t.Fatalf("repo header=%q", lines[0])
	}
	if lines[1] != "" {
		t.Fatalf("expected blank line after header, got %q", lines[1])
	}
	body := strings.Join(lines[2:], "\n")
	for _, want := range []string{"● main.go", "✓ run.sh", "+ link", "✓ dead"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	if !strings.Contains(body, "-rw-r--r-- dev staff 2.0K May  1 10:30 ● main.go") {
		t.Fatalf("marker placement changed:\n%s", body)
	}
}

func TestGridGitMarkers(t *testing.T) {
	o := opts(t, 80)
	o.Git = gitView()
	got := render(t, "grid", flatSnap(), o)
	for _, want := range []string{"main", "●", "✓", "+"} {
		if !strings.Contains(got, want) {
			t.Fatalf("grid missing %q:\n%s", want, got)
		}
	}
	for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if w := displayWidth(line); w > 80 {
			t.Fatalf("line %d wide: %q", w, line)
		}
	}
}

func TestVisualGitMarkerAndHeader(t *testing.T) {
	o := visualOptions(t, 80)
	o.Git = gitView()
	got := render(t, "visual", visualSnap(), o)
	if !strings.Contains(got, "main ↑2 ↓1") {
		t.Fatalf("repo line missing:\n%s", got)
	}
	if !strings.Contains(got, "● src/") {
		t.Fatalf("directory marker missing:\n%s", got)
	}
}

func TestTreeDeletedGhost(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/fixture",
		Entries: []entry.Entry{
			{Name: "src", Rel: "src", Parent: -1, Depth: 1, Kind: entry.KindDir, Last: true, Has: allNeeds,
				Meta: fullMeta(96, 0o755, entry.KindDir)},
			{Name: "legacy.go", Rel: "src/legacy.go", Parent: 0, Depth: 2, Kind: entry.KindFile, Last: true, Deleted: true},
		},
	}
	o := opts(t, 120)
	o.Git = gitx.NewView(gitx.Repo{Root: "/fixture", Branch: "main"}, map[string]gitx.State{
		"src":           gitx.Modified,
		"src/legacy.go": gitx.Deleted,
	})
	got := render(t, "tree", snap, o)
	if !strings.Contains(got, "└── - legacy.go") {
		t.Fatalf("ghost row missing or misplaced:\n%s", got)
	}
	if !strings.Contains(got, "● src/") {
		t.Fatalf("dir marker missing:\n%s", got)
	}
}

func TestJSONGit(t *testing.T) {
	o := opts(t, 200)
	o.Git = gitView()
	got := render(t, "json", treeSnap(), o)
	var doc struct {
		Repo struct {
			Root   string `json:"root"`
			Branch string `json:"branch"`
			Ahead  int    `json:"ahead"`
			Behind int    `json:"behind"`
		} `json:"repo"`
		Entries []struct {
			Path string `json:"path"`
			Git  string `json:"git"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("bad json: %v\n%s", err, got)
	}
	if doc.Repo.Branch != "main" || doc.Repo.Ahead != 2 || doc.Repo.Behind != 1 {
		t.Fatalf("repo=%+v", doc.Repo)
	}
	states := map[string]string{}
	for _, e := range doc.Entries {
		states[e.Path] = e.Git
	}
	if states["src/main.go"] != "modified" || states["link"] != "untracked" || states["src/run.sh"] != "clean" {
		t.Fatalf("states=%v\n%s", states, got)
	}
}

func TestGitMarkerWidthIsStable(t *testing.T) {
	// A clean and a modified entry must occupy the same name column.
	o := opts(t, 200)
	o.Git = gitView()
	lines := strings.Split(strings.TrimRight(render(t, "long", flatSnap(), o), "\n"), "\n")
	if len(lines) < 4 {
		t.Fatal("not enough rows")
	}
	col := func(sub string) int {
		for _, line := range lines {
			if i := strings.Index(line, sub); i >= 0 {
				return i
			}
		}
		t.Fatalf("%q not found", sub)
		return 0
	}
	// Markers are single-cell, so the name column is identical.
	a := col("main.go") - 2
	b := col("run.sh") - 2
	if a != b {
		t.Fatalf("name columns differ: %d vs %d\n%s", a, b, strings.Join(lines, "\n"))
	}
}
