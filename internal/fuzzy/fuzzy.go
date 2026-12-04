// Package fuzzy implements the subsequence matcher shared by the explorer
// finder and the CLI --find mode. It is deliberately small and dependency-free:
// scores order results, they are never shown.
package fuzzy

import (
	"strings"
	"unicode"
)

// Score reports whether pattern is a subsequence of s and scores the match.
// Consecutive characters and word starts score higher, so "mg" prefers
// "main.go" over "image.png" while both match.
func Score(pattern, s string) (int, bool) {
	if pattern == "" {
		return 0, true
	}
	p := []rune(strings.ToLower(pattern))
	sr := []rune(s)
	lower := make([]rune, len(sr))
	for i, r := range sr {
		lower[i] = unicode.ToLower(r)
	}
	pi := 0
	prev := -2
	score := 0
	for i, r := range lower {
		if pi >= len(p) {
			break
		}
		if r != p[pi] {
			continue
		}
		score += 10
		if i == prev+1 {
			score += 15
		}
		if i == 0 || !isWordRune(sr[i-1]) {
			score += 12
		}
		prev = i
		pi++
	}
	return score, pi == len(p)
}

// Match is Score without the numeric result.
func Match(pattern, s string) bool {
	_, ok := Score(pattern, s)
	return ok
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
