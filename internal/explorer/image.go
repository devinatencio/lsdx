package explorer

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/theme"
)

const (
	imageMaxBytes  = 32 << 20 // refuse files larger than 32 MiB
	imageMaxPixels = 24_000_000
	imageMaxDim    = 1024 // downsample before storing in the model
)

func isImageName(name string) bool {
	return filetype.CategoryOf(name) == filetype.Image
}

// imageDecodeError marks a format the standard library could not decode, so
// loadImagePreview may try a system converter. Size and containment failures
// are ordinary errors and never trigger an external process.
type imageDecodeError struct{ err error }

func (e *imageDecodeError) Error() string { return e.err.Error() }
func (e *imageDecodeError) Unwrap() error { return e.err }

// loadImagePreview decodes an image through the explorer's os.Root and
// downsamples it. Formats the standard library cannot handle (HEIC, WebP,
// TIFF, SVG, RAW) fall back to a system converter.
func loadImagePreview(rootPath, path string) (image.Image, error) {
	img, err := loadNativeImagePreview(rootPath, path)
	if err == nil {
		return img, nil
	}
	var decodeErr *imageDecodeError
	if !errors.As(err, &decodeErr) {
		return nil, err
	}
	if external, xerr := loadExternalImagePreview(rootPath, path); xerr == nil {
		return external, nil
	}
	return nil, err
}

func loadNativeImagePreview(rootPath, path string) (image.Image, error) {
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return nil, fmt.Errorf("outside the explorer root")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	return decodeImageReader(f, fi.Size())
}

// decodePreviewImage opens a renderer-produced file (always inside a private
// temp directory) with the same size and pixel limits as native images.
func decodePreviewImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return decodeImageReader(f, fi.Size())
}

func decodeImageReader(f io.ReadSeeker, size int64) (image.Image, error) {
	if size > imageMaxBytes {
		return nil, fmt.Errorf("image too large (%s)", humanBytes(size))
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, &imageDecodeError{err}
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("invalid image dimensions")
	}
	if int64(cfg.Width)*int64(cfg.Height) > imageMaxPixels {
		return nil, fmt.Errorf("image dimensions too large (%dx%d)", cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, &imageDecodeError{err}
	}
	return downsample(img, imageMaxDim), nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// downsample keeps the model's copy small (<= imageMaxDim on the long side).
// Each destination pixel averages a small grid inside its source rectangle,
// which removes the jagged edges that center sampling produced on screenshots
// and line art. The work is bounded by the destination size, not the input.
func downsample(src image.Image, maxDim int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	scale := 1.0
	if sw > maxDim || sh > maxDim {
		scale = math.Min(float64(maxDim)/float64(sw), float64(maxDim)/float64(sh))
	}
	return resizeImage(src, max(1, int(math.Round(float64(sw)*scale))), max(1, int(math.Round(float64(sh)*scale))))
}

// resizeImage is the shared area-average scaler. Each destination pixel
// samples a small grid inside its source rectangle, which removes the jagged
// edges that point sampling produced on screenshots and line art. The work is
// bounded by the destination size, not the input.
func resizeImage(src image.Image, dw, dh int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))

	if dw == sw && dh == sh {
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				r, g, bl, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				dst.SetRGBA(x, y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: 255})
			}
		}
		return dst
	}

	const maxSamples = 4
	for y := 0; y < dh; y++ {
		y0 := b.Min.Y + y*sh/dh
		y1 := b.Min.Y + (y+1)*sh/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > b.Max.Y {
			y1 = b.Max.Y
		}
		ys := min(maxSamples, y1-y0)
		for x := 0; x < dw; x++ {
			x0 := b.Min.X + x*sw/dw
			x1 := b.Min.X + (x+1)*sw/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > b.Max.X {
				x1 = b.Max.X
			}
			xs := min(maxSamples, x1-x0)

			var r, g, bl, n uint64
			for sy := 0; sy < ys; sy++ {
				py := y0 + ((2*sy+1)*(y1-y0))/(2*ys)
				for sx := 0; sx < xs; sx++ {
					px := x0 + ((2*sx+1)*(x1-x0))/(2*xs)
					cr, cg, cb, _ := src.At(px, py).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((r / n) >> 8),
				G: uint8((g / n) >> 8),
				B: uint8((bl / n) >> 8),
				A: 255,
			})
		}
	}
	return dst
}

// renderImageLines draws an image into terminal cells using upper-half blocks:
// the foreground color paints the top pixel and the background the bottom one.
// Every returned line is exactly width cells wide. Only truecolor is supported;
// callers fall back to a note in narrower profiles.
func renderImageLines(img image.Image, width, rows int, profile theme.Profile) []string {
	if img == nil || width <= 0 || rows <= 0 || profile != theme.TrueColor {
		return nil
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	fit := fitImage(img, width, rows)
	dw, dh := fit.cols, fit.rows
	topPad, leftPad := fit.top, fit.left
	scaled := resizeImage(img, dw, dh*2)

	blank := strings.Repeat(" ", width)
	out := make([]string, rows)
	for i := range out {
		out[i] = blank
	}
	rightPad := width - leftPad - dw
	for cy := 0; cy < dh; cy++ {
		var bld strings.Builder
		bld.Grow(width*24 + 32)
		bld.WriteString(strings.Repeat(" ", leftPad))
		yTop := cy * 2
		yBot := min(dh*2-1, yTop+1)
		for cx := 0; cx < dw; cx++ {
			tr, tg, tb := rgbAt(scaled, cx, yTop)
			br, bg, bb := rgbAt(scaled, cx, yBot)
			fmt.Fprintf(&bld, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb)
		}
		bld.WriteString("\x1b[0m")
		if rightPad > 0 {
			bld.WriteString(strings.Repeat(" ", rightPad))
		}
		out[topPad+cy] = bld.String()
	}
	return out
}

func rgbAt(img image.Image, x, y int) (uint8, uint8, uint8) {
	r, g, b, _ := img.At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}
