//go:build !linux && !darwin

package preview

func queryCellPixels() (int, int) { return 8, 16 }
