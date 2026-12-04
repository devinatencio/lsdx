//go:build !linux && !darwin

package explorer

func queryCellPixels() (int, int) { return 8, 16 }
