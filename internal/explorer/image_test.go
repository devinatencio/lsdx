package explorer

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func visible(s string) string { return sgr.ReplaceAllString(s, "") }

func writePNG(t *testing.T, path string, w, h int, fill func(x, y int) color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fill(x, y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestLoadImagePreview(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "photo.png")
	writePNG(t, path, 4, 4, func(x, y int) color.RGBA {
		if x < 2 {
			return color.RGBA{255, 0, 0, 255}
		}
		return color.RGBA{0, 0, 255, 255}
	})
	img, err := loadImagePreview(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 4 {
		t.Fatalf("bounds=%v", b)
	}
}

func TestDownsampleAverages(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if (x+y)%2 == 0 {
				src.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			} else {
				src.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			}
		}
	}
	got := downsample(src, 1)
	r, _, _, _ := got.At(0, 0).RGBA()
	// A 4x4 checkerboard averages to mid-grey; center sampling would return
	// either black or white instead.
	if r < 0x7000 || r > 0x9000 {
		t.Fatalf("averaged red=%#x want mid-grey", r)
	}
}

func TestLoadImageRefusesEscape(t *testing.T) {
	root := t.TempDir()
	if _, err := loadImagePreview(root, "/etc/passwd"); err == nil {
		t.Fatal("outside path should fail")
	}
	link := filepath.Join(root, "link.png")
	if err := os.Symlink("/etc/passwd", link); err == nil {
		if _, err := loadImagePreview(root, link); err == nil {
			t.Fatal("symlink escape should fail")
		}
	}
}

func TestRenderImageLines(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if y < 2 {
				img.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{0, 255, 0, 255})
			}
		}
	}
	lines := renderImageLines(img, 10, 4, theme.TrueColor)
	if len(lines) != 4 {
		t.Fatalf("lines=%d", len(lines))
	}
	for i, line := range lines {
		if w := text.Width(visible(line)); w != 10 {
			t.Fatalf("line %d width=%d: %q", i, w, visible(line))
		}
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "▀") {
		t.Fatal("no half blocks rendered")
	}
	if !strings.Contains(joined, "38;2;255;0;0") {
		t.Fatal("truecolor foreground missing")
	}
	if renderImageLines(img, 10, 4, theme.ANSI256) != nil {
		t.Fatal("non-truecolor profile must not render cells")
	}
	if renderImageLines(img, 10, 4, theme.NoColor) != nil {
		t.Fatal("no-color profile must not render cells")
	}
}

func TestRenderImageAspect(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	lines := renderImageLines(img, 20, 10, theme.TrueColor)
	if len(lines) != 10 {
		t.Fatalf("lines=%d", len(lines))
	}
	withBlocks := 0
	for _, line := range lines {
		if w := text.Width(visible(line)); w != 20 {
			t.Fatalf("width=%d", w)
		}
		if strings.Contains(line, "▀") {
			withBlocks++
		}
	}
	// 100x50 at 20 cells wide -> 20x10 pixels -> 5 text rows, centered.
	if withBlocks != 5 {
		t.Fatalf("rows with blocks=%d want 5", withBlocks)
	}
}

func TestImagePreviewCapabilityGate(t *testing.T) {
	m := testModel(t) // NoColor style
	load(m, file("photo.png", 100))
	cmd := m.handleKey(key{name: "j"}) // move from nothing? single row stays
	if cmd != nil {
		// A text preview command may be issued for a non-image path; for an
		// image in NoColor, syncPreview must not decode.
	}
	m.cursor = 0
	cmd = m.syncPreview()
	if cmd != nil {
		t.Fatal("NoColor terminal should not start an image decode")
	}
	if !strings.Contains(m.preview.note, "truecolor") {
		t.Fatalf("note=%q", m.preview.note)
	}
}

func TestImageInPreviewPane(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	load(m, file("photo.png", 100))
	m.resize(120, 30)
	m.cursor = 0
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 180
	}
	m.preview = previewState{path: "/root/photo.png", requested: true, img: img}
	out := m.render()
	lines := strings.Split(out, "\n")
	listW := 120 * 55 / 100
	for i, line := range lines[2 : 2+m.listHeight()] {
		if w := text.Width(visible(line)); w != 120 {
			t.Fatalf("row %d width=%d", i, w)
		}
		idx := strings.Index(visible(line), "│")
		if idx < 0 || text.Width(visible(line)[:idx]) != listW+1 {
			t.Fatalf("row %d divider misplaced: %q", i, visible(line))
		}
	}
	if !strings.Contains(out, "▀") {
		t.Fatal("image cells missing from the pane")
	}
}

func TestImageCacheAvoidsReload(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	load(m, file("photo.png", 100))
	m.cursor = 0
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	m.cacheImage("/root/photo.png", img)
	if cmd := m.syncPreview(); cmd != nil {
		t.Fatal("cached image should not start a decode")
	}
	if m.preview.img == nil {
		t.Fatal("cached image not applied")
	}
}
