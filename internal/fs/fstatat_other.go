//go:build !linux && !darwin

package fs

import (
	"errors"
	"io/fs"

	"github.com/devinatencio/lsdx/internal/entry"
)

const hasFstatat = false

var errStatAtUnsupported = errors.New("fstatat unsupported on this platform")

// statAt is never called when hasFstatat is false; the scanner falls back to
// os.Root.Lstat, which is portable.
func statAt(int, string, *entry.Meta) error { return errStatAtUnsupported }

// fillTimesFromInfo is a no-op on platforms without the extra stat timestamps.
func fillTimesFromInfo(fs.FileInfo, *entry.Meta) {}
