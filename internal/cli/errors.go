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
