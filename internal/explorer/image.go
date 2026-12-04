package explorer

import (
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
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
	imageMaxDim    = 512 // downsample before storing in the model
)

func isImageName(name string) bool {
	return filetype.CategoryOf(name) == filetype.Image
}

// loadImagePreview decodes an image through the explorer's os.Root, enforces
// size limits, and downsamples it so the model never holds a full-resolution
// photo in memory.
func loadImagePreview(rootPath, path string) (image.Image, error) {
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
	if fi.Size() > imageMaxBytes {
		return nil, fmt.Errorf("image too large (%s)", humanBytes(fi.Size()))
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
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
		return nil, err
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

// downsample keeps the model's copy small (<= imageMaxDim on the long side)
// with center sampling. It is only used for previews, so aliasing is
// acceptable and the work is bounded by the output size, not the input.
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
	dw := max(1, int(math.Round(float64(sw)*scale)))
	dh := max(1, int(math.Round(float64(sh)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + min(sh-1, int((float64(y)+0.5)/scale))
		for x := 0; x < dw; x++ {
			sx := b.Min.X + min(sw-1, int((float64(x)+0.5)/scale))
			r, g, bl, _ := src.At(sx, sy).RGBA()
			dst.SetRGBA(x, y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: 255})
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
		yTop := min(sh-1, cy*2*sh/(dh*2))
		yBot := min(sh-1, (cy*2+1)*sh/(dh*2))
		for cx := 0; cx < dw; cx++ {
			sx := min(sw-1, cx*sw/dw)
			tr, tg, tb := rgbAt(img, b.Min.X+sx, b.Min.Y+yTop)
			br, bg, bb := rgbAt(img, b.Min.X+sx, b.Min.Y+yBot)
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
