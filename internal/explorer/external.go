package explorer

import (
	"context"
	"image"

	"github.com/devinatencio/lsdx/internal/preview"
)

// PDF and external-image rendering live in internal/preview so `view` and the
// explorer share the same bounded converters.
func loadPDFPreview(ctx context.Context, rootPath, path string) (image.Image, error) {
	return preview.LoadPDF(ctx, rootPath, path, 1)
}

func checkPDFHeader(path string) error { return preview.CheckPDFHeader(path) }

func copyPreviewInput(rootPath, path, dst string, max int64) error {
	return preview.CopyFile(rootPath, path, dst, max)
}
