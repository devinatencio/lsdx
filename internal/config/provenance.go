package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ValueSource is one resolved setting and the layer that supplied it:
// "env", "file" or "default". CLI flags are applied by the caller after this
// snapshot, so subcommands such as `config check` do not see a "flag" layer.
type ValueSource struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

// envKeys mirrors ApplyEnv. Keeping it next to the loader makes drift visible
// in tests: every LSDX_* variable that is read must appear here.
var envKeys = map[string]string{
	"theme":                   "LSDX_THEME",
	"icons":                   "LSDX_ICONS",
	"color":                   "LSDX_COLOR",
	"quiet":                   "LSDX_QUIET",
	"listing.sort":            "LSDX_SORT",
	"listing.only":            "LSDX_ONLY",
	"listing.classify":        "LSDX_CLASSIFY",
	"listing.hyperlink":       "LSDX_HYPERLINK",
	"listing.time_style":      "LSDX_TIME_STYLE",
	"listing.all":             "LSDX_ALL",
	"listing.long":            "LSDX_LONG",
	"listing.tree":            "LSDX_TREE",
	"listing.visual":          "LSDX_VISUAL",
	"listing.smart":           "LSDX_SMART",
	"listing.mime":            "LSDX_MIME",
	"listing.dirs_first":      "LSDX_DIRS_FIRST",
	"listing.owner":           "LSDX_OWNER",
	"listing.numeric_owner":   "LSDX_NUMERIC_OWNER",
	"listing.size_color":      "LSDX_SIZE_COLOR",
	"listing.bars":            "LSDX_BARS",
	"listing.link_targets":    "LSDX_LINK_TARGETS",
	"listing.inode":           "LSDX_INODE",
	"listing.links":           "LSDX_LINKS",
	"listing.blocks":          "LSDX_BLOCKS",
	"listing.total":           "LSDX_TOTAL",
	"listing.git_ignore":      "LSDX_GIT_IGNORE",
	"listing.ignore":          "LSDX_IGNORE",
	"listing.depth":           "LSDX_DEPTH",
	"performance.workers":     "LSDX_WORKERS",
	"performance.max_entries": "LSDX_MAX_ENTRIES",
	"git.enabled":             "LSDX_GIT",
	"heatmap.top":             "LSDX_HEATMAP_TOP",
	"heatmap.allocated":       "LSDX_HEATMAP_ALLOCATED",
}

// Provenance returns every resolved setting with the layer that supplied it.
func Provenance(c Config, path string, getenv func(string) string) ([]ValueSource, error) {
	fileValues := map[string]string{}
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err == nil {
			var raw map[string]any
			if err := yaml.Unmarshal(data, &raw); err != nil {
				return nil, fmt.Errorf("parse config %s: %w", path, err)
			}
			flatten("", raw, fileValues)
		}
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return nil, err
	}
	var resolved map[string]any
	if err := yaml.Unmarshal(data, &resolved); err != nil {
		return nil, err
	}
	values := map[string]string{}
	flatten("", resolved, values)

	out := make([]ValueSource, 0, len(values))
	for key, value := range values {
		source := "default"
		if env := envKeys[key]; env != "" && getenv(env) != "" {
			source = "env"
		} else if _, ok := fileValues[key]; ok {
			source = "file"
		}
		out = append(out, ValueSource{Key: key, Value: value, Source: source})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// FileExists reports whether path names a regular file.
func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func flatten(prefix string, in map[string]any, out map[string]string) {
	for k, v := range in {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch vv := v.(type) {
		case map[string]any:
			flatten(key, vv, out)
		case []any:
			parts := make([]string, len(vv))
			for i := range vv {
				parts[i] = fmt.Sprint(vv[i])
			}
			out[key] = strings.Join(parts, ", ")
		default:
			out[key] = fmt.Sprint(v)
		}
	}
}
