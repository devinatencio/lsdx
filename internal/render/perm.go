package render

import (
	"io/fs"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/userlook"
)

// ModeString is exposed for long listings; the implementation lives on the
// domain type so the explorer can use it without importing render.
func ModeString(m fs.FileMode) string { return entry.ModeString(m) }

func DefaultUserName(uid uint32) string  { return userlook.UserName(uid) }
func DefaultGroupName(gid uint32) string { return userlook.GroupName(gid) }
