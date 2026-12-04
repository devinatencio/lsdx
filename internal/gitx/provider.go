// Package gitx integrates Git status into listings.
//
// Design rules:
//
//   - One `git status` per repository per process, cached and shared.
//   - `--no-optional-locks` and GIT_OPTIONAL_LOCKS=0, so status can never
//     rewrite or refresh the index. A listing must not mutate a repository.
//   - A missing git binary, a non-repository directory, or a timeout degrades
//     to a warning, never a failed listing.
//   - Work happens concurrently with the directory scan; the caller receives
//     data keyed by repository path and maps it to the listing.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	// ErrNotRepo means the directory is not inside a git work tree.
	ErrNotRepo = errors.New("not a git repository")
	// ErrNoGit means the git executable could not be found.
	ErrNoGit = errors.New("git executable not found")
	// ErrTimeout means status collection exceeded the provider timeout.
	ErrTimeout = errors.New("git status timed out")
)

// DefaultTimeout bounds a single git invocation.
const DefaultTimeout = 2 * time.Second

// Provider shells out to git and caches results per repository. It is safe for
// concurrent use; calls are serialized to keep the cache simple.
type Provider struct {
	Bin     string
	Timeout time.Duration

	mu    sync.Mutex
	repos map[string]repoCache
	bases map[string]*baseStatus
}

type repoCache struct {
	repo Repo
	err  error
}

type baseStatus struct {
	info     repoInfo
	statuses map[string]Code
}

// New returns a provider using the git on PATH and the default timeout.
func New() *Provider {
	return &Provider{Bin: "git", Timeout: DefaultTimeout}
}

// Collect returns the repository perspective and full status for dir.
func (p *Provider) Collect(ctx context.Context, dir string) (*Result, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// A file target lives in its parent directory for repository purposes.
	if fi, statErr := os.Stat(abs); statErr == nil && !fi.IsDir() {
		abs = filepath.Dir(abs)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.repos == nil {
		p.repos = map[string]repoCache{}
		p.bases = map[string]*baseStatus{}
	}

	rc, ok := p.repos[abs]
	if !ok {
		repo, err := p.repoFor(ctx, abs)
		rc = repoCache{repo: repo, err: err}
		if err == nil || errors.Is(err, ErrNotRepo) || errors.Is(err, ErrNoGit) {
			p.repos[abs] = rc // cache definitive answers, not cancellations
		}
	}
	if rc.err != nil {
		return nil, rc.err
	}

	base, ok := p.bases[rc.repo.Root]
	if !ok {
		info, statuses, err := p.status(ctx, rc.repo.Root)
		if err != nil {
			return nil, err
		}
		base = &baseStatus{info: info, statuses: statuses}
		p.bases[rc.repo.Root] = base
	}

	repo := rc.repo
	repo.Branch = base.info.branch
	repo.Upstream = base.info.upstream
	repo.Head = base.info.head
	repo.Ahead = base.info.ahead
	repo.Behind = base.info.behind
	return &Result{Repo: repo, Status: base.statuses}, nil
}

// repoFor finds the work tree without spawning git in the common case: a walk
// up to the nearest .git costs microseconds, while `git rev-parse` costs a
// process launch. Explicit git environment overrides fall back to git so that
// GIT_DIR, GIT_WORK_TREE and GIT_CEILING_DIRECTORIES keep working.
func (p *Provider) repoFor(ctx context.Context, dir string) (Repo, error) {
	if root, prefix, ok := discoverWorkTree(dir); ok {
		return Repo{Root: root, Prefix: prefix}, nil
	}
	root, prefix, err := p.revParse(ctx, dir)
	if err != nil {
		return Repo{}, err
	}
	return Repo{Root: root, Prefix: prefix}, nil
}

func discoverWorkTree(dir string) (root, prefix string, ok bool) {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_WORK_TREE") != "" || os.Getenv("GIT_CEILING_DIRECTORIES") != "" {
		return "", "", false
	}
	cur := dir
	for {
		if fi, err := os.Stat(filepath.Join(cur, ".git")); err == nil && (fi.IsDir() || fi.Mode().IsRegular()) {
			rel, err := filepath.Rel(cur, dir)
			if err != nil {
				return "", "", false
			}
			p := filepath.ToSlash(rel)
			if p == "." {
				p = ""
			}
			return cur, p, true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", false
		}
		cur = parent
	}
}

func (p *Provider) revParse(ctx context.Context, dir string) (root, prefix string, err error) {
	out, stderr, err := p.run(ctx, dir, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return "", "", classify(err, stderr)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return "", "", fmt.Errorf("git rev-parse returned no toplevel")
	}
	root = lines[0]
	if len(lines) > 1 {
		prefix = strings.TrimSuffix(lines[1], "/")
	}
	return root, prefix, nil
}

func (p *Provider) status(ctx context.Context, root string) (repoInfo, map[string]Code, error) {
	out, stderr, err := p.run(ctx, root,
		"--no-optional-locks",
		"-c", "core.fsmonitor=false",
		"status", "--porcelain=v2", "-z", "--branch", "--untracked-files=normal",
	)
	if err != nil {
		return repoInfo{}, nil, classify(err, stderr)
	}
	return parseStatus([]byte(out))
}

func (p *Provider) run(ctx context.Context, dir string, args ...string) (string, string, error) {
	bin := p.Bin
	if bin == "" {
		bin = "git"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "", "", ErrNoGit
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cctx, bin, append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// git can leave hooks or fsmonitor children holding the pipes; without a
	// delay a timeout would wait for them instead of returning.
	cmd.WaitDelay = 250 * time.Millisecond
	err := cmd.Run()
	if err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return "", stderr.String(), ErrTimeout
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", stderr.String(), ErrNoGit
		}
		return stdout.String(), stderr.String(), err
	}
	return stdout.String(), stderr.String(), nil
}

func classify(err error, stderr string) error {
	switch {
	case errors.Is(err, ErrTimeout), errors.Is(err, ErrNoGit), errors.Is(err, ErrNotRepo):
		return err
	case errors.Is(err, exec.ErrNotFound):
		return ErrNoGit
	case strings.Contains(stderr, "not a git repository"),
		strings.Contains(stderr, "not a working tree"):
		return ErrNotRepo
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		return fmt.Errorf("git: %w", err)
	}
	return fmt.Errorf("git: %s", msg)
}
