//go:build !linux && !darwin

package term

func QuerySize() (width, height int, ok bool) { return 0, 0, false }
