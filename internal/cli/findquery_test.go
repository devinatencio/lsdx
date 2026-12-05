package cli

import (
	"testing"
	"time"

	"github.com/devinatencio/lsdx/internal/entry"
)

func TestParseQueryDSLPlainQueriesStayLiteral(t *testing.T) {
	for _, q := range []string{"foo", "foo bar", "foo:bar", "*.tar.gz", "-foo", `foo"bar`} {
		got, err := parseQueryDSL(q)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if got != nil {
			t.Fatalf("%q should not be a DSL query: %+v", q, got)
		}
	}
}

func TestParseQueryDSLFields(t *testing.T) {
	q, err := parseQueryDSL(`ext:go,md size:>1M mtime:<7d path:src -path:vendor type:file`)
	if err != nil {
		t.Fatal(err)
	}
	if q == nil {
		t.Fatal("expected a DSL query")
	}
	if len(q.terms) != 6 {
		t.Fatalf("terms=%d", len(q.terms))
	}
	if q.needs != entry.NeedSize|entry.NeedMtime {
		t.Fatalf("needs=%v", q.needs)
	}
	if !q.terms[4].negate || q.terms[4].kind != termPath {
		t.Fatalf("negated path term=%+v", q.terms[4])
	}
}

func TestParseQueryDSLQuotesAndEscapes(t *testing.T) {
	tokens, err := splitQuery(`ext:go path:"src/my dir" "two words" escaped\ space`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ext:go", "path:src/my dir", "two words", "escaped space"}
	if len(tokens) != len(want) {
		t.Fatalf("tokens=%v", tokens)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Fatalf("token %d=%q want %q", i, tokens[i], want[i])
		}
	}
	if _, err := splitQuery(`path:"unterminated`); err == nil {
		t.Fatal("unterminated quote should fail")
	}
}

func TestParseQueryDSLErrors(t *testing.T) {
	for _, q := range []string{`size:>1X`, `size:>`, `mtime:1y`, `mtime:`, `ext:`, `type:`, `type:bogus`} {
		if _, err := parseQueryDSL(q); err == nil {
			t.Fatalf("%q should fail", q)
		}
	}
}

func TestParseSizeAndAge(t *testing.T) {
	sizes := map[string]int64{
		"1K":    1024,
		"1.5M":  1024*1024 + 512*1024,
		"2GiB":  2 << 30,
		"0":     0,
		"512B":  512,
		"1.25K": 1280,
	}
	for in, want := range sizes {
		got, err := parseByteSize(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != want {
			t.Fatalf("%s=%d want %d", in, got, want)
		}
	}
	for in, want := range map[string]time.Duration{
		"30s": 30 * time.Second,
		"15m": 15 * time.Minute,
		"2h":  2 * time.Hour,
		"7d":  7 * 24 * time.Hour,
		"2w":  14 * 24 * time.Hour,
	} {
		got, err := parseAge(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != want {
			t.Fatalf("%s=%v want %v", in, got, want)
		}
	}
}

func TestQueryDSLMatch(t *testing.T) {
	now := time.Now()
	file := &entry.Entry{
		Name: "main.go",
		Rel:  "src/main.go",
		Kind: entry.KindFile,
		Has:  entry.NeedSize | entry.NeedMtime,
		Meta: entry.Meta{Size: 2048, ModTime: now.Add(-48 * time.Hour)},
	}
	q, err := parseQueryDSL(`ext:go size:>1K mtime:<7d path:src type:file`)
	if err != nil {
		t.Fatal(err)
	}
	if score, ok := q.match(file); !ok || score == 0 {
		t.Fatalf("query should match: score=%d ok=%v", score, ok)
	}

	old, err := parseQueryDSL(`mtime:>7d`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := old.match(file); ok {
		t.Fatal("48h old file should not be older than 7d")
	}

	neg, err := parseQueryDSL(`ext:go -path:vendor`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := neg.match(file); !ok {
		t.Fatal("src file should pass -path:vendor")
	}
	vendor := &entry.Entry{Name: "lib.go", Rel: "vendor/lib.go", Kind: entry.KindFile}
	if _, ok := neg.match(vendor); ok {
		t.Fatal("vendor file should be excluded")
	}

	dirQuery, err := parseQueryDSL(`type:dir`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := dirQuery.match(file); ok {
		t.Fatal("file should not match type:dir")
	}
	if _, ok := dirQuery.match(&entry.Entry{Name: "src", Rel: "src", Kind: entry.KindDir}); !ok {
		t.Fatal("dir should match type:dir")
	}

	glob, err := parseQueryDSL(`path:src/*.go`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := glob.match(file); !ok {
		t.Fatal("glob path should match")
	}
}

func TestQueryDSLUnknownFieldFallsBackToText(t *testing.T) {
	q, err := parseQueryDSL(`ext:go foo:bar`)
	if err != nil {
		t.Fatal(err)
	}
	if q == nil || len(q.terms) != 2 || q.terms[1].kind != termText || q.terms[1].text != "foo:bar" {
		t.Fatalf("q=%+v", q)
	}
	q, err = parseQueryDSL(`ext:go -foo:bar`)
	if err != nil {
		t.Fatal(err)
	}
	if q == nil || len(q.terms) != 2 || q.terms[1].kind != termText || q.terms[1].text != "foo:bar" || !q.terms[1].negate {
		t.Fatalf("negated text=%+v", q)
	}
}
