package render

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"math/rand"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/devinatencio/lsdx/internal/detect"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

var testTime = time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)

func fullMeta(size int64, mode fs.FileMode, kind entry.Kind) entry.Meta {
	return entry.Meta{Size: size, Mode: mode, ModTime: testTime, Nlink: 1, UID: 1000, GID: 1000}
}

const allNeeds = entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink

func flatSnap() *entry.Snapshot {
	return &entry.Snapshot{
		Root: "/fixture",
		Entries: []entry.Entry{
			{Name: "src", Rel: "src", Parent: -1, Depth: 1, Kind: entry.KindDir, Has: allNeeds,
				Meta: fullMeta(96, fs.ModeDir|0o755, entry.KindDir)},
			{Name: "main.go", Rel: "main.go", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: allNeeds,
				Meta: fullMeta(2048, 0o644, entry.KindFile)},
			{Name: "run.sh", Rel: "run.sh", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: allNeeds,
				Meta: fullMeta(120, 0o755, entry.KindFile)},
			{Name: "link", Rel: "link", Parent: -1, Depth: 1, Kind: entry.KindSymlink, Has: allNeeds,
				Meta: entry.Meta{Size: 7, Mode: fs.ModeSymlink | 0o777, ModTime: testTime, LinkTo: "main.go"}},
			{Name: "dead", Rel: "dead", Parent: -1, Depth: 1, Kind: entry.KindBrokenSymlink, Has: allNeeds,
				Meta: entry.Meta{Size: 4, Mode: fs.ModeSymlink | 0o777, ModTime: testTime, LinkTo: "gone"}},
		},
	}
}

func treeSnap() *entry.Snapshot {
	return &entry.Snapshot{
		Root: "/fixture",
		Entries: []entry.Entry{
			{Name: "src", Rel: "src", Parent: -1, Depth: 1, Kind: entry.KindDir, Has: allNeeds,
				Meta: fullMeta(96, fs.ModeDir|0o755, entry.KindDir)},
			{Name: "main.go", Rel: "src/main.go", Parent: 0, Depth: 2, Kind: entry.KindFile, Has: allNeeds,
				Meta: fullMeta(2048, 0o644, entry.KindFile)},
			{Name: "run.sh", Rel: "src/run.sh", Parent: 0, Depth: 2, Kind: entry.KindFile, Last: true, Has: allNeeds,
				Meta: fullMeta(120, 0o755, entry.KindFile)},
			{Name: "link", Rel: "link", Parent: -1, Depth: 1, Kind: entry.KindSymlink, Last: true, Has: allNeeds,
				Meta: entry.Meta{Size: 7, Mode: fs.ModeSymlink | 0o777, ModTime: testTime, LinkTo: "src"}},
		},
	}
}

func plainStyle(t *testing.T) *theme.Style {
	t.Helper()
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	return theme.NewStyle(th, theme.NoColor, false)
}

func opts(t *testing.T, width int) Options {
	return Options{
		Width:     width,
		Style:     plainStyle(t),
		Now:       testTime,
		Root:      "/fixture",
		UserName:  func(uint32) string { return "dev" },
		GroupName: func(uint32) string { return "staff" },
	}
}

func render(t *testing.T, layout string, snap *entry.Snapshot, o Options) string {
	t.Helper()
	r, ok := Get(layout)
	if !ok {
		t.Fatalf("layout %q not registered", layout)
	}
	var b bytes.Buffer
	if err := r.Render(&b, snap, o); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestGridSingleRow(t *testing.T) {
	got := render(t, "grid", flatSnap(), opts(t, 60))
	want := "src/  main.go  run.sh  link@  dead@\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestGridColumnMajor(t *testing.T) {
	got := render(t, "grid", flatSnap(), opts(t, 18))
	want := "src/     link@\nmain.go  dead@\nrun.sh\n"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestGridUnlimitedIsOneColumn(t *testing.T) {
	got := render(t, "grid", flatSnap(), opts(t, 0))
	want := "src/\nmain.go\nrun.sh\nlink@\ndead@\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestLongExact(t *testing.T) {
	got := render(t, "long", flatSnap(), opts(t, 200))
	want := strings.Join([]string{
		"drwxr-xr-x dev staff    - May  1 10:30 src",
		"-rw-r--r-- dev staff 2.0K May  1 10:30 main.go",
		"-rwxr-xr-x dev staff 120B May  1 10:30 run.sh",
		"lrwxrwxrwx dev staff   7B May  1 10:30 link → main.go",
		"lrwxrwxrwx dev staff   4B May  1 10:30 dead → gone",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestLongDegradesColumns(t *testing.T) {
	got := render(t, "long", flatSnap(), opts(t, 30))
	if strings.Contains(got, "staff") || strings.Contains(got, "May") {
		t.Fatalf("columns should be dropped at width 30:\n%s", got)
	}
	for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if displayWidth(line) > 30 {
			t.Fatalf("line wider than 30: %q", line)
		}
	}
	if !strings.Contains(got, "main.go") {
		t.Fatalf("name lost:\n%s", got)
	}
}

func TestLongNoOwner(t *testing.T) {
	o := opts(t, 200)
	o.HideOwner = true
	got := render(t, "long", flatSnap(), o)
	if strings.Contains(got, "staff") {
		t.Fatalf("owner should be hidden:\n%s", got)
	}
}

func TestTreeExact(t *testing.T) {
	got := render(t, "tree", treeSnap(), opts(t, 200))
	want := strings.Join([]string{
		"├── src/       -",
		"│   ├── main.go   2.0K",
		"│   └── run.sh    120B",
		"└── link@ → src",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRecursiveSections(t *testing.T) {
	var b bytes.Buffer
	if err := RenderRecursive(&b, treeSnap(), opts(t, 0), "oneline", "."); err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"src/",
		"link@ → src",
		"",
		"src:",
		"main.go",
		"run.sh",
		"",
	}, "\n")
	if b.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", b.String(), want)
	}
}

func TestTreeTruncatesAtWidth(t *testing.T) {
	got := render(t, "tree", treeSnap(), opts(t, 12))
	for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if displayWidth(line) > 12 {
			t.Fatalf("line wider than 12: %q", line)
		}
	}
}

func TestOneline(t *testing.T) {
	got := render(t, "oneline", treeSnap(), opts(t, 0))
	want := "src/\nmain.go\nrun.sh\nlink@ → src\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestIconsAndColor(t *testing.T) {
	th, _ := theme.Get(theme.Default)
	o := opts(t, 60)
	o.Style = theme.NewStyle(th, theme.TrueColor, true)
	got := render(t, "grid", flatSnap(), o)
	if !strings.Contains(got, o.Style.Prefix(theme.RoleDirType)) {
		t.Fatalf("missing truecolor dir sequence: %q", got)
	}
	if !strings.Contains(got, "\x1b[38;2;247;118;142m") {
		t.Fatalf("broken symlink should be red: %q", got)
	}
	if strings.HasSuffix(got, " \n") {
		t.Fatalf("trailing padding not trimmed: %q", got)
	}
}

func TestJSON(t *testing.T) {
	got := render(t, "json", treeSnap(), opts(t, 0))
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Root          string `json:"root"`
		Entries       []struct {
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Size   *int64 `json:"size"`
			Mode   string `json:"mode"`
			Target string `json:"target"`
			Parent int    `json:"parent"`
			Depth  int    `json:"depth"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, got)
	}
	if doc.Root != "/fixture" || len(doc.Entries) != 4 {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.SchemaVersion != JSONSchemaVersion {
		t.Fatalf("schema_version=%d", doc.SchemaVersion)
	}
	e := doc.Entries[1]
	if e.Name != "main.go" || e.Kind != "file" || e.Size == nil || *e.Size != 2048 || e.Parent != 0 || e.Depth != 2 {
		t.Fatalf("entry=%+v", e)
	}
	if doc.Entries[3].Target != "src" || doc.Entries[3].Kind != "symlink" {
		t.Fatalf("symlink=%+v", doc.Entries[3])
	}
	if !strings.Contains(got, `"mtime":"2026-05-01T10:30:00Z"`) {
		t.Fatalf("mtime missing: %s", got)
	}
}

func TestJSONSections(t *testing.T) {
	a := render(t, "json", flatSnap(), opts(t, 0))
	b := render(t, "json", treeSnap(), opts(t, 0))
	var out bytes.Buffer
	if err := WriteJSONSections(&out, [][]byte{[]byte(a), []byte(b)}); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int               `json:"schema_version"`
		Sections      []json.RawMessage `json:"sections"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid sections json: %v\n%s", err, out.String())
	}
	if doc.SchemaVersion != JSONSchemaVersion || len(doc.Sections) != 2 {
		t.Fatalf("doc=%+v", doc)
	}
	var first, second struct {
		Root string `json:"root"`
	}
	if err := json.Unmarshal(doc.Sections[0], &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc.Sections[1], &second); err != nil {
		t.Fatal(err)
	}
	if first.Root != "/fixture" || second.Root != "/fixture" {
		t.Fatalf("section order lost: %q %q", first.Root, second.Root)
	}
}

func TestJSONDetected(t *testing.T) {
	o := opts(t, 0)
	o.Detect = map[string]detect.Info{
		"src/main.go": {Language: "Go", MIME: "text/x-go", Description: "Go source", Source: detect.SourceName},
	}
	got := render(t, "json", treeSnap(), o)
	var doc struct {
		Entries []struct {
			Name     string `json:"name"`
			Detected *struct {
				Description string `json:"description"`
				MIME        string `json:"mime"`
				Language    string `json:"language"`
				Source      string `json:"source"`
			} `json:"detected"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, got)
	}
	if doc.Entries[1].Name != "main.go" || doc.Entries[1].Detected == nil {
		t.Fatalf("detected missing: %+v", doc.Entries[1])
	}
	if d := doc.Entries[1].Detected; d.Language != "Go" || d.MIME != "text/x-go" || d.Source != "name" {
		t.Fatalf("detected=%+v", *d)
	}
	if doc.Entries[0].Detected != nil {
		t.Fatalf("undetected entry should omit detected: %+v", doc.Entries[0])
	}
}

func TestJSONSchemaDocument(t *testing.T) {
	data, err := os.ReadFile("../../docs/json-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Schema string         `json:"$schema"`
		Defs   map[string]any `json:"$defs"`
		OneOf  []any          `json:"oneOf"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	if schema.Schema == "" || len(schema.OneOf) == 0 {
		t.Fatalf("schema incomplete: %+v", schema)
	}
	for _, name := range []string{"listing", "entry", "heatmap", "heatItem", "find", "findMatch", "sections", "themes", "configCheck", "doctor", "repo", "detected"} {
		if _, ok := schema.Defs[name]; !ok {
			t.Errorf("schema missing $defs/%s", name)
		}
	}
}

func TestClassifyModes(t *testing.T) {
	o := opts(t, 80)
	o.Classify = theme.Never
	got := render(t, "grid", flatSnap(), o)
	if strings.Contains(got, "src/") || strings.Contains(got, "link@") {
		t.Fatalf("classify=never kept suffixes:\n%s", got)
	}

	o.Classify = theme.Always
	got = render(t, "oneline", flatSnap(), o)
	if !strings.Contains(got, "src/") || !strings.Contains(got, "link@") {
		t.Fatalf("classify=always missing suffixes:\n%s", got)
	}

	// Icons and classify are independent.
	th, _ := theme.Get(theme.Default)
	o.Style = theme.NewStyle(th, theme.NoColor, true)
	got = render(t, "oneline", flatSnap(), o)
	if !strings.Contains(got, "src/") {
		t.Fatalf("classify=always must append even with icons:\n%s", got)
	}
}

func TestLongTimeStyles(t *testing.T) {
	for _, tc := range []struct {
		spec string
		want string
	}{
		{"iso", "2026-05-01"},
		{"long-iso", "2026-05-01 10:30"},
		{"full-iso", "2026-05-01 10:30:00 +0000"},
		{"+%Y/%m/%d %H:%M", "2026/05/01 10:30"},
	} {
		style, err := humanize.ParseTimeStyle(tc.spec)
		if err != nil {
			t.Fatal(err)
		}
		o := opts(t, 200)
		o.TimeStyle = style
		got := render(t, "long", flatSnap(), o)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s: missing %q:\n%s", tc.spec, tc.want, got)
		}
		if strings.Contains(got, "May  1") && tc.spec != "default" {
			t.Fatalf("%s: default stamp leaked:\n%s", tc.spec, got)
		}
	}

	style, _ := humanize.ParseTimeStyle("relative")
	o := opts(t, 200)
	o.TimeStyle = style
	o.Now = testTime.AddDate(0, 7, 0)
	got := render(t, "long", flatSnap(), o)
	if !strings.Contains(got, "7mo") {
		t.Fatalf("relative age missing:\n%s", got)
	}
}

func TestLongExtraColumns(t *testing.T) {
	o := opts(t, 240)
	o.Inode = true
	o.Links = true
	o.Blocks = true

	snap := flatSnap()
	snap.Entries[1].Meta.Ino = 424242
	snap.Entries[1].Meta.Nlink = 3
	snap.Entries[1].Meta.Blocks = 8
	snap.Entries[1].Has |= entry.NeedBlocks
	got := render(t, "long", snap, o)
	if !strings.Contains(got, "424242") || !strings.Contains(got, "8") {
		t.Fatalf("inode/blocks missing:\n%s", got)
	}
	main := ""
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "main.go") {
			main = line
		}
	}
	if !strings.Contains(main, "3") {
		t.Fatalf("links missing from %q", main)
	}
}

func TestLongTotal(t *testing.T) {
	o := opts(t, 200)
	o.Total = true
	got := render(t, "long", flatSnap(), o)
	first := strings.Split(got, "\n")[0]
	if first != "total 2.1K" {
		t.Fatalf("total line=%q", first)
	}
	if !strings.Contains(got, "main.go") {
		t.Fatalf("listing missing:\n%s", got)
	}
}

func TestHyperlinks(t *testing.T) {
	o := opts(t, 80)
	o.Hyperlink = true
	got := render(t, "grid", flatSnap(), o)
	open := "\x1b]8;;file:///fixture/main.go\x1b\\"
	closeTag := "\x1b]8;;\x1b\\"
	if !strings.Contains(got, open) || !strings.Contains(got, closeTag) {
		t.Fatalf("hyperlink missing:\n%q", got)
	}
	if strings.Count(got, "\x1b]8;;file://") != len(flatSnap().Entries) {
		t.Fatalf("expected one link per entry:\n%q", got)
	}
}

func TestModeString(t *testing.T) {
	for _, tc := range []struct {
		mode fs.FileMode
		want string
	}{
		{0o644, "-rw-r--r--"},
		{fs.ModeDir | 0o755, "drwxr-xr-x"},
		{fs.ModeSymlink | 0o777, "lrwxrwxrwx"},
		{fs.ModeSocket | 0o755, "srwxr-xr-x"},
		{fs.ModeNamedPipe | 0o600, "prw-------"},
		{fs.ModeDevice | 0o660, "brw-rw----"},
		{fs.ModeDevice | fs.ModeCharDevice | 0o660, "crw-rw----"},
		{fs.ModeSetuid | 0o755, "-rwsr-xr-x"},
		{fs.ModeSetuid | 0o644, "-rwSr--r--"},
		{fs.ModeDir | fs.ModeSetgid | 0o755, "drwxr-sr-x"},
		{fs.ModeDir | fs.ModeSticky | 0o777, "drwxrwxrwt"},
		{fs.ModeDir | fs.ModeSticky | 0o666, "drw-rw-rwT"},
	} {
		if got := ModeString(tc.mode); got != tc.want {
			t.Errorf("ModeString(%v)=%q want %q", tc.mode, got, tc.want)
		}
	}
}

func TestGridLayout(t *testing.T) {
	widths := []int{4, 7, 6, 5, 5}
	ncols, rows, colW := gridLayout(widths, 60, false)
	if ncols != 5 || rows != 1 {
		t.Fatalf("60 cols: ncols=%d rows=%d", ncols, rows)
	}
	if len(colW) != 5 || colW[1] != 7 {
		t.Fatalf("colW=%v", colW)
	}
	ncols, rows, _ = gridLayout(widths, 18, false)
	if ncols != 2 || rows != 3 {
		t.Fatalf("18 cols: ncols=%d rows=%d", ncols, rows)
	}
	ncols, rows, _ = gridLayout(widths, 5, false)
	if ncols != 1 || rows != 5 {
		t.Fatalf("5 cols: ncols=%d rows=%d", ncols, rows)
	}
	if n, r, w := gridLayout(nil, 80, false); n != 0 || r != 0 || w != nil {
		t.Fatalf("empty: %d %d %v", n, r, w)
	}
}

func TestGridLayoutAcross(t *testing.T) {
	widths := []int{10, 1, 1, 1, 10}

	// Column-major puts the two long names in the same column.
	_, rows, colW := gridLayout(widths, 23, false)
	if rows != 3 || len(colW) != 2 || colW[0] != 10 || colW[1] != 10 {
		t.Fatalf("column layout: rows=%d colW=%v", rows, colW)
	}

	// Across spreads them over the first row.
	ncols, rows, colW := gridLayout(widths, 23, true)
	if ncols != 2 || rows != 3 || len(colW) != 2 || colW[0] != 10 || colW[1] != 1 {
		t.Fatalf("across layout: ncols=%d rows=%d colW=%v", ncols, rows, colW)
	}
}

func TestGridPacksMixedWidths(t *testing.T) {
	widths := []int{6, 9, 18, 11, 11, 4, 9, 8, 7, 10, 8}
	ncols, rows, colW := gridLayout(widths, 140, false)
	if rows != 1 || ncols != len(widths) {
		t.Fatalf("mixed widths: ncols=%d rows=%d", ncols, rows)
	}
	if len(colW) != len(widths) {
		t.Fatalf("colW=%v", colW)
	}
}

func TestGridLayoutMinimalRows(t *testing.T) {
	// For random width sets, the chosen row count must be the smallest that
	// fits; this guards the binary search against a non-monotonic packing.
	rng := rand.New(rand.NewSource(3))
	for iter := 0; iter < 300; iter++ {
		n := 1 + rng.Intn(40)
		widths := make([]int, n)
		for i := range widths {
			widths[i] = 1 + rng.Intn(30)
		}
		width := 10 + rng.Intn(300)
		_, rows, colW := gridLayout(widths, width, false)
		want := bruteRows(widths, width)
		if rows != want {
			t.Fatalf("n=%d width=%d: rows=%d want %d", n, width, rows, want)
		}
		total := gridGap * (len(colW) - 1)
		for _, w := range colW {
			total += w
		}
		if total > width && rows < len(widths) {
			t.Fatalf("layout does not fit: %d > %d", total, width)
		}
	}
}

func bruteRows(widths []int, width int) int {
	n := len(widths)
	for rows := 1; rows <= n; rows++ {
		cols := (n + rows - 1) / rows
		cw := make([]int, cols)
		for i, w := range widths {
			c := i / rows
			if c >= cols {
				c = cols - 1
			}
			if w > cw[c] {
				cw[c] = w
			}
		}
		total := gridGap * (cols - 1)
		for _, w := range cw {
			total += w
		}
		if total <= width {
			return rows
		}
	}
	return n
}

func TestNameRole(t *testing.T) {
	for _, tc := range []struct {
		e    entry.Entry
		want theme.Role
	}{
		{entry.Entry{Kind: entry.KindDir}, theme.RoleDirType},
		{entry.Entry{Kind: entry.KindSymlink}, theme.RoleSymlink},
		{entry.Entry{Kind: entry.KindBrokenSymlink}, theme.RoleBroken},
		{entry.Entry{Kind: entry.KindFIFO}, theme.RoleFIFO},
		{entry.Entry{Kind: entry.KindSocket}, theme.RoleSocket},
		{entry.Entry{Kind: entry.KindFile, Has: entry.NeedMode, Meta: entry.Meta{Mode: 0o755}}, theme.RoleExec},
		{entry.Entry{Kind: entry.KindFile, Has: entry.NeedMode, Meta: entry.Meta{Mode: 0o644}}, theme.RoleFile},
	} {
		if got := nameRole(&tc.e); got != tc.want {
			t.Errorf("kind=%v mode=%v: got %v want %v", tc.e.Kind, tc.e.Meta.Mode, got, tc.want)
		}
	}
}

func TestNameLayoutsCollectModesWhenColored(t *testing.T) {
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	colored := theme.NewStyle(th, theme.ANSI256, false)
	plain := theme.NewStyle(th, theme.NoColor, false)
	for _, layout := range []string{"grid", "oneline", "visual", "tree"} {
		r, ok := Get(layout)
		if !ok {
			t.Fatalf("layout %q is not registered", layout)
		}
		if r.Needs(Options{Style: colored})&entry.NeedMode == 0 {
			t.Errorf("%s: colored layout should request mode bits", layout)
		}
		if r.Needs(Options{Style: plain})&entry.NeedMode != 0 {
			t.Errorf("%s: uncolored layout should not request mode bits", layout)
		}
	}
}

func TestGridColorsExecutable(t *testing.T) {
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	o := opts(t, 80)
	o.Style = theme.NewStyle(th, theme.ANSI256, false)
	got := render(t, "grid", flatSnap(), o)
	if !strings.Contains(got, o.Style.Prefix(theme.RoleExec)+"run.sh") {
		t.Fatalf("executable should use the exec role in the grid:\n%q", got)
	}
}

func TestCategoryRoles(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode fs.FileMode
		want theme.Role
	}{
		{"main.go", 0o644, theme.RoleCode},
		{"check.sh", 0o755, theme.RoleExec},
		{"check.sh", 0o644, theme.RoleCode},
		{"backup.tar.gz", 0o644, theme.RoleArchive},
		{"photo.png", 0o644, theme.RoleMedia},
		{"manual.pdf", 0o644, theme.RoleDocument},
		{".env", 0o644, theme.RoleConfig},
		{"object.bin", 0o644, theme.RoleBinary},
		{"notes.txt", 0o644, theme.RoleFile},
		{"old.bak", 0o644, theme.RoleMuted},
	} {
		e := entry.Entry{Name: tc.name, Kind: entry.KindFile, Has: entry.NeedMode, Meta: entry.Meta{Mode: tc.mode}}
		if got := nameRole(&e); got != tc.want {
			t.Errorf("%s mode=%v: got %v want %v", tc.name, tc.mode, got, tc.want)
		}
	}
}

func TestModeRoles(t *testing.T) {
	check := func(kind entry.Kind, mode fs.FileMode, index int, want theme.Role) {
		t.Helper()
		e := entry.Entry{Kind: kind, Has: entry.NeedMode, Meta: entry.Meta{Mode: mode}}
		s := ModeString(mode)
		roles := modeRoles(&e, s, theme.RolePerm)
		if roles[index] != want {
			t.Errorf("%s index %d (%q): got %v want %v", s, index, s[index], roles[index], want)
		}
	}
	check(entry.KindDir, fs.ModeDir|0o777, 0, theme.RoleDirType)
	check(entry.KindDir, fs.ModeDir|0o777, 3, theme.RoleDir)
	check(entry.KindDir, fs.ModeDir|0o777, 5, theme.RoleWarn)
	check(entry.KindDir, fs.ModeDir|0o777, 8, theme.RoleWarn)
	check(entry.KindFile, 0o644, 0, theme.RoleMuted)
	check(entry.KindFile, 0o644, 1, theme.RolePerm)
	check(entry.KindFile, 0o755, 3, theme.RoleExec)
	check(entry.KindFile, fs.ModeSetuid|0o755, 3, theme.RoleWarn)
	check(entry.KindFile, 0o666, 8, theme.RoleWarn)
	check(entry.KindFile, 0o755, 2, theme.RolePerm)
}

func TestMetaTextUsesBodyColor(t *testing.T) {
	o := trueOpts(t, 200)
	o.MetaText = true
	got := render(t, "long", flatSnap(), o)
	body := o.Style.Prefix(theme.RoleFile)
	if !strings.Contains(got, body+"dev") {
		t.Fatalf("owner should use body text under meta-color=text:\n%s", got)
	}
	if !strings.Contains(got, body+"staff") {
		t.Fatalf("group should use body text under meta-color=text:\n%s", got)
	}
	if !strings.Contains(got, body+"May  1 10:30") {
		t.Fatalf("date should use body text under meta-color=text:\n%s", got)
	}
	if strings.Contains(got, o.Style.Prefix(theme.RoleOwner)+"dev") {
		t.Fatalf("owner should not use the owner role under meta-color=text:\n%s", got)
	}
	// Permission accents survive: execute bits keep the exec role.
	if !strings.Contains(got, o.Style.Prefix(theme.RoleExec)+"x") {
		t.Fatalf("execute bits should keep the exec role:\n%s", got)
	}
}

func TestRiskMarker(t *testing.T) {
	cases := []struct {
		kind entry.Kind
		mode fs.FileMode
		want string
	}{
		{entry.KindFile, 0o644, ""},
		{entry.KindFile, 0o666, " ⚠"},
		{entry.KindDir, fs.ModeDir | 0o777, " ⚠"},
		{entry.KindFile, fs.ModeSetuid | 0o755, " ⚠"},
		{entry.KindSymlink, fs.ModeSymlink | 0o777, ""},
	}
	for _, tc := range cases {
		e := entry.Entry{Kind: tc.kind, Has: entry.NeedMode, Meta: entry.Meta{Mode: tc.mode}}
		if got := riskMarker(&e); got != tc.want {
			t.Errorf("kind=%v mode=%v: got %q want %q", tc.kind, tc.mode, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 4); got != "abc…" {
		t.Errorf("truncate=%q", got)
	}
	if got := truncate("abc", 10); got != "abc" {
		t.Errorf("truncate should not pad: %q", got)
	}
	if got := truncate("abcdef", 0); got != "abcdef" {
		t.Errorf("width 0 means unlimited: %q", got)
	}
}

func TestLongNumericOwner(t *testing.T) {
	o := opts(t, 200)
	o.NumericOwner = true
	got := render(t, "long", flatSnap(), o)
	if !strings.Contains(got, "1000") {
		t.Fatalf("numeric ids missing:\n%s", got)
	}
	if strings.Contains(got, "dev") || strings.Contains(got, "staff") {
		t.Fatalf("names leaked into numeric output:\n%s", got)
	}
}

func TestOwnerLookupSkippedWhenColumnDropped(t *testing.T) {
	userCalls, groupCalls := 0, 0
	o := opts(t, 30)
	o.UserName = func(uint32) string { userCalls++; return "a-very-long-user-name" }
	o.GroupName = func(uint32) string { groupCalls++; return "a-very-long-group-name" }
	render(t, "long", flatSnap(), o)
	if userCalls != 0 || groupCalls != 0 {
		t.Fatalf("lookups happened for dropped columns: user=%d group=%d", userCalls, groupCalls)
	}

	userCalls, groupCalls = 0, 0
	o = opts(t, 200)
	o.UserName = func(uint32) string { userCalls++; return "dev" }
	o.GroupName = func(uint32) string { groupCalls++; return "staff" }
	render(t, "long", flatSnap(), o)
	if userCalls == 0 || groupCalls == 0 {
		t.Fatalf("wide layout should resolve owners: user=%d group=%d", userCalls, groupCalls)
	}
}

func TestNumericOwnerLayoutDoesNotLookup(t *testing.T) {
	userCalls := 0
	o := opts(t, 200)
	o.NumericOwner = true
	o.UserName = func(uint32) string { userCalls++; return "dev" }
	render(t, "long", flatSnap(), o)
	if userCalls != 0 {
		t.Fatalf("numeric mode performed %d name lookups", userCalls)
	}
}

func TestDirectorySizesAreNotInodeSizes(t *testing.T) {
	flat := render(t, "long", flatSnap(), opts(t, 200))
	if strings.Contains(flat, "96B") {
		t.Fatalf("directory inode size leaked into long output:\n%s", flat)
	}
	if !strings.Contains(flat, "src") || !strings.Contains(flat, " - ") {
		t.Fatalf("directory size placeholder missing:\n%s", flat)
	}

	snap := &entry.Snapshot{
		Root: "/x",
		Entries: []entry.Entry{
			{Name: "vendor", Rel: "vendor", Parent: -1, Depth: 1, Kind: entry.KindDir, Last: true, Unscanned: true, Has: allNeeds,
				Meta: fullMeta(128, 0o755, entry.KindDir)},
		},
	}
	tree := render(t, "tree", snap, opts(t, 80))
	if !strings.Contains(tree, "      -") || strings.Contains(tree, "128B") || strings.Contains(tree, "…") {
		t.Fatalf("tree directories should show -, not a size:\n%s", tree)
	}
}

func sizeSnap() *entry.Snapshot {
	mk := func(name string, size int64) entry.Entry {
		return entry.Entry{
			Name: name, Rel: name, Parent: -1, Depth: 1, Kind: entry.KindFile, Last: true,
			Has: allNeeds, Meta: fullMeta(size, 0o644, entry.KindFile),
		}
	}
	return &entry.Snapshot{
		Root: "/x",
		Entries: []entry.Entry{
			mk("movie.mkv", 240<<20),
			mk("backup.tar", 120<<20),
			mk("render.mov", 48<<20),
			mk("dataset.csv", 12<<20),
			mk("empty.txt", 0),
			{Name: "videos", Rel: "videos", Parent: -1, Depth: 1, Kind: entry.KindDir, Last: true,
				Has: allNeeds, Meta: fullMeta(128, 0o755|1<<31, entry.KindDir)},
		},
	}
}

func trueOpts(t *testing.T, width int) Options {
	t.Helper()
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	return Options{
		Width:     width,
		Style:     theme.NewStyle(th, theme.TrueColor, false),
		Now:       testTime,
		UserName:  func(uint32) string { return "dev" },
		GroupName: func(uint32) string { return "staff" },
	}
}

func TestSizeColorThresholds(t *testing.T) {
	o := trueOpts(t, 200)
	o.SizeColor = true
	got := render(t, "long", sizeSnap(), o)
	st := o.Style
	for _, want := range []string{
		st.Prefix(theme.RoleSizeHot) + "240M",
		st.Prefix(theme.RoleSizeHot) + "120M",
		st.Prefix(theme.RoleSizeWarm) + " 48M",
		st.Prefix(theme.RoleSize) + " 12M",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// Directory rows keep the normal size role and the "-" placeholder.
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "videos") && strings.Contains(line, st.Prefix(theme.RoleSizeHot)) {
			t.Fatalf("directory painted as hot: %q", line)
		}
	}

	o.SizeColor = false
	plain := render(t, "long", sizeSnap(), o)
	if strings.Contains(plain, st.Prefix(theme.RoleSizeHot)+"240M") || strings.Contains(plain, st.Prefix(theme.RoleSizeWarm)+" 48M") {
		t.Fatal("size colors leaked when disabled")
	}
}

func TestSizeColorFloor(t *testing.T) {
	snap := &entry.Snapshot{Entries: []entry.Entry{
		{Name: "small", Rel: "small", Parent: -1, Kind: entry.KindFile, Has: allNeeds,
			Meta: fullMeta(1024, 0o644, entry.KindFile)},
	}}
	o := trueOpts(t, 120)
	o.SizeColor = true
	got := render(t, "long", snap, o)
	if strings.Contains(got, o.Style.Prefix(theme.RoleSizeHot)) {
		t.Fatal("files below the 1 MiB floor must not be painted")
	}
}

func TestSizeBars(t *testing.T) {
	o := trueOpts(t, 200)
	o.Bars = true
	got := render(t, "long", sizeSnap(), o)
	plain := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(got, "")
	for _, want := range []string{"██████ 240M", "███░░░ 120M", "█░░░░░  48M"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing bar %q in:\n%s", want, plain)
		}
	}
	if !strings.Contains(got, o.Style.Prefix(theme.RoleSizeHot)+"██████") {
		t.Fatal("hot bar is not accented")
	}

	// Directories get blank bar cells, not a glyph.
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "videos") && strings.Contains(line, "█") {
			t.Fatalf("directory bar should be blank: %q", line)
		}
	}
}

func TestSizeBarsNeedWidth(t *testing.T) {
	for _, width := range []int{0, 60, 80} {
		o := trueOpts(t, width)
		o.Bars = true
		got := render(t, "long", sizeSnap(), o)
		if strings.ContainsAny(got, "█░") {
			t.Fatalf("width %d should not draw bars:\n%s", width, got)
		}
	}
	o := trueOpts(t, 100)
	o.Bars = true
	if got := render(t, "long", sizeSnap(), o); !strings.Contains(got, "█") {
		t.Fatal("width 100 should draw bars")
	}
}

func TestSizeBarsRespectWidthFloor(t *testing.T) {
	// Bars need >80 columns; below that they are omitted while owner/group stay.
	o := opts(t, 78)
	o.Bars = true
	got := render(t, "long", sizeSnap(), o)
	if strings.ContainsAny(got, "█░") {
		t.Fatalf("bars should be omitted at width 78:\n%s", got)
	}
	if !strings.Contains(got, "dev") || !strings.Contains(got, "staff") {
		t.Fatalf("owner/group should survive without bars:\n%s", got)
	}
}

func treeSizeSnap() *entry.Snapshot {
	mk := func(name, rel string, parent int32, kind entry.Kind, size int64, nlink uint32, ino uint64, last bool) entry.Entry {
		e := entry.Entry{
			Name: name, Rel: rel, Parent: parent, Depth: 1, Kind: kind, Last: last,
			Has:  allNeeds,
			Meta: entry.Meta{Size: size, Mode: 0o644, ModTime: testTime, Nlink: nlink, Dev: 1, Ino: ino, Blocks: size / 512},
		}
		if kind == entry.KindDir {
			e.Meta.Mode = 0o755 | 1<<31
			e.Meta.Nlink = 2
		}
		return e
	}
	return &entry.Snapshot{
		Root: "/x",
		Entries: []entry.Entry{
			mk("a", "a", -1, entry.KindDir, 128, 2, 1, false),
			mk("f1", "a/f1", 0, entry.KindFile, 100, 2, 9, false),
			mk("f2", "a/f2", 0, entry.KindFile, 200, 1, 3, false),
			mk("hard", "a/hard", 0, entry.KindFile, 100, 2, 9, true),
			mk("b", "b", -1, entry.KindFile, 50, 1, 4, true),
		},
	}
}

func TestTreeDirectorySizes(t *testing.T) {
	o := opts(t, 120)
	o.DirSizes = true
	got := render(t, "tree", treeSizeSnap(), o)

	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "a/") && !strings.Contains(line, "300B") {
			t.Fatalf("a should show 300B (hardlink counted once): %q", line)
		}
	}
	if strings.Contains(got, "400B") {
		t.Fatalf("hardlink was double counted:\n%s", got)
	}
	if !strings.Contains(got, "50B") {
		t.Fatalf("file size missing:\n%s", got)
	}

	o.DirSizes = false
	plain := render(t, "tree", treeSizeSnap(), o)
	if strings.Contains(plain, "300B") {
		t.Fatalf("directory totals leaked without --sizes:\n%s", plain)
	}
}

func TestTreeSizesMarkPartialDirectories(t *testing.T) {
	snap := &entry.Snapshot{
		Root: "/x",
		Entries: []entry.Entry{
			{Name: "a", Rel: "a", Parent: -1, Depth: 1, Kind: entry.KindDir, Last: true, Has: allNeeds,
				Meta: fullMeta(128, 0o755|1<<31, entry.KindDir)},
			{Name: "f", Rel: "a/f", Parent: 0, Depth: 2, Kind: entry.KindFile, Has: allNeeds,
				Meta: fullMeta(120, 0o644, entry.KindFile)},
			{Name: "deep", Rel: "a/deep", Parent: 0, Depth: 2, Kind: entry.KindDir, Last: true, Unscanned: true, Has: allNeeds,
				Meta: fullMeta(128, 0o755|1<<31, entry.KindDir)},
		},
	}
	o := opts(t, 120)
	o.DirSizes = true
	got := render(t, "tree", snap, o)
	if !strings.Contains(got, "≥120B") {
		t.Fatalf("partial directory total should be marked ≥:\n%s", got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("unscanned directory should show …:\n%s", got)
	}
}

func TestSizePlaceholdersAreMuted(t *testing.T) {
	o := trueOpts(t, 200)
	got := render(t, "long", sizeSnap(), o)
	if !strings.Contains(got, o.Style.Prefix(theme.RoleMuted)+"   -") {
		t.Fatalf("directory placeholder should be muted:\n%s", got)
	}
	if !strings.Contains(got, o.Style.Prefix(theme.RoleSize)+"240M") {
		t.Fatalf("long file sizes should stay readable:\n%s", got)
	}

	o = trueOpts(t, 120)
	got = render(t, "tree", treeSizeSnap(), o)
	if !strings.Contains(got, o.Style.Prefix(theme.RoleMuted)+"    -") {
		t.Fatalf("tree placeholder should be muted:\n%s", got)
	}
	if !strings.Contains(got, o.Style.Prefix(theme.RoleSize)+" 200B") {
		t.Fatalf("tree file sizes should keep the size accent:\n%s", got)
	}
}
