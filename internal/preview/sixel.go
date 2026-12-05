package preview

import (
	"bytes"
	"fmt"
	"image"
	"strings"

	"github.com/mattn/go-sixel"
)

// EncodeSixel renders img into the pixel rectangle described by r.
func EncodeSixel(img image.Image, r Rect) (string, error) {
	cw, ch := CellPixels()
	scaled := Resize(img, r.W*cw, r.H*ch)

	var data bytes.Buffer
	enc := sixel.NewEncoder(&data)
	enc.Dither = true
	enc.Colors = 256
	if err := enc.Encode(scaled); err != nil {
		return "", err
	}

	var out strings.Builder
	out.WriteString("\x1b[0m\x1b7")
	fmt.Fprintf(&out, "\x1b[%d;%dH", r.Y+1, r.X+1)
	out.Write(data.Bytes())
	out.WriteString("\x1b8\x1b[0m")
	return out.String(), nil
}

// ClearSixel erases the cells occupied by a previous sixel image. Sixel lives
// in the terminal grid, unlike kitty graphics, so it has to be painted over.
func ClearSixel(r Rect) string {
	var out strings.Builder
	out.WriteString("\x1b[0m\x1b7")
	for y := 0; y < r.H; y++ {
		fmt.Fprintf(&out, "\x1b[%d;%dH\x1b[%dX", r.Y+1+y, r.X+1, r.W)
	}
	out.WriteString("\x1b8\x1b[0m")
	return out.String()
}
