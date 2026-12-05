package explorer

import (
	"image"

	"github.com/devinatencio/lsdx/internal/preview"
)

// ImagesMode and its helpers live in internal/preview so the `view` command
// and the explorer share one implementation.
type ImagesMode = preview.ImagesMode

const (
	ImagesBlocks = preview.ImagesBlocks
	ImagesKitty  = preview.ImagesKitty
	ImagesSixel  = preview.ImagesSixel
	ImagesAuto   = preview.ImagesAuto
)

func ParseImages(s string) (ImagesMode, error) { return preview.ParseImages(s) }

func DetectImages(getenv func(string) string) ImagesMode { return preview.DetectImages(getenv) }

func resolveImages(mode ImagesMode, getenv func(string) string) ImagesMode {
	return preview.ResolveImages(mode, getenv)
}

// imageFit is the terminal-cell rectangle for a scaled image.
type imageFit = preview.Fit

func fitImage(img image.Image, width, rows int) imageFit {
	return preview.FitImage(img, width, rows)
}

// imageRect is the terminal-cell rectangle where a preview image lives.
type imageRect = preview.Rect

// imagePlacement is the currently displayed raster, if any.
type imagePlacement struct {
	active bool
	id     uint32
	path   string
	rect   imageRect
	proto  ImagesMode
}

func kittyPlace(id uint32, img image.Image, x, y, w, h int) (string, error) {
	return preview.KittyPlace(id, img, preview.Rect{X: x, Y: y, W: w, H: h})
}

func kittyDelete(id uint32) string { return preview.KittyDelete(id) }

func kittyWrap(seq string) string { return preview.KittyWrap(seq) }
