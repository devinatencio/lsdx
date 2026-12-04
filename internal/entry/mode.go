package entry

import "io/fs"

// ModeString renders a 10-column ls-style mode, including setuid, setgid and
// sticky bits. Go's FileMode.String is close but uses its own vocabulary and
// is not fixed width, which breaks column alignment.
func ModeString(m fs.FileMode) string {
	b := []byte("----------")
	switch {
	case m&fs.ModeSymlink != 0:
		b[0] = 'l'
	case m.IsDir():
		b[0] = 'd'
	case m&fs.ModeSocket != 0:
		b[0] = 's'
	case m&fs.ModeNamedPipe != 0:
		b[0] = 'p'
	case m&fs.ModeCharDevice != 0:
		b[0] = 'c'
	case m&fs.ModeDevice != 0:
		b[0] = 'b'
	case m.IsRegular():
		b[0] = '-'
	default:
		b[0] = '?'
	}
	set := func(bit fs.FileMode, idx int, ch byte) {
		if m&bit != 0 {
			b[idx] = ch
		}
	}
	set(0o400, 1, 'r')
	set(0o200, 2, 'w')
	set(0o100, 3, 'x')
	set(0o040, 4, 'r')
	set(0o020, 5, 'w')
	set(0o010, 6, 'x')
	set(0o004, 7, 'r')
	set(0o002, 8, 'w')
	set(0o001, 9, 'x')
	if m&fs.ModeSetuid != 0 {
		if b[3] == 'x' {
			b[3] = 's'
		} else {
			b[3] = 'S'
		}
	}
	if m&fs.ModeSetgid != 0 {
		if b[6] == 'x' {
			b[6] = 's'
		} else {
			b[6] = 'S'
		}
	}
	if m&fs.ModeSticky != 0 {
		if b[9] == 'x' {
			b[9] = 't'
		} else {
			b[9] = 'T'
		}
	}
	return string(b)
}
