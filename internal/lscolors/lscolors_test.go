package lscolors

import (
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func TestParseAndLookup(t *testing.T) {
	tab := Parse("di=01;34:ln=01;36:or=01;31:ex=01;32:fi=0:*.go=38;5;81:*.tar.gz=01;35")
	if tab == nil {
		t.Fatal("table should parse")
	}
	cases := []struct {
		name string
		e    entry.Entry
		want string
		ok   bool
	}{
		{"dir", entry.Entry{Kind: entry.KindDir}, "\x1b[01;34m", true},
		{"symlink", entry.Entry{Kind: entry.KindSymlink}, "\x1b[01;36m", true},
		{"broken", entry.Entry{Kind: entry.KindBrokenSymlink}, "\x1b[01;31m", true},
		{"go file", entry.Entry{Name: "main.go", Kind: entry.KindFile}, "\x1b[38;5;81m", true},
		{"tar.gz", entry.Entry{Name: "a.tar.gz", Kind: entry.KindFile}, "\x1b[01;35m", true},
		{"exec", entry.Entry{Name: "run", Kind: entry.KindFile, Has: entry.NeedMode, Meta: entry.Meta{Mode: 0o755}}, "\x1b[01;32m", true},
		{"plain", entry.Entry{Name: "notes.txt", Kind: entry.KindFile}, "", true},
	}
	for _, tc := range cases {
		got, ok := tab.Lookup(&tc.e)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: got (%q,%v) want (%q,%v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestEmptyAndEscapes(t *testing.T) {
	if Parse("") != nil {
		t.Fatal("empty should be nil")
	}
	tab := Parse(`di=\e[1;34m`)
	if tab == nil {
		t.Fatal("table should parse")
	}
	if got, _ := tab.Lookup(&entry.Entry{Kind: entry.KindDir}); got != "\x1b[1;34m" {
		t.Fatalf("escape passthrough got %q", got)
	}
}

func TestFromEnv(t *testing.T) {
	if FromEnv(func(string) string { return "" }) != nil {
		t.Fatal("unset should be nil")
	}
	tab := FromEnv(func(k string) string {
		if k == "LS_COLORS" {
			return "di=34"
		}
		return ""
	})
	if tab == nil {
		t.Fatal("set should parse")
	}
}
