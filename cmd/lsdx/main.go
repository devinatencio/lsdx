// Command lsdx lists directories.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/devinatencio/lsdx/internal/cli"
)

func main() {
	// Without this, a closed downstream pipe kills the process with SIGPIPE
	// and a shell reports 141. Ignoring it turns the write into EPIPE, which we
	// treat as a clean end of output (`lsdx | head` behaves like ls).
	signal.Ignore(syscall.SIGPIPE)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := cli.ExecuteAs(ctx, filepath.Base(os.Args[0]), os.Args[1:], os.Stdout, os.Stderr)
	if err == nil {
		return
	}
	if errors.Is(err, context.Canceled) {
		os.Exit(130)
	}
	if errors.Is(err, syscall.EPIPE) {
		os.Exit(0)
	}
	var exitCoder interface{ ExitCode() int }
	if errors.As(err, &exitCoder) {
		os.Exit(exitCoder.ExitCode())
	}
	fmt.Fprintf(os.Stderr, "lsdx: %v\n", err)
	if cli.IsUsage(err) {
		os.Exit(2)
	}
	os.Exit(1)
}
