package preview

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
)

// FormatJSON pretty-prints a JSON document.
func FormatJSON(source string) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(source), "", "  "); err != nil {
		return "", err
	}
	return buf.String() + "\n", nil
}

// FormatYAML normalizes a YAML document. Comments are not preserved.
func FormatYAML(source string) (string, error) {
	var v any
	if err := yaml.Unmarshal([]byte(source), &v); err != nil {
		return "", err
	}
	out, err := yaml.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// FormatTOML normalizes a TOML document. Key order and comments are not
// preserved.
func FormatTOML(source string) (string, error) {
	var v map[string]any
	if err := toml.Unmarshal([]byte(source), &v); err != nil {
		return "", err
	}
	out, err := toml.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// RenderCSV renders a CSV document as an aligned table, capped to maxRows.
func RenderCSV(source string, maxRows int) (string, error) {
	r := csv.NewReader(strings.NewReader(source))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("empty CSV")
	}
	if maxRows > 0 && len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	const maxCell = 40
	cols := 0
	for _, row := range rows {
		if len(row) > cols {
			cols = len(row)
		}
	}
	widths := make([]int, cols)
	for _, row := range rows {
		for i, cell := range row {
			cell = text.Truncate(cell, maxCell)
			if w := text.Width(cell); w > widths[i] {
				widths[i] = w
			}
		}
	}
	var b strings.Builder
	for ri, row := range rows {
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = text.Truncate(row[i], maxCell)
			}
			b.WriteString(cell)
			if i < cols-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-text.Width(cell)+2))
			}
		}
		b.WriteByte('\n')
		if ri == 0 {
			for i := 0; i < cols; i++ {
				b.WriteString(strings.Repeat("─", widths[i]))
				if i < cols-1 {
					b.WriteString("  ")
				}
			}
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

// RenderMarkdown renders Markdown to sanitised ANSI terminal text.
func RenderMarkdown(source string, width int, profile theme.Profile, themeName string) (string, error) {
	source = reflowMarkdown(source)
	cfg := styles.DarkStyleConfig
	if themeName == "minimal" || themeName == "paper" {
		cfg = styles.LightStyleConfig
	}
	// Glamour's standard styles keep the literal # markers. Rendered headings
	// are already visually distinct, so drop the markers.
	cfg.H1.Prefix, cfg.H2.Prefix, cfg.H3.Prefix = "", "", ""
	cfg.H4.Prefix, cfg.H5.Prefix, cfg.H6.Prefix = "", "", ""
	opts := []glamour.TermRendererOption{
		glamour.WithStyles(cfg),
		glamour.WithTableWrap(true),
	}
	if width > 0 {
		opts = append(opts, glamour.WithWordWrap(width))
	}
	switch profile {
	case theme.TrueColor:
		opts = append(opts, glamour.WithChromaFormatter("terminal16m"))
	case theme.ANSI256:
		opts = append(opts, glamour.WithChromaFormatter("terminal256"))
	}
	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return "", err
	}
	out, err := r.Render(source)
	if err != nil {
		return "", err
	}
	if profile == theme.NoColor {
		out = ansi.Strip(out)
	}
	return trimANSIOutput(SanitizeANSI(out)), nil
}

// reflowMarkdown joins soft-wrapped source lines so glamour wraps them to the
// terminal width instead of preserving the source's hard wraps. Fenced code
// blocks and table rows are copied verbatim.
func reflowMarkdown(source string) string {
	lines := strings.Split(source, "\n")
	out := make([]string, 0, len(lines))
	var cur string
	joinable := false
	inFence := false
	var fence string

	flush := func() {
		if cur != "" {
			out = append(out, cur)
			cur = ""
		}
		joinable = false
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inFence {
			out = append(out, line)
			if strings.HasPrefix(trimmed, fence) {
				inFence = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			flush()
			out = append(out, line)
			fence = trimmed[:3]
			inFence = true
			continue
		}
		if trimmed == "" {
			flush()
			out = append(out, "")
			continue
		}
		if isMarkdownBlockStart(trimmed) {
			flush()
			if isMarkdownJoinable(trimmed) {
				cur = line
				joinable = true
			} else {
				out = append(out, line)
			}
			continue
		}
		if joinable && cur != "" {
			cur = strings.TrimRight(cur, " ") + " " + strings.TrimSpace(line)
		} else {
			flush()
			cur = line
			joinable = true
		}
	}
	flush()
	return strings.Join(out, "\n")
}

func isMarkdownJoinable(trimmed string) bool {
	if strings.HasPrefix(trimmed, ">") {
		return true
	}
	return isListMarker(trimmed)
}

func isMarkdownBlockStart(trimmed string) bool {
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ">") ||
		strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "<") ||
		trimmed == "---" || trimmed == "***" || trimmed == "___" {
		return true
	}
	return isListMarker(trimmed)
}

func isListMarker(s string) bool {
	if len(s) >= 2 && (s[0] == '-' || s[0] == '*' || s[0] == '+') && s[1] == ' ' {
		return true
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(s) && (s[i] == '.' || s[i] == ')') && s[i+1] == ' '
}

// trimANSIOutput removes glamour's word-wrap padding and leading/trailing
// blank lines without touching ANSI colour sequences.
func trimANSIOutput(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		visible := strings.TrimRight(ansi.Strip(line), " \t")
		if visible == "" {
			out = append(out, "")
			continue
		}
		w := ansi.StringWidth(visible)
		clean := ansi.Truncate(line, w, "")
		if strings.Contains(clean, "\x1b") {
			clean += "\x1b[0m"
		}
		out = append(out, clean)
	}
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
