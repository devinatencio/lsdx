package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SetTheme updates the top-level theme key, preserving the rest of the file
// (including comments). It refuses to edit an invalid config and writes
// atomically through a temp file in the same directory. A missing config is
// created from the commented template.
func SetTheme(path, value string) (old string, err error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("theme is empty")
	}
	resolved := path
	if resolved == "" {
		resolved, err = DefaultPath()
		if err != nil {
			return "", err
		}
	}

	data, readErr := os.ReadFile(resolved)
	exists := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return "", fmt.Errorf("read config %s: %w", resolved, readErr)
	}
	if !exists {
		data = DefaultYAML()
		old = Defaults().Theme
	} else {
		cfg, parseErr := parse(data)
		if parseErr != nil {
			return "", fmt.Errorf("config %s is invalid: %w", resolved, parseErr)
		}
		old = cfg.Theme
	}

	next := replaceTheme(data, value)
	if _, err := parse(next); err != nil {
		return "", fmt.Errorf("theme %q: %w", value, err)
	}

	// Follow a symlinked config so a dotfile setup keeps working.
	writePath := resolved
	if real, err := filepath.EvalSymlinks(resolved); err == nil {
		writePath = real
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(writePath); err == nil {
		mode = info.Mode().Perm()
	}
	dir := filepath.Dir(writePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".lsdx-config-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(next); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, writePath); err != nil {
		return "", err
	}
	return old, nil
}

func replaceTheme(data []byte, value string) []byte {
	newline := "\n"
	text := string(data)
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	lines := strings.Split(text, "\n")
	line := "theme: " + yamlValue(value)
	found := false
	for i, l := range lines {
		if !isThemeLine(l) {
			continue
		}
		// Keep an inline comment if one exists.
		if idx := strings.Index(l, "#"); idx >= 0 {
			line += " " + l[idx:]
		}
		lines[i] = line
		found = true
		break
	}
	if !found {
		lines = append([]string{line}, lines...)
	}
	return []byte(strings.Join(lines, newline))
}

func isThemeLine(line string) bool {
	l := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(l, "theme:") || strings.HasPrefix(l, "theme :")
}

// yamlValue leaves simple theme IDs unquoted and quotes paths or anything that
// could be misread as YAML syntax.
func yamlValue(s string) string {
	if len(s) > 0 {
		simple := true
		for _, r := range s {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' || r == '/') {
				simple = false
				break
			}
		}
		if simple && s[0] != '/' && s[0] != '-' {
			return s
		}
	}
	return strconv.Quote(s)
}
