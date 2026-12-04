package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/spf13/cobra"
)

var aliasNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func newAliasCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alias",
		Short: "create or remove a short user-level command name",
		Long: `Create a short command name without touching system packages.

Aliases are symlinks in $XDG_BIN_HOME, or ~/.local/bin when it is unset.
The directory must be on PATH. This is deliberately user-level: shipping a
global /usr/bin/lsx would collide with existing tools.`,
		Args: cobra.NoArgs,
	}
	var force bool
	install := &cobra.Command{
		Use:   "install <name>",
		Short: "create a symlink to this binary",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := validateAliasName(name); err != nil {
				return &UsageError{Err: err}
			}
			dir, err := aliasDir()
			if err != nil {
				return err
			}
			target, err := aliasTarget()
			if err != nil {
				return err
			}
			dest, created, err := installAlias(name, dir, target, force)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !created {
				fmt.Fprintf(out, "%s is already installed -> %s\n", dest, target)
				return nil
			}
			fmt.Fprintf(out, "created %s -> %s\n", dest, target)
			if !onPath(dir) {
				fmt.Fprintf(cmd.ErrOrStderr(), "lsdx: warning: %s is not on PATH; add it to use %q\n", dir, name)
			}
			return nil
		},
	}
	install.Flags().BoolVar(&force, "force", false, "replace an existing file or link")
	remove := &cobra.Command{
		Use:   "remove <name>",
		Short: "remove a symlink created by alias install",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := validateAliasName(name); err != nil {
				return &UsageError{Err: err}
			}
			dir, err := aliasDir()
			if err != nil {
				return err
			}
			target, err := aliasTarget()
			if err != nil {
				return err
			}
			dest, removed, err := removeAlias(name, dir, target, force)
			if err != nil {
				return err
			}
			if removed {
				fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", dest)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "%s is not installed\n", dest)
			}
			return nil
		},
	}
	remove.Flags().BoolVar(&force, "force", false, "remove a link even if it points elsewhere")
	list := &cobra.Command{
		Use:   "list",
		Short: "list symlinks in the alias directory that point here",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := aliasDir()
			if err != nil {
				return err
			}
			target, err := aliasTarget()
			if err != nil {
				return err
			}
			names, err := listAliases(dir, target)
			if err != nil {
				return err
			}
			if len(names) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "no aliases in %s\n", dir)
				return nil
			}
			for _, name := range names {
				fmt.Fprintln(cmd.OutOrStdout(), filepath.Join(dir, name))
			}
			return nil
		},
	}
	cmd.AddCommand(install, remove, list)
	return cmd
}

func validateAliasName(name string) error {
	if name == "lsdx" {
		return fmt.Errorf("%q is already the canonical command name", name)
	}
	if len(name) > 64 || !aliasNameRE.MatchString(name) || name == "." || name == ".." {
		return fmt.Errorf("invalid alias %q (use letters, digits, dot, underscore or hyphen)", name)
	}
	return nil
}

func aliasDir() (string, error) {
	if dir := os.Getenv("XDG_BIN_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return filepath.Join(home, ".local", "bin"), nil
}

func aliasTarget() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func installAlias(name, dir, target string, force bool) (string, bool, error) {
	dest := filepath.Join(dir, name)
	if info, err := os.Lstat(dest); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if to, err := filepath.EvalSymlinks(dest); err == nil && sameFile(to, target) {
				return dest, false, nil
			}
		}
		if !force {
			return dest, false, fmt.Errorf("%s already exists (use --force to replace it)", dest)
		}
		if info.IsDir() {
			return dest, false, fmt.Errorf("%s is a directory", dest)
		}
		if err := os.Remove(dest); err != nil {
			return dest, false, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dest, false, err
	}
	if err := os.Symlink(target, dest); err != nil {
		return dest, false, fmt.Errorf("create %s: %w (shell aliases are the portable fallback)", dest, err)
	}
	return dest, true, nil
}

func removeAlias(name, dir, target string, force bool) (string, bool, error) {
	dest := filepath.Join(dir, name)
	info, err := os.Lstat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return dest, false, nil
		}
		return dest, false, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		if !force {
			return dest, false, fmt.Errorf("%s is not a symlink (use --force to remove it)", dest)
		}
		if info.IsDir() {
			return dest, false, fmt.Errorf("%s is a directory", dest)
		}
	} else if to, err := filepath.EvalSymlinks(dest); err == nil && !sameFile(to, target) && !force {
		return dest, false, fmt.Errorf("%s points to %s, not this binary (use --force)", dest, to)
	}
	if err := os.Remove(dest); err != nil {
		return dest, false, err
	}
	return dest, true, nil
}

func listAliases(dir, target string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, de := range entries {
		if de.Type()&os.ModeSymlink == 0 {
			continue
		}
		p := filepath.Join(dir, de.Name())
		if to, err := filepath.EvalSymlinks(p); err == nil && sameFile(to, target) {
			out = append(out, de.Name())
		}
	}
	return out, nil
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func onPath(dir string) bool {
	want := filepath.Clean(dir)
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" {
			p = "."
		}
		if filepath.Clean(p) == want {
			return true
		}
	}
	return false
}
