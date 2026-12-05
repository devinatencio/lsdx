package preview

import (
	"os"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/theme"
)

func TestFormatJSON(t *testing.T) {
	out, err := FormatJSON(`{"b":2,"a":1}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\n  \"b\": 2") {
		t.Fatalf("out=%q", out)
	}
	if _, err := FormatJSON("{"); err == nil {
		t.Fatal("invalid JSON should fail")
	}
}

func TestFormatYAMLAndTOML(t *testing.T) {
	y, err := FormatYAML("a: 1\nb:\n  - x\n")
	if err != nil || !strings.Contains(y, "a: 1") {
		t.Fatalf("yaml=%q err=%v", y, err)
	}
	tm, err := FormatTOML("title = \"hi\"\n")
	if err != nil || !strings.Contains(tm, "title") {
		t.Fatalf("toml=%q err=%v", tm, err)
	}
}

func TestRenderCSV(t *testing.T) {
	out, err := RenderCSV("name,age\nalice,30\nbob,25\n", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"name", "age", "alice", "bob", "─────"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRenderMarkdown(t *testing.T) {
	out, err := RenderMarkdown("# Title\n\nSome **bold** text.\n", 60, theme.NoColor, "minimal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Title") || strings.Contains(out, "\x1b") {
		t.Fatalf("out=%q", out)
	}
}

func TestDetectFormat(t *testing.T) {
	dir := t.TempDir()
	for name, format := range map[string]string{
		"a.json": "json",
		"a.yaml": "yaml",
		"a.toml": "toml",
		"a.csv":  "csv",
		"a.md":   "markdown",
	} {
		path := dir + "/" + name
		if err := osWriteFile(path, "x"); err != nil {
			t.Fatal(err)
		}
		info, err := DetectFile(path)
		if err != nil || info.Format != format {
			t.Errorf("%s: format=%q err=%v", name, info.Format, err)
		}
	}
}

func osWriteFile(path, s string) error {
	return os.WriteFile(path, []byte(s), 0o644)
}
