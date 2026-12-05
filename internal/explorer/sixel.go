package explorer

import (
	"image"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/preview"
)

type sixelPlaceMsg struct {
	token int
	seq   string
}

func sixelEncode(img image.Image, rect imageRect) (string, error) {
	return preview.EncodeSixel(img, rect)
}

func sixelClear(rect imageRect) string {
	return preview.ClearSixel(rect)
}

// sixelPlaceCmd delays the raw write until after the next frame. Raw output is
// flushed before the renderer's frame, so an immediate write would be erased
// by the same update that loaded the image.
func sixelPlaceCmd(token int, seq string) tea.Cmd {
	return tea.Tick(32*time.Millisecond, func(time.Time) tea.Msg {
		return sixelPlaceMsg{token: token, seq: seq}
	})
}
