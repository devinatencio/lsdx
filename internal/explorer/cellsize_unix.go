//go:build linux || darwin

package explorer

import (
	"os"

	"golang.org/x/sys/unix"
)

func queryCellPixels() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err == nil && ws.Xpixel > 0 && ws.Ypixel > 0 && ws.Col > 0 && ws.Row > 0 {
		w := int(ws.Xpixel) / int(ws.Col)
		h := int(ws.Ypixel) / int(ws.Row)
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return 8, 16
}
