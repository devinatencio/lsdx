package cli

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func permissionSnap() *entry.Snapshot {
	snap := &entry.Snapshot{WarnCount: 4}
	for _, name := range []string{".DocumentRevisions-V100", ".Spotlight-V100", ".TemporaryItems", ".Trashes"} {
		snap.Warns = append(snap.Warns, entry.Warning{
			Path: "/Volumes/Backup/" + name,
			Op:   "open",
			Err:  os.ErrPermission,
		})
	}
	return snap
}

func TestReportWarningsCollapsesPermissionDenied(t *testing.T) {
	var b strings.Builder
	reportWarnings(&b, permissionSnap(), 500_000, false)
	got := b.String()
	if !strings.Contains(got, "4 directories unreadable (permission denied)") {
		t.Fatalf("missing summary: %q", got)
	}
	if strings.Contains(got, ".Spotlight") || strings.Count(got, "\n") != 1 {
		t.Fatalf("details should collapse into one line: %q", got)
	}
}

func TestReportWarningsKeepsMixedDetails(t *testing.T) {
	snap := &entry.Snapshot{
		WarnCount: 2,
		Warns: []entry.Warning{
			{Path: "/x/a", Op: "open", Err: os.ErrPermission},
			{Path: "/x/b", Op: "read", Err: errors.New("input/output error")},
		},
	}
	var b strings.Builder
	reportWarnings(&b, snap, 500_000, false)
	got := b.String()
	if strings.Contains(got, "unreadable (permission denied)") {
		t.Fatalf("mixed errors should keep per-path details: %q", got)
	}
	if !strings.Contains(got, "/x/a") || !strings.Contains(got, "/x/b") {
		t.Fatalf("missing paths: %q", got)
	}
}

func TestReportWarningsQuietStillShowsTruncation(t *testing.T) {
	snap := permissionSnap()
	snap.Truncated = true
	var b strings.Builder
	reportWarnings(&b, snap, 1234, true)
	got := b.String()
	if strings.Contains(got, "unreadable") {
		t.Fatalf("quiet should suppress scan warnings: %q", got)
	}
	if !strings.Contains(got, "output truncated at 1234 entries") {
		t.Fatalf("truncation must survive quiet: %q", got)
	}
}
