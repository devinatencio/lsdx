package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/devinatencio/lsdx/internal/term"
)

// shouldPage reports whether auto-paging should kick in: the output is a
// terminal and the listing is taller than the screen.
func shouldPage(w io.Writer, data []byte) bool {
	f, ok := w.(*os.File)
	if !ok || !term.IsTTY(f) {
		return false
	}
	env := term.Detect(f)
	return bytes.Count(data, []byte{'\n'}) > env.Height
}

// pageThrough sends data to $PAGER (default "less -R"). It honors shell
// pipelines when $PAGER contains shell metacharacters, and falls back to
// writing directly so output is never lost when no pager is available.
func pageThrough(w io.Writer, data []byte) error {
	spec := strings.TrimSpace(os.Getenv("PAGER"))
	if spec == "" {
		spec = "less -R"
	}
	if ok, err := runPager(spec, data, w); ok {
		return err
	}
	_, err := w.Write(data)
	return err
}

// puaPrintable marks the Unicode Private Use Areas as printable to less.
// Nerd Font glyphs live in these ranges; without this, less replaces each icon
// with a visible <U+F1C9>-style codepoint.
const puaPrintable = "E000-F8FF:p,F0000-FFFFD:p,100000-10FFFD:p"

// pagerEnv adds the Nerd Font ranges to the pager environment. An explicit
// LESSUTFCHARDEF is left alone: the user has taken over character classes.
func pagerEnv(w io.Writer, env []string) []string {
	// A stale COLUMNS from the shell makes less wrap incorrectly. Drop it and
	// use the terminal's real size when we can see it.
	filtered := env[:0]
	for _, e := range env {
		if strings.HasPrefix(e, "COLUMNS=") || strings.HasPrefix(e, "LINES=") {
			continue
		}
		filtered = append(filtered, e)
	}
	env = filtered
	if f, ok := w.(*os.File); ok && term.IsTTY(f) {
		e := term.Detect(f)
		if e.Width > 0 {
			env = append(env, fmt.Sprintf("COLUMNS=%d", e.Width))
		}
		if e.Height > 0 {
			env = append(env, fmt.Sprintf("LINES=%d", e.Height))
		}
	}
	for _, e := range env {
		if strings.HasPrefix(e, "LESSUTFCHARDEF=") {
			return env
		}
	}
	return append(env, "LESSUTFCHARDEF="+puaPrintable)
}

// runPager runs spec as a pager. It reports whether a pager actually handled
// the output; false means the caller should write it directly.
func runPager(spec string, data []byte, w io.Writer) (bool, error) {
	var cmd *exec.Cmd
	if runtime.GOOS != "windows" {
		cmd = exec.Command("sh", "-c", spec)
	} else {
		fields := strings.Fields(spec)
		if len(fields) == 0 {
			return false, nil
		}
		bin, err := exec.LookPath(fields[0])
		if err != nil {
			return false, nil
		}
		cmd = exec.Command(bin, fields[1:]...)
	}
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = w
	cmd.Stderr = os.Stderr
	cmd.Env = pagerEnv(w, os.Environ())
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			// 126/127 mean "cannot execute": fall back to direct output.
			if code := exit.ExitCode(); code == 126 || code == 127 {
				return false, nil
			}
			// Otherwise the user likely quit the pager; output was shown.
			return true, nil
		}
		return false, nil
	}
	return true, nil
}

// runWatch polls the listing and redraws when the rendered output changes,
// until the context is cancelled (Ctrl+C). It clears the screen between
// distinct frames so the view updates in place.
func runWatch(ctx context.Context, o *runOptions, stdout, errw io.Writer) error {
	interval := o.watchInterval
	if interval <= 0 {
		interval = time.Second
	}
	var last string
	first := true
	for {
		var buf bytes.Buffer
		// Scan warnings would repeat every tick; errors still abort via the
		// returned error below.
		if err := runListTo(ctx, o, &buf, io.Discard); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		cur := buf.String()
		if first || cur != last {
			if !first {
				fmt.Fprint(stdout, "\x1b[H\x1b[2J")
			}
			if _, err := io.WriteString(stdout, cur); err != nil {
				return err
			}
			last, first = cur, false
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}
