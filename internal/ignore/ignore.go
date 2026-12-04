// Package ignore implements the scanner's name and path filters.
//
// Two sources of rules share one engine:
//
//   - explicit --ignore globs, which may be bare names ("node_modules"), path
//     globs ("build/*"), or use "**" to cross directories;
//   - .gitignore files consumed by --git-ignore, with the usual git semantics
//     (comments, negation, anchoring, directory-only rules, nested overrides).
//
// Rules are immutable once parsed. Child directories add a new Rules value that
// points at its parent, so a directory's own .gitignore can override the files
// above it without copying or mutating the parent's rules.
package ignore

import (
	"fmt"
	"path"
	"strings"
)

// Rules is one directory's ordered set of patterns plus a link to its parent
// rules. A nil *Rules matches nothing.
type Rules struct {
	base   string // slash path relative to the scan root; "" for the root
	parent *Rules
	rules  []rule
}

type rule struct {
	negate   bool
	dirOnly  bool
	anchored bool
	hasSlash bool
	pattern  string
}

// Root compiles explicit --ignore patterns. Unlike a .gitignore file, these
// patterns are not comments, so a leading "#" is part of the name. A leading
// "!" negates a previous pattern and a trailing "/" restricts a rule to
// directories.
func Root(patterns []string) (*Rules, error) {
	r := &Rules{}
	for _, p := range patterns {
		ru, ok, err := parseLine(p, false)
		if err != nil {
			return nil, err
		}
		if ok {
			r.rules = append(r.rules, ru)
		}
	}
	if len(r.rules) == 0 {
		return nil, nil
	}
	return r, nil
}

// Validate checks that every pattern is a well-formed glob without building a
// matcher. The CLI uses it to fail with a usage error before scanning.
func Validate(patterns []string) error {
	for _, p := range patterns {
		if _, _, err := parseLine(p, false); err != nil {
			return err
		}
	}
	return nil
}

// Child parses a .gitignore file that lives in base and returns a new rule set
// whose parent is r. When the file contributes no rules, r is returned as-is.
func (r *Rules) Child(base string, data []byte) *Rules {
	rules := parseGitignore(data)
	if len(rules) == 0 {
		return r
	}
	return &Rules{base: normalizeBase(base), parent: r, rules: rules}
}

// Match reports whether rel is ignored. rel is the slash path relative to the
// root that owns this rule chain; isDir selects directory-only patterns.
// Matching walks from the deepest rule set to the root, and within each set
// from the last pattern to the first, so the most specific rule wins.
func (r *Rules) Match(rel string, isDir bool) bool {
	if r == nil {
		return false
	}
	rel = strings.TrimPrefix(rel, "./")
	for rs := r; rs != nil; rs = rs.parent {
		within, ok := withinBase(rs.base, rel)
		if !ok {
			continue
		}
		for i := len(rs.rules) - 1; i >= 0; i-- {
			if rs.rules[i].match(within, isDir) {
				return !rs.rules[i].negate
			}
		}
	}
	return false
}

func (ru rule) match(rel string, isDir bool) bool {
	if rel == "" {
		return false
	}
	if ru.dirOnly && !isDir {
		return false
	}
	if !ru.hasSlash {
		if ru.anchored {
			return rel == ru.pattern
		}
		return globMatch(ru.pattern, path.Base(rel))
	}
	// A trailing "/**" means "everything inside", not the directory itself.
	// Matching the directory would prune a subtree that a deeper negation may
	// have re-included anyway, which git does not allow either.
	if strings.HasSuffix(ru.pattern, "/**") && rel == strings.TrimSuffix(ru.pattern, "/**") {
		return false
	}
	return globMatch(ru.pattern, rel)
}

func withinBase(base, rel string) (string, bool) {
	if base == "" {
		return rel, true
	}
	if rel == base {
		return "", true
	}
	if strings.HasPrefix(rel, base+"/") {
		return rel[len(base)+1:], true
	}
	return "", false
}

func normalizeBase(base string) string {
	base = strings.TrimSuffix(base, "/")
	if base == "." || base == "/" {
		return ""
	}
	return base
}

// parseGitignore parses file contents, silently dropping malformed patterns.
// A bad .gitignore must never make a listing fail.
func parseGitignore(data []byte) []rule {
	var out []rule
	for _, line := range strings.Split(string(data), "\n") {
		ru, ok, err := parseLine(line, true)
		if ok && err == nil {
			out = append(out, ru)
		}
	}
	return out
}

func parseLine(line string, git bool) (rule, bool, error) {
	line = strings.TrimSuffix(line, "\r")
	if git {
		if line == "" || strings.HasPrefix(line, "#") {
			return rule{}, false, nil
		}
		line = trimTrailingSpaces(line)
		if strings.HasPrefix(line, `\#`) {
			line = line[1:]
		}
	} else {
		line = strings.TrimSpace(line)
		if line == "" {
			return rule{}, false, nil
		}
	}

	var ru rule
	switch {
	case strings.HasPrefix(line, "!"):
		ru.negate = true
		line = line[1:]
	case git && strings.HasPrefix(line, `\!`):
		line = line[1:]
	}
	if line == "" {
		return rule{}, false, nil
	}
	if strings.HasSuffix(line, "/") {
		ru.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if strings.HasPrefix(line, "/") {
		ru.anchored = true
		line = line[1:]
	}
	if line == "" {
		return rule{}, false, nil
	}
	if err := validateGlob(line); err != nil {
		return rule{}, false, fmt.Errorf("invalid ignore pattern %q: %w", line, err)
	}
	ru.pattern = line
	ru.hasSlash = strings.Contains(line, "/")
	return ru, true, nil
}

// trimTrailingSpaces implements git's rule: unescaped trailing spaces are
// insignificant, while "\ " is a literal space.
func trimTrailingSpaces(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		backslashes := 0
		for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
			backslashes++
		}
		if backslashes%2 == 1 {
			return s[:len(s)-2] + " "
		}
		s = s[:len(s)-1]
	}
	return s
}

func validateGlob(pattern string) error {
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "" || seg == "**" {
			continue
		}
		if _, err := path.Match(seg, "x"); err != nil {
			return err
		}
	}
	return nil
}

// globMatch matches slash-separated path segments, where "**" matches zero or
// more whole segments. path.Match handles everything within one segment.
func globMatch(pattern, name string) bool {
	pat := strings.Split(pattern, "/")
	seg := strings.Split(name, "/")
	// dp[i][j] reports whether pat[:i] matches seg[:j].
	dp := make([][]bool, len(pat)+1)
	for i := range dp {
		dp[i] = make([]bool, len(seg)+1)
	}
	dp[0][0] = true
	for i := 1; i <= len(pat); i++ {
		if pat[i-1] == "**" {
			dp[i][0] = dp[i-1][0]
		}
		for j := 1; j <= len(seg); j++ {
			if pat[i-1] == "**" {
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
				continue
			}
			ok, _ := path.Match(pat[i-1], seg[j-1])
			dp[i][j] = ok && dp[i-1][j-1]
		}
	}
	return dp[len(pat)][len(seg)]
}
