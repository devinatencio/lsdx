package explorer

import (
	"os"
	"strconv"
	"strings"
)

// cellPixels returns the terminal cell size in pixels. Sixel images are
// positioned in pixels, so knowing the cell size keeps the preview inside its
// pane. LSDX_CELL_PIXELS=WxH overrides the query for terminals that cannot
// report it.
func cellPixels() (int, int) {
	if w, h, ok := envCellPixels(); ok {
		return w, h
	}
	return queryCellPixels()
}

func envCellPixels() (int, int, bool) {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("LSDX_CELL_PIXELS")))
	if v == "" {
		return 0, 0, false
	}
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == 'x' || r == '*' || r == ' ' })
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(parts[0])
	h, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}
