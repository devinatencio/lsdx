package explorer

import (
	"image"

	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/preview"
	"github.com/devinatencio/lsdx/internal/theme"
)

func isImageName(name string) bool {
	return filetype.CategoryOf(name) == filetype.Image
}

func loadImagePreview(rootPath, path string) (image.Image, error) {
	return preview.LoadImage(rootPath, path)
}

func renderImageLines(img image.Image, width, rows int, profile theme.Profile) []string {
	return preview.RenderBlocks(img, width, rows, profile)
}
