package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/theme"
)

func TestThemesJSON(t *testing.T) {
	var b bytes.Buffer
	if err := writeThemesJSON(&b, theme.All(), theme.Default); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int    `json:"schema_version"`
		Default       string `json:"default"`
		Themes        []struct {
			ID          string              `json:"id"`
			Name        string              `json:"name"`
			Description string              `json:"description"`
			Default     bool                `json:"default"`
			Roles       map[string]string   `json:"roles"`
			Attributes  map[string][]string `json:"attributes"`
		} `json:"themes"`
	}
	if err := json.Unmarshal(b.Bytes(), &doc); err != nil {
		t.Fatalf("invalid themes json: %v\n%s", err, b.String())
	}
	if doc.SchemaVersion != render.JSONSchemaVersion || doc.Default != "tokyo-night" {
		t.Fatalf("doc=%+v", doc)
	}
	if len(doc.Themes) != len(theme.All()) {
		t.Fatalf("themes=%d want %d", len(doc.Themes), len(theme.All()))
	}
	first := doc.Themes[0]
	if first.ID != "tokyo-night" || !first.Default {
		t.Fatalf("default theme should sort first: %+v", first)
	}
	if first.Roles["dir"] == "" || first.Roles["file"] == "" {
		t.Fatalf("roles missing: %+v", first.Roles)
	}
	if attrs := first.Attributes["dir"]; len(attrs) == 0 || attrs[0] != "bold" {
		t.Fatalf("dir attributes=%v", attrs)
	}
}
