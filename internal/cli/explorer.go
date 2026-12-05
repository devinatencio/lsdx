package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/explorer"
	"github.com/devinatencio/lsdx/internal/term"
)

func runExplorer(cmd *cobra.Command, o *runOptions) error {
	if len(o.targets) != 1 {
		return usagef("--interactive accepts a single path")
	}
	out := cmd.OutOrStdout()
	// In choose mode stdout is the machine-readable result, so the UI must own
	// the terminal on stderr instead. This is what makes $(lsdx --choose) work.
	if o.choose {
		if f := asFile(cmd.ErrOrStderr()); f == nil || !term.IsTTY(f) {
			return fmt.Errorf("--choose requires a terminal on stderr (stdout is reserved for the result)")
		}
	} else if f := asFile(out); f == nil || !term.IsTTY(f) {
		return fmt.Errorf("the explorer requires a terminal")
	}
	if f := asInputFile(cmd.InOrStdin()); f == nil || !term.IsTTY(f) {
		return fmt.Errorf("the explorer requires a terminal on stdin")
	}
	home, _ := os.UserHomeDir()
	m := explorer.New(explorer.Options{
		Root:       o.targets[0],
		All:        o.all,
		Sort:       o.sort.Key,
		Style:      o.style,
		Home:       home,
		Workers:    o.workers,
		MaxEntries: o.maxEntries,
		Images:     o.images,
		PDFPreview: o.pdfPreview,
		Ignore:     o.ignore,
		GitIgnore:  o.gitIgnore,
		Choose:     o.choose,
		Output:     cmd.ErrOrStderr(),
	})
	if err := m.Run(cmd.Context()); err != nil {
		return err
	}
	if o.choose {
		if err := writeChosen(out, m.Chosen(), o.print0); err != nil {
			return err
		}
	}
	return nil
}

func writeChosen(out io.Writer, paths []string, print0 bool) error {
	for _, p := range paths {
		if print0 {
			if _, err := fmt.Fprintf(out, "%s\x00", p); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintln(out, p); err != nil {
			return err
		}
	}
	return nil
}

// detectEnv gathers terminal facts from the stream the UI actually draws on.
// --choose reserves stdout for the result, so capability detection must look at
// stderr in that mode.
func detectEnv(cmd *cobra.Command, choose bool) term.Env {
	if choose {
		return term.Detect(asFile(cmd.ErrOrStderr()))
	}
	return term.Detect(asFile(cmd.OutOrStdout()))
}

func asInputFile(r io.Reader) *os.File {
	if f, ok := r.(*os.File); ok {
		return f
	}
	return nil
}
