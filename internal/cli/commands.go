package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/config"
	"github.com/devinatencio/lsdx/internal/render"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
)

func newThemesCmd(f *flagValues, stdout io.Writer) *cobra.Command {
	var asJSON bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "themes",
		Short: "list built-in and user color themes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			themes := theme.All()
			if dir, err := theme.UserDir(); err == nil {
				var errs []error
				themes, errs = theme.Display(dir)
				for _, e := range errs {
					fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: %v\n", e)
				}
			}
			active := theme.Default
			cfg, _, cfgErr := config.Load(f.configPath)
			if cfgErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: %v\n", cfgErr)
			} else if err := cfg.ApplyEnv(os.Getenv); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: %v\n", err)
			} else if th, err := theme.Get(cfg.Theme); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: %v\n", err)
			} else {
				active = th.ID
			}
			if asJSON {
				return writeThemesJSON(cmd.OutOrStdout(), themes, active)
			}
			env := term.Detect(asFile(stdout))
			profile := theme.DetectProfile(theme.Env{
				TTY: env.TTY, TERM: env.TERM, ColorTerm: env.ColorTerm,
				Lang: env.Lang, NoColor: env.NoColor,
			}, theme.Auto)
			out := bufio.NewWriter(cmd.OutOrStdout())
			for _, t := range themes {
				st := theme.NewStyle(t, profile, false)
				mark := " "
				if t.ID == active {
					mark = "*"
				}
				name := t.Name
				if t.Custom {
					if mark == "*" {
						mark = "*+"
					} else {
						mark = "+"
					}
					name = fmt.Sprintf("%s [%s]", t.Name, t.ID)
				}
				swatch := st.Paint(theme.RoleDirType, "████") +
					st.Paint(theme.RoleDir, "████") +
					st.Paint(theme.RoleExec, "████") +
					st.Paint(theme.RoleSize, "████") +
					st.Paint(theme.RoleBroken, "████")
				fmt.Fprintf(out, "%s %s  %s  %s\n", mark, padRight(name, 12), swatch, st.Paint(theme.RoleMuted, t.Description))
				if verbose {
					for _, r := range theme.StyleRoles() {
						c := st.Theme().Color(r)
						attrs := ""
						if a := c.AttrNames(); len(a) > 0 {
							attrs = " " + strings.Join(a, ",")
						}
						fmt.Fprintf(out, "      %-10s %s%s\n", r, c.Hex(), attrs)
					}
					for _, w := range st.Theme().ContrastWarnings() {
						fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: theme %q: %s\n", t.ID, w)
					}
					if t.Custom {
						for _, r := range t.MissingOptional {
							fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: theme %q omits optional role %q (falls back to %q)\n", t.ID, r, t.FallbackRole(r))
						}
					}
				}
			}
			return out.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable theme list")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "show every role color for each theme")
	return cmd
}

type themesDoc struct {
	SchemaVersion int          `json:"schema_version"`
	Default       string       `json:"default"`
	Active        string       `json:"active"`
	Themes        []themeEntry `json:"themes"`
}

type themeEntry struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Default     bool                `json:"default,omitempty"`
	Custom      bool                `json:"custom,omitempty"`
	Source      string              `json:"source,omitempty"`
	Roles       map[string]string   `json:"roles"`
	Attributes  map[string][]string `json:"attributes,omitempty"`
}

func writeThemesJSON(w io.Writer, themes []*theme.Theme, active string) error {
	doc := themesDoc{SchemaVersion: render.JSONSchemaVersion, Default: theme.Default, Active: active}
	for _, t := range themes {
		entry := themeEntry{
			ID:          t.ID,
			Name:        t.Name,
			Description: t.Description,
			Default:     t.ID == theme.Default,
			Custom:      t.Custom,
			Source:      t.Source,
			Roles:       make(map[string]string, len(t.Roles)),
		}
		for role, color := range t.Roles {
			entry.Roles[string(role)] = color.Hex()
			if attrs := color.AttrNames(); len(attrs) > 0 {
				if entry.Attributes == nil {
					entry.Attributes = make(map[string][]string)
				}
				entry.Attributes[string(role)] = attrs
			}
		}
		doc.Themes = append(doc.Themes, entry)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

func newConfigCmd(f *flagValues) *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "inspect or create the configuration file",
	}
	var force bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "write a commented default configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := config.Init(f.configPath, force)
			if err != nil {
				return &UsageError{Err: err}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
			return nil
		},
	}
	initCmd.Flags().BoolVar(&force, "force", false, "overwrite an existing configuration")
	pathCmd := &cobra.Command{
		Use:   "path",
		Short: "print the configuration file path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := f.configPath
			if path == "" {
				p, err := config.DefaultPath()
				if err != nil {
					return err
				}
				path = p
			}
			fmt.Fprintln(cmd.OutOrStdout(), path)
			return nil
		},
	}
	cfgCmd.AddCommand(initCmd, pathCmd, newConfigCheckCmd(f))
	return cfgCmd
}

type configCheckDoc struct {
	SchemaVersion int                  `json:"schema_version"`
	Path          string               `json:"path"`
	Exists        bool                 `json:"exists"`
	Values        []config.ValueSource `json:"values"`
}

func newConfigCheckCmd(f *flagValues) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "validate the configuration and show where each value came from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, path, err := config.Load(f.configPath)
			if err != nil {
				return &UsageError{Err: err}
			}
			if err := cfg.ApplyEnv(os.Getenv); err != nil {
				return &UsageError{Err: err}
			}
			values, err := config.Provenance(cfg, path, os.Getenv)
			if err != nil {
				return &UsageError{Err: err}
			}
			exists := config.FileExists(path)
			if asJSON {
				doc := configCheckDoc{
					SchemaVersion: render.JSONSchemaVersion,
					Path:          path,
					Exists:        exists,
					Values:        values,
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetEscapeHTML(false)
				return enc.Encode(doc)
			}
			out := bufio.NewWriter(cmd.OutOrStdout())
			if exists {
				fmt.Fprintf(out, "config  %s\n", path)
			} else {
				fmt.Fprintf(out, "config  %s (not found; defaults + environment)\n", path)
			}
			for _, v := range values {
				fmt.Fprintf(out, "%-26s %-8s %s\n", v.Key, v.Source, v.Value)
			}
			return out.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable provenance")
	return cmd
}

func padRight(s string, w int) string {
	if n := w - len(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
