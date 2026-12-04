// Package version carries build identity, set at link time by goreleaser or
// the Makefile.
package version

import "fmt"

var (
	Version = "1.0.2"
	Commit  = "none"
	Date    = "unknown"
)

// String is the short form printed by --version.
func String() string {
	if Commit == "" || Commit == "none" {
		return Version
	}
	return fmt.Sprintf("%s (%s, %s)", Version, Commit, Date)
}
