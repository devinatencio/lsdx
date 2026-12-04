package fuzzy

import "testing"

func TestScoreSubsequence(t *testing.T) {
	if _, ok := Score("mg", "main.go"); !ok {
		t.Fatal("mg should match main.go")
	}
	if _, ok := Score("mg", "image.png"); !ok {
		t.Fatal("mg should match image.png")
	}
	if _, ok := Score("xyz", "main.go"); ok {
		t.Fatal("xyz should not match main.go")
	}
}

func TestScoreCaseInsensitive(t *testing.T) {
	if !Match("MAIN", "main.go") || !Match("Main", "main.go") {
		t.Fatal("matching should be case-insensitive")
	}
}

func TestScorePrefersWordStartsAndRuns(t *testing.T) {
	wordStart, _ := Score("mg", "main.go")
	scattered, _ := Score("mg", "image.png")
	if wordStart <= scattered {
		t.Fatalf("main.go score=%d should beat image.png score=%d", wordStart, scattered)
	}
}

func TestEmptyPattern(t *testing.T) {
	if score, ok := Score("", "anything"); !ok || score != 0 {
		t.Fatalf("empty pattern: %d %v", score, ok)
	}
}
