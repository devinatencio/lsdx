package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/theme"
)

func newThemeCmd(f *flagValues) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "theme",
		Short: "inspect or switch the default theme",
		Args:  cobra.NoArgs,
	}
	var dryRun bool
	use := &cobra.Command{
		Use:               "use <id|path>",
		Short:             "write the default theme to the config file",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeThemes,
		RunE: func(cmd *cobra.Command, args []string) error {
			spec := args[0]
			th, err := theme.Get(spec)
			if err != nil {
				return &UsageError{Err: err}
			}
			stored := th.ID
			if looksLikeThemePath(spec) {
				abs, err := filepath.Abs(spec)
				if err != nil {
					return err
				}
				stored = abs
			}
			path := f.configPath
			if path == "" {
				path, err = config.DefaultPath()
				if err != nil {
					return err
				}
			}
			if dryRun {
				cfg, _, err := config.Load(f.configPath)
				if err != nil {
					return &UsageError{Err: err}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "theme: %s -> %s (%s)\n", cfg.Theme, stored, path)
				return nil
			}
			old, err := config.SetTheme(f.configPath, stored)
			if err != nil {
				return &UsageError{Err: err}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "theme: %s -> %s (%s)\n", old, stored, path)
			if v := os.Getenv("LSDX_THEME"); v != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: LSDX_THEME=%q overrides the config file\n", v)
			}
			return nil
		},
	}
	use.Flags().BoolVar(&dryRun, "dry-run", false, "show the change without writing")
	current := &cobra.Command{
		Use:   "current",
		Short: "show the effective theme and where it came from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, path, err := config.Load(f.configPath)
			if err != nil {
				return &UsageError{Err: err}
			}
			if err := cfg.ApplyEnv(os.Getenv); err != nil {
				return &UsageError{Err: err}
			}
			source := "default"
			if values, err := config.Provenance(cfg, path, os.Getenv); err == nil {
				for _, v := range values {
					if v.Key == "theme" {
						source = v.Source
						break
					}
				}
			}
			th, err := theme.Get(cfg.Theme)
			line := cfg.Theme
			kind := "unknown"
			if err != nil {
				kind = "error: " + err.Error()
			} else {
				line = th.ID
				kind = "built-in"
				if th.Custom {
					kind = "custom"
					if th.Source != "" {
						kind += ": " + th.Source
					}
				}
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "theme: %s (%s, %s)\n", line, kind, source)
			fmt.Fprintf(out, "config: %s\n", path)
			return nil
		},
	}
	cmd.AddCommand(use, current, newThemePreviewCmd(f))
	return cmd
}

func looksLikeThemePath(s string) bool {
	l := strings.ToLower(s)
	return strings.ContainsAny(s, `/\`) || strings.HasSuffix(l, ".yaml") || strings.HasSuffix(l, ".yml")
}

// completeThemes is used by --theme flags and `theme use`.
func completeThemes(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	themes := theme.All()
	if dir, err := theme.UserDir(); err == nil {
		if display, _ := theme.Display(dir); len(display) > 0 {
			themes = display
		}
	}
	names := make([]string, 0, len(themes))
	for _, t := range themes {
		names = append(names, t.ID)
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// previewTime is a fixed timestamp so preview output is stable.
var previewTime = time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)

// previewAll is the full set of metadata bits needed by grid and long renderers.
var previewAll = entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink

// previewSnapshot builds a small, representative snapshot so users can see how
// a theme's colors look before making it the default.
func previewSnapshot() *entry.Snapshot {
	meta := func(size int64, mode fs.FileMode) entry.Meta {
		return entry.Meta{Size: size, Mode: mode, ModTime: previewTime, Nlink: 1, UID: 1000, GID: 1000}
	}
	return &entry.Snapshot{
		Root: "/preview",
		Entries: []entry.Entry{
			{Name: "src", Rel: "src", Parent: -1, Depth: 1, Kind: entry.KindDir, Has: previewAll,
				Meta: meta(4096, fs.ModeDir|0o755)},
			{Name: "main.go", Rel: "main.go", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: previewAll,
				Meta: meta(2048, 0o644)},
			{Name: "run.sh", Rel: "run.sh", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: previewAll,
				Meta: meta(120, 0o755)},
			{Name: "README.md", Rel: "README.md", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: previewAll,
				Meta: meta(4096, 0o644)},
			{Name: "archive.tar.gz", Rel: "archive.tar.gz", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: previewAll,
				Meta: meta(102400, 0o644)},
			{Name: "photo.png", Rel: "photo.png", Parent: -1, Depth: 1, Kind: entry.KindFile, Has: previewAll,
				Meta: meta(30720, 0o644)},
			{Name: "link", Rel: "link", Parent: -1, Depth: 1, Kind: entry.KindSymlink, Has: previewAll,
				Meta: entry.Meta{Size: 7, Mode: fs.ModeSymlink | 0o777, ModTime: previewTime, LinkTo: "main.go"}},
			{Name: "dead", Rel: "dead", Parent: -1, Depth: 1, Kind: entry.KindBrokenSymlink, Has: previewAll,
				Meta: entry.Meta{Size: 4, Mode: fs.ModeSymlink | 0o777, ModTime: previewTime, LinkTo: "gone"}},
		},
	}
}

func newThemePreviewCmd(f *flagValues) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "preview <id|path>",
		Short:             "render a sample grid and long listing with a theme",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeThemes,
		RunE: func(cmd *cobra.Command, args []string) error {
			spec := args[0]
			th, err := theme.Get(spec)
			if err != nil {
				return &UsageError{Err: err}
			}
			st := theme.NewStyle(th, theme.TrueColor, false)
			snap := previewSnapshot()

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "theme: %s (%s)\n\n", th.Name, th.ID)

			ropts := render.Options{
				Width:     100,
				Style:     st,
				Now:       previewTime,
				Root:      "/preview",
				UserName:  func(uint32) string { return "dev" },
				GroupName: func(uint32) string { return "staff" },
			}

			fmt.Fprintln(out, "--- grid ---")
			var buf bytes.Buffer
			r, ok := render.Get("grid")
			if !ok {
				return fmt.Errorf("internal: grid renderer not registered")
			}
			if err := r.Render(&buf, snap, ropts); err != nil {
				return err
			}
			fmt.Fprint(out, buf.String())

			ropts.Long = true
			buf.Reset()
			fmt.Fprintln(out, "--- long ---")
			r, ok = render.Get("long")
			if !ok {
				return fmt.Errorf("internal: long renderer not registered")
			}
			if err := r.Render(&buf, snap, ropts); err != nil {
				return err
			}
			fmt.Fprint(out, buf.String())
			return nil
		},
	}
	return cmd
}
