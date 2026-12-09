package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/usage"
)

func heatUsage() *usage.Result {
	return &usage.Result{
		Total:    4_200_000,
		Files:    1234,
		Dirs:     87,
		DirRoots: 87,
		Roots: []usage.Item{
			{Rel: "node_modules", Size: 2_400_000, Files: 1114, Dir: true},
			{Rel: "target", Size: 1_200_000, Files: 87, Dir: true},
			{Rel: "docs", Size: 478_000, Files: 12, Dir: true},
			{Rel: "src", Size: 120_000, Files: 20, Dir: true},
			{Rel: "go.mod", Size: 2_000, Files: 1},
		},
		Largest: []usage.Item{
			{Rel: "node_modules", Size: 2_400_000, Files: 1114, Dir: true},
			{Rel: "target", Size: 1_200_000, Files: 87, Dir: true},
			{Rel: "src", Size: 120_000, Files: 20, Dir: true},
		},
		LargestF: []usage.Item{
			{Rel: "node_modules/foo.js", Size: 240_000},
			{Rel: "target/app.bin", Size: 100_000},
		},
	}
}

func heatOptions(t *testing.T, width int) Options {
	o := opts(t, width)
	o.Home = "/home/dev"
	o.Usage = heatUsage()
	return o
}

func TestHeatmapHeaderAndRows(t *testing.T) {
	snap := &entry.Snapshot{Root: "/home/dev/proj"}
	got := render(t, "heatmap", snap, heatOptions(t, 100))
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if lines[0] != "~/proj" {
		t.Fatalf("header=%q", lines[0])
	}
	if lines[1] != "⟨ 4.0M apparent ⟩ · 1,234 files · 87 dirs" {
		t.Fatalf("summary=%q", lines[1])
	}
	if !strings.Contains(got, "TOP-LEVEL") || !strings.Contains(got, "SIZE") || !strings.Contains(got, "FILES") {
		t.Fatalf("top-level section missing:\n%s", got)
	}
	if !strings.Contains(got, "1,114") {
		t.Fatalf("file count missing:\n%s", got)
	}
	if strings.Contains(got, "other (") {
		t.Fatalf("complete first level should not need an other row:\n%s", got)
	}
	if !strings.Contains(got, "LARGEST FILES") || !strings.Contains(got, "top 2 of 1234") {
		t.Fatalf("files section missing:\n%s", got)
	}
	if !strings.Contains(got, "node_modules/") || !strings.Contains(got, "57%") {
		t.Fatalf("dir row wrong:\n%s", got)
	}
	// Bars are share of the whole tree now, not scaled to the section max:
	// node_modules is 57% of 4.2M, so 8 of 14 cells.
	if !strings.Contains(got, strings.Repeat("█", 8)+strings.Repeat("░", 6)) {
		t.Fatalf("top row bar should be share-of-total:\n%s", got)
	}
	if !strings.Contains(got, "29%") {
		t.Fatalf("second dir percentage wrong:\n%s", got)
	}
	if !strings.Contains(got, "TOTAL") {
		t.Fatalf("total missing:\n%s", got)
	}
	for _, line := range lines {
		if w := displayWidth(line); w > 100 {
			t.Fatalf("line %d cells: %q", w, line)
		}
	}
}

func TestHeatmapFlatDirOmitsDuplicateFiles(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage = &usage.Result{
		Total:    100,
		Files:    2,
		Roots:    []usage.Item{{Rel: "a.txt", Size: 60}, {Rel: "b.txt", Size: 40}},
		LargestF: []usage.Item{{Rel: "a.txt", Size: 60}, {Rel: "b.txt", Size: 40}},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if strings.Contains(got, "LARGEST FILES") {
		t.Fatalf("a flat directory already lists every file:\n%s", got)
	}
	if strings.Count(got, "a.txt") != 1 {
		t.Fatalf("duplicate file row:\n%s", got)
	}
}

func TestHeatmapShowsCompleteFirstLevel(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage = &usage.Result{
		Total: 100,
		Files: 12,
		Dirs:  12,
		Roots: []usage.Item{
			{Rel: "d01", Size: 12, Dir: true},
			{Rel: "d02", Size: 11, Dir: true},
			{Rel: "d03", Size: 10, Dir: true},
			{Rel: "d04", Size: 9, Dir: true},
			{Rel: "d05", Size: 8, Dir: true},
			{Rel: "d06", Size: 7, Dir: true},
			{Rel: "d07", Size: 6, Dir: true},
			{Rel: "d08", Size: 5, Dir: true},
			{Rel: "d09", Size: 4, Dir: true},
			{Rel: "d10", Size: 3, Dir: true},
			{Rel: "d11", Size: 2, Dir: true},
			{Rel: "d12", Size: 1, Dir: true},
		},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("d%02d/", i)
		if !strings.Contains(got, name) {
			t.Fatalf("first level entry %q missing:\n%s", name, got)
		}
	}
	if strings.Contains(got, "other (") {
		t.Fatalf("complete first level should not need an other row:\n%s", got)
	}
}

func TestHeatmapNestedShowsLimit(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage = &usage.Result{
		Total:   100,
		Files:   3,
		Dirs:    57,
		Nested:  true,
		Largest: []usage.Item{{Rel: "a", Size: 50}, {Rel: "a/b", Size: 40}, {Rel: "c", Size: 10}},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "top 3 of 57") {
		t.Fatalf("nested mode should announce the limit:\n%s", got)
	}
}

func TestHeatmapWidthTiers(t *testing.T) {
	snap := &entry.Snapshot{Root: "/home/dev/proj"}
	for _, width := range []int{40, 60, 100, 160} {
		got := render(t, "heatmap", snap, heatOptions(t, width))
		for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
			if w := displayWidth(line); w > width {
				t.Fatalf("width %d: line %d cells: %q", width, w, line)
			}
		}
	}
	narrow := render(t, "heatmap", snap, heatOptions(t, 40))
	if strings.ContainsAny(narrow, "█░") {
		t.Fatalf("bars should vanish at 40 columns:\n%s", narrow)
	}
	if strings.Contains(narrow, "%") {
		t.Fatalf("percentages should vanish at 40 columns:\n%s", narrow)
	}
}

func TestHeatmapPiped(t *testing.T) {
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, heatOptions(t, 0))
	if strings.ContainsAny(got, "█░") {
		t.Fatalf("piped heatmap should not draw bars:\n%s", got)
	}
	if !strings.Contains(got, "node_modules/") || !strings.Contains(got, "2.3M") {
		t.Fatalf("piped rows missing:\n%s", got)
	}
}

func TestHeatmapPartialAndUnscanned(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage = &usage.Result{
		Total:    1_000,
		Files:    3,
		Dirs:     1,
		Partial:  true,
		Roots:    []usage.Item{{Rel: "partial", Size: 500, Dir: true, Unscanned: true}},
		Largest:  []usage.Item{{Rel: "partial", Size: 500, Dir: true, Unscanned: true}},
		LargestF: []usage.Item{{Rel: "a.bin", Size: 300}},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "≥ 1000B") {
		t.Fatalf("partial total not marked:\n%s", got)
	}
	if !strings.Contains(got, "≥500B") {
		t.Fatalf("unscanned size not marked:\n%s", got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("unscanned file count should be unknown:\n%s", got)
	}
}

func TestHeatmapGitExcludedNote(t *testing.T) {
	o := heatOptions(t, 100)
	o.GitExcluded = true
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, ".git excluded") {
		t.Fatalf("note missing:\n%s", got)
	}
}

func TestHeatmapAllocated(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage.Allocated = true
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "on disk") {
		t.Fatalf("allocated mode not shown:\n%s", got)
	}
}

func TestHeatmapLongPathsKeepLeaf(t *testing.T) {
	o := heatOptions(t, 50)
	o.Usage = &usage.Result{
		Total:    200,
		Files:    1,
		Dirs:     1,
		Roots:    []usage.Item{{Rel: "dir", Size: 100, Dir: true}},
		LargestF: []usage.Item{{Rel: "very/deep/directory/tree/structure/with/many/levels/file.txt", Size: 100}},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "file.txt") || !strings.Contains(got, "…") {
		t.Fatalf("long path not truncated from the left:\n%s", got)
	}
}

func TestHeatmapEmpty(t *testing.T) {
	o := heatOptions(t, 80)
	o.Usage = &usage.Result{}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/empty"}, o)
	if !strings.Contains(got, "0 files") || !strings.Contains(got, "TOTAL") {
		t.Fatalf("empty heatmap:\n%s", got)
	}
}

func TestHeatmapSummary(t *testing.T) {
	o := heatOptions(t, 100)
	o.Summary = true
	got := render(t, "heatmap", &entry.Snapshot{Root: "/home/dev/proj"}, o)
	if got != "4.0M  ~/proj\n" {
		t.Fatalf("summary=%q", got)
	}
	if strings.Contains(got, "LARGEST") || strings.Contains(got, "TOTAL") {
		t.Fatalf("summary should stand alone:\n%s", got)
	}

	o.Usage.Partial = true
	got = render(t, "heatmap", &entry.Snapshot{Root: "/home/dev/proj"}, o)
	if !strings.HasPrefix(got, "≥ 4.0M  ") {
		t.Fatalf("partial summary=%q", got)
	}
}

func TestHeatmapJSON(t *testing.T) {
	o := heatOptions(t, 0)
	o.Top = 10
	o.Depth = 3
	o.GitExcluded = true
	o.Usage.Partial = true
	o.Usage.Largest[0].Unscanned = true
	snap := &entry.Snapshot{Root: "/home/dev/proj", Truncated: true}
	o.Usage.Partial = true

	got := render(t, "heatmap-json", snap, o)
	var doc struct {
		SchemaVersion      int    `json:"schema_version"`
		Root               string `json:"root"`
		Total              int64  `json:"total"`
		Files              int    `json:"files"`
		Dirs               int    `json:"dirs"`
		Allocated          bool   `json:"allocated"`
		Partial            bool   `json:"partial"`
		Depth              int    `json:"depth"`
		Top                int    `json:"top"`
		Nested             bool   `json:"nested"`
		DirRoots           int    `json:"dir_roots"`
		GitExcluded        bool   `json:"git_excluded"`
		Truncated          bool   `json:"truncated"`
		LargestDirectories []struct {
			Path      string  `json:"path"`
			Size      int64   `json:"size"`
			Files     int     `json:"files"`
			Percent   float64 `json:"percent"`
			Unscanned bool    `json:"unscanned"`
		} `json:"largest_directories"`
		LargestFiles []struct {
			Path    string  `json:"path"`
			Size    int64   `json:"size"`
			Percent float64 `json:"percent"`
		} `json:"largest_files"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid heatmap json: %v\n%s", err, got)
	}
	if doc.SchemaVersion != JSONSchemaVersion || doc.Root != "/home/dev/proj" {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Total != 4_200_000 || doc.Files != 1234 || doc.Dirs != 87 {
		t.Fatalf("totals=%+v", doc)
	}
	if !doc.Partial || doc.Depth != 3 || doc.Top != 10 || doc.Nested || doc.DirRoots != 87 {
		t.Fatalf("mode metadata=%+v", doc)
	}
	if !doc.GitExcluded || !doc.Truncated || doc.Allocated {
		t.Fatalf("flags=%+v", doc)
	}
	if len(doc.LargestDirectories) != 3 || len(doc.LargestFiles) != 2 {
		t.Fatalf("rankings=%d/%d", len(doc.LargestDirectories), len(doc.LargestFiles))
	}
	top := doc.LargestDirectories[0]
	if top.Path != "node_modules" || top.Size != 2_400_000 || top.Files != 1114 || top.Percent != 57.14 || !top.Unscanned {
		t.Fatalf("top directory=%+v", top)
	}
	if doc.LargestFiles[0].Path != "node_modules/foo.js" || doc.LargestFiles[0].Percent != 5.71 {
		t.Fatalf("top file=%+v", doc.LargestFiles[0])
	}
}

func TestHeatmapJSONRequiresUsage(t *testing.T) {
	var b bytes.Buffer
	r, ok := Get("heatmap-json")
	if !ok {
		t.Fatal("heatmap-json not registered")
	}
	if err := r.Render(&b, &entry.Snapshot{Root: "/x"}, Options{}); err == nil {
		t.Fatal("expected an error without usage data")
	}
}
