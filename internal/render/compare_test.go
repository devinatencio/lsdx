package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/entry"
)

func snap(entries ...entry.Entry) *entry.Snapshot {
	for i := range entries {
		entries[i].Has |= entry.NeedSize
	}
	return &entry.Snapshot{Entries: entries}
}

func TestCompare(t *testing.T) {
	left := snap(
		entry.Entry{Rel: "same.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 10}},
		entry.Entry{Rel: "only-left.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 1}},
		entry.Entry{Rel: "changed.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 5}},
	)
	right := snap(
		entry.Entry{Rel: "same.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 10}},
		entry.Entry{Rel: "only-right.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 2}},
		entry.Entry{Rel: "changed.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 9}},
	)
	got := Compare(left, right)
	want := []struct {
		rel    string
		status CompareStatus
	}{
		{"changed.txt", CompareChanged},
		{"only-left.txt", CompareLeftOnly},
		{"only-right.txt", CompareRightOnly},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d diffs, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Rel != w.rel || got[i].Status != w.status {
			t.Errorf("diff %d = (%s,%c) want (%s,%c)", i, got[i].Rel, got[i].Status, w.rel, w.status)
		}
	}
}

func TestRenderCompare(t *testing.T) {
	left := snap(entry.Entry{Rel: "a.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 6}})
	right := snap(entry.Entry{Rel: "a.txt", Kind: entry.KindFile, Meta: entry.Meta{Size: 32}})
	var b bytes.Buffer
	if err := RenderCompare(&b, Compare(left, right), opts(t, 0)); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if !strings.Contains(got, "~ a.txt") || !strings.Contains(got, "6B → 32B") {
		t.Fatalf("unexpected compare output: %q", got)
	}
}
