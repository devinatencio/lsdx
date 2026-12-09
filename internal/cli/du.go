package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/theme"
)

// newDuCmd exposes the disk-usage engine as a familiar `du` subcommand:
//
//	lsdx du            space used by the current directory
//	lsdx du src -d 2   two levels under src
//	lsdx du -s .       just the total, like `du -s`
//
// It is the same recursive scan, totals, rankings and bars as --heatmap, but
// with du's semantics: allocated blocks by default, and the total first when
// --summary is requested.
func newDuCmd() *cobra.Command {
	f := &flagValues{
		sort:      "name",
		theme:     theme.Default,
		icons:     "auto",
		color:     "auto",
		images:    "auto",
		only:      "all",
		top:       10,
		allocated: true, // du measures blocks on disk, not apparent bytes
	}
	cmd := &cobra.Command{
		Use:   "du [path...]",
		Short: "recursive disk usage, ranked and readable",
		Long: `Print how much space each path uses: a complete TOP-LEVEL table of the
immediate children, the largest files, and the total, with proportional bars
and share-of-total percentages. Directories carry the number of files in their
subtree.

Sizes are allocated blocks by default (the space actually used on disk, like
du); --apparent sums file lengths instead. Hardlinks are counted once, symlinks
are never followed, and directory inodes are not counted.

The scan is recursive and complete unless --depth limits it. .git is skipped
unless --all is given; use --ignore to prune build output. Warnings go to
stderr, so piping the report only captures the report.`,
		Example: `  lsdx du
  lsdx du src
  lsdx du --apparent .
  lsdx du --depth 2 --top 20 ~/Code
  lsdx du -s .
  lsdx du --json
  lsdx du --ignore node_modules`,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("allocated") && cmd.Flags().Changed("apparent") {
				return usagef("--allocated and --apparent are mutually exclusive")
			}
			if cfgPath, err := cmd.Flags().GetString("config"); err == nil {
				f.configPath = cfgPath
			}
			// The usage view is the mode; resolve still applies every
			// presentation and filtering flag exactly as the root command does.
			f.heatmap = true
			cfg, err := loadConfig(f)
			if err != nil {
				return err
			}
			env := detectEnv(cmd, false)
			opts, err := resolve(f, cmd.Flags().Changed, cfg, env, args)
			if err != nil {
				return err
			}
			if opts.mode != ModeHeatmap && opts.mode != ModeHeatmapJSON {
				return fmt.Errorf("internal: du resolved to %s", opts.mode)
			}
			return runList(cmd, opts)
		},
	}
	fs := cmd.Flags()
	fs.BoolVarP(&f.all, "all", "a", false, "include hidden entries and .git in the totals")
	fs.IntVar(&f.depth, "depth", 0, "limit the walk to N levels (0 = unlimited)")
	fs.IntVar(&f.top, "top", 10, "rows kept in the largest-files ranking")
	fs.BoolVar(&f.allocated, "allocated", true, "count allocated blocks instead of apparent sizes")
	fs.BoolVar(&f.apparent, "apparent", false, "sum apparent file sizes instead of allocated blocks")
	fs.BoolVarP(&f.summary, "summary", "s", false, "print only the total, like du -s")
	fs.BoolVar(&f.nested, "nested", false, "keep nested directories instead of pruning them")
	fs.BoolVar(&f.json, "json", false, "machine-readable usage document")
	fs.StringArrayVar(&f.ignore, "ignore", nil, "ignore glob (repeatable): base name or root-relative path")
	fs.StringArrayVar(&f.ignore, "exclude", nil, "alias for --ignore (repeatable)")
	fs.BoolVar(&f.gitIgnore, "git-ignore", false, "honor .gitignore files from the listing root (read-only)")
	fs.BoolVar(&f.includeCloud, "include-cloud", false, "include iCloud/cloud-sync directories in the walk")
	fs.BoolVarP(&f.quiet, "quiet", "q", false, "suppress non-fatal warnings")
	fs.IntVar(&f.width, "width", 0, "output width in columns (0 = auto)")
	fs.StringVar(&f.theme, "theme", theme.Default, "color theme (list with: lsdx themes)")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&f.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&f.noColor, "no-color", false, "disable color (same as --color=never)")
	return cmd
}
