package cli

import "fmt"

// UsageError marks an invocation problem: bad flag, conflicting options, or a
// feature that this build does not implement yet. main maps it to exit code 2.
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

func usagef(format string, args ...any) error {
	return &UsageError{Err: fmt.Errorf(format, args...)}
}

// SilentExit requests a process exit status without printing a message. grep
// uses it for the conventional "no matches" exit code 1.
type SilentExit struct{ Code int }

func (e *SilentExit) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// ExitCode implements the interface main uses to pick a silent status.
func (e *SilentExit) ExitCode() int { return e.Code }
