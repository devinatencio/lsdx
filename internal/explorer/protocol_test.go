package explorer

import (
	"image"
	"image/color"
	"math/rand"
	"strings"
	"testing"

	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
)

func TestParseImages(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want ImagesMode
		err  bool
	}{
		{"", ImagesBlocks, false},
		{"blocks", ImagesBlocks, false},
		{"halfblocks", ImagesBlocks, false},
		{"kitty", ImagesKitty, false},
		{"KITTY", ImagesKitty, false},
		{"auto", ImagesAuto, false},
		{"sixel", ImagesSixel, false},
		{"SIXEL", ImagesSixel, false},
		{"bogus", ImagesBlocks, true},
	} {
		got, err := ParseImages(tc.in)
		if (err != nil) != tc.err {
			t.Errorf("ParseImages(%q) err=%v want %v", tc.in, err, tc.err)
			continue
		}
		if !tc.err && got != tc.want {
			t.Errorf("ParseImages(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}

func TestDetectImages(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
		want ImagesMode
	}{
		{"kitty", map[string]string{"KITTY_WINDOW_ID": "1"}, ImagesKitty},
		{"term-kitty", map[string]string{"TERM": "xterm-kitty"}, ImagesKitty},
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, ImagesKitty},
		{"wezterm", map[string]string{"TERM_PROGRAM": "WezTerm"}, ImagesKitty},
		{"wezterm-exe", map[string]string{"WEZTERM_EXECUTABLE": "/x"}, ImagesKitty},
		{"konsole-new", map[string]string{"KONSOLE_VERSION": "240800"}, ImagesKitty},
		{"konsole-old", map[string]string{"KONSOLE_VERSION": "210000"}, ImagesBlocks},
		{"iterm-new", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.6.1"}, ImagesKitty},
		{"iterm-old", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.4.19"}, ImagesBlocks},
		{"lc-iterm", map[string]string{"LC_TERMINAL": "iTerm2"}, ImagesKitty},
		{"tabby", map[string]string{"TERM_PROGRAM": "Tabby"}, ImagesSixel},
		{"foot", map[string]string{"TERM": "foot"}, ImagesSixel},
		{"windows-terminal", map[string]string{"WT_SESSION": "1"}, ImagesSixel},
		{"mlterm", map[string]string{"TERM": "mlterm"}, ImagesSixel},
		{"contour", map[string]string{"TERM": "contour"}, ImagesSixel},
		{"blackbox", map[string]string{"TERM_PROGRAM": "BlackBox"}, ImagesSixel},
		{"apple-terminal", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, ImagesBlocks},
		{"hyper", map[string]string{"TERM_PROGRAM": "Hyper"}, ImagesBlocks},
		{"unknown", map[string]string{"TERM": "xterm-256color"}, ImagesBlocks},
	} {
		if got := DetectImages(env(tc.env)); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func smallImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 8), uint8(y * 8), 120, 255})
		}
	}
	return img
}

func TestKittyPlace(t *testing.T) {
	seq, err := kittyPlace(7, smallImage(8, 8), 5, 3, 10, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\x1b7",                // save cursor
		"\x1b[4;6H",            // row 3+1, col 5+1
		"a=T,f=100,t=d,i=7",    // direct PNG transfer + display
		"p=1,c=10,r=4,C=1,q=2", // placement geometry, no cursor move
		"m=0;",                 // final chunk
		"\x1b8",                // restore cursor
	} {
		if !strings.Contains(seq, want) {
			t.Fatalf("missing %q:\n%q", want, seq)
		}
	}
	if !strings.Contains(seq, ";iVBOR") {
		t.Fatalf("PNG payload missing: %q", seq[:120])
	}
}

func TestKittyPlaceChunks(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	rng := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = byte(rng.Intn(256))
	}
	seq, err := kittyPlace(1, img, 0, 0, 30, 15)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seq, "m=1;") {
		t.Fatal("expected chunked transmission")
	}
	if strings.Count(seq, "\x1b_G") < 2 {
		t.Fatal("expected multiple APC chunks")
	}
}

func TestKittyDeleteAndTmux(t *testing.T) {
	t.Setenv("TMUX", "")
	if got := kittyDelete(0); got != "" {
		t.Fatal("id 0 must be a no-op")
	}
	del := kittyDelete(9)
	if !strings.Contains(del, "a=d,d=i,i=9") {
		t.Fatalf("delete=%q", del)
	}
	t.Setenv("TMUX", "/tmp/tmux")
	wrapped := kittyWrap(del)
	if !strings.HasPrefix(wrapped, "\x1bPtmux;") || !strings.HasSuffix(wrapped, "\x1b\\") {
		t.Fatalf("tmux wrap=%q", wrapped)
	}
	if !strings.Contains(wrapped, "\x1b\x1b_G") {
		t.Fatalf("ESC must be doubled for tmux: %q", wrapped)
	}
}

func TestImageRectInsidePane(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	m.imageProto = ImagesKitty
	load(m, file("photo.png", 100))
	m.resize(120, 30)
	m.cursor = 0
	m.preview = previewState{path: "/root/photo.png", requested: true, img: smallImage(200, 100)}
	rect, ok := m.imageRect()
	if !ok {
		t.Fatal("no rect")
	}
	listW := 120 * 55 / 100
	if rect.x < listW+3 || rect.y < 3 || rect.w <= 0 || rect.h <= 0 {
		t.Fatalf("rect=%+v", rect)
	}
	if rect.x+rect.w > 120 || rect.y+rect.h > 30-2 {
		t.Fatalf("rect outside the body: %+v", rect)
	}
}

func TestKittyPreviewLeavesBlankCells(t *testing.T) {
	m := testModel(t)
	th, _ := theme.Get(theme.Default)
	m.style = theme.NewStyle(th, theme.TrueColor, false)
	m.imageProto = ImagesKitty
	load(m, file("photo.png", 100))
	m.resize(120, 30)
	m.cursor = 0
	m.preview = previewState{path: "/root/photo.png", requested: true, img: smallImage(40, 40)}
	out := m.render()
	if strings.Contains(out, "▀") {
		t.Fatal("kitty backend should not draw half-blocks")
	}
	for i, line := range strings.Split(out, "\n") {
		if w := text.Width(visible(line)); w != 120 {
			t.Fatalf("row %d width=%d", i, w)
		}
	}
}

func TestPlacePreviewTracksRect(t *testing.T) {
	m := testModel(t)
	m.imageProto = ImagesKitty
	load(m, file("photo.png", 100))
	m.resize(120, 30)
	m.cursor = 0
	m.preview = previewState{path: "/root/photo.png", requested: true, img: smallImage(40, 40)}
	cmd := m.placePreviewCmd()
	if cmd == nil || !m.placement.active {
		t.Fatal("placement was not started")
	}
	if again := m.placePreviewCmd(); again != nil {
		t.Fatal("identical placement should be a no-op")
	}
	if cmd := m.resize(140, 30); cmd == nil {
		t.Fatal("resize should re-place the image")
	}
	if del := m.deletePlacementCmd(); del == nil || m.placement.active {
		t.Fatal("delete did not clear placement")
	}
}
