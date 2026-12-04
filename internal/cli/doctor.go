package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/version"
)

type doctorDoc struct {
	SchemaVersion int    `json:"schema_version"`
	Version       string `json:"version"`
	Config        struct {
		Path   string `json:"path"`
		Exists bool   `json:"exists"`
		Error  string `json:"error,omitempty"`
	} `json:"config"`
	Target struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"target"`
	Terminal struct {
		TTY         bool   `json:"tty"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		WidthSource string `json:"width_source"`
		TERM        string `json:"term,omitempty"`
		ColorTerm   string `json:"colorterm,omitempty"`
		TermProgram string `json:"term_program,omitempty"`
		VTEVersion  string `json:"vte_version,omitempty"`
		Locale      string `json:"locale,omitempty"`
		UTF8        bool   `json:"utf8"`
		NoColor     bool   `json:"no_color"`
		NoIcons     bool   `json:"no_icons"`
	} `json:"terminal"`
	Resolved struct {
		Color       string `json:"color"`
		Icons       bool   `json:"icons"`
		Hyperlinks  bool   `json:"hyperlinks"`
		Theme       string `json:"theme"`
		ThemeSource string `json:"theme_source,omitempty"`
		ThemeCustom bool   `json:"theme_custom"`
		ThemeError  string `json:"theme_error,omitempty"`
	} `json:"resolved"`
	Git struct {
		Executable string `json:"executable,omitempty"`
		Repo       string `json:"repo,omitempty"`
	} `json:"git"`
}

func newDoctorCmd(f *flagValues) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor [path]",
		Short: "show resolved terminal, color, icon, theme and config facts",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := "."
			if len(args) == 1 {
				target = args[0]
			}
			abs, err := filepath.Abs(target)
			if err != nil {
				abs = target
			}
			cfg, path, cfgErr := config.Load(f.configPath)
			envErr := cfg.ApplyEnv(os.Getenv)
			env := term.Detect(asFile(cmd.OutOrStdout()))
			tenv := theme.Env{
				TTY:         env.TTY,
				TERM:        env.TERM,
				ColorTerm:   env.ColorTerm,
				TermProgram: env.TermProgram,
				VTEVersion:  env.VTEVersion,
				Lang:        env.Lang,
				NoColor:     env.NoColor,
			}
			colorMode, _ := theme.ParseMode(cfg.Color)
			iconMode, _ := theme.ParseMode(cfg.Icons)
			linkMode, _ := theme.ParseMode(cfg.Listing.Hyperlink)
			profile := theme.DetectProfile(tenv, colorMode)

			doc := doctorDoc{SchemaVersion: render.JSONSchemaVersion, Version: version.String()}
			doc.Config.Path = path
			doc.Config.Exists = config.FileExists(path)
			if cfgErr != nil {
				doc.Config.Error = cfgErr.Error()
			} else if envErr != nil {
				doc.Config.Error = envErr.Error()
			}
			doc.Target.Path = abs
			doc.Target.Kind = "missing"
			if info, statErr := os.Stat(abs); statErr == nil {
				if info.IsDir() {
					doc.Target.Kind = "directory"
				} else {
					doc.Target.Kind = "file"
				}
			}
			doc.Terminal.TTY = env.TTY
			doc.Terminal.Width = env.Width
			doc.Terminal.Height = env.Height
			doc.Terminal.WidthSource = env.WidthSource
			doc.Terminal.TERM = env.TERM
			doc.Terminal.ColorTerm = env.ColorTerm
			doc.Terminal.TermProgram = env.TermProgram
			doc.Terminal.VTEVersion = env.VTEVersion
			doc.Terminal.Locale = env.Lang
			doc.Terminal.UTF8 = theme.IsUTF8(env.Lang)
			doc.Terminal.NoColor = env.NoColor
			doc.Terminal.NoIcons = env.NoIcons
			doc.Resolved.Color = profile.String()
			doc.Resolved.Icons = theme.DetectIcons(tenv, iconMode)
			doc.Resolved.Hyperlinks = theme.DetectHyperlinks(tenv, linkMode)
			doc.Resolved.Theme = cfg.Theme
			if th, err := theme.Get(cfg.Theme); err != nil {
				doc.Resolved.ThemeError = err.Error()
			} else {
				doc.Resolved.Theme = th.ID
				doc.Resolved.ThemeSource = th.Source
				doc.Resolved.ThemeCustom = th.Custom
			}
			if gitPath, err := exec.LookPath("git"); err == nil {
				doc.Git.Executable = gitPath
				doc.Git.Repo = findGitRoot(doc.Target.Path)
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				return enc.Encode(doc)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "lsdx      %s\n", doc.Version)
			configLine := doc.Config.Path
			if doc.Config.Error != "" {
				configLine += " (error: " + doc.Config.Error + ")"
			} else if !doc.Config.Exists {
				configLine += " (not found; defaults + environment)"
			}
			fmt.Fprintf(out, "config    %s\n", configLine)
			fmt.Fprintf(out, "target    %s (%s)\n", doc.Target.Path, doc.Target.Kind)
			fmt.Fprintf(out, "terminal  tty=%v %dx%d via %s\n", doc.Terminal.TTY, doc.Terminal.Width, doc.Terminal.Height, doc.Terminal.WidthSource)
			fmt.Fprintf(out, "term      TERM=%q COLORTERM=%q TERM_PROGRAM=%q VTE_VERSION=%q\n",
				doc.Terminal.TERM, doc.Terminal.ColorTerm, doc.Terminal.TermProgram, doc.Terminal.VTEVersion)
			fmt.Fprintf(out, "locale    %s (utf8=%v)\n", doc.Terminal.Locale, doc.Terminal.UTF8)
			fmt.Fprintf(out, "color     %s (NO_COLOR=%v)\n", doc.Resolved.Color, doc.Terminal.NoColor)
			fmt.Fprintf(out, "icons     %v (NO_ICONS=%v)\n", doc.Resolved.Icons, doc.Terminal.NoIcons)
			fmt.Fprintf(out, "links     %v\n", doc.Resolved.Hyperlinks)
			themeLine := doc.Resolved.Theme
			if doc.Resolved.ThemeCustom {
				themeLine += " (custom: " + doc.Resolved.ThemeSource + ")"
			} else if doc.Resolved.ThemeSource != "" {
				themeLine += " (built-in)"
			}
			if doc.Resolved.ThemeError != "" {
				themeLine += " (error: " + doc.Resolved.ThemeError + ")"
			}
			fmt.Fprintf(out, "theme     %s\n", themeLine)
			if doc.Git.Executable == "" {
				fmt.Fprintln(out, "git       not found")
			} else if doc.Git.Repo != "" {
				fmt.Fprintf(out, "git       %s; repo %s\n", doc.Git.Executable, doc.Git.Repo)
			} else {
				fmt.Fprintf(out, "git       %s; not a repository\n", doc.Git.Executable)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable diagnostics")
	return cmd
}

// findGitRoot walks up until it sees a .git file or directory.
func findGitRoot(path string) string {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		path = filepath.Dir(path)
	}
	for {
		if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return ""
		}
		path = parent
	}
}
