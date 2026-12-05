package cli

import (
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/theme"
)

func TestBuildRipgrepArgs(t *testing.T) {
	gf := &grepFlags{
		globs:      []string{"*.go"},
		iglobs:     []string{"*.MD"},
		ignore:     []string{"vendor"},
		ignoreCase: true,
		fixed:      true,
		hidden:     true,
		gitIgnore:  true,
		context:    2,
		before:     1,
		after:      3,
		maxCount:   4,
		depth:      5,
	}
	got := strings.Join(buildRipgrepArgs(gf, "foo.*", []string{".", "src"}), "\x00")
	want := []string{"--json", "--line-number", "--ignore-case", "--fixed-strings", "--hidden", "--no-require-git", "--max-depth", "5", "--max-count", "4", "--context", "2", "--before-context", "1", "--after-context", "3", "--glob", "*.go", "--iglob", "*.MD", "--glob", "!vendor", "--", "foo.*", ".", "src"}
	parts := strings.Split(got, "\x00")
	for _, w := range want {
		found := false
		for _, p := range parts {
			if p == w {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %q in %v", w, parts)
		}
	}
}

func TestBuildRipgrepArgsFilesWithMatches(t *testing.T) {
	gf := &grepFlags{filesWithMatches: true}
	got := strings.Join(buildRipgrepArgs(gf, "x", []string{"."}), " ")
	if !strings.Contains(got, "--max-count 1") {
		t.Fatalf("files-with-matches should cap per file: %s", got)
	}
	if strings.Contains(got, "--ignore-case") || strings.Contains(got, "--fixed-strings") {
		t.Fatalf("unexpected mode flags: %s", got)
	}
}

func TestBuildRipgrepArgsNoIgnore(t *testing.T) {
	gf := &grepFlags{noIgnore: true, includeCloud: true}
	got := strings.Join(buildRipgrepArgs(gf, "x", []string{"."}), " ")
	if !strings.Contains(got, "--no-ignore") || strings.Contains(got, "--no-require-git") {
		t.Fatalf("no-ignore args: %s", got)
	}
	if strings.Contains(got, "Mobile Documents") {
		t.Fatalf("include-cloud should drop cloud excludes: %s", got)
	}
}

func TestGrepCaseName(t *testing.T) {
	for _, tc := range []struct {
		gf   grepFlags
		want string
	}{
		{grepFlags{}, "sensitive"},
		{grepFlags{ignoreCase: true}, "insensitive"},
		{grepFlags{smartCase: true}, "smart"},
	} {
		if got := grepCaseName(&tc.gf); got != tc.want {
			t.Fatalf("case name=%q want %q", got, tc.want)
		}
	}
}

func TestPaintSubmatches(t *testing.T) {
	th, err := theme.Get(theme.Default)
	if err != nil {
		t.Fatal(err)
	}
	style := theme.NewStyle(th, theme.TrueColor, false)
	got := paintSubmatches("alpha beta", []grepSubmatch{{Start: 0, End: 5}, {Start: 6, End: 10}}, style)
	if !strings.Contains(got, "alpha") || !strings.Contains(got, "beta") {
		t.Fatalf("painted text lost content: %q", got)
	}
	// Out-of-range submatches are ignored rather than panicking.
	if got := paintSubmatches("x", []grepSubmatch{{Start: 2, End: 3}}, style); got != "x" {
		t.Fatalf("out-of-range paint=%q", got)
	}
}

func TestGrepMissingEngine(t *testing.T) {
	t.Setenv("LSDX_RG", "definitely-not-a-real-rg-binary")
	if _, err := grepRipgrep(); err == nil || !strings.Contains(err.Error(), "not found on PATH") {
		t.Fatalf("grepRipgrep err=%v", err)
	}
}
