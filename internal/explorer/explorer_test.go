package explorer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
)

var testTime = time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)

const need = entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink

func testStyle(t *testing.T) *theme.Style {
	t.Helper()
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	return theme.NewStyle(th, theme.NoColor, false)
}

func testModel(t *testing.T) *Model {
	t.Helper()
	m := New(Options{
		Root:  "/root",
		Style: testStyle(t),
		Home:  "/home/dev",
	})
	m.setNow(testTime)
	m.resize(120, 30)
	return m
}

func file(name string, sizes ...int64) entry.Entry {
	size := int64(100)
	if len(sizes) > 0 {
		size = sizes[0]
	}
	return entry.Entry{
		Name: name, Rel: name, Kind: entry.KindFile,
		Has: need,
		Meta: entry.Meta{
			Size: size, Mode: 0o644, ModTime: testTime,
			UID: 501, GID: 20, Nlink: 1, Dev: 1, Ino: uint64(len(name) + 1),
		},
	}
}

func exec(name string) entry.Entry {
	e := file(name, 100)
	e.Meta.Mode = 0o755
	return e
}

func dir(name string) entry.Entry {
	return entry.Entry{
		Name: name, Rel: name, Kind: entry.KindDir,
		Has:  need,
		Meta: entry.Meta{Size: 96, Mode: fs.ModeDir | 0o755, ModTime: testTime, UID: 501, GID: 20, Nlink: 2},
	}
}

func load(m *Model, entries ...entry.Entry) {
	m.setChildren(m.root, &entry.Snapshot{Entries: entries})
	m.clampCursor()
}

func TestNavigationAndResize(t *testing.T) {
	m := testModel(t)
	load(m, file("a"), file("b"), file("c"))
	if len(m.visible()) != 3 {
		t.Fatalf("visible=%d", len(m.visible()))
	}
	m.handleKey(key{name: "down"})
	m.handleKey(key{name: "down"})
	if m.cursor != 2 {
		t.Fatalf("cursor=%d", m.cursor)
	}
	m.handleKey(key{name: "down"})
	if m.cursor != 2 {
		t.Fatalf("cursor should clamp at the end, got %d", m.cursor)
	}
	m.handleKey(key{name: "home"})
	if m.cursor != 0 || m.offset != 0 {
		t.Fatalf("home cursor=%d offset=%d", m.cursor, m.offset)
	}
	m.handleKey(key{name: "end"})
	if m.cursor != 2 {
		t.Fatalf("end cursor=%d", m.cursor)
	}
	m.resize(30, 10)
	if m.width != 30 || m.height != 10 {
		t.Fatalf("resize=%dx%d", m.width, m.height)
	}
	m.resize(5, 2)
	if m.width != 20 || m.height != 8 {
		t.Fatalf("minimum resize=%dx%d", m.width, m.height)
	}
}

func TestExpandCollapse(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"), file("readme"))
	cmd := m.handleKey(key{name: "right"})
	if cmd == nil {
		t.Fatal("expanding an unloaded directory should start a load")
	}
	n := m.find("/root/src")
	if n == nil || !n.expanded || !n.loading {
		t.Fatalf("node=%+v", n)
	}
	// Deliver the load result.
	snap := &entry.Snapshot{Entries: []entry.Entry{file("main.go"), file("util.go")}}
	m.onDirLoaded(dirLoadedMsg{treeGen: m.treeGen, token: n.token, path: n.path, snap: snap})
	if !n.loaded || len(n.children) != 2 {
		t.Fatalf("children=%d loaded=%v", len(n.children), n.loaded)
	}
	vis := m.visible()
	if len(vis) != 4 {
		t.Fatalf("visible=%d", len(vis))
	}
	m.cursor = 0
	m.handleKey(key{name: "left"})
	if n.expanded {
		t.Fatal("left should collapse")
	}
	if len(m.visible()) != 2 {
		t.Fatalf("visible after collapse=%d", len(m.visible()))
	}
}

func TestLeftGoesUpAtTopLevel(t *testing.T) {
	m := testModel(t)
	load(m, file("readme"), dir("src"))
	m.cursor = 0
	m.handleKey(key{name: "left"})
	if m.root.path != "/" {
		t.Fatalf("left at top level should go up, root=%q", m.root.path)
	}

	// A directory collapses first; a second left goes up.
	m = testModel(t)
	load(m, dir("src"))
	src := m.find("/root/src")
	m.setChildren(src, &entry.Snapshot{Entries: []entry.Entry{file("a")}})
	m.cursor = 0
	m.handleKey(key{name: "left"})
	if src.expanded {
		t.Fatal("first left should collapse")
	}
	m.handleKey(key{name: "left"})
	if m.root.path != "/" {
		t.Fatalf("second left should go up, root=%q", m.root.path)
	}

	// Never above the filesystem root.
	m = testModel(t)
	m.root.path = "/"
	m.root.e.Name = "/"
	load(m, file("a"))
	m.cursor = 0
	m.handleKey(key{name: "left"})
	if m.root.path != "/" {
		t.Fatalf("root moved above /: %q", m.root.path)
	}
}

func TestEnterAndGoUp(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"))
	m.handleKey(key{name: "enter"})
	if m.root.path != "/root/src" {
		t.Fatalf("root=%q", m.root.path)
	}
	if !strings.Contains(m.root.path, "src") {
		t.Fatal("root did not change")
	}
	m.handleKey(key{name: "backspace"})
	if m.root.path != "/root" {
		t.Fatalf("up root=%q", m.root.path)
	}
}

func TestSortCycle(t *testing.T) {
	m := testModel(t)
	load(m, file("small", 10), file("large", 100), dir("zzz"))
	names := func() []string {
		var out []string
		for _, n := range m.visible() {
			out = append(out, n.e.Name)
		}
		return out
	}
	if got := names(); got[0] != "zzz" || got[1] != "large" {
		t.Fatalf("name sort=%v", got)
	}
	m.handleKey(key{name: "s"}) // size; directories stay first
	if got := names(); got[0] != "zzz" || got[1] != "large" || got[2] != "small" {
		t.Fatalf("size sort=%v", got)
	}
	m.handleKey(key{name: "s"}) // time (all equal -> name tie-break)
	m.handleKey(key{name: "s"}) // type
	if sortName(m.sort) != "type" {
		t.Fatalf("sort=%v", m.sort)
	}
	m.handleKey(key{name: "s"})
	if sortName(m.sort) != "name" {
		t.Fatalf("sort cycle did not wrap: %v", m.sort)
	}
}

func TestFiltering(t *testing.T) {
	m := testModel(t)
	load(m, file("main.go"), file("image.png"), dir("src"))
	m.handleKey(key{name: "/"})
	for _, r := range "main" {
		m.handleKey(key{name: string(r), text: string(r)})
	}
	m.handleKey(key{name: "enter"})
	if m.filterMode || m.filter != "main" {
		t.Fatalf("filter=%q mode=%v", m.filter, m.filterMode)
	}
	vis := m.visible()
	if len(vis) != 1 || vis[0].e.Name != "main.go" {
		t.Fatalf("filtered=%v", namesOf(vis))
	}
	m.handleKey(key{name: "esc"})
	if m.filter != "" || len(m.visible()) != 3 {
		t.Fatalf("esc did not clear filter (filter=%q visible=%d)", m.filter, len(m.visible()))
	}
}

func TestFilterIncludesNestedLoaded(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"))
	src := m.find("/root/src")
	m.setChildren(src, &entry.Snapshot{Entries: []entry.Entry{file("deep.go")}})
	m.filter = "deep"
	vis := m.visible()
	if len(vis) != 1 || vis[0].e.Name != "deep.go" {
		t.Fatalf("nested filter=%v", namesOf(vis))
	}
}

func TestSelectionAndCopy(t *testing.T) {
	m := testModel(t)
	load(m, file("a"), file("b"))
	m.handleKey(key{name: "space"})
	if _, ok := m.selected["/root/a"]; !ok {
		t.Fatalf("selection=%v", m.selected)
	}
	if m.cursor != 1 {
		t.Fatalf("cursor should advance after selecting, got %d", m.cursor)
	}
	m.handleKey(key{name: "a"})
	if len(m.selected) != 2 {
		t.Fatalf("select all=%v", m.selected)
	}
	m.handleKey(key{name: "c"})
	if len(m.selected) != 0 {
		t.Fatalf("clear=%v", m.selected)
	}
	m.cursor = 1
	cmd := m.handleKey(key{name: "y"})
	if cmd == nil {
		t.Fatal("copy should return a command")
	}
	if !strings.Contains(m.statusMsg, "copied 1 path") {
		t.Fatalf("status=%q", m.statusMsg)
	}
	m.handleKey(key{name: "a"})
	if !strings.Contains(m.statusMsg, "2 selected") {
		t.Fatalf("status=%q", m.statusMsg)
	}
}

func TestOsc52(t *testing.T) {
	seq := osc52("a\nb")
	if !strings.HasPrefix(seq, "\x1b]52;c;") || !strings.HasSuffix(seq, "\a") {
		t.Fatalf("osc52=%q", seq)
	}
	if strings.Contains(seq, "a\nb") {
		t.Fatal("paths must be base64 encoded")
	}
}

func TestStaleLoadsAreDiscarded(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"))
	n := m.find("/root/src")
	m.handleKey(key{name: "right"})
	oldGen, token := m.treeGen, n.token
	m.handleKey(key{name: "enter"}) // changes root, increments generation
	m.onDirLoaded(dirLoadedMsg{treeGen: oldGen, token: token, path: n.path, snap: &entry.Snapshot{Entries: []entry.Entry{file("stale")}}})
	if m.find("/root/src/stale") != nil {
		t.Fatal("stale load was applied")
	}

	// Preview tokens behave the same way.
	m.previewToken = 7
	m.onPreviewLoaded(previewLoadedMsg{token: 6, path: "x", lines: []string{"stale"}})
	if len(m.preview.lines) != 0 {
		t.Fatal("stale preview was applied")
	}
}

func TestScrollPreview(t *testing.T) {
	m := testModel(t)
	load(m, file("a"))
	m.preview = previewState{path: "/root/a", requested: true, lines: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}}
	m.handleKey(key{name: "]"})
	if m.preview.offset != 5 {
		t.Fatalf("offset=%d", m.preview.offset)
	}
	m.handleKey(key{name: "]"})
	m.handleKey(key{name: "]"})
	if m.preview.offset != 9 {
		t.Fatalf("offset should clamp to the last line, got %d", m.preview.offset)
	}
	m.handleKey(key{name: "["})
	if m.preview.offset != 4 {
		t.Fatalf("offset=%d", m.preview.offset)
	}
}

func TestScrollPreviewKeys(t *testing.T) {
	m := testModel(t)
	load(m, file("a"))
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	m.preview = previewState{path: "/root/a", requested: true, lines: lines}

	m.handleKey(key{name: "ctrl+d"})
	afterDown := m.preview.offset
	if afterDown == 0 {
		t.Fatal("ctrl+d did not scroll the preview")
	}
	m.handleKey(key{name: "ctrl+u"})
	if m.preview.offset >= afterDown {
		t.Fatalf("ctrl+u offset=%d after down=%d", m.preview.offset, afterDown)
	}
	before := m.preview.offset
	m.handleKey(key{name: "J"})
	if m.preview.offset != before+1 {
		t.Fatalf("J offset=%d want %d", m.preview.offset, before+1)
	}
	m.handleKey(key{name: "K"})
	if m.preview.offset != before {
		t.Fatalf("K offset=%d want %d", m.preview.offset, before)
	}
}

func TestPreviewScrollHint(t *testing.T) {
	m := testModel(t)
	load(m, file("a"))
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	m.preview = previewState{path: "/root/a", requested: true, lines: lines}
	if out := m.render(); !strings.Contains(out, "[ ] scroll") {
		t.Fatalf("scroll hint missing:\n%s", out)
	}
	m.preview.lines = []string{"short"}
	if out := m.render(); strings.Contains(out, "[ ] scroll") {
		t.Fatalf("scroll hint shown for a short preview:\n%s", out)
	}
}

func TestRenderLayout(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"), exec("run.sh"), file("readme.md"))
	// Put the cursor on the file so the preview pane has content.
	m.cursor = 2
	m.preview = previewState{path: "/root/readme.md", requested: true, lines: []string{"# hello", "body"}}
	out := m.render()
	lines := strings.Split(out, "\n")
	if len(lines) != m.height {
		t.Fatalf("lines=%d want %d", len(lines), m.height)
	}
	for _, line := range lines {
		if w := text.Width(line); w > m.width {
			t.Fatalf("line %d cells: %q", w, line)
		}
	}
	if !strings.Contains(out, "lsdx") || !strings.Contains(out, "readme.md") {
		t.Fatalf("missing header or entry:\n%s", out)
	}
	if !strings.Contains(out, "# hello") {
		t.Fatalf("preview missing:\n%s", out)
	}
	if !strings.Contains(out, "sort:name") {
		t.Fatalf("status missing:\n%s", out)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("NoColor render emitted escapes")
	}
}

func TestRenderAllWidths(t *testing.T) {
	for _, w := range []int{20, 30, 40, 60, 80, 96, 120, 160} {
		for _, h := range []int{8, 12, 24, 40} {
			m := testModel(t)
			load(m, dir("a-very-long-directory-name"), file("a-long-file-name.md"), exec("run.sh"))
			m.resize(w, h)
			m.cursor = 2
			m.preview = previewState{path: "/root/a-long-file-name.md", requested: true, lines: []string{"one", "two"}}
			m.selected["/root/run.sh"] = struct{}{}
			out := m.render()
			lines := strings.Split(out, "\n")
			if len(lines) != h {
				t.Fatalf("%dx%d: lines=%d", w, h, len(lines))
			}
			for _, line := range lines {
				if lw := text.Width(line); lw > w {
					t.Fatalf("%dx%d: line %d cells: %q", w, h, lw, line)
				}
			}
		}
	}
}

func TestPreviewPaneKeepsDividerColumn(t *testing.T) {
	m := testModel(t)
	load(m, file("go.mod", 1100))
	m.resize(120, 30)
	m.cursor = 0
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "line " + string(rune('a'+i%26))
	}
	m.preview = previewState{path: "/root/go.mod", requested: true, lines: lines}
	out := strings.Split(m.render(), "\n")
	listW := 120 * 55 / 100
	body := out[2 : 2+m.listHeight()]
	for i, line := range body {
		if got := text.Width(line); got != 120 {
			t.Fatalf("row %d width=%d want 120: %q", i, got, line)
		}
		idx := strings.Index(line, "│")
		if idx < 0 {
			t.Fatalf("row %d has no divider: %q", i, line)
		}
		if col := text.Width(line[:idx]); col != listW+1 {
			t.Fatalf("row %d divider at %d, want %d: %q", i, col, listW+1, line)
		}
	}
}

func TestRenderNarrowHidesPreview(t *testing.T) {
	m := testModel(t)
	load(m, file("a"))
	m.resize(70, 24)
	out := m.render()
	if strings.Contains(out, " │ ") {
		t.Fatalf("narrow layout should not split panes:\n%s", out)
	}
}

func TestHelpOverlay(t *testing.T) {
	m := testModel(t)
	load(m, file("a"))
	m.handleKey(key{name: "?"})
	out := m.render()
	if !strings.Contains(out, "LSDX explorer") || !strings.Contains(out, "copy absolute") || !strings.Contains(out, "open in default app") {
		t.Fatalf("help missing:\n%s", out)
	}
	m.handleKey(key{name: "?"})
	if m.help {
		t.Fatal("help did not close")
	}
}

func TestEmptyDirectory(t *testing.T) {
	m := testModel(t)
	load(m)
	out := m.render()
	if !strings.Contains(out, "(empty)") {
		t.Fatalf("empty state missing:\n%s", out)
	}
}

func namesOf(ns []*node) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.e.Name
	}
	return out
}

func TestGitIgnoreFiltersLoadedChildren(t *testing.T) {
	root := t.TempDir()
	writeFile := func(rel, data string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(".gitignore", "*.log\nbuild/\n")
	writeFile("keep.txt", "keep")
	writeFile("a.log", "log")
	writeFile("build/out.o", "obj")

	m := New(Options{Root: root, Style: testStyle(t), GitIgnore: true})
	m.resize(120, 30)
	if msg := m.Init()(); msg != nil {
		m.Update(msg)
	}

	var names []string
	for _, c := range m.root.children {
		names = append(names, c.e.Name)
	}
	got := strings.Join(names, ",")
	if strings.Contains(got, "a.log") || strings.Contains(got, "build") {
		t.Fatalf("gitignore not applied in explorer: %s", got)
	}
	if !strings.Contains(got, "keep.txt") {
		t.Fatalf("keep.txt missing: %s", got)
	}
}

func TestIgnoreGlobsFilterExplorer(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"keep.txt", "skip.tmp"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := New(Options{Root: root, Style: testStyle(t), Ignore: []string{"*.tmp"}})
	m.resize(120, 30)
	if msg := m.Init()(); msg != nil {
		m.Update(msg)
	}
	if len(m.root.children) != 1 || m.root.children[0].e.Name != "keep.txt" {
		t.Fatalf("ignore glob not applied: %d children", len(m.root.children))
	}
}

func TestRecursiveFind(t *testing.T) {
	root := t.TempDir()
	write := func(rel, data string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("src/main.go", "package main\n")
	write("src/util/helper.go", "package util\n")
	write("docs/readme.md", "readme\n")
	write("node_modules/pkg/index.js", "js\n")
	write(".gitignore", "node_modules/\n")

	m := New(Options{Root: root, Style: testStyle(t), GitIgnore: true})
	m.resize(120, 30)
	if msg := m.Init()(); msg != nil {
		m.Update(msg)
	}

	cmd := m.handleKey(key{name: "ctrl+f"})
	if cmd == nil {
		t.Fatal("ctrl+f should start the index")
	}
	if msg := cmd(); msg != nil {
		m.Update(msg)
	}
	for _, r := range "main" {
		m.handleKey(key{name: string(r)})
	}
	if len(m.searchNodes) == 0 {
		t.Fatal("no find results for main")
	}
	if got := m.searchNodes[0].e.Name; got != "main.go" {
		t.Fatalf("best match=%q", got)
	}
	// Searching the ignored dependency must not surface it.
	m.handleKey(key{name: "ctrl+u"})
	for _, r := range "index" {
		m.handleKey(key{name: string(r)})
	}
	for _, n := range m.searchNodes {
		if strings.Contains(n.path, "node_modules") {
			t.Fatalf("find leaked an ignored path: %s", n.path)
		}
	}

	m.handleKey(key{name: "esc"})
	if m.search != "" || m.searchMode {
		t.Fatalf("esc should close find: %q %v", m.search, m.searchMode)
	}
	if len(m.visible()) == 0 {
		t.Fatal("tree should be visible again")
	}
}

func TestFindKindFilter(t *testing.T) {
	m := testModel(t)
	load(m, dir("src"), file("src.go"))
	// Simulate a completed index without touching the filesystem.
	m.searchIndex = []searchEntry{
		{e: dir("src"), path: "/root/src"},
		{e: file("src.go"), path: "/root/src.go"},
	}
	m.search = "src"
	m.recomputeSearch()
	if len(m.searchNodes) != 2 {
		t.Fatalf("matches=%d", len(m.searchNodes))
	}
	m.cycleKind() // files
	for _, n := range m.searchNodes {
		if n.e.Kind == entry.KindDir {
			t.Fatal("files filter kept a directory")
		}
	}
	m.cycleKind() // dirs
	for _, n := range m.searchNodes {
		if n.e.Kind != entry.KindDir {
			t.Fatal("dirs filter kept a file")
		}
	}
	m.cycleKind() // all
	if len(m.searchNodes) != 2 {
		t.Fatalf("all filter matches=%d", len(m.searchNodes))
	}
}

func TestToggleHidden(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".hidden", "visible"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := New(Options{Root: root, Style: testStyle(t)})
	m.resize(120, 30)
	if msg := m.Init()(); msg != nil {
		m.Update(msg)
	}
	if len(m.root.children) != 1 {
		t.Fatalf("hidden file leaked: %d children", len(m.root.children))
	}
	cmd := m.handleKey(key{name: "H"})
	if cmd == nil {
		t.Fatal("H should reload the directory")
	}
	if msg := cmd(); msg != nil {
		m.Update(msg)
	}
	if len(m.root.children) != 2 {
		t.Fatalf("H did not show hidden entries: %d children", len(m.root.children))
	}
}

func TestChooseCurrentFileAndSelection(t *testing.T) {
	m := New(Options{Root: "/root", Style: testStyle(t), Choose: true})
	m.resize(120, 30)
	load(m, file("a"), file("b"))
	m.handleKey(key{name: "enter"})
	if len(m.chosen) != 1 || m.chosen[0] != "/root/a" {
		t.Fatalf("choose current=%v", m.chosen)
	}

	m = New(Options{Root: "/root", Style: testStyle(t), Choose: true})
	m.resize(120, 30)
	load(m, file("a"), file("b"))
	m.handleKey(key{name: "space"}) // select a, cursor advances
	m.handleKey(key{name: "enter"})
	if len(m.chosen) != 1 || m.chosen[0] != "/root/a" {
		t.Fatalf("choose selection=%v", m.chosen)
	}
}

func TestChooseDirectoryNavigates(t *testing.T) {
	m := New(Options{Root: "/root", Style: testStyle(t), Choose: true})
	m.resize(120, 30)
	load(m, dir("sub"))
	cmd := m.handleKey(key{name: "enter"})
	if len(m.chosen) != 0 {
		t.Fatalf("enter on a directory must navigate, got %v", m.chosen)
	}
	if cmd == nil {
		t.Fatal("enter on a directory should load it")
	}
}

func TestCopyFormatting(t *testing.T) {
	paths := []string{"/root/src/a.go", "/root/b.txt"}
	if got, label := formatPaths(paths, copyRel, "/root"); got != "src/a.go\nb.txt" || label != "relative path" {
		t.Fatalf("rel=%q %q", got, label)
	}
	if got, label := formatPaths(paths, copyName, "/root"); got != "a.go\nb.txt" || label != "name" {
		t.Fatalf("name=%q %q", got, label)
	}
	if got, label := formatPaths(paths, copyJSON, "/root"); got != `["/root/src/a.go","/root/b.txt"]` || label != "JSON path" {
		t.Fatalf("json=%q %q", got, label)
	}
}

func TestStatusAndHelpKeysUseAccent(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	load(m, file("a"))
	m.resize(120, 30)

	status := strings.Split(m.render(), "\n")[m.height-1]
	for _, want := range []string{
		m.style.Prefix(theme.RoleHeader) + "?",
		m.style.Prefix(theme.RoleHeader) + "space",
		m.style.Prefix(theme.RoleMuted) + " help",
	} {
		if !strings.Contains(status, want) {
			t.Fatalf("status missing %q:\n%q", want, status)
		}
	}

	m.help = true
	help := m.render()
	if !strings.Contains(help, m.style.Prefix(theme.RoleHeader)+"↑/k") {
		t.Fatalf("help keys are not accented:\n%q", help)
	}
}
