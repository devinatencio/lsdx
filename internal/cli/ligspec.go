package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/ligspec"
)

// newLigSpecCmd generates or installs lig/fig completion specs. It is hidden
// from normal help but documented in the README.
func newLigSpecCmd() *cobra.Command {
	var install bool
	var names []string
	cmd := &cobra.Command{
		Use:           "lig-spec",
		Short:         "generate or install lig/fig autocomplete specs",
		Hidden:        true,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root := cmd.Root()
			spec := ligspec.Generate(root)
			if err := ligspec.Check(spec); err != nil {
				return err
			}
			if len(names) == 0 {
				names = []string{root.Name()}
			}
			if !install {
				if len(names) != 1 {
					return usagef("--name can only be repeated with --install")
				}
				data, err := ligspec.MarshalIndent(ligspec.WithName(spec, names[0]))
				if err != nil {
					return err
				}
				_, err = cmd.OutOrStdout().Write(data)
				return err
			}

			dir, err := ligSpecDir()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			for _, name := range names {
				data, err := ligspec.MarshalIndent(ligspec.WithName(spec, name))
				if err != nil {
					return err
				}
				path := filepath.Join(dir, name+".json")
				if err := os.WriteFile(path, data, 0o644); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
				if out, err := exec.Command("lig", "specs", "check", name).CombinedOutput(); err != nil {
					return fmt.Errorf("lig specs check %s: %v\n%s", name, err, strings.TrimSpace(string(out)))
				}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "restart your shell to reload lig")
			return nil
		},
	}
	cmd.Flags().BoolVar(&install, "install", false, "write specs to the lig user spec directory")
	cmd.Flags().StringArrayVar(&names, "name", nil, "spec name to generate/install (repeatable; default: this binary's name)")
	return cmd
}

// ligSpecDir asks lig where user specs live. This keeps the generator working
// with lig's platform-specific data directories.
func ligSpecDir() (string, error) {
	out, err := exec.Command("lig", "specs", "path").Output()
	if err != nil {
		return "", fmt.Errorf("lig not found; install lig or print a spec with `lsdx lig-spec --name lsdx`")
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "user specs:") {
			dir := strings.TrimSpace(strings.TrimPrefix(line, "user specs:"))
			if dir != "" {
				return dir, nil
			}
		}
	}
	return "", fmt.Errorf("could not find the lig user spec directory in `lig specs path` output")
}
