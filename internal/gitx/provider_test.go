package gitx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func initRepo(t *testing.T) string {
	t.Helper()
	needGit(t)
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "config", "user.email", "test@example.com")
	gitRun(t, dir, "config", "user.name", "Test")
	writeFile(t, dir, "tracked.txt", "one\n")
	writeFile(t, dir, "del.txt", "delete me\n")
	writeFile(t, dir, "old.txt", "rename me\n")
	writeFile(t, dir, "sub/nested.txt", "nested\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "init")
	return dir
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollectRealRepo(t *testing.T) {
	dir := initRepo(t)
	writeFile(t, dir, "tracked.txt", "modified\n")
	writeFile(t, dir, "sub/nested.txt", "modified too\n")
	writeFile(t, dir, "untracked.txt", "new\n")
	writeFile(t, dir, "added.txt", "staged\n")
	gitRun(t, dir, "add", "added.txt")
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "mv", "old.txt", "new.txt")

	p := New()
	res, err := p.Collect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo.Branch != "main" || res.Repo.Prefix != "" {
		t.Fatalf("repo=%+v", res.Repo)
	}
	want := map[string]State{
		"tracked.txt":    Modified,
		"sub/nested.txt": Modified,
		"untracked.txt":  Untracked,
		"added.txt":      Staged,
		"del.txt":        Deleted,
		"new.txt":        Renamed,
	}
	for path, state := range want {
		code, ok := res.Status[path]
		if !ok {
			t.Errorf("%q missing from status", path)
			continue
		}
		if got := code.State(); got != state {
			t.Errorf("%q state=%v want %v (code %c%c)", path, got, state, code.X, code.Y)
		}
	}

	sub, err := p.Collect(context.Background(), filepath.Join(dir, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if sub.Repo.Prefix != "sub" {
		t.Fatalf("prefix=%q", sub.Repo.Prefix)
	}
	if _, ok := sub.Status["sub/nested.txt"]; !ok {
		t.Fatal("status should stay repo-relative")
	}
}

func TestCollectFileTarget(t *testing.T) {
	dir := initRepo(t)
	res, err := New().Collect(context.Background(), filepath.Join(dir, "sub", "nested.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo.Prefix != "sub" {
		t.Fatalf("file target prefix=%q want sub", res.Repo.Prefix)
	}
}

func TestCollectConflict(t *testing.T) {
	dir := initRepo(t)
	gitRun(t, dir, "checkout", "-qb", "feature")
	writeFile(t, dir, "tracked.txt", "feature\n")
	gitRun(t, dir, "commit", "-qam", "feature")
	gitRun(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "tracked.txt", "main\n")
	gitRun(t, dir, "commit", "-qam", "main")
	// merge is expected to fail with a conflict
	_ = exec.Command("git", "-C", dir, "merge", "feature").Run()

	res, err := New().Collect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	code, ok := res.Status["tracked.txt"]
	if !ok {
		t.Fatalf("conflict not reported: %+v", res.Status)
	}
	if code.State() != Conflict {
		t.Fatalf("state=%v code=%c%c", code.State(), code.X, code.Y)
	}
}

func TestNotARepo(t *testing.T) {
	needGit(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if _, err := New().Collect(context.Background(), dir); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("err=%v want ErrNotRepo", err)
	}
}

func TestNoGitBinary(t *testing.T) {
	p := New()
	p.Bin = filepath.Join(t.TempDir(), "git-does-not-exist")
	if _, err := p.Collect(context.Background(), t.TempDir()); !errors.Is(err, ErrNoGit) {
		t.Fatalf("err=%v want ErrNoGit", err)
	}
}

func TestTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	script := filepath.Join(t.TempDir(), "slow-git")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := New()
	p.Bin = script
	p.Timeout = 50 * time.Millisecond
	start := time.Now()
	_, err := p.Collect(context.Background(), t.TempDir())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err=%v want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout took %v", elapsed)
	}
}

func TestCommandFlagsAndEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args.log")
	envLog := filepath.Join(dir, "env.log")
	statusFile := filepath.Join(dir, "status.bin")
	script := filepath.Join(dir, "fake-git")
	scriptBody := `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_ARGS"
printf '%s\n' "${GIT_OPTIONAL_LOCKS:-unset}" >> "$FAKE_ENV"
case " $* " in
  *" rev-parse "*)
    printf '%s\n' "$FAKE_ROOT"
    printf '%s\n' "$FAKE_PREFIX"
    ;;
  *)
    cat "$FAKE_STATUS"
    ;;
esac
`
	if err := os.WriteFile(script, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statusFile, porcelain(
		"# branch.head main",
		"1 .M N... 100644 100644 100644 aaa bbb changed.txt",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ARGS", argsLog)
	t.Setenv("FAKE_ENV", envLog)
	t.Setenv("FAKE_ROOT", "/fake/root")
	t.Setenv("FAKE_PREFIX", "sub/")
	t.Setenv("FAKE_STATUS", statusFile)

	p := New()
	p.Bin = script
	res, err := p.Collect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo.Root != "/fake/root" || res.Repo.Prefix != "sub" || res.Repo.Branch != "main" {
		t.Fatalf("repo=%+v", res.Repo)
	}
	if res.Status["changed.txt"].State() != Modified {
		t.Fatalf("status=%+v", res.Status)
	}
	args, _ := os.ReadFile(argsLog)
	if !strings.Contains(string(args), "--no-optional-locks") {
		t.Fatalf("missing --no-optional-locks:\n%s", args)
	}
	if !strings.Contains(string(args), "status --porcelain=v2 -z --branch") {
		t.Fatalf("unexpected status args:\n%s", args)
	}
	env, _ := os.ReadFile(envLog)
	if strings.Contains(string(env), "unset") || !strings.Contains(string(env), "0") {
		t.Fatalf("GIT_OPTIONAL_LOCKS not forced to 0:\n%s", env)
	}
}

func TestDiscoveryAvoidsRevParse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	repo := initRepo(t)
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args.log")
	statusFile := filepath.Join(dir, "status.bin")
	script := filepath.Join(dir, "fake-git")
	body := `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_ARGS"
case " $* " in
  *" rev-parse "*) exit 99 ;;
  *) cat "$FAKE_STATUS" ;;
esac
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statusFile, porcelain("# branch.head main"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ARGS", argsLog)
	t.Setenv("FAKE_STATUS", statusFile)

	p := New()
	p.Bin = script
	res, err := p.Collect(context.Background(), filepath.Join(repo, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo.Root != repo || res.Repo.Prefix != "sub" {
		t.Fatalf("repo=%+v", res.Repo)
	}
	args, _ := os.ReadFile(argsLog)
	if strings.Contains(string(args), "rev-parse") {
		t.Fatalf("rev-parse should be skipped when .git is discoverable:\n%s", args)
	}
}

func TestStatusDoesNotWriteIndex(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores index permissions")
	}
	dir := initRepo(t)
	writeFile(t, dir, "tracked.txt", "dirty\n")
	// Warm any git-side setup with a throwaway provider.
	if _, err := New().Collect(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, ".git", "index")
	before, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(index, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(index, 0o644) })

	if _, err := New().Collect(context.Background(), dir); err != nil {
		t.Fatalf("status must not need to write the index: %v", err)
	}
	after, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("index mtime changed: %v -> %v", before.ModTime(), after.ModTime())
	}
}
