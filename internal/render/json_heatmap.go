package render

import (
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/usage"
)

func init() {
	Register(Renderer{
		Name: "heatmap-json",
		Needs: func(Options) entry.Needs {
			// Owner carries dev/ino/nlink for hardlink accounting; blocks power
			// --allocated.
			return entry.NeedSize | entry.NeedOwner | entry.NeedBlocks
		},
		Render: renderHeatmapJSON,
	})
}

type heatmapDoc struct {
	SchemaVersion      int        `json:"schema_version"`
	Root               string     `json:"root"`
	Total              int64      `json:"total"`
	Files              int        `json:"files"`
	Dirs               int        `json:"dirs"`
	Allocated          bool       `json:"allocated"`
	Partial            bool       `json:"partial"`
	Depth              int        `json:"depth,omitempty"`
	Top                int        `json:"top"`
	Nested             bool       `json:"nested"`
	DirRoots           int        `json:"dir_roots"`
	GitExcluded        bool       `json:"git_excluded,omitempty"`
	Truncated          bool       `json:"truncated,omitempty"`
	Warnings           []string   `json:"warnings,omitempty"`
	LargestDirectories []heatItem `json:"largest_directories"`
	LargestFiles       []heatItem `json:"largest_files"`
}

type heatItem struct {
	Path      string  `json:"path"`
	Size      int64   `json:"size"`
	Files     int     `json:"files,omitempty"`
	Percent   float64 `json:"percent"`
	Unscanned bool    `json:"unscanned,omitempty"`
}

func renderHeatmapJSON(w io.Writer, snap *entry.Snapshot, o Options) error {
	u := o.Usage
	if u == nil {
		return fmt.Errorf("heatmap-json: usage data missing")
	}
	doc := heatmapDoc{
		SchemaVersion: JSONSchemaVersion,
		Root:          snap.Root,
		Total:         u.Total,
		Files:         u.Files,
		Dirs:          u.Dirs,
		Allocated:     u.Allocated,
		Partial:       u.Partial,
		Depth:         o.Depth,
		Top:           o.Top,
		Nested:        u.Nested,
		DirRoots:      u.DirRoots,
		GitExcluded:   o.GitExcluded,
		Truncated:     snap.Truncated,
	}
	for _, warn := range snap.Warns {
		doc.Warnings = append(doc.Warnings, warn.String())
	}
	doc.LargestDirectories = heatItems(u.Largest, u.Total)
	doc.LargestFiles = heatItems(u.LargestF, u.Total)

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

func heatItems(items []usage.Item, total int64) []heatItem {
	out := make([]heatItem, 0, len(items))
	for _, it := range items {
		out = append(out, heatItem{
			Path:      it.Rel,
			Size:      it.Size,
			Files:     it.Files,
			Percent:   percentOf(it.Size, total),
			Unscanned: it.Unscanned,
		})
	}
	return out
}

func percentOf(size, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(float64(size)/float64(total)*10000) / 100
}
