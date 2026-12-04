package explorer

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"strings"
)

// ImagesMode is the requested preview backend.
type ImagesMode uint8

const (
	ImagesBlocks ImagesMode = iota
	ImagesKitty
	ImagesSixel
	ImagesAuto
)

// ParseImages accepts the value of --images.
func ParseImages(s string) (ImagesMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "blocks", "halfblocks":
		return ImagesBlocks, nil
	case "kitty":
		return ImagesKitty, nil
	case "sixel":
		return ImagesSixel, nil
	case "auto":
		return ImagesAuto, nil
	}
	return ImagesBlocks, fmt.Errorf("invalid images mode %q (want blocks, kitty, sixel, auto)", s)
}

func (m ImagesMode) String() string {
	switch m {
	case ImagesKitty:
		return "kitty"
	case ImagesSixel:
		return "sixel"
	case ImagesAuto:
		return "auto"
	default:
		return "blocks"
	}
}

// DetectImages chooses the best graphics protocol for known terminals.
// Kitty comes first because it draws underneath text and survives redraws;
// Sixel is the fallback for Tabby, foot, Windows Terminal and friends.
// Anything uncertain stays on half-blocks.
func DetectImages(getenv func(string) string) ImagesMode {
	term := strings.ToLower(getenv("TERM"))
	prog := getenv("TERM_PROGRAM")
	if getenv("KITTY_WINDOW_ID") != "" || strings.Contains(term, "kitty") {
		return ImagesKitty
	}
	if getenv("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(term, "ghostty") {
		return ImagesKitty
	}
	if getenv("WEZTERM_EXECUTABLE") != "" {
		return ImagesKitty
	}
	if getenv("KONSOLE_VERSION") != "" {
		if v, err := strconv.Atoi(getenv("KONSOLE_VERSION")); err == nil && v >= 220400 {
			return ImagesKitty
		}
	}
	switch prog {
	case "WezTerm", "ghostty", "WarpTerminal", "Rio":
		return ImagesKitty
	case "iTerm.app":
		// iTerm2 gained kitty graphics in 3.5; older versions stay on blocks.
		if versionAtLeast(getenv("TERM_PROGRAM_VERSION"), 3, 5) {
			return ImagesKitty
		}
	}
	if getenv("LC_TERMINAL") == "iTerm2" {
		return ImagesKitty
	}

	// Sixel terminals. Tabby only advertises Sixel, not Kitty or iTerm2.
	if strings.Contains(strings.ToLower(prog), "tabby") ||
		getenv("WT_SESSION") != "" ||
		strings.Contains(term, "foot") ||
		strings.Contains(term, "mlterm") ||
		strings.Contains(term, "contour") ||
		prog == "BlackBox" {
		return ImagesSixel
	}
	return ImagesBlocks
}

func versionAtLeast(v string, major, minor int) bool {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	if maj != major {
		return maj > major
	}
	return min >= minor
}

func resolveImages(mode ImagesMode, getenv func(string) string) ImagesMode {
	if mode == ImagesAuto {
		return DetectImages(getenv)
	}
	return mode
}

// imageFit computes the cell rectangle for an image inside width x rows.
type imageFit struct {
	cols, rows, left, top int
}

func fitImage(img image.Image, width, rows int) imageFit {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || width <= 0 || rows <= 0 {
		return imageFit{cols: 1, rows: 1}
	}
	scale := minF(float64(width)/float64(sw), float64(rows*2)/float64(sh))
	cols := clampInt(int(scale*float64(sw)+0.5), 1, width)
	px := clampInt(int(scale*float64(sh)+0.5), 2, rows*2)
	dh := max(1, (px+1)/2)
	return imageFit{
		cols: cols,
		rows: dh,
		left: (width - cols) / 2,
		top:  (rows - dh) / 2,
	}
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// imagePlacement is the currently displayed raster, if any.
type imagePlacement struct {
	active bool
	id     uint32
	path   string
	rect   imageRect
	proto  ImagesMode
}

// imageRect is the terminal-cell rectangle where the preview image lives.
type imageRect struct {
	x, y, w, h int
}

func (r imageRect) equal(o imageRect) bool { return r == o }

// kittyPlace encodes a PNG for the kitty graphics protocol, positions the
// cursor at (x,y), displays the image in a w x h cell area and restores the
// cursor. The image keeps the cell area, so text rendered afterwards stays on
// top of it (kitty draws graphics below text by default).
func kittyPlace(id uint32, img image.Image, x, y, w, h int) (string, error) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		return "", err
	}
	data := base64.StdEncoding.EncodeToString(pngData.Bytes())

	var out strings.Builder
	out.WriteString("\x1b7") // save cursor
	fmt.Fprintf(&out, "\x1b[%d;%dH", y+1, x+1)
	first := true
	const chunk = 4096
	for len(data) > 0 {
		part := data
		more := 0
		if len(part) > chunk {
			part = part[:chunk]
			data = data[chunk:]
			more = 1
		} else {
			data = ""
		}
		var seq string
		if first {
			seq = fmt.Sprintf("\x1b_Ga=T,f=100,t=d,i=%d,p=1,c=%d,r=%d,C=1,q=2,m=%d;%s\x1b\\",
				id, w, h, more, part)
			first = false
		} else {
			seq = fmt.Sprintf("\x1b_Gm=%d;%s\x1b\\", more, part)
		}
		out.WriteString(kittyWrap(seq))
	}
	out.WriteString("\x1b8") // restore cursor
	return out.String(), nil
}

// kittyDelete removes an image and its placement by id.
func kittyDelete(id uint32) string {
	if id == 0 {
		return ""
	}
	return kittyWrap(fmt.Sprintf("\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", id))
}

// kittyWrap applies tmux passthrough when running inside tmux. Kitty
// requires allow-passthrough on the server; without it the sequences are
// ignored and the blocks fallback remains available.
func kittyWrap(seq string) string {
	if os.Getenv("TMUX") == "" {
		return seq
	}
	return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
}
