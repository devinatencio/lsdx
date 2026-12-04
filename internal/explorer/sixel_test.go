package explorer

import (
	"image"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSixelEncode(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 8), uint8(y * 8), 120, 255})
		}
	}
	seq, err := sixelEncode(img, imageRect{x: 1, y: 2, w: 4, h: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seq, "\x1b[0m\x1b7") {
		t.Fatalf("missing cursor save: %q", seq[:20])
	}
	if !strings.Contains(seq, "\x1b[3;2H") {
		t.Fatalf("missing image position: %q", seq[:40])
	}
	if !strings.Contains(seq, "\x1bP") {
		t.Fatal("missing sixel DCS")
	}
	if !strings.HasSuffix(seq, "\x1b8\x1b[0m") {
		t.Fatal("missing cursor restore")
	}
}

func TestSixelClear(t *testing.T) {
	seq := sixelClear(imageRect{x: 1, y: 2, w: 4, h: 3})
	for _, want := range []string{"\x1b[3;2H", "\x1b[4;2H", "\x1b[5;2H", "\x1b[4X"} {
		if !strings.Contains(seq, want) {
			t.Fatalf("clear missing %q: %q", want, seq)
		}
	}
}

func TestSixelPlacement(t *testing.T) {
	m := testModel(t)
	m.imageProto = ImagesSixel
	load(m, file("photo.png"))
	m.cursor = 0
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	m.preview = previewState{path: "/root/photo.png", requested: true, img: img}

	if _, ok := m.imageRect(); !ok {
		t.Fatal("sixel image rect should be available")
	}
	cmd := m.placePreviewCmd()
	if cmd == nil {
		t.Fatal("sixel placement returned no command")
	}
	if !m.placement.active || m.placement.proto != ImagesSixel {
		t.Fatalf("placement=%+v", m.placement)
	}

	clear := m.deletePlacementCmd()
	if clear == nil {
		t.Fatal("sixel delete returned no command")
	}
	if _, ok := clear().(tea.RawMsg); !ok {
		t.Fatalf("delete message=%T", clear())
	}
	if m.placement.active {
		t.Fatal("placement still active after delete")
	}
}
