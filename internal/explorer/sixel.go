package explorer

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-sixel"
)

type sixelPlaceMsg struct {
	token int
	seq   string
}

// sixelEncode renders img into the pixel rectangle described by rect. Sixel is
// a pixel protocol, so the cell size is only used to choose the raster size.
func sixelEncode(img image.Image, rect imageRect) (string, error) {
	cw, ch := cellPixels()
	scaled := resizeImage(img, rect.w*cw, rect.h*ch)

	var data bytes.Buffer
	enc := sixel.NewEncoder(&data)
	enc.Dither = true
	enc.Colors = 256
	if err := enc.Encode(scaled); err != nil {
		return "", err
	}

	var out strings.Builder
	out.WriteString("\x1b[0m\x1b7")
	fmt.Fprintf(&out, "\x1b[%d;%dH", rect.y+1, rect.x+1)
	out.Write(data.Bytes())
	out.WriteString("\x1b8\x1b[0m")
	return out.String(), nil
}

// sixelClear erases the cells occupied by a previous sixel image. Sixel lives
// in the terminal grid, unlike kitty graphics, so it has to be painted over.
func sixelClear(rect imageRect) string {
	var out strings.Builder
	out.WriteString("\x1b[0m\x1b7")
	for y := 0; y < rect.h; y++ {
		fmt.Fprintf(&out, "\x1b[%d;%dH\x1b[%dX", rect.y+1+y, rect.x+1, rect.w)
	}
	out.WriteString("\x1b8\x1b[0m")
	return out.String()
}

// sixelPlaceCmd delays the raw write until after the next frame. Raw output is
// flushed before the renderer's frame, so an immediate write would be erased
// by the same update that loaded the image.
func sixelPlaceCmd(token int, seq string) tea.Cmd {
	return tea.Tick(32*time.Millisecond, func(time.Time) tea.Msg {
		return sixelPlaceMsg{token: token, seq: seq}
	})
}
