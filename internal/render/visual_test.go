package render

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
)

func visualSnap() *entry.Snapshot {
	mk := func(name, rel string, parent int32, depth int, kind entry.Kind, size int64, last bool) entry.Entry {
		e := entry.Entry{
			Name: name, Rel: rel, Parent: parent, Depth: uint8(depth),
			Kind: kind, Last: last, Has: allNeeds,
			Meta: fullMeta(size, 0o644, kind),
		}
		if kind == entry.KindDir {
			e.Meta.Mode = fs.ModeDir | 0o755
		}
		return e
	}
	return &entry.Snapshot{
		Root: "/home/dev/proj",
		Entries: []entry.Entry{
			mk("src", "src", -1, 1, entry.KindDir, 96, false),
			mk("a.go", "src/a.go", 0, 2, entry.KindFile, 2048, false),
			mk("b.sh", "src/b.sh", 0, 2, entry.KindFile, 1024, true),
			mk("notes.md", "notes.md", -1, 1, entry.KindFile, 1024, true),
		},
	}
}

func visualOptions(t *testing.T, width int) Options {
	o := opts(t, width)
	o.Home = "/home/dev"
	return o
}

func TestVisualHeaderAndTotals(t *testing.T) {
	got := render(t, "visual", visualSnap(), visualOptions(t, 80))
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if lines[0] != "~/proj" {
		t.Fatalf("header=%q", lines[0])
	}
	if lines[1] != "1 directory · 3 files · 4.0K" {
		t.Fatalf("stats=%q", lines[1])
	}
	if strings.Trim(lines[2], "─") != "" || displayWidth(lines[2]) != 72 {
		t.Fatalf("separator=%q", lines[2])
	}
	if lines[3] != "" {
		t.Fatalf("expected blank line after header, got %q", lines[3])
	}
	body := lines[4:]
	if len(body) != 4 {
		t.Fatalf("expected 4 rows, got %d:\n%s", len(body), got)
	}
	for _, line := range body {
		if w := displayWidth(line); w != 80 {
			t.Fatalf("row width=%d want 80: %q", w, line)
		}
	}
	if !strings.Contains(body[0], "├── src/") || !strings.Contains(body[0], "3.0K") || !strings.Contains(body[0], "(2)") {
		t.Fatalf("src row=%q", body[0])
	}
	if !strings.Contains(body[0], "████████░░") {
		t.Fatalf("src bar should be 80%% of the total: %q", body[0])
	}
	if !strings.Contains(body[1], "███████░░░") {
		t.Fatalf("a.go bar should be 2/3 of src: %q", body[1])
	}
}

func TestVisualWidthTiers(t *testing.T) {
	for _, width := range []int{40, 60, 80, 120, 200} {
		got := render(t, "visual", visualSnap(), visualOptions(t, width))
		for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
			if w := displayWidth(line); w > width {
				t.Fatalf("width %d: line %d cells: %q", width, w, line)
			}
		}
	}
	narrow := render(t, "visual", visualSnap(), visualOptions(t, 40))
	if strings.ContainsAny(narrow, "█░") {
		t.Fatalf("bars should disappear at 40 columns:\n%s", narrow)
	}
	if strings.Contains(narrow, "(2)") {
		t.Fatalf("counts should disappear at 40 columns:\n%s", narrow)
	}
}

func TestVisualUnscannedAndDepth(t *testing.T) {
	snap := visualSnap()
	snap.Entries[1].Unscanned = true
	snap.Entries[2].Unscanned = true
	o := visualOptions(t, 100)
	o.Depth = 1
	got := render(t, "visual", snap, o)
	if !strings.Contains(got, "depth 1") {
		t.Fatalf("partial scan not announced:\n%s", got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("unknown sizes not marked:\n%s", got)
	}
}

func TestVisualPiped(t *testing.T) {
	got := render(t, "visual", visualSnap(), visualOptions(t, 0))
	if strings.ContainsAny(got, "█░") {
		t.Fatalf("piped output must not contain bars:\n%s", got)
	}
	if !strings.Contains(got, "~/proj") || !strings.Contains(got, "src/") {
		t.Fatalf("piped output lost structure:\n%s", got)
	}
}

func TestVisualThemesProfilesWidths(t *testing.T) {
	// The phase 2 exit criterion: every theme, every capability profile and
	// every width tier renders, and colour never leaks into NoColor.
	for _, th := range theme.All() {
		for _, profile := range []theme.Profile{theme.NoColor, theme.ANSI16, theme.ANSI256, theme.TrueColor} {
			for _, width := range []int{40, 80, 120, 200} {
				o := visualOptions(t, width)
				o.Style = theme.NewStyle(th, profile, true)
				out := render(t, "visual", visualSnap(), o)
				if profile == theme.NoColor && strings.Contains(out, "\x1b") {
					t.Fatalf("%s/%v/%d: escapes in NoColor output", th.ID, profile, width)
				}
				if !strings.Contains(out, "src") {
					t.Fatalf("%s/%v/%d: content missing", th.ID, profile, width)
				}
			}
		}
	}
}
