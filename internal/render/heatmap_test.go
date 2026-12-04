package render

import (
	"bytes"
	"encoding/json"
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
		Largest: []usage.Item{
			{Rel: "node_modules", Size: 2_400_000},
			{Rel: "target", Size: 1_200_000},
			{Rel: "src", Size: 120_000},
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
	if lines[1] != "1,234 files · 87 directories · 4.0M · apparent" {
		t.Fatalf("summary=%q", lines[1])
	}
	if !strings.Contains(got, "LARGEST DIRECTORIES") || !strings.Contains(got, "top 3 of 87") {
		t.Fatalf("directories section missing:\n%s", got)
	}
	if !strings.Contains(got, "LARGEST FILES") || !strings.Contains(got, "top 2 of 1234") {
		t.Fatalf("files section missing:\n%s", got)
	}
	if !strings.Contains(got, "node_modules/") || !strings.Contains(got, "57%") {
		t.Fatalf("dir row wrong:\n%s", got)
	}
	if !strings.Contains(got, strings.Repeat("█", 14)) {
		t.Fatalf("top row should fill the bar (scaled to the section max):\n%s", got)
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

func TestHeatmapPrunedHeaderExplainsOmission(t *testing.T) {
	o := heatOptions(t, 100)
	o.Usage = &usage.Result{
		Total:    273_000_000,
		Files:    149,
		Dirs:     57,
		DirRoots: 4,
		Largest: []usage.Item{
			{Rel: "WD_Security_MACOS", Size: 14_000_000},
			{Rel: "Source File", Size: 11_000_000},
			{Rel: "Opera GX Installer.app", Size: 6_900_000},
			{Rel: "UgreenSupportUtility_Mac.app", Size: 2_500_000},
		},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "4 top-level · 53 nested omitted") {
		t.Fatalf("pruned header should explain the count:\n%s", got)
	}
	if strings.Contains(got, "top 4 of 57") {
		t.Fatalf("misleading top-N header:\n%s", got)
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
		Largest:  []usage.Item{{Rel: "partial", Size: 500, Unscanned: true}},
		LargestF: []usage.Item{{Rel: "a.bin", Size: 300}},
	}
	got := render(t, "heatmap", &entry.Snapshot{Root: "/x"}, o)
	if !strings.Contains(got, "≥ 1000B") {
		t.Fatalf("partial total not marked:\n%s", got)
	}
	if !strings.Contains(got, "≥500B") {
		t.Fatalf("unscanned size not marked:\n%s", got)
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
	if !strings.Contains(got, "allocated") {
		t.Fatalf("allocated mode not shown:\n%s", got)
	}
}

func TestHeatmapLongPathsKeepLeaf(t *testing.T) {
	o := heatOptions(t, 50)
	o.Usage = &usage.Result{
		Total:    100,
		Files:    1,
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
	if top.Path != "node_modules" || top.Size != 2_400_000 || top.Percent != 57.14 || !top.Unscanned {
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
