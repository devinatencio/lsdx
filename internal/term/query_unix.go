//go:build linux || darwin

package term

import (
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// QuerySize asks the controlling terminal for its text-area size using
// XTWINOPS CSI 18 t. This is the fallback for terminals such as Tabby that do
// not implement the TIOCGWINSZ ioctl. It returns false when there is no
// controlling terminal, the query is unsupported, or it times out.
func QuerySize() (width, height int, ok bool) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()

	fd := int(f.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return 0, 0, false
	}
	defer term.Restore(fd, state)

	_ = unix.SetNonblock(fd, true)
	defer unix.SetNonblock(fd, false)
	if err := f.SetReadDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
		return 0, 0, false
	}
	if _, err := f.WriteString("\x1b[18t"); err != nil {
		return 0, 0, false
	}

	var resp []byte
	buf := make([]byte, 64)
	for len(resp) < 256 {
		n, err := f.Read(buf)
		if n > 0 {
			resp = append(resp, buf[:n]...)
			if strings.IndexByte(string(resp), 't') >= 0 {
				break
			}
		}
		if err != nil {
			break
		}
	}
	return parseWindowSize(resp)
}

func parseWindowSize(resp []byte) (int, int, bool) {
	const prefix = "\x1b[8;"
	s := string(resp)
	i := strings.Index(s, prefix)
	if i < 0 {
		return 0, 0, false
	}
	s = s[i+len(prefix):]
	end := strings.IndexByte(s, 't')
	if end < 0 {
		return 0, 0, false
	}
	parts := strings.Split(s[:end], ";")
	if len(parts) != 2 {
		return 0, 0, false
	}
	rows, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	cols, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || rows <= 0 || cols <= 0 {
		return 0, 0, false
	}
	return cols, rows, true
}
