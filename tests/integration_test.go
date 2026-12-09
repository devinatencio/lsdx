package tests

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/version"
)

var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lsdx-it-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binPath = filepath.Join(dir, "lsdx")
	build := exec.Command("go", "build", "-o", binPath, "../cmd/lsdx")
	build.Stderr = os.Stderr
	build.Stdout = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build failed:", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	stdout string
	stderr string
	code   int
}

func run(t *testing.T, dir string, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	r := result{stdout: out.String(), stderr: errb.String()}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			r.code = ee.ExitCode()
		} else {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return r
}

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "beta.txt"), "beta")
	write(t, filepath.Join(dir, "alpha.go"), "package alpha\n")
	write(t, filepath.Join(dir, "script.sh"), "#!/bin/sh\n")
	write(t, filepath.Join(dir, ".hidden"), "x")
	if err := os.MkdirAll(filepath.Join(dir, "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "nested", "inner.md"), "inner")
	write(t, filepath.Join(dir, "nested", "deep", "leaf.txt"), "leaf")
	if err := os.Symlink("beta.txt", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(dir, "broken")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "script.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 10), uint8(y * 10), 120, 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestVersionAndHelp(t *testing.T) {
	dir := t.TempDir()
	r := run(t, dir, nil, "--version")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "lsdx ") {
		t.Fatalf("version: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	r = run(t, dir, nil, "--help")
	if r.code != 0 {
		t.Fatalf("help code=%d", r.code)
	}
	for _, want := range []string{"--tree", "--json", "Views", "LSDX lists directories"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("help missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestJSONMatchesDirectory(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--json", "--all")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		Root    string `json:"root"`
		Entries []struct {
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Size   *int64 `json:"size"`
			Target string `json:"target"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("bad json: %v\n%s", err, r.stdout)
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != len(des) {
		t.Fatalf("json entries=%d dir entries=%d", len(doc.Entries), len(des))
	}
	kinds := map[string]string{}
	targets := map[string]string{}
	for _, e := range doc.Entries {
		kinds[e.Name] = e.Kind
		targets[e.Name] = e.Target
	}
	if kinds["broken"] != "broken-symlink" || targets["broken"] != "missing" {
		t.Fatalf("broken link not classified: %v / %q", kinds["broken"], targets["broken"])
	}
	if kinds["nested"] != "dir" || kinds["script.sh"] != "file" {
		t.Fatalf("kinds=%v", kinds)
	}
	if kinds["alias"] != "symlink" || targets["alias"] != "beta.txt" {
		t.Fatalf("alias=%v/%q", kinds["alias"], targets["alias"])
	}
}

func TestDefaultSkipsHiddenAndIsPlainWhenPiped(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, []string{"TERM=dumb"}, "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 non-hidden entries, got %d:\n%s", len(lines), r.stdout)
	}
	for _, line := range lines {
		if strings.Contains(line, ".hidden") {
			t.Fatalf("hidden entry leaked: %q", line)
		}
		if strings.ContainsAny(line, "\x1b") {
			t.Fatalf("color escaped into --color=never output: %q", line)
		}
		if strings.Contains(line, "  ") {
			t.Fatalf("piped output should be one entry per line: %q", line)
		}
	}
	r = run(t, dir, nil, "--all", "--json")
	if !strings.Contains(r.stdout, ".hidden") {
		t.Fatalf("--all did not include hidden entries")
	}
}

func TestTreeDepth(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--tree", "--depth", "2", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"├──", "└──", "inner.md", "deep"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("tree missing %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "leaf.txt") {
		t.Fatalf("depth 2 leaked depth 3:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "--tree", "--depth", "3", "--color=never", "--icons=never", "nested")
	if !strings.Contains(r.stdout, "leaf.txt") {
		t.Fatalf("depth 3 should include leaf.txt:\n%s", r.stdout)
	}
}

func TestShortTreeFlag(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "-T", "--depth", "2", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("-T: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "├──") || !strings.Contains(r.stdout, "inner.md") {
		t.Fatalf("-T did not render a tree:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, "leaf.txt") {
		t.Fatalf("-T --depth 2 leaked depth 3:\n%s", r.stdout)
	}
}

func TestShortSortFlags(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "small.txt"), 10)
	writeSized(t, filepath.Join(dir, "medium.txt"), 100)
	writeSized(t, filepath.Join(dir, "large.txt"), 1000)
	writeSized(t, filepath.Join(dir, ".hidden"), 5)

	// Make time order the opposite of size order so -S and -t cannot pass
	// each other's test by accident.
	base := time.Now().Add(-2 * time.Hour)
	for name, at := range map[string]time.Time{
		"small.txt":  base.Add(20 * time.Minute),
		"medium.txt": base.Add(10 * time.Minute),
		"large.txt":  base,
		".hidden":    base,
	} {
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}

	order := func(out string, names ...string) bool {
		last := -1
		for _, name := range names {
			i := strings.Index(out, name)
			if i < 0 || i <= last {
				return false
			}
			last = i
		}
		return true
	}

	r := run(t, dir, nil, "-alS", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("-alS: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, ".hidden") {
		t.Fatalf("-alS did not include hidden entries:\n%s", r.stdout)
	}
	if !order(r.stdout, "large.txt", "medium.txt", "small.txt", ".hidden") {
		t.Fatalf("-alS is not largest-first:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "-alt", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("-alt: code=%d err=%s", r.code, r.stderr)
	}
	if !order(r.stdout, "small.txt", "medium.txt", "large.txt") {
		t.Fatalf("-alt is not newest-first:\n%s", r.stdout)
	}

	// -r flips the ls-style descending order.
	r = run(t, dir, nil, "-alSr", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("-alSr: code=%d err=%s", r.code, r.stderr)
	}
	if !order(r.stdout, ".hidden", "small.txt", "medium.txt", "large.txt") {
		t.Fatalf("-alSr is not smallest-first:\n%s", r.stdout)
	}
}

func TestExitCodes(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"missing path", []string{"definitely-not-here"}, 1},
		{"bad sort", []string{"--sort", "colour"}, 2},
		{"sort size+time", []string{"-S", "-t"}, 2},
		{"sort shortcut and --sort", []string{"-S", "--sort", "name"}, 2},
		{"depth without tree", []string{"--depth", "2"}, 2},
		{"interactive conflict", []string{"--interactive", "--tree"}, 2},
		{"tree short conflict", []string{"-T", "-1"}, 2},
		{"images alone", []string{"--images", "kitty"}, 2},
		{"images invalid", []string{"--interactive", "--images", "bogus"}, 2},
		{"across long", []string{"-alx", "--color=never"}, 0},
		{"human readable alias", []string{"-alh", "--color=never"}, 0},
		{"conflicting views", []string{"--heatmap", "--git"}, 2},
		{"conflicting layouts", []string{"--tree", "-1"}, 2},
		{"visual+long", []string{"--visual", "--long"}, 2},
		{"mime without smart", []string{"--mime"}, 2},
		{"depth without recursive", []string{"--depth", "2"}, 2},
		{"allocated alone", []string{"--allocated"}, 2},
		{"ok", []string{"--color=never"}, 0},
	} {
		r := run(t, dir, nil, tc.args...)
		if r.code != tc.code {
			t.Errorf("%s: code=%d want %d (stderr=%q)", tc.name, r.code, tc.code, r.stderr)
		}
	}

}

func TestConfigFileIsHonored(t *testing.T) {
	dir := fixture(t)
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	body := "theme: minimal\ncolor: never\nicons: never\nlisting:\n  sort: none\n  all: true\n  depth: 1\n"
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, dir, nil, "--config", cfg, "--json")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, ".hidden") {
		t.Fatalf("config listing.all not applied")
	}
	// Flags still win over the file.
	r = run(t, dir, nil, "--config", cfg, "--color=never", "--json")
	if r.code != 0 {
		t.Fatal(r.stderr)
	}
	if strings.Contains(r.stdout, "\x1b") {
		t.Fatal("unexpected escapes")
	}
}

func TestBrokenPipeExitsCleanly(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 200; i++ {
		write(t, filepath.Join(dir, fmt.Sprintf("file-%03d.txt", i)), "x")
	}
	cmd := exec.Command("sh", "-c", fmt.Sprintf("%q --color=never | head -n 1", binPath))
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pipeline failed: %v\n%s", err, out)
	}
	if len(strings.Split(strings.TrimSpace(string(out)), "\n")) != 1 {
		t.Fatalf("head produced %q", out)
	}
}

func TestSymlinkArgument(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--json", "./alias")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, `"kind":"symlink"`) || !strings.Contains(r.stdout, `"target":"beta.txt"`) {
		t.Fatalf("symlink argument not reported as a link: %s", r.stdout)
	}
}

func TestSizePresentation(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "big.bin"), 2<<20)
	writeSized(t, filepath.Join(dir, "small.bin"), 1024)

	r := run(t, dir, nil, "--bars", "--width", "120", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("bars: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "-rw") || !strings.ContainsAny(r.stdout, "█░") {
		t.Fatalf("--bars should imply long and draw bars:\n%s", r.stdout)
	}

	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("listing:\n  size_color: true\n  bars: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = run(t, dir, nil, "--config", cfg, "--width", "120", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("config: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "-rw") || !strings.ContainsAny(r.stdout, "█░") {
		t.Fatalf("config size_color/bars should imply long:\n%s", r.stdout)
	}
}

func TestTreeSizes(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "a", "f1"), 100)
	writeSized(t, filepath.Join(dir, "a", "f2"), 200)
	writeSized(t, filepath.Join(dir, "a", "deep", "f3"), 300)
	writeSized(t, filepath.Join(dir, "b", "f4"), 50)
	if err := os.Link(filepath.Join(dir, "a", "f1"), filepath.Join(dir, "a", "hard")); err != nil {
		t.Skipf("hardlinks unavailable: %v", err)
	}

	// Without --sizes, directories keep the "-" placeholder.
	r := run(t, dir, nil, "--tree", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("tree: code=%d err=%s", r.code, r.stderr)
	}
	for _, line := range strings.Split(r.stdout, "\n") {
		if strings.Contains(line, "a/") && !strings.Contains(line, " -") {
			t.Fatalf("directory row should show - without --sizes: %q", line)
		}
	}
	if strings.Contains(r.stdout, "600B") {
		t.Fatalf("directory totals leaked without --sizes:\n%s", r.stdout)
	}

	// --sizes shows subtree totals, counting a hardlink once.
	r = run(t, dir, nil, "--tree", "--sizes", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("tree --sizes: code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"a/", "600B", "b/", "50B"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("missing %q in:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "700B") {
		t.Fatalf("hardlink was double counted:\n%s", r.stdout)
	}

	// A depth limit makes ancestor totals lower bounds and unread dirs "…".
	r = run(t, dir, nil, "--tree", "--sizes", "--depth", "2", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("tree --sizes --depth: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "≥300B") || !strings.Contains(r.stdout, "…") {
		t.Fatalf("depth-limited totals should be marked:\n%s", r.stdout)
	}

	// --sizes only makes sense for the tree renderer.
	r = run(t, dir, nil, "--sizes", "--color=never")
	if r.code != 2 || !strings.Contains(r.stderr, "--sizes requires --tree") {
		t.Fatalf("--sizes alone: code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestUnreadableDirectoryIsPartialAndQuiet(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read anything")
	}
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "visible.bin"), 100)
	writeSized(t, filepath.Join(dir, "secret", "hidden.bin"), 5000)
	secret := filepath.Join(dir, "secret")
	if err := os.Chmod(secret, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o755) })

	r := run(t, dir, nil, "--heatmap", "--depth", "0", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "≥") {
		t.Fatalf("unreadable directory should make the total a lower bound:\n%s", r.stdout)
	}
	if !strings.Contains(r.stderr, "1 directory unreadable (permission denied)") {
		t.Fatalf("permission warnings should collapse to one line:\n%s", r.stderr)
	}

	r = run(t, dir, nil, "--heatmap", "--depth", "0", "--quiet", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("quiet: code=%d err=%s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "unreadable") {
		t.Fatalf("--quiet should suppress scan warnings:\n%s", r.stderr)
	}
	if !strings.Contains(r.stdout, "≥") {
		t.Fatalf("quiet must not hide the lower-bound marker:\n%s", r.stdout)
	}

	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("quiet: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = run(t, dir, nil, "--config", cfg, "--heatmap", "--depth", "0", "--color=never", "--icons=never")
	if strings.Contains(r.stderr, "unreadable") {
		t.Fatalf("config quiet should suppress scan warnings:\n%s", r.stderr)
	}
	r = run(t, dir, nil, "--config", cfg, "--quiet=false", "--heatmap", "--depth", "0", "--color=never", "--icons=never")
	if !strings.Contains(r.stderr, "unreadable") {
		t.Fatalf("--quiet=false should override config quiet:\n%s", r.stderr)
	}
}

func TestNumericOwner(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "-ln", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	uid := fmt.Sprintf("%d", os.Getuid())
	gid := fmt.Sprintf("%d", os.Getgid())
	if !strings.Contains(r.stdout, uid) || !strings.Contains(r.stdout, gid) {
		t.Fatalf("numeric ids missing (uid=%s gid=%s):\n%s", uid, gid, r.stdout)
	}
	if !strings.Contains(r.stdout, "rw") {
		t.Fatalf("-n should imply long format:\n%s", r.stdout)
	}
}

func TestMultipleTargets(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--color=never", "--icons=never", "nested", "nested/deep")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "nested:") || !strings.Contains(r.stdout, "nested/deep:") {
		t.Fatalf("missing section headers:\n%s", r.stdout)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func gitFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "config", "user.email", "t@example.com")
	gitRun(t, dir, "config", "user.name", "Test")
	write(t, filepath.Join(dir, "tracked.go"), "package x\n")
	write(t, filepath.Join(dir, "del.txt"), "delete me\n")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "sub", "nested.go"), "package y\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "init")

	write(t, filepath.Join(dir, "tracked.go"), "package x // changed\n")
	write(t, filepath.Join(dir, "sub", "nested.go"), "package y // changed\n")
	write(t, filepath.Join(dir, "untracked.txt"), "new\n")
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestGitIntegration(t *testing.T) {
	dir := gitFixture(t)
	r := run(t, dir, nil, "--git", "--json", "--all")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		Repo struct {
			Root   string `json:"root"`
			Branch string `json:"branch"`
		} `json:"repo"`
		Entries []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
			Git  string `json:"git"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("bad json: %v\n%s", err, r.stdout)
	}
	if doc.Repo.Branch != "main" || doc.Repo.Root == "" {
		t.Fatalf("repo=%+v", doc.Repo)
	}
	states := map[string]string{}
	kinds := map[string]string{}
	for _, e := range doc.Entries {
		states[e.Path] = e.Git
		kinds[e.Path] = e.Kind
	}
	if states["tracked.go"] != "modified" {
		t.Fatalf("tracked.go state=%q", states["tracked.go"])
	}
	if states["untracked.txt"] != "untracked" {
		t.Fatalf("untracked.txt state=%q", states["untracked.txt"])
	}
	if states["del.txt"] != "deleted" || kinds["del.txt"] != "file" {
		t.Fatalf("deleted ghost missing: state=%q kind=%q\n%s", states["del.txt"], kinds["del.txt"], r.stdout)
	}
	r = run(t, dir, nil, "--git", "--tree", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "- del.txt") {
		t.Fatalf("tree does not show deleted ghost:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "main") {
		t.Fatalf("branch header missing:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--git", "--color=never", "--icons=never", "sub")
	if !strings.Contains(r.stdout, "nested.go") || !strings.Contains(r.stdout, "●") {
		t.Fatalf("subdirectory status not mapped:\n%s", r.stdout)
	}

	// Inside a subdirectory, repo-relative status must be re-keyed.
	r = run(t, dir, nil, "--git", "--json", "sub")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var subDoc struct {
		Entries []struct {
			Path string `json:"path"`
			Git  string `json:"git"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &subDoc); err != nil {
		t.Fatalf("bad json: %v\n%s", err, r.stdout)
	}
	found := false
	for _, e := range subDoc.Entries {
		if e.Path == "nested.go" {
			found = true
			if e.Git != "modified" {
				t.Fatalf("nested.go git=%q", e.Git)
			}
		}
	}
	if !found {
		t.Fatalf("nested.go missing from sub listing:\n%s", r.stdout)
	}
}

func TestGitNonRepoIsSoft(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "plain.txt"), "x")
	env := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir)}
	r := run(t, dir, env, "--git", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("non-repo --git should not fail: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "not a git repository") {
		t.Fatalf("expected a warning, got %q", r.stderr)
	}
	if !strings.Contains(r.stdout, "plain.txt") {
		t.Fatalf("listing missing:\n%s", r.stdout)
	}
}

func TestGitDisabledByConfig(t *testing.T) {
	dir := gitFixture(t)
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("git:\n  enabled: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, dir, nil, "--config", cfg, "--git")
	if r.code != 2 || !strings.Contains(r.stderr, "disabled") {
		t.Fatalf("code=%d err=%q", r.code, r.stderr)
	}
}

func writeSized(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHeatmap(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "big.bin"), 100000)
	writeSized(t, filepath.Join(dir, "sub", "a.dat"), 50000)
	writeSized(t, filepath.Join(dir, "sub", "b.dat"), 25000)
	writeSized(t, filepath.Join(dir, "h1.dat"), 10000)
	if err := os.Link(filepath.Join(dir, "h1.dat"), filepath.Join(dir, "h2.dat")); err != nil {
		t.Skipf("hardlinks unavailable: %v", err)
	}

	r := run(t, dir, nil, "--heatmap", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"5 files", "1 dir", "181K", "apparent", "TOP-LEVEL", "sub/", "LARGEST FILES", "big.bin", "h1.dat", "TOTAL"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("heatmap missing %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "h2.dat") {
		t.Fatalf("hardlink counted twice:\n%s", r.stdout)
	}
	if strings.Contains(r.stderr, "scanning") {
		t.Fatalf("progress leaked into a pipe: %q", r.stderr)
	}

	r = run(t, dir, nil, "--heatmap", "--allocated", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 || !strings.Contains(r.stdout, "on disk") {
		t.Fatalf("allocated mode: code=%d\n%s", r.code, r.stdout)
	}

	r = run(t, dir, nil, "--heatmap", "--depth", "1", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "depth 1") || !strings.Contains(r.stdout, "≥") {
		t.Fatalf("depth limit not surfaced:\n%s", r.stdout)
	}
}

func TestTrashSubcommand(t *testing.T) {
	dir := t.TempDir()
	trashDir := t.TempDir()
	env := []string{"LSDX_TRASH_DIR=" + trashDir}
	for _, d := range []string{filepath.Join(dir, "sub"), filepath.Join(dir, ".git", "objects", "pack")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "big.log"), "big")
	write(t, filepath.Join(dir, "sub", "old.log"), "old")
	write(t, filepath.Join(dir, "small.txt"), "keep")
	write(t, filepath.Join(dir, ".git", "objects", "pack", "x.log"), "git")

	// Dry run: shows matches, changes nothing, and skips .git.
	r := run(t, dir, env, "trash", "ext:log", ".", "--color=never")
	if r.code != 0 {
		t.Fatalf("dry-run code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "WOULD TRASH 2 files") ||
		!strings.Contains(r.stdout, "big.log") ||
		!strings.Contains(r.stdout, "old.log") {
		t.Fatalf("dry-run output:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, "x.log") {
		t.Fatalf(".git should be skipped by default:\n%s", r.stdout)
	}
	for _, name := range []string{"big.log", filepath.Join("sub", "old.log")} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("dry run moved %s: %v", name, err)
		}
	}

	// --all includes .git.
	r = run(t, dir, env, "trash", "ext:log", ".", "--all", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "WOULD TRASH 3 files") {
		t.Fatalf("--all: code=%d\n%s", r.code, r.stdout)
	}

	// Move for real.
	r = run(t, dir, env, "trash", "ext:log", ".", "--yes", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "TRASHED 2 files") || !strings.Contains(r.stdout, "restore with") {
		t.Fatalf("trash: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	for _, name := range []string{"big.log", filepath.Join("sub", "old.log")} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after trash", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "small.txt")); err != nil {
		t.Fatalf("unmatched file moved: %v", err)
	}

	// List and restore.
	r = run(t, dir, env, "trash", "--list", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "ext:log") || !strings.Contains(r.stdout, "2") {
		t.Fatalf("list: code=%d\n%s", r.code, r.stdout)
	}
	r = run(t, dir, env, "trash", "--restore", "last", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "RESTORED 2 items") {
		t.Fatalf("restore: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	for _, name := range []string{"big.log", filepath.Join("sub", "old.log")} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s not restored: %v", name, err)
		}
	}
}

func TestTrashEmpty(t *testing.T) {
	dir := t.TempDir()
	env := []string{"LSDX_TRASH_DIR=" + t.TempDir()}
	write(t, filepath.Join(dir, "a.log"), "a")

	r := run(t, dir, env, "trash", "ext:log", ".", "--yes", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "TRASHED 1 file") {
		t.Fatalf("trash: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
	}

	// Dry run changes nothing.
	r = run(t, dir, env, "trash", "--empty", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "WOULD EMPTY TRASH 1 session") {
		t.Fatalf("empty preview: code=%d\n%s", r.code, r.stdout)
	}
	r = run(t, dir, env, "trash", "--list", "--color=never")
	if strings.Contains(r.stdout, "no trash sessions") {
		t.Fatalf("dry run emptied the trash:\n%s", r.stdout)
	}

	// --yes purges permanently.
	r = run(t, dir, env, "trash", "--empty", "--yes", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "EMPTIED TRASH 1 session") {
		t.Fatalf("empty: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	r = run(t, dir, env, "trash", "--list", "--color=never")
	if !strings.Contains(r.stdout, "no trash sessions") {
		t.Fatalf("trash still has sessions:\n%s", r.stdout)
	}
	r = run(t, dir, env, "trash", "--restore", "last", "--color=never")
	if r.code != 1 || !strings.Contains(r.stderr, "nothing to restore") {
		t.Fatalf("restore after empty: code=%d err=%q", r.code, r.stderr)
	}
}

func TestTrashPurge(t *testing.T) {
	dir := t.TempDir()
	env := []string{"LSDX_TRASH_DIR=" + t.TempDir()}
	write(t, filepath.Join(dir, "a.log"), "a")
	write(t, filepath.Join(dir, "keep.txt"), "keep")

	r := run(t, dir, env, "trash", "ext:log", ".", "--purge", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "WOULD PURGE 1 file") {
		t.Fatalf("purge preview: code=%d\n%s", r.code, r.stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.log")); err != nil {
		t.Fatalf("dry-run purged the file: %v", err)
	}

	r = run(t, dir, env, "trash", "ext:log", ".", "--purge", "--yes", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "PURGED 1 file") {
		t.Fatalf("purge: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.log")); !os.IsNotExist(err) {
		t.Fatalf("matched file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatalf("unmatched file removed: %v", err)
	}
	r = run(t, dir, env, "trash", "--list", "--color=never")
	if !strings.Contains(r.stdout, "no trash sessions") {
		t.Fatalf("purge created a trash session:\n%s", r.stdout)
	}

	r = run(t, dir, env, "trash", "--purge", "/", "--yes")
	if r.code != 2 || !strings.Contains(r.stderr, "filesystem root") {
		t.Fatalf("purge root guard: code=%d err=%q", r.code, r.stderr)
	}
}

func TestTrashRefusesRoot(t *testing.T) {
	dir := t.TempDir()
	env := []string{"XDG_CONFIG_HOME=" + t.TempDir(), "LSDX_TRASH_DIR=" + t.TempDir()}
	r := run(t, dir, env, "trash", "ext:log", "/", "--yes")
	if r.code != 2 || !strings.Contains(r.stderr, "filesystem root") {
		t.Fatalf("root guard: code=%d err=%q", r.code, r.stderr)
	}
}

func TestTrashJSON(t *testing.T) {
	dir := t.TempDir()
	env := []string{"LSDX_TRASH_DIR=" + t.TempDir()}
	write(t, filepath.Join(dir, "a.log"), "a")
	r := run(t, dir, env, "trash", "ext:log", ".", "--json", "--color=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int  `json:"schema_version"`
		DryRun        bool `json:"dry_run"`
		Items         int  `json:"items"`
		Entries       []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || !doc.DryRun || doc.Items != 1 || len(doc.Entries) != 1 || doc.Entries[0].Kind != "file" {
		t.Fatalf("doc=%+v", doc)
	}
}

func TestDuSubcommand(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "big.bin"), 100000)
	writeSized(t, filepath.Join(dir, "sub", "a.dat"), 50000)
	writeSized(t, filepath.Join(dir, "sub", "b.dat"), 25000)

	// No path means "." like du; allocated blocks are the default.
	r := run(t, dir, nil, "du", "--width", "100", "--color=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"on disk", "TOP-LEVEL", "SIZE", "FILES", "sub/", "big.bin", "TOTAL"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("du missing %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "apparent") {
		t.Fatalf("du should default to allocated blocks:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "du", "--apparent", "--width", "100", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "apparent") {
		t.Fatalf("--apparent: code=%d\n%s", r.code, r.stdout)
	}

	// --summary is one machine-friendly line: value, then path.
	r = run(t, dir, nil, "du", "-s", "--color=never")
	if r.code != 0 {
		t.Fatalf("summary code=%d err=%s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("summary should be one line:\n%s", r.stdout)
	}
	if !strings.HasSuffix(lines[0], dir) || strings.Contains(lines[0], "TOTAL") {
		t.Fatalf("summary line=%q", lines[0])
	}

	// The data form is the same heatmap document.
	r = run(t, dir, nil, "du", "--json", "--color=never")
	if r.code != 0 {
		t.Fatalf("json code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int   `json:"schema_version"`
		Total         int64 `json:"total"`
		Allocated     bool  `json:"allocated"`
		LargestFiles  []struct {
			Path string `json:"path"`
		} `json:"largest_files"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("invalid du json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Total <= 0 || !doc.Allocated || len(doc.LargestFiles) == 0 {
		t.Fatalf("du json=%+v", doc)
	}

	r = run(t, dir, nil, "du", "--depth", "1", "--width", "100", "--color=never")
	if r.code != 0 || !strings.Contains(r.stdout, "depth 1") {
		t.Fatalf("depth: code=%d\n%s", r.code, r.stdout)
	}

	r = run(t, dir, nil, "du", "--allocated", "--apparent")
	if r.code != 2 || !strings.Contains(r.stderr, "mutually exclusive") {
		t.Fatalf("conflict: code=%d err=%q", r.code, r.stderr)
	}
}

func TestHeatmapPrunesNestedDirectories(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "app", "Contents", "MacOS", "bin"), 6000)
	writeSized(t, filepath.Join(dir, "app", "Contents", "res.dat"), 1000)
	writeSized(t, filepath.Join(dir, "loose.bin"), 1000)

	r := run(t, dir, nil, "--heatmap", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	cut := strings.Index(r.stdout, "LARGEST FILES")
	if cut < 0 {
		t.Fatalf("sections missing:\n%s", r.stdout)
	}
	dirs, files := r.stdout[:cut], r.stdout[cut:]
	if !strings.Contains(dirs, "TOP-LEVEL") || !strings.Contains(dirs, "app/") {
		t.Fatalf("top-level app missing:\n%s", dirs)
	}
	if strings.Contains(dirs, "app/Contents/") || strings.Contains(dirs, "app/Contents/MacOS/") {
		t.Fatalf("top-level view should only show immediate children:\n%s", dirs)
	}
	if !strings.Contains(files, "app/Contents/MacOS/bin") {
		t.Fatalf("file detail lost:\n%s", files)
	}

	// --nested restores the old behaviour on request.
	r = run(t, dir, nil, "--heatmap", "--nested", "--width", "100", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("nested code=%d err=%s", r.code, r.stderr)
	}
	nestedCut := strings.Index(r.stdout, "LARGEST FILES")
	if nestedCut < 0 || !strings.Contains(r.stdout[:nestedCut], "app/Contents/") {
		t.Fatalf("--nested should include nested directories:\n%s", r.stdout)
	}
}

func TestInteractiveRequiresTTY(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x")
	for _, args := range [][]string{{"--interactive"}, {"explore"}} {
		r := run(t, dir, nil, args...)
		if r.code != 1 {
			t.Fatalf("%v: code=%d want 1 (stderr=%q)", args, r.code, r.stderr)
		}
		if !strings.Contains(r.stderr, "requires a terminal") {
			t.Fatalf("%v: stderr=%q", args, r.stderr)
		}
	}
}

func TestExploreSubcommand(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x")
	r := run(t, dir, nil, "explore", "a", "b")
	if r.code != 2 || !strings.Contains(r.stderr, "single path") {
		t.Fatalf("extra paths: code=%d err=%q", r.code, r.stderr)
	}
	r = run(t, dir, nil, "explore", "--tree")
	if r.code != 2 || !strings.Contains(r.stderr, "unknown flag") {
		t.Fatalf("view flag accepted: code=%d err=%q", r.code, r.stderr)
	}
	r = run(t, dir, nil, "explore", "--sort", "bogus")
	if r.code != 2 {
		t.Fatalf("bad sort: code=%d err=%q", r.code, r.stderr)
	}
	r = run(t, dir, nil, "--help")
	if !strings.Contains(r.stdout, "explore") {
		t.Fatalf("help does not list explore:\n%s", r.stdout)
	}
}

func TestVisual(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--visual", "--depth", "2", "--width", "90", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"2 directories", "files", "█", "deep", "nested"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("visual output missing %q:\n%s", want, r.stdout)
		}
	}
	for _, line := range strings.Split(strings.TrimRight(r.stdout, "\n"), "\n") {
		if len([]rune(line)) > 90 {
			t.Fatalf("line exceeds width 90: %q", line)
		}
	}

	// Piped output has no bars and no width-dependent padding.
	r = run(t, dir, nil, "--visual", "--depth", "1", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d", r.code)
	}
	if strings.ContainsAny(r.stdout, "█░") {
		t.Fatalf("piped visual should not draw bars:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "depth 1") {
		t.Fatalf("partial depth should be announced:\n%s", r.stdout)
	}
}

func TestSmartDetection(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--smart", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, want := range []string{"Go source", "Shell script", "Plain text"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("smart output missing %q:\n%s", want, r.stdout)
		}
	}
	r = run(t, dir, nil, "--smart", "--color=never", "--icons=never", "nested")
	if !strings.Contains(r.stdout, "Markdown document") {
		t.Fatalf("nested markdown not detected:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--smart", "--mime", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "text/x-go") || !strings.Contains(r.stdout, "text/x-shellscript") {
		t.Fatalf("mime view missing types:\n%s", r.stdout)
	}

	// A file with no extension and no shebang is sniffed by magic.
	unknown := t.TempDir()
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	if err := os.WriteFile(filepath.Join(unknown, "blob"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	r = run(t, unknown, nil, "--smart", "--mime", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "image/png") {
		t.Fatalf("magic MIME detection failed:\n%s", r.stdout)
	}
	r = run(t, unknown, nil, "--smart", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "PNG image") {
		t.Fatalf("magic description failed:\n%s", r.stdout)
	}
}

func TestThemesCommand(t *testing.T) {
	xdg := t.TempDir()
	r := run(t, t.TempDir(), []string{"XDG_CONFIG_HOME=" + xdg}, "themes")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	for _, name := range []string{"Tokyo Night", "Cyberpunk", "Dracula", "Catppuccin", "Minimal", "Carbon", "Paper", "Gruvbox Dark"} {
		if !strings.Contains(r.stdout, name) {
			t.Fatalf("themes output missing %q:\n%s", name, r.stdout)
		}
	}
}

func TestFilteringFlags(t *testing.T) {
	dir := t.TempDir()
	mk := func(p string) {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("node_modules/pkg")
	mk("src")
	mk("build")
	write(t, filepath.Join(dir, "keep.txt"), "keep")
	write(t, filepath.Join(dir, "root.log"), "log")
	write(t, filepath.Join(dir, "node_modules", "pkg", "index.js"), "js")
	write(t, filepath.Join(dir, "src", "main.go"), "package main\n")
	write(t, filepath.Join(dir, "src", "keep.log"), "log")
	write(t, filepath.Join(dir, "build", "out.o"), "obj")
	write(t, filepath.Join(dir, ".gitignore"), "*.log\nbuild/\n")
	write(t, filepath.Join(dir, "src", ".gitignore"), "!keep.log\n")

	args := []string{"--oneline", "--color=never", "--icons=never"}

	r := run(t, dir, nil, append(args, "--ignore", "node_modules", "--ignore", "*.o")...)
	if r.code != 0 {
		t.Fatalf("ignore: code=%d err=%s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "node_modules") || strings.Contains(r.stdout, "out.o") {
		t.Fatalf("ignore did not filter:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "keep.txt") {
		t.Fatalf("keep.txt missing:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--tree", "--git-ignore", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("git-ignore: code=%d err=%s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "root.log") || strings.Contains(r.stdout, "out.o") {
		t.Fatalf("git-ignore did not filter:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "keep.log") {
		t.Fatalf("nested negation should re-include src/keep.log:\n%s", r.stdout)
	}

	r = run(t, dir, nil, append(args, "--only", "dirs")...)
	if r.code != 0 {
		t.Fatalf("only dirs: code=%d err=%s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "keep.txt") || strings.Contains(r.stdout, "main.go") {
		t.Fatalf("--only dirs listed files:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--only", "dirs", "--tree", "--color=never", "--icons=never")
	if r.code != 2 || !strings.Contains(r.stderr, "--only") {
		t.Fatalf("--only with --tree: code=%d err=%q", r.code, r.stderr)
	}

	r = run(t, dir, nil, append(args, "--ignore", "[")...)
	if r.code != 2 || !strings.Contains(r.stderr, "ignore") {
		t.Fatalf("invalid glob: code=%d err=%q", r.code, r.stderr)
	}
}

func TestJSONMultiPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a", "one.txt"), "1")
	write(t, filepath.Join(dir, "b", "two.txt"), "2")

	r := run(t, dir, nil, "--json", "a")
	if r.code != 0 {
		t.Fatalf("single: code=%d err=%s", r.code, r.stderr)
	}
	var single struct {
		SchemaVersion int    `json:"schema_version"`
		Root          string `json:"root"`
		Entries       []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &single); err != nil {
		t.Fatalf("single json: %v\n%s", err, r.stdout)
	}
	if single.SchemaVersion != 1 || len(single.Entries) != 1 || !strings.HasSuffix(single.Root, "/a") {
		t.Fatalf("single=%+v", single)
	}

	r = run(t, dir, nil, "--json", "a", "b")
	if r.code != 0 {
		t.Fatalf("multi: code=%d err=%s", r.code, r.stderr)
	}
	var multi struct {
		SchemaVersion int               `json:"schema_version"`
		Sections      []json.RawMessage `json:"sections"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &multi); err != nil {
		t.Fatalf("multi json: %v\n%s", err, r.stdout)
	}
	if multi.SchemaVersion != 1 || len(multi.Sections) != 2 {
		t.Fatalf("multi=%+v", multi)
	}
	for i, want := range []string{"/a", "/b"} {
		var section struct {
			SchemaVersion int    `json:"schema_version"`
			Root          string `json:"root"`
		}
		if err := json.Unmarshal(multi.Sections[i], &section); err != nil {
			t.Fatalf("section %d: %v", i, err)
		}
		if section.SchemaVersion != 1 || !strings.HasSuffix(section.Root, want) {
			t.Fatalf("section %d=%+v want suffix %s", i, section, want)
		}
	}
}

func TestJSONSmartDetected(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "--json", "--smart", "alpha.go")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		Entries []struct {
			Name     string `json:"name"`
			Detected *struct {
				Language string `json:"language"`
				MIME     string `json:"mime"`
				Source   string `json:"source"`
			} `json:"detected"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("smart json: %v\n%s", err, r.stdout)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].Detected == nil {
		t.Fatalf("detected missing: %+v", doc.Entries)
	}
	if d := doc.Entries[0].Detected; d.Language != "Go" || d.MIME != "text/x-go" || d.Source != "name" {
		t.Fatalf("detected=%+v", *d)
	}
}

func TestHeatmapJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSized(t, filepath.Join(dir, "big.bin"), 4096)
	writeSized(t, filepath.Join(dir, "small.bin"), 128)
	write(t, filepath.Join(dir, "sub", "nested.bin"), strings.Repeat("x", 512))

	r := run(t, dir, nil, "--heatmap", "--json", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion      int    `json:"schema_version"`
		Root               string `json:"root"`
		Total              int64  `json:"total"`
		Files              int    `json:"files"`
		Dirs               int    `json:"dirs"`
		Allocated          bool   `json:"allocated"`
		Partial            bool   `json:"partial"`
		LargestDirectories []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"largest_directories"`
		LargestFiles []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"largest_files"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("heatmap json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Total != 4096+128+512 || doc.Files != 3 || doc.Dirs != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Allocated || doc.Partial {
		t.Fatalf("flags=%+v", doc)
	}
	if len(doc.LargestFiles) != 3 || doc.LargestFiles[0].Path != "big.bin" {
		t.Fatalf("largest files=%+v", doc.LargestFiles)
	}
	if len(doc.LargestDirectories) != 1 || doc.LargestDirectories[0].Path != "sub" {
		t.Fatalf("largest dirs=%+v", doc.LargestDirectories)
	}
}

func TestHeatmapJSONMulti(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "a", "one.bin"), 1024)
	writeSized(t, filepath.Join(dir, "b", "two.bin"), 2048)

	r := run(t, dir, nil, "--heatmap", "--json", "a", "b")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int               `json:"schema_version"`
		Sections      []json.RawMessage `json:"sections"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("heatmap sections: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || len(doc.Sections) != 2 {
		t.Fatalf("doc=%+v", doc)
	}
	for i, want := range []int64{1024, 2048} {
		var section struct {
			Total int64 `json:"total"`
		}
		if err := json.Unmarshal(doc.Sections[i], &section); err != nil {
			t.Fatalf("section %d: %v", i, err)
		}
		if section.Total != want {
			t.Fatalf("section %d total=%d want %d", i, section.Total, want)
		}
	}
}

func TestThemesJSONCommand(t *testing.T) {
	xdg := t.TempDir()
	r := run(t, t.TempDir(), []string{"XDG_CONFIG_HOME=" + xdg}, "themes", "--json")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Default       string `json:"default"`
		Active        string `json:"active"`
		Themes        []struct {
			ID      string              `json:"id"`
			Default bool                `json:"default"`
			Roles   map[string]string   `json:"roles"`
			Attrs   map[string][]string `json:"attributes"`
		} `json:"themes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("themes json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Default != "tokyo-night" || doc.Active != "tokyo-night" || len(doc.Themes) != len(theme.All()) {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Themes[0].ID != "tokyo-night" || !doc.Themes[0].Default || doc.Themes[0].Roles["file"] == "" {
		t.Fatalf("first theme=%+v", doc.Themes[0])
	}
}

func TestChooseRequiresTerminal(t *testing.T) {
	// The test harness gives the child pipes, so --choose must fail before
	// writing anything to stdout.
	r := run(t, t.TempDir(), nil, "--choose")
	if r.code != 1 || !strings.Contains(r.stderr, "terminal") {
		t.Fatalf("choose without a tty: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	if r.stdout != "" {
		t.Fatalf("choose must keep stdout clean on failure: %q", r.stdout)
	}
}

func TestClassifyAndHyperlinks(t *testing.T) {
	dir := fixture(t)
	r := run(t, dir, nil, "-F", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "nested/") || !strings.Contains(r.stdout, "alias@") || !strings.Contains(r.stdout, "broken@") {
		t.Fatalf("classify suffixes missing:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--no-classify", "--color=never", "--icons=never")
	if strings.Contains(r.stdout, "nested/") || strings.Contains(r.stdout, "alias@") {
		t.Fatalf("no-classify kept suffixes:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--hyperlink=always", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "\x1b]8;;file://") {
		t.Fatalf("hyperlink missing:\n%q", r.stdout)
	}
	r = run(t, dir, nil, "--hyperlink=never", "--color=never", "--icons=never")
	if strings.Contains(r.stdout, "\x1b]8;;") {
		t.Fatalf("hyperlink=never emitted a link:\n%q", r.stdout)
	}
	r = run(t, dir, nil, "--color=never", "--icons=never")
	if strings.Contains(r.stdout, "\x1b]8;;") {
		t.Fatalf("auto hyperlinks must be off in a pipe:\n%q", r.stdout)
	}
	r = run(t, dir, []string{"TERM=dumb"}, "--color=never")
	if !strings.Contains(r.stdout, "nested/") {
		t.Fatalf("TERM=dumb should fall back to ASCII suffixes:\n%s", r.stdout)
	}
}

func TestTimeStyleAndColumns(t *testing.T) {
	dir := fixture(t)
	iso := regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	for _, tc := range []struct {
		args []string
		re   *regexp.Regexp
	}{
		{[]string{"-l", "--time-style=iso"}, iso},
		{[]string{"-l", "--time-style=long-iso"}, iso},
		{[]string{"-l", "--time-style=+%Y/%m/%d"}, regexp.MustCompile(`\d{4}/\d{2}/\d{2}`)},
		{[]string{"-l", "--full-time"}, iso},
	} {
		r := run(t, dir, nil, append(tc.args, "--color=never", "--icons=never")...)
		if r.code != 0 {
			t.Fatalf("%v: code=%d err=%s", tc.args, r.code, r.stderr)
		}
		if !tc.re.MatchString(r.stdout) {
			t.Fatalf("%v: no matching date in output:\n%s", tc.args, r.stdout)
		}
	}

	r := run(t, dir, nil, "-l", "--inode", "--links", "--blocks", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("columns: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "alpha.go") {
		t.Fatalf("columns lost names:\n%s", r.stdout)
	}

	// -i is the ls-compatible inode shorthand.
	r = run(t, dir, nil, "-li", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("-li: code=%d err=%s", r.code, r.stderr)
	}
	if !regexp.MustCompile(`(?m)^\d+ -`).MatchString(r.stdout) {
		t.Fatalf("-li did not render an inode column:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "-l", "--total", "--color=never", "--icons=never")
	if !strings.HasPrefix(r.stdout, "total ") {
		t.Fatalf("total line missing:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "-l", "--time-style=relative", "--color=never", "--icons=never")
	if r.code != 0 || !strings.Contains(r.stdout, "now") {
		t.Fatalf("relative time: code=%d\n%s", r.code, r.stdout)
	}

	r = run(t, dir, nil, "--time-style=iso", "--color=never")
	if r.code != 2 {
		t.Fatalf("--time-style without long: code=%d err=%q", r.code, r.stderr)
	}
}

func TestNoIconsEnvAndGroupFirst(t *testing.T) {
	dir := fixture(t)
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("icons: always\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	always := run(t, dir, []string{"NO_ICONS="}, "--config", cfg, "--color=never")
	disabled := run(t, dir, []string{"NO_ICONS=1"}, "--config", cfg, "--color=never")
	if always.stdout == disabled.stdout {
		t.Fatalf("NO_ICONS did not change output:\n%s", always.stdout)
	}
	never := run(t, dir, nil, "--config", cfg, "--icons=never", "--color=never")
	if disabled.stdout != never.stdout {
		t.Fatalf("NO_ICONS should equal --icons=never:\n%q\n%q", disabled.stdout, never.stdout)
	}
	explicit := run(t, dir, []string{"NO_ICONS=1"}, "--config", cfg, "--icons=always", "--color=never")
	if explicit.stdout != always.stdout {
		t.Fatalf("--icons=always should override NO_ICONS:\n%q\n%q", explicit.stdout, always.stdout)
	}

	r := run(t, dir, nil, "--group-directories-first", "--oneline", "--icons=never", "--color=never")
	if first := strings.Split(strings.TrimSpace(r.stdout), "\n")[0]; !strings.HasSuffix(first, "nested/") {
		t.Fatalf("group-directories-first first row=%q\n%s", first, r.stdout)
	}
}

func TestFindCommand(t *testing.T) {
	dir := t.TempDir()
	mk := func(rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("a/b/target.dmg")
	mk(".hidden/secret.dmg")
	mk("a/other.txt")
	write(t, filepath.Join(dir, "a", "b", "target.dmg"), "dmg")
	write(t, filepath.Join(dir, "a", "b", "target.dmg.cryptex_info"), "meta")
	write(t, filepath.Join(dir, ".hidden", "secret.dmg"), "dmg")
	write(t, filepath.Join(dir, "a", "other.txt"), "txt")
	write(t, filepath.Join(dir, "a", "b", "archive.tar.gz"), "gz")
	write(t, filepath.Join(dir, "a", "b", "archive.tar.gz.sig"), "sig")
	write(t, filepath.Join(dir, "a", "b", "archive.zip"), "zip")

	// A bare query is literal: it matches the base name and related names that
	// contain it, unlike --find-mode=exact.
	r := run(t, dir, nil, "--find", "target.dmg")
	if r.code != 0 {
		t.Fatalf("literal find: code=%d err=%s", r.code, r.stderr)
	}
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 2 || !strings.Contains(r.stdout, "a/b/target.dmg") || !strings.Contains(r.stdout, "target.dmg.cryptex_info") {
		t.Fatalf("literal find should return both related paths:\n%s", r.stdout)
	}
	if !strings.HasPrefix(strings.TrimSpace(r.stdout), "-") {
		t.Fatalf("default find should be a long listing:\n%s", r.stdout)
	}

	// Exact mode keeps the old, strict behavior.
	r = run(t, dir, nil, "--find", "target.dmg", "--find-mode", "exact")
	if r.code != 0 {
		t.Fatalf("exact find: code=%d err=%s", r.code, r.stderr)
	}
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 1 || !strings.Contains(r.stdout, "a/b/target.dmg") {
		t.Fatalf("exact find should return one path:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--find", "target.dmg", "--find-mode", "exact", "--find-format", "path")
	gotPath := strings.TrimSpace(r.stdout)
	if !filepath.IsAbs(gotPath) || !strings.HasSuffix(gotPath, filepath.Join("a", "b", "target.dmg")) {
		t.Fatalf("path format=%q", gotPath)
	}

	r = run(t, dir, nil, "--find", "target.dmg", "--find-mode", "exact", "--find-format", "short")
	if got := strings.TrimSpace(r.stdout); !strings.HasSuffix(got, filepath.Join("a", "b", "target.dmg")) {
		t.Fatalf("short format (piped)=%q", got)
	}

	r = run(t, dir, nil, "--find", "target.dmg", "--time-style", "iso")
	if r.code != 0 {
		t.Fatalf("find long with time-style: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "-") || !strings.Contains(r.stdout, "a/b/target.dmg") {
		t.Fatalf("find long/time-style output:\n%s", r.stdout)
	}

	// Fuzzy mode is still available and does match related names.
	r = run(t, dir, nil, "--find", "target.dmg", "--find-mode", "fuzzy")
	if !strings.Contains(r.stdout, "target.dmg.cryptex_info") || !strings.Contains(r.stdout, "a/b/target.dmg") {
		t.Fatalf("fuzzy find missing related files:\n%s", r.stdout)
	}

	// Auto is literal, so a partial word matches without an extra mode.
	r = run(t, dir, nil, "--find", "target")
	if r.code != 0 {
		t.Fatalf("find: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "a/b/target.dmg") || !strings.Contains(r.stdout, "target.dmg.cryptex_info") || strings.Contains(r.stdout, "other.txt") {
		t.Fatalf("literal find: %q", r.stdout)
	}

	// --mode literal bypasses glob metacharacters.
	write(t, filepath.Join(dir, "a", "b", "weird[1].txt"), "x")
	r = run(t, dir, nil, "--find", "weird[1].txt", "--find-mode", "literal")
	if !strings.Contains(r.stdout, "weird[1].txt") {
		t.Fatalf("literal mode did not match brackets:\n%s", r.stdout)
	}

	// A suffix-looking query is literal by default: no *.tar.gz needed.
	r = run(t, dir, nil, "--find", "tar.gz")
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 2 || !strings.Contains(r.stdout, "archive.tar.gz") || !strings.Contains(r.stdout, "archive.tar.gz.sig") {
		t.Fatalf("literal tar.gz find:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "--find", "*.tar.gz")
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 1 || !strings.Contains(r.stdout, "archive.tar.gz") {
		t.Fatalf("glob tar.gz find:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "--find", "tar.gz", "--find-mode", "exact")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("exact tar.gz should not match suffixes:\n%s", r.stdout)
	}

	// Regex is explicit and anchored by the user.
	r = run(t, dir, nil, "--find", `^target\.dmg$`, "--find-mode", "regex")
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 1 || !strings.Contains(r.stdout, "a/b/target.dmg") || strings.Contains(r.stdout, "cryptex_info") {
		t.Fatalf("regex find should return only the exact file:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "--find", "target.*", "--find-mode", "regex")
	if got := strings.Count(strings.TrimSpace(r.stdout), "\n") + 1; got != 2 {
		t.Fatalf("regex find matched %d:\n%s", got, r.stdout)
	}
	r = run(t, dir, nil, "--find", "[", "--find-mode", "regex")
	if r.code != 2 {
		t.Fatalf("invalid regex: code=%d err=%q", r.code, r.stderr)
	}

	r = run(t, dir, nil, "--find", "*.dmg")
	if got := strings.Count(r.stdout, ".dmg\n"); got != 2 {
		t.Fatalf("glob find matched %d:\n%s", got, r.stdout)
	}
	if !strings.Contains(r.stdout, ".hidden/secret.dmg") {
		t.Fatalf("find should include hidden entries:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--find", "target.dmg", "--json")
	if r.code != 0 {
		t.Fatalf("find json: code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Mode          string `json:"mode"`
		Query         string `json:"query"`
		Matches       []struct {
			Path string `json:"path"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("find json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Mode != "auto" || doc.Query != "target.dmg" || len(doc.Matches) != 2 {
		t.Fatalf("find doc=%+v", doc)
	}

	r = run(t, dir, nil, "--find", "target.dmg", "--find-mode", "exact", "--json")
	if r.code != 0 {
		t.Fatalf("exact find json: code=%d err=%s", r.code, r.stderr)
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("exact find json: %v\n%s", err, r.stdout)
	}
	if doc.Mode != "exact" || len(doc.Matches) != 1 {
		t.Fatalf("exact find doc=%+v", doc)
	}
	if doc.Matches[0].Name != "target.dmg" || doc.Matches[0].Kind != "file" {
		t.Fatalf("find match=%+v", doc.Matches[0])
	}

	r = run(t, dir, nil, "--ignore", ".hidden", "--find", "secret.dmg")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("find ignored path leaked:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--find", "*.dmg", "--find-limit", "1")
	if r.code != 0 {
		t.Fatalf("limit: code=%d err=%s", r.code, r.stderr)
	}
	if got := strings.Count(r.stdout, ".dmg"); got != 1 {
		t.Fatalf("limit kept %d matches:\n%s", got, r.stdout)
	}
	if !strings.Contains(r.stderr, "stopped after 1 match") {
		t.Fatalf("limit warning missing: %q", r.stderr)
	}

	r = run(t, dir, nil, "--find", "*.dmg", "--only", "dirs")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("--only dirs kept files:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "--find", "x", "--tree")
	if r.code != 2 {
		t.Fatalf("find conflict: code=%d err=%q", r.code, r.stderr)
	}
}

func TestGrepCommand(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep (rg) is not installed")
	}
	dir := t.TempDir()
	mk := func(rel string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk("src/a.go")
	mk("src/b.md")
	mk("vendor/c.go")
	mk("plain.txt")
	write(t, filepath.Join(dir, "src", "a.go"), "package main\nfunc main() {}\n// TODO fix\n")
	write(t, filepath.Join(dir, "src", "b.md"), "# Func main\nfunc main in prose\n")
	write(t, filepath.Join(dir, "vendor", "c.go"), "package vendor\nfunc main() {}\n")
	write(t, filepath.Join(dir, "plain.txt"), "a.b\naxb\n")
	write(t, filepath.Join(dir, ".hidden.txt"), "func main hidden\n")

	// Default: regex, path:line:text, hidden skipped, vendor included unless ignored.
	r := run(t, dir, nil, "grep", "func main", ".")
	if r.code != 0 {
		t.Fatalf("grep: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "./src/a.go:2:func main") || !strings.Contains(r.stdout, "./src/b.md:2:func main") {
		t.Fatalf("grep output:\n%s", r.stdout)
	}
	if strings.Contains(r.stdout, ".hidden.txt") {
		t.Fatalf("hidden file leaked:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "./vendor/c.go:2:func main") {
		t.Fatalf("vendor should be searched by default:\n%s", r.stdout)
	}

	// Case modes and fixed strings.
	r = run(t, dir, nil, "grep", "-i", "FUNC MAIN", ".")
	if !strings.Contains(r.stdout, "./src/a.go:2:func main") || !strings.Contains(r.stdout, "./src/b.md:1:# Func main") {
		t.Fatalf("case-insensitive grep:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "grep", "FUNC MAIN", ".")
	if r.code != 1 || strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("case-sensitive no-match: code=%d out=%q", r.code, r.stdout)
	}
	r = run(t, dir, nil, "grep", "-F", "a.b", "plain.txt")
	if !strings.Contains(r.stdout, "a.b") || strings.Contains(r.stdout, "axb") {
		t.Fatalf("fixed-string grep:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "grep", "a.b", "plain.txt")
	if !strings.Contains(r.stdout, "a.b") || !strings.Contains(r.stdout, "axb") {
		t.Fatalf("regex dot should match both:\n%s", r.stdout)
	}

	// Globs and ignores.
	r = run(t, dir, nil, "grep", "--glob", "*.go", "func main", ".")
	if !strings.Contains(r.stdout, "./src/a.go") || !strings.Contains(r.stdout, "./vendor/c.go") || strings.Contains(r.stdout, "./src/b.md") {
		t.Fatalf("glob grep:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "grep", "--ignore", "vendor", "func main", ".")
	if strings.Contains(r.stdout, "vendor/c.go") {
		t.Fatalf("ignored path leaked:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "grep", "--hidden", "func main", ".")
	if !strings.Contains(r.stdout, ".hidden.txt") {
		t.Fatalf("--hidden did not search dotfiles:\n%s", r.stdout)
	}

	// Context uses dashes for non-matching lines.
	r = run(t, dir, nil, "grep", "-C", "1", "TODO", "src/a.go")
	if !strings.Contains(r.stdout, "src/a.go-2-func main") || !strings.Contains(r.stdout, "src/a.go:3:// TODO fix") {
		t.Fatalf("context grep:\n%s", r.stdout)
	}

	// File lists and counts.
	r = run(t, dir, nil, "grep", "-l", "func main", ".")
	if strings.Contains(r.stdout, ":2:") || !strings.Contains(r.stdout, "./src/a.go") {
		t.Fatalf("files-with-matches:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "rg", "-c", "func main", "src/a.go")
	if got := strings.TrimSpace(r.stdout); got != "src/a.go:1" {
		t.Fatalf("count=%q", got)
	}
	r = run(t, dir, nil, "grep", "-l", "--print0", "func main", ".")
	if !strings.Contains(r.stdout, "./src/a.go\x00") || strings.Contains(r.stdout, "\n") {
		t.Fatalf("print0 output=%q", r.stdout)
	}

	// JSON is stable and includes submatches.
	r = run(t, dir, nil, "grep", "--json", "func main", "src/a.go")
	if r.code != 0 {
		t.Fatalf("grep json: code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Query         string `json:"query"`
		Mode          string `json:"mode"`
		Case          string `json:"case"`
		Files         []string
		Counts        []struct {
			Path  string `json:"path"`
			Count int    `json:"count"`
		}
		Matches []struct {
			Path       string `json:"path"`
			LineNumber int    `json:"line_number"`
			Text       string `json:"text"`
			Submatches []struct {
				Start int `json:"start"`
				End   int `json:"end"`
			} `json:"submatches"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("grep json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Query != "func main" || doc.Mode != "regex" || doc.Case != "sensitive" {
		t.Fatalf("grep doc=%+v", doc)
	}
	if len(doc.Matches) != 1 || doc.Matches[0].LineNumber != 2 || doc.Matches[0].Submatches[0].Start != 0 {
		t.Fatalf("grep matches=%+v", doc.Matches)
	}

	// A global limit stops the search and marks the document truncated.
	r = run(t, dir, nil, "grep", "--json", "--limit", "1", "func main", ".")
	if r.code != 0 || !strings.Contains(r.stdout, `"truncated":true`) || !strings.Contains(r.stdout, `"line_number":2`) {
		t.Fatalf("limit json: code=%d out=%q", r.code, r.stdout)
	}

	// No match is exit 1 with no text, but JSON still emits its document.
	r = run(t, dir, nil, "grep", "definitely-absent", ".")
	if r.code != 1 || strings.TrimSpace(r.stdout) != "" || strings.TrimSpace(r.stderr) != "" {
		t.Fatalf("no-match: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	r = run(t, dir, nil, "grep", "--json", "definitely-absent", ".")
	if r.code != 1 || !strings.Contains(r.stdout, `"matches":[]`) {
		t.Fatalf("no-match json: code=%d out=%q", r.code, r.stdout)
	}

	// A bad regex is an rg error: exit 2, message on stderr.
	r = run(t, dir, nil, "grep", "[", ".")
	if r.code != 2 || !strings.Contains(r.stderr, "regex parse error") {
		t.Fatalf("invalid regex: code=%d err=%q", r.code, r.stderr)
	}

	// A missing engine is a clear error, not a silent empty result.
	r = run(t, dir, []string{"LSDX_RG=definitely-not-a-real-rg-binary"}, "grep", "x", ".")
	if r.code != 1 || !strings.Contains(r.stderr, "not found on PATH") {
		t.Fatalf("missing engine: code=%d err=%q", r.code, r.stderr)
	}

	// Conflicting output modes are usage errors.
	r = run(t, dir, nil, "grep", "--json", "--print0", "x", ".")
	if r.code != 2 {
		t.Fatalf("json+print0: code=%d err=%q", r.code, r.stderr)
	}
}

func TestFindQueryDSL(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"src", "vendor"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "src", "main.go"), "package main\n")
	write(t, filepath.Join(dir, "src", "README.md"), "# readme\n")
	write(t, filepath.Join(dir, "vendor", "lib.go"), "package vendor\n")
	write(t, filepath.Join(dir, "big.bin"), strings.Repeat("x", 4096))
	write(t, filepath.Join(dir, "old.txt"), "old\n")
	old := time.Now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "old.txt"), old, old); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, nil, "find", "ext:go", ".")
	if r.code != 0 {
		t.Fatalf("ext:go: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "src/main.go") || !strings.Contains(r.stdout, "vendor/lib.go") || strings.Contains(r.stdout, "README.md") {
		t.Fatalf("ext:go output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "ext:go -path:vendor", ".")
	if !strings.Contains(r.stdout, "src/main.go") || strings.Contains(r.stdout, "vendor/lib.go") {
		t.Fatalf("negated path output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "ext:go main", ".")
	if !strings.Contains(r.stdout, "src/main.go") || strings.Contains(r.stdout, "vendor/lib.go") {
		t.Fatalf("bare term output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "size:>1K type:file", ".")
	if !strings.Contains(r.stdout, "big.bin") || strings.Contains(r.stdout, "main.go") {
		t.Fatalf("size output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "mtime:<1d type:file", ".")
	if !strings.Contains(r.stdout, "main.go") || strings.Contains(r.stdout, "old.txt") {
		t.Fatalf("recent mtime output:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "find", "mtime:>7d type:file", ".")
	if !strings.Contains(r.stdout, "old.txt") || strings.Contains(r.stdout, "main.go") {
		t.Fatalf("old mtime output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "type:dir", ".")
	if !strings.Contains(r.stdout, "src") || !strings.Contains(r.stdout, "vendor") || strings.Contains(r.stdout, "main.go") {
		t.Fatalf("type:dir output:\n%s", r.stdout)
	}
	if !strings.HasPrefix(strings.TrimSpace(r.stdout), "d") {
		t.Fatalf("directory row should render a d mode:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "path:src", ".")
	if !strings.Contains(r.stdout, "src/main.go") || !strings.Contains(r.stdout, "src/README.md") || strings.Contains(r.stdout, "vendor/lib.go") {
		t.Fatalf("path output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "ext:go", "--json", ".")
	if r.code != 0 {
		t.Fatalf("dsl json: code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		Mode    string `json:"mode"`
		Query   string `json:"query"`
		Matches []struct {
			Path string `json:"path"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("dsl json: %v\n%s", err, r.stdout)
	}
	if doc.Mode != "query" || doc.Query != "ext:go" || len(doc.Matches) != 2 {
		t.Fatalf("dsl doc=%+v", doc)
	}

	// The root --find flag form resolves the same query.
	r = run(t, dir, nil, "--find", "ext:go", ".")
	if !strings.Contains(r.stdout, "src/main.go") || !strings.Contains(r.stdout, "vendor/lib.go") {
		t.Fatalf("--find dsl output:\n%s", r.stdout)
	}

	// An explicit mode opts out, so a DSL-looking string stays literal.
	r = run(t, dir, nil, "find", "ext:go", "--mode", "literal", ".")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("literal escape matched:\n%s", r.stdout)
	}

	// Bad field values are usage errors, not silent literal fallbacks.
	r = run(t, dir, nil, "find", "size:>1X", ".")
	if r.code != 2 || !strings.Contains(r.stderr, "find query") {
		t.Fatalf("bad dsl: code=%d err=%q", r.code, r.stderr)
	}
}

func TestCustomThemeAndSupportCommands(t *testing.T) {
	xdg := t.TempDir()
	themeDir := filepath.Join(xdg, "lsdx", "themes")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../internal/theme/themes/minimal.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "forest.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x")

	r := run(t, dir, []string{"XDG_CONFIG_HOME=" + xdg}, "themes", "--json")
	if r.code != 0 {
		t.Fatalf("themes: code=%d err=%s", r.code, r.stderr)
	}
	var themes struct {
		Themes []struct {
			ID     string `json:"id"`
			Custom bool   `json:"custom"`
		} `json:"themes"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &themes); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, th := range themes.Themes {
		if th.ID == "forest" && th.Custom {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom theme missing from themes --json:\n%s", r.stdout)
	}

	// Custom theme by ID and by path.
	for _, args := range [][]string{
		{"--theme", "forest"},
		{"--theme", filepath.Join(themeDir, "forest.yaml")},
	} {
		r = run(t, dir, []string{"XDG_CONFIG_HOME=" + xdg}, append(args, "--oneline", "--color=always", "--icons=never")...)
		if r.code != 0 || !(strings.Contains(r.stdout, "\x1b[38;2;212;212;212m") || strings.Contains(r.stdout, "\x1b[38;5;252m")) {
			t.Fatalf("%v: code=%d out=%q err=%q", args, r.code, r.stdout, r.stderr)
		}
	}

	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("quiet: true\ntheme: forest\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = run(t, dir, []string{"XDG_CONFIG_HOME=" + xdg, "LSDX_SORT=size"}, "--config", cfg, "config", "check", "--json")
	if r.code != 0 {
		t.Fatalf("config check: code=%d err=%s", r.code, r.stderr)
	}
	var check struct {
		SchemaVersion int `json:"schema_version"`
		Values        []struct {
			Key    string `json:"key"`
			Value  string `json:"value"`
			Source string `json:"source"`
		} `json:"values"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &check); err != nil {
		t.Fatalf("config check json: %v\n%s", err, r.stdout)
	}
	sources := map[string]string{}
	for _, v := range check.Values {
		sources[v.Key] = v.Source
	}
	if check.SchemaVersion != 1 || sources["quiet"] != "file" || sources["theme"] != "file" || sources["listing.sort"] != "env" || sources["listing.depth"] != "default" {
		t.Fatalf("sources=%v", sources)
	}

	r = run(t, dir, []string{"XDG_CONFIG_HOME=" + xdg}, "--config", cfg, "doctor", "--json")
	if r.code != 0 {
		t.Fatalf("doctor: code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Version       string `json:"version"`
		Resolved      struct {
			Theme       string `json:"theme"`
			ThemeCustom bool   `json:"theme_custom"`
		} `json:"resolved"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("doctor json: %v\n%s", err, r.stdout)
	}
	if doc.SchemaVersion != 1 || doc.Version == "" || doc.Resolved.Theme != "forest" || !doc.Resolved.ThemeCustom {
		t.Fatalf("doctor=%+v", doc)
	}
}

func TestAliasCommandAndArgv0(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions")
	}
	binDir := t.TempDir()
	env := []string{"XDG_BIN_HOME=" + binDir}
	r := run(t, t.TempDir(), env, "alias", "install", "lsx")
	if r.code != 0 {
		t.Fatalf("install: code=%d err=%s", r.code, r.stderr)
	}
	link := filepath.Join(binDir, "lsx")
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("link missing: %v", err)
	}
	if to, err := filepath.EvalSymlinks(link); err != nil {
		t.Fatalf("link target: %v", err)
	} else if real, rerr := filepath.EvalSymlinks(binPath); rerr != nil {
		t.Fatalf("resolve binary: %v", rerr)
	} else if to != real {
		t.Fatalf("link target=%q want %q", to, real)
	}

	out, err := exec.Command(link, "--version").Output()
	if err != nil {
		t.Fatalf("alias --version: %v", err)
	}
	if !strings.HasPrefix(string(out), "lsx "+version.Version) {
		t.Fatalf("alias version=%q", out)
	}
	help, err := exec.Command(link, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("alias --help: %v", err)
	}
	if !strings.Contains(string(help), "lsx [path...]") {
		t.Fatalf("alias help does not use argv0:\n%s", help)
	}
	completion, err := exec.Command(link, "completion", "bash").CombinedOutput()
	if err != nil {
		t.Fatalf("alias completion: %v", err)
	}
	if !strings.Contains(string(completion), "for lsx") {
		t.Fatalf("alias completion does not use argv0:\n%s", completion)
	}

	r = run(t, t.TempDir(), env, "alias", "list")
	if !strings.Contains(r.stdout, link) {
		t.Fatalf("alias list=%q", r.stdout)
	}
	r = run(t, t.TempDir(), env, "alias", "remove", "lsx")
	if r.code != 0 {
		t.Fatalf("remove: code=%d err=%s", r.code, r.stderr)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("link still exists: %v", err)
	}

	r = run(t, t.TempDir(), env, "alias", "install", "lsdx")
	if r.code != 2 {
		t.Fatalf("installing the current name: code=%d err=%q", r.code, r.stderr)
	}
}

func TestFindSubcommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a", "b", "target.dmg"), "dmg")
	write(t, filepath.Join(dir, "a", "b", "target.dmg.cryptex_info"), "meta")
	write(t, filepath.Join(dir, "bashrc"), "x")
	write(t, filepath.Join(dir, "bash"), "x")
	write(t, filepath.Join(dir, "build-agent.sh"), "x")

	r := run(t, dir, nil, "find", "target.dmg", ".")
	if r.code != 0 {
		t.Fatalf("find: code=%d err=%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "a/b/target.dmg") || !strings.Contains(r.stdout, "cryptex_info") {
		t.Fatalf("literal find output:\n%s", r.stdout)
	}
	if !strings.HasPrefix(strings.TrimSpace(r.stdout), "-") {
		t.Fatalf("find should default to a long listing:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "target.dmg", ".", "--mode", "exact")
	if !strings.Contains(r.stdout, "a/b/target.dmg") || strings.Contains(r.stdout, "cryptex_info") {
		t.Fatalf("exact find output:\n%s", r.stdout)
	}

	// A bare query is literal, so it matches partial names too.
	r = run(t, dir, nil, "find", "bash", ".")
	if !strings.Contains(r.stdout, "/bash\n") || !strings.Contains(r.stdout, "bashrc") || strings.Contains(r.stdout, "build-agent") {
		t.Fatalf("literal default:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "find", "bash*", ".")
	if !strings.Contains(r.stdout, "/bash\n") || !strings.Contains(r.stdout, "bashrc") || strings.Contains(r.stdout, "build-agent") {
		t.Fatalf("glob find:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "find", "bash", ".", "--mode", "substring")
	if !strings.Contains(r.stdout, "bashrc") || strings.Contains(r.stdout, "build-agent") {
		t.Fatalf("substring mode:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", `^target\.dmg$`, ".", "--regex")
	if !strings.Contains(r.stdout, "a/b/target.dmg") || strings.Contains(r.stdout, "cryptex_info") {
		t.Fatalf("regex find:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "bash", ".", "--regex", "--mode", "exact")
	if r.code != 2 {
		t.Fatalf("--regex/--mode conflict: code=%d err=%q", r.code, r.stderr)
	}

	r = run(t, dir, nil, "find", "target.dmg", ".", "--mode", "exact", "--format", "path")
	if got := strings.TrimSpace(r.stdout); !filepath.IsAbs(got) || !strings.HasSuffix(got, filepath.Join("a", "b", "target.dmg")) {
		t.Fatalf("find path format=%q", got)
	}

	r = run(t, dir, nil, "find", "target.dmg", ".", "--mode", "exact", "--json")
	if r.code != 0 {
		t.Fatalf("find json: code=%d err=%s", r.code, r.stderr)
	}
	var doc struct {
		Mode    string `json:"mode"`
		Matches []struct {
			Name string `json:"name"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("find json: %v\n%s", err, r.stdout)
	}
	if doc.Mode != "exact" || len(doc.Matches) != 1 || doc.Matches[0].Name != "target.dmg" {
		t.Fatalf("find doc=%+v", doc)
	}

	r = run(t, dir, nil, "find", "target.dmg", ".", "--mode", "fuzzy")
	if !strings.Contains(r.stdout, "cryptex_info") {
		t.Fatalf("find --mode fuzzy missing related file:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find")
	if r.code != 2 {
		t.Fatalf("find without query: code=%d err=%q", r.code, r.stderr)
	}
	r = run(t, dir, nil, "find", "x", ".", "--tree")
	if r.code != 2 {
		t.Fatalf("find with view flag: code=%d err=%q", r.code, r.stderr)
	}
}

func TestThemeCommand(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("# keep\ntheme: tokyo-night\nquiet: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, nil, "--config", cfg, "theme", "use", "dracula")
	if r.code != 0 || !strings.Contains(r.stdout, "tokyo-night -> dracula") {
		t.Fatalf("use: code=%d out=%q err=%q", r.code, r.stdout, r.stderr)
	}
	r = run(t, dir, nil, "--config", cfg, "themes")
	if !strings.Contains(r.stdout, "* Dracula") {
		t.Fatalf("themes did not mark the active theme:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "--config", cfg, "themes", "--json")
	if !strings.Contains(r.stdout, `"active":"dracula"`) {
		t.Fatalf("themes json active missing: %s", r.stdout)
	}
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme: dracula") || !strings.Contains(string(data), "# keep") || !strings.Contains(string(data), "quiet: true") {
		t.Fatalf("config not updated cleanly:\n%s", data)
	}

	r = run(t, dir, nil, "--config", cfg, "theme", "current")
	if !strings.Contains(r.stdout, "theme: dracula (built-in, file)") {
		t.Fatalf("current=%q", r.stdout)
	}
	r = run(t, dir, []string{"LSDX_THEME=cyberpunk"}, "--config", cfg, "theme", "current")
	if !strings.Contains(r.stdout, "cyberpunk") || !strings.Contains(r.stdout, "env") {
		t.Fatalf("env override=%q", r.stdout)
	}

	example, err := filepath.Abs("../docs/example-theme.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r = run(t, dir, nil, "--config", cfg, "theme", "use", example, "--dry-run")
	if !strings.Contains(r.stdout, "-> ") || !strings.Contains(r.stdout, "example-theme") {
		t.Fatalf("dry-run=%q", r.stdout)
	}
	r = run(t, dir, nil, "--config", cfg, "theme", "use", example)
	if r.code != 0 {
		t.Fatalf("path theme: code=%d err=%s", r.code, r.stderr)
	}
	r = run(t, dir, nil, "--config", cfg, "theme", "current")
	if !strings.Contains(r.stdout, "custom") {
		t.Fatalf("custom current=%q", r.stdout)
	}

	// Completion lists theme IDs.
	r = run(t, dir, nil, "__complete", "--theme", "")
	for _, want := range []string{"tokyo-night", "dracula", "catppuccin"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("theme completion missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestFindFast(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "target", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "target", "deep", "tool"), "x")

	r := run(t, dir, nil, "find", "tool", ".", "--format", "path")
	if !strings.Contains(r.stdout, filepath.Join("target", "deep", "tool")) {
		t.Fatalf("normal find should see target/:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "find", "tool", ".", "--fast", "--format", "path")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("--fast did not prune target/:\n%s", r.stdout)
	}
}

func TestFindCloudSkip(t *testing.T) {
	dir := t.TempDir()
	cloud := filepath.Join(dir, "Library", "Mobile Documents", "com~apple~CloudDocs")
	if err := os.MkdirAll(cloud, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cloud, "cloud-tool"), "x")
	write(t, filepath.Join(dir, "visible-tool"), "x")

	r := run(t, dir, nil, "find", "cloud-tool", ".", "--limit", "0", "--format", "path")
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("cloud path was not pruned:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "find", "cloud-tool", ".", "--include-cloud", "--limit", "0", "--format", "path")
	if !strings.Contains(r.stdout, filepath.Join("Mobile Documents", "com~apple~CloudDocs", "cloud-tool")) {
		t.Fatalf("--include-cloud should search it:\n%s", r.stdout)
	}
	// An explicit cloud root is honoured without the flag.
	r = run(t, dir, nil, "find", "cloud-tool", cloud, "--format", "path")
	if !strings.Contains(r.stdout, "cloud-tool") {
		t.Fatalf("explicit cloud root was pruned:\n%s", r.stdout)
	}
}

func TestRecursiveCloudSkip(t *testing.T) {
	dir := t.TempDir()
	cloud := filepath.Join(dir, "Library", "CloudStorage", "CloudMounter")
	if err := os.MkdirAll(cloud, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cloud, "big.bin"), strings.Repeat("x", 4096))
	write(t, filepath.Join(dir, "local.txt"), "local")

	// --heatmap includes hidden directories, so it reaches Library/ on its own.
	r := run(t, dir, nil, "--heatmap", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("heatmap: code=%d err=%s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "big.bin") {
		t.Fatalf("heatmap entered the cloud directory:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "local.txt") {
		t.Fatalf("heatmap lost the local file:\n%s", r.stdout)
	}

	// Tree only reaches the hidden Library/ with --all.
	r = run(t, dir, nil, "-aT", "--depth", "5", "--color=never", "--icons=never")
	if strings.Contains(r.stdout, "big.bin") {
		t.Fatalf("tree entered the cloud directory:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "-aT", "--depth", "5", "--include-cloud", "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "big.bin") {
		t.Fatalf("--include-cloud did not re-enable the cloud directory:\n%s", r.stdout)
	}

	// Naming the cloud directory as the root always scans it.
	r = run(t, dir, nil, "-T", "--depth", "5", cloud, "--color=never", "--icons=never")
	if !strings.Contains(r.stdout, "big.bin") {
		t.Fatalf("explicit cloud root was pruned:\n%s", r.stdout)
	}
}

func TestFindExclude(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "archive.tar.gz"), "root")
	write(t, filepath.Join(dir, "cache", "archive.tar.gz"), "cached")
	write(t, filepath.Join(dir, "cache", "stale.tar.gz"), "stale")

	r := run(t, dir, nil, "find", "tar.gz", ".", "--exclude", "cache", "--format", "path")
	if r.code != 0 {
		t.Fatalf("find --exclude: code=%d err=%s", r.code, r.stderr)
	}
	got := strings.TrimSpace(r.stdout)
	if strings.Contains(got, "cache") || !strings.Contains(got, filepath.Join(dir, "archive.tar.gz")) {
		t.Fatalf("--exclude output:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "tar.gz", ".", "--format", "path")
	if !strings.Contains(r.stdout, "cache") {
		t.Fatalf("without --exclude the cache should appear:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "find", "tar.gz", ".", "--print0")
	if strings.Count(r.stdout, "\x00") != 3 || strings.Contains(r.stdout, "\n") {
		t.Fatalf("--print0 output=%q", r.stdout)
	}
}

func TestViewCommand(t *testing.T) {
	dir := t.TempDir()
	textPath := filepath.Join(dir, "main.go")
	write(t, textPath, "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n")
	binPath := filepath.Join(dir, "blob")
	write(t, binPath, "abc\x00def")
	imgPath := filepath.Join(dir, "photo.png")
	writeTestPNG(t, imgPath, 8, 8)
	outPath := filepath.Join(dir, "preview.png")

	r := run(t, dir, nil, "view", textPath)
	if r.code != 0 || !strings.Contains(r.stdout, "func main") {
		t.Fatalf("view text: code=%d err=%s out=%q", r.code, r.stderr, r.stdout)
	}

	r = run(t, dir, nil, "view", "--lines", "3:4", textPath)
	if !strings.Contains(r.stdout, "func main") || strings.Contains(r.stdout, "package main") {
		t.Fatalf("view --lines:\n%s", r.stdout)
	}

	r = run(t, dir, nil, "view", "--json", textPath)
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Kind          string `json:"kind"`
		Lines         int    `json:"lines"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || doc.SchemaVersion != 1 || doc.Kind != "text" || doc.Lines != 5 {
		t.Fatalf("view json: %v doc=%+v out=%q", err, doc, r.stdout)
	}

	r = run(t, dir, nil, "view", binPath)
	if r.code != 0 || !strings.Contains(r.stdout, "00000000") {
		t.Fatalf("view binary: code=%d out=%q", r.code, r.stdout)
	}

	r = run(t, dir, nil, "view", "--output", outPath, imgPath)
	if r.code != 0 {
		t.Fatalf("view image output: code=%d err=%s", r.code, r.stderr)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if sig := make([]byte, 8); func() bool { _, err := f.Read(sig); return err == nil }() && !strings.HasPrefix(string(sig), "\x89PNG") {
		t.Fatalf("output is not PNG: %q", sig)
	}

	r = run(t, dir, nil, "view", imgPath)
	if r.code == 0 || !strings.Contains(r.stderr, "terminal") {
		t.Fatalf("piped image view: code=%d err=%q", r.code, r.stderr)
	}

	r = run(t, dir, nil, "view", "--type", "bogus", textPath)
	if r.code != 2 {
		t.Fatalf("bad --type: code=%d err=%q", r.code, r.stderr)
	}
}

func TestViewStructuredAndArchive(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.json"), `{"b":2,"a":1}`)
	write(t, filepath.Join(dir, "a.csv"), "name,age\nalice,30\n")
	write(t, filepath.Join(dir, "a.md"), "# Title\n\nSome **bold** text.\n")

	zipPath := filepath.Join(dir, "a.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("inside.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, nil, "view", "--color=never", filepath.Join(dir, "a.json"))
	if !strings.Contains(r.stdout, "\"b\": 2") || !strings.HasSuffix(r.stdout, "\n") {
		t.Fatalf("json view:\n%q", r.stdout)
	}
	r = run(t, dir, nil, "view", "--color=never", filepath.Join(dir, "a.csv"))
	if !strings.Contains(r.stdout, "alice") || !strings.Contains(r.stdout, "─────") {
		t.Fatalf("csv view:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "view", "--color=never", filepath.Join(dir, "a.md"))
	if !strings.Contains(r.stdout, "Title") {
		t.Fatalf("markdown view:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "view", "--color=never", zipPath)
	if !strings.Contains(r.stdout, "inside.txt") {
		t.Fatalf("zip view:\n%s", r.stdout)
	}
	r = run(t, dir, nil, "view", "--json", zipPath)
	var doc struct {
		Kind    string `json:"kind"`
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || doc.Kind != "archive" || len(doc.Entries) != 1 || doc.Entries[0].Name != "inside.txt" {
		t.Fatalf("zip json: %v %+v %q", err, doc, r.stdout)
	}
}

func TestFindLongAlignment(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x")
	write(t, filepath.Join(dir, "a-much-longer-name.txt"), strings.Repeat("x", 200_000))

	r := run(t, dir, nil, "find", "*.txt", ".", "--color=never", "--icons=never")
	if r.code != 0 {
		t.Fatalf("find: code=%d err=%s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 rows:\n%s", r.stdout)
	}
	col := strings.Index(lines[0], "/")
	if col < 0 {
		t.Fatalf("no path in row: %q", lines[0])
	}
	for _, line := range lines[1:] {
		if got := strings.Index(line, "/"); got != col {
			t.Fatalf("path column shifted: %d vs %d\n%s", got, col, r.stdout)
		}
	}
}

func TestConfigInitAndPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "config.yaml")
	r := run(t, dir, nil, "--config", path, "config", "init")
	if r.code != 0 {
		t.Fatalf("code=%d err=%s", r.code, r.stderr)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config not written: %v", err)
	}
	r = run(t, dir, nil, "--config", path, "config", "init")
	if r.code != 2 || !strings.Contains(r.stderr, "already exists") {
		t.Fatalf("expected refusal, code=%d err=%q", r.code, r.stderr)
	}
	r = run(t, dir, nil, "--config", path, "config", "path")
	if strings.TrimSpace(r.stdout) != path {
		t.Fatalf("path=%q want %q", r.stdout, path)
	}
}
