package render

import (
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/detect"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
)

func smartSnap() *entry.Snapshot {
	mk := func(name string, size int64) entry.Entry {
		return entry.Entry{
			Name: name, Rel: name, Parent: -1, Depth: 1, Kind: entry.KindFile,
			Has: allNeeds, Meta: fullMeta(size, 0o644, entry.KindFile),
		}
	}
	return &entry.Snapshot{
		Root: "/x",
		Entries: []entry.Entry{
			mk("main.go", 2048),
			mk("tool", 1024),
			mk("notes", 512),
		},
	}
}

func smartDetect() map[string]detect.Info {
	return map[string]detect.Info{
		"main.go": {Language: "Go", MIME: "text/x-go", Description: "Go source", Source: detect.SourceName},
		"tool":    {Language: "", MIME: "application/x-executable", Description: "ELF 64-bit LSB executable, x86-64", Binary: true, Source: detect.SourceMagic},
		"notes":   {Language: "", MIME: "text/markdown", Description: "Markdown document", Source: detect.SourceName},
	}
}

func TestSmartAlignedDescriptions(t *testing.T) {
	o := opts(t, 200)
	o.Detect = smartDetect()
	got := render(t, "smart", smartSnap(), o)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines=%d:\n%s", len(lines), got)
	}
	if !strings.Contains(got, "Go source") || !strings.Contains(got, "Markdown document") {
		t.Fatalf("descriptions missing:\n%s", got)
	}
	idx := make([]int, 0, 3)
	for _, want := range []string{"Go source", "ELF 64-bit", "Markdown document"} {
		pos := strings.Index(got, want)
		if pos < 0 {
			t.Fatalf("%q missing:\n%s", want, got)
		}
		idx = append(idx, pos-strings.LastIndex(got[:pos], "\n")-1)
	}
	if idx[0] != idx[1] || idx[1] != idx[2] {
		t.Fatalf("descriptions not aligned: %v\n%s", idx, got)
	}
}

func TestSmartMIME(t *testing.T) {
	o := opts(t, 200)
	o.Detect = smartDetect()
	o.Mime = true
	got := render(t, "smart", smartSnap(), o)
	for _, want := range []string{"text/x-go", "application/x-executable", "text/markdown"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q missing:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Go source") {
		t.Fatalf("--mime should replace descriptions:\n%s", got)
	}
}

func TestSmartWithoutDetectionMatchesLong(t *testing.T) {
	long := render(t, "long", smartSnap(), opts(t, 200))
	smart := render(t, "smart", smartSnap(), opts(t, 200))
	if long != smart {
		t.Fatalf("smart without detection differed from long:\n%s\n---\n%s", long, smart)
	}
}

func TestSmartNarrowDropsDescriptions(t *testing.T) {
	o := opts(t, 50)
	o.Detect = smartDetect()
	got := render(t, "smart", smartSnap(), o)
	if strings.Contains(got, "Go source") {
		t.Fatalf("descriptions should be dropped at 50 columns:\n%s", got)
	}
	for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if w := displayWidth(line); w > 50 {
			t.Fatalf("line %d cells: %q", w, line)
		}
	}
	if !strings.Contains(got, "main.go") {
		t.Fatalf("name lost:\n%s", got)
	}
}

func TestSmartThemesProfilesWidths(t *testing.T) {
	for _, th := range theme.All() {
		for _, profile := range []theme.Profile{theme.NoColor, theme.ANSI16, theme.ANSI256, theme.TrueColor} {
			for _, width := range []int{60, 100, 160, 240} {
				o := opts(t, width)
				o.Style = theme.NewStyle(th, profile, false)
				o.Detect = smartDetect()
				out := render(t, "smart", smartSnap(), o)
				if profile == theme.NoColor && strings.Contains(out, "\x1b") {
					t.Fatalf("%s/%v/%d: escapes in NoColor", th.ID, profile, width)
				}
			}
		}
	}
}
