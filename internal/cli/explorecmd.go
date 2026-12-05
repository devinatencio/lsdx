package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/theme"
)

// newExploreCmd is the discoverable entry point for the full-screen explorer.
// It shares the same resolver as --interactive but only exposes flags that
// affect browsing.
func newExploreCmd(stdout io.Writer) *cobra.Command {
	f := &flagValues{
		sort:   "name",
		depth:  4,
		theme:  theme.Default,
		icons:  "auto",
		color:  "auto",
		images: "auto",
	}
	cmd := &cobra.Command{
		Use:   "explore [path]",
		Short: "browse a directory in a full-screen explorer",
		Long: `Browse a directory in a full-screen, keyboard-driven explorer.

The tree is loaded lazily; enter opens a directory as the new root, arrows
expand and collapse, "/" fuzzy-filters loaded nodes and "ctrl+f" finds across
the whole tree. "H" toggles hidden entries, "f" cycles the type filter, "s"
cycles sort, space selects and "y" copies paths via OSC 52. Image previews use
kitty graphics where supported, Sixel on Tabby/foot/Windows Terminal, and
truecolor blocks everywhere else; "p" renders the first page of a PDF on demand.

With --choose the UI is drawn on stderr and the accepted paths are printed to
stdout, so "cd \"$(lsdx explore --choose)\"" works.

Requires a terminal on stdin and stdout (stderr for --choose).`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usagef("explore accepts a single path")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			f.interactive = true
			if cfgPath, err := cmd.Flags().GetString("config"); err == nil {
				f.configPath = cfgPath
			}
			cfg, err := loadConfig(f)
			if err != nil {
				return err
			}
			env := detectEnv(cmd, f.choose)
			opts, err := resolve(f, cmd.Flags().Changed, cfg, env, args)
			if err != nil {
				return err
			}
			if opts.mode != ModeInteractive {
				return fmt.Errorf("internal: explore resolved to %s", opts.mode)
			}
			return runExplorer(cmd, opts)
		},
	}
	fs := cmd.Flags()
	fs.BoolVarP(&f.all, "all", "a", false, "include entries whose name starts with a dot")
	fs.StringVar(&f.sort, "sort", "name", "initial sort: name, size, time, type")
	fs.StringVar(&f.theme, "theme", theme.Default, "color theme (list with: lsdx themes)")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&f.icons, "icons", "auto", "icons: auto, always, never")
	fs.StringVar(&f.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&f.noColor, "no-color", false, "disable color and image previews")
	fs.StringVar(&f.images, "images", "auto", "image previews: auto, blocks, kitty, sixel")
	fs.StringVar(&f.pdfPreview, "pdf-preview", "manual", "PDF previews: manual, auto, off")
	fs.BoolVar(&f.choose, "choose", false, "pick paths: print the selection to stdout")
	fs.BoolVarP(&f.print0, "print0", "0", false, "separate chosen paths with NUL")
	fs.StringArrayVar(&f.ignore, "ignore", nil, "ignore glob (repeatable): base name or root-relative path")
	fs.StringArrayVar(&f.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&f.gitIgnore, "git-ignore", false, "honor .gitignore files from the explorer root (read-only)")
	return cmd
}
