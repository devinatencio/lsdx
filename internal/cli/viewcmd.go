package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devinatencio/lsdx/internal/preview"
	"github.com/devinatencio/lsdx/internal/term"
	"github.com/devinatencio/lsdx/internal/theme"
)

type viewFlags struct {
	lines      string
	maxLines   int
	page       int
	width      int
	height     int
	images     string
	syntax     string
	theme      string
	color      string
	noColor    bool
	pager      bool
	noPager    bool
	output     string
	json       bool
	kind       string
	numbers    bool
	configPath string
}

type viewDoc struct {
	SchemaVersion int                    `json:"schema_version"`
	Path          string                 `json:"path"`
	Kind          string                 `json:"kind"`
	Format        string                 `json:"format,omitempty"`
	Size          int64                  `json:"size,omitempty"`
	MIME          string                 `json:"mime,omitempty"`
	Lines         int                    `json:"lines,omitempty"`
	Truncated     bool                   `json:"truncated,omitempty"`
	Width         int                    `json:"width,omitempty"`
	Height        int                    `json:"height,omitempty"`
	Page          int                    `json:"page,omitempty"`
	Entries       []preview.ArchiveEntry `json:"entries,omitempty"`
	Media         *preview.MediaInfo     `json:"media,omitempty"`
	EXIF          map[string]string      `json:"exif,omitempty"`
}

func newViewCmd() *cobra.Command {
	vf := &viewFlags{
		maxLines: 5000,
		page:     1,
		images:   "auto",
		syntax:   "auto",
		theme:    theme.Default,
		color:    "auto",
		kind:     "auto",
	}
	cmd := &cobra.Command{
		Use:   "view <file>",
		Short: "preview a text, image, PDF or binary file",
		Long: `Preview one file without opening the full explorer.

The type is detected from content and name. Text is sanitised and
syntax-highlighted by the embedded lexer; Markdown is rendered, JSON/YAML/TOML
are pretty-printed, CSV becomes a table. Images use the same Kitty, Sixel and
block renderers as the explorer. PDFs render one page through sips, qlmanage,
pdftoppm, pdftocairo or mutool. Zip/tar archives list without extraction;
audio/video metadata comes from ffprobe or macOS mdls.

Piped output is always plain text. Use --output to save an image, PDF page,
video thumbnail or audio waveform.`,
		Example: `  lsdx view README.md
  lsdx view --lines 100:200 main.go
  lsdx view --page 2 contract.pdf
  lsdx view --images=sixel photo.png
  lsdx view --output page.png contract.pdf
  lsdx view --json archive.bin`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			vf.configPath, _ = cmd.Flags().GetString("config")
			return runView(cmd, vf, args[0])
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&vf.lines, "lines", "", "text line range (A:B, A:, :B or A)")
	fs.IntVar(&vf.maxLines, "max-lines", 5000, "maximum text lines to print")
	fs.IntVar(&vf.page, "page", 1, "PDF page to render")
	fs.IntVar(&vf.width, "width", 0, "output width in columns (0 = terminal)")
	fs.IntVar(&vf.height, "height", 0, "output height in rows (0 = terminal)")
	fs.StringVar(&vf.images, "images", "auto", "image backend: auto, blocks, kitty, sixel")
	fs.StringVar(&vf.syntax, "syntax", "auto", "syntax highlighting: auto, on, off")
	fs.StringVar(&vf.theme, "theme", theme.Default, "color theme")
	_ = cmd.RegisterFlagCompletionFunc("theme", completeThemes)
	fs.StringVar(&vf.color, "color", "auto", "color: auto, always, never")
	fs.BoolVar(&vf.noColor, "no-color", false, "disable color")
	fs.BoolVar(&vf.pager, "pager", false, "page long text output through $PAGER")
	fs.BoolVar(&vf.noPager, "no-pager", false, "never page text output")
	fs.StringVar(&vf.output, "output", "", "write image/PDF PNG to this path")
	fs.BoolVar(&vf.json, "json", false, "emit metadata as JSON")
	fs.StringVar(&vf.kind, "type", "auto", "force type: auto, text, image, pdf, archive, audio, video, binary")
	fs.BoolVar(&vf.numbers, "numbers", false, "show line numbers for plain text")
	return cmd
}

func runView(cmd *cobra.Command, vf *viewFlags, path string) error {
	cfg, err := loadConfig(&flagValues{configPath: vf.configPath})
	if err != nil {
		return err
	}
	themeName := cfg.Theme
	if cmd.Flags().Changed("theme") {
		themeName = vf.theme
	}
	th, err := theme.Get(themeName)
	if err != nil {
		return usagef("%v", err)
	}

	colorSpec := cfg.Color
	if cmd.Flags().Changed("color") {
		colorSpec = vf.color
	}
	colorMode, err := theme.ParseMode(colorSpec)
	if err != nil {
		return usagef("--color: %v", err)
	}
	if vf.noColor {
		colorMode = theme.Never
	} else if !vf.noColor && os.Getenv("NO_COLOR") != "" && !cmd.Flags().Changed("color") {
		colorMode = theme.Never
	}
	env := detectEnv(cmd, false)
	if env.TTY && (env.WidthSource != "ioctl" || env.Width <= 80) {
		if w, h, ok := term.QuerySize(); ok {
			env.Width, env.Height = w, h
		}
	}
	profile := theme.DetectProfile(theme.Env{
		TTY:         env.TTY,
		TERM:        env.TERM,
		ColorTerm:   env.ColorTerm,
		TermProgram: env.TermProgram,
		VTEVersion:  env.VTEVersion,
		Lang:        env.Lang,
		NoColor:     env.NoColor,
	}, colorMode)
	style := theme.NewStyle(th, profile, false)

	imagesMode, err := preview.ParseImages(vf.images)
	if err != nil {
		return usagef("--images: %v", err)
	}
	imagesMode = preview.ResolveImages(imagesMode, os.Getenv)

	syntax, err := parseViewSyntax(vf.syntax)
	if err != nil {
		return usagef("--syntax: %v", err)
	}
	forcedKind, forced := preview.KindText, false
	if !strings.EqualFold(strings.TrimSpace(vf.kind), "auto") {
		forcedKind, err = parseViewKind(vf.kind)
		if err != nil {
			return usagef("--type: %v", err)
		}
		forced = true
	}
	start, end, err := parseLineRange(vf.lines)
	if err != nil {
		return usagef("--lines: %v", err)
	}
	if vf.page < 1 {
		return usagef("--page must be >= 1")
	}
	if vf.pager && vf.noPager {
		return usagef("--pager and --no-pager are mutually exclusive")
	}
	if vf.maxLines <= 0 {
		return usagef("--max-lines must be > 0")
	}
	if vf.width < 0 || vf.height < 0 {
		return usagef("--width and --height must be >= 0")
	}

	if path == "-" {
		return viewStdin(cmd, vf, style, env, syntax, start, end)
	}
	info, err := preview.DetectFile(path)
	if err != nil {
		return err
	}
	if forced {
		info.Kind = forcedKind
	}
	if vf.lines != "" && info.Kind != preview.KindText {
		return usagef("--lines only applies to text")
	}
	renderWidth := env.Width
	if vf.width > 0 {
		renderWidth = vf.width
	}
	return viewFile(cmd, vf, info, style, env, imagesMode, syntax, start, end, themeName, renderWidth)
}

func viewFile(cmd *cobra.Command, vf *viewFlags, info preview.Info, style *theme.Style, env term.Env, imagesMode preview.ImagesMode, syntax viewSyntax, start, end int, themeName string, width int) error {
	out := cmd.OutOrStdout()
	switch info.Kind {
	case preview.KindText:
		return viewText(out, vf, info, style, syntax, start, end, themeName, width)
	case preview.KindBinary:
		return viewBinary(out, vf, info)
	case preview.KindArchive:
		return viewArchive(out, vf, info)
	case preview.KindAudio, preview.KindVideo:
		return viewMedia(cmd.Context(), out, vf, info)
	case preview.KindImage, preview.KindPDF:
		return viewRaster(cmd.Context(), out, vf, info, style, env, imagesMode)
	default:
		return usagef("unsupported file type")
	}
}

func viewText(out io.Writer, vf *viewFlags, info preview.Info, style *theme.Style, syntax viewSyntax, start, end int, themeName string, width int) error {
	if vf.output != "" {
		return usagef("--output only applies to images and PDFs")
	}
	res, err := preview.ReadTextFile(info.Path, preview.TextOptions{
		MaxBytes:  preview.SourceMaxBytes,
		MaxLines:  vf.maxLines,
		StartLine: start,
		EndLine:   end,
	})
	if err != nil {
		return err
	}
	if res.Binary {
		return fmt.Errorf("%s is binary; use --type binary for a hex view", info.Path)
	}
	if vf.json {
		return writeViewJSON(out, viewDoc{
			SchemaVersion: 1,
			Path:          info.Path,
			Kind:          "text",
			Format:        info.Format,
			Size:          info.Size,
			MIME:          info.MIME,
			Lines:         len(res.Lines),
			Truncated:     res.Truncated,
		})
	}

	var rendered string
	showNumbers := vf.numbers && info.Format == ""
	renderProfile := style.Profile()
	if syntax == viewSyntaxOff {
		renderProfile = theme.NoColor
	}
	source, _, sourceErr := preview.ReadSourceFile(info.Path, preview.SourceMaxBytes)
	if sourceErr == nil && info.Format != "" {
		switch info.Format {
		case "json":
			if pretty, ferr := preview.FormatJSON(source); ferr == nil {
				rendered = preview.Highlight(pretty, "doc.json", renderProfile, themeName, start, end, vf.maxLines)
			}
		case "yaml":
			if pretty, ferr := preview.FormatYAML(source); ferr == nil {
				rendered = preview.Highlight(pretty, "doc.yaml", renderProfile, themeName, start, end, vf.maxLines)
			}
		case "toml":
			if pretty, ferr := preview.FormatTOML(source); ferr == nil {
				rendered = preview.Highlight(pretty, "doc.toml", renderProfile, themeName, start, end, vf.maxLines)
			}
		case "markdown":
			if md, ferr := preview.RenderMarkdown(source, width, renderProfile, themeName); ferr == nil {
				rendered = sliceStructured(md, start, end, vf.maxLines)
			}
		case "csv":
			maxRows := vf.maxLines
			if start > 0 {
				maxRows += start
			}
			if table, ferr := preview.RenderCSV(source, maxRows); ferr == nil {
				rendered = sliceStructured(table, start, end, vf.maxLines)
			}
		}
	}
	if rendered == "" && syntax != viewSyntaxOff && style.Profile() != theme.NoColor {
		if sourceErr != nil {
			if syntax == viewSyntaxOn {
				return sourceErr
			}
		} else {
			rendered = preview.Highlight(source, info.Name, style.Profile(), themeName, start, end, vf.maxLines)
		}
	}
	if rendered == "" {
		var b strings.Builder
		for i, line := range res.Lines {
			if showNumbers {
				n := start + i
				if start == 0 {
					n = i + 1
				}
				b.WriteString(style.Paint(theme.RoleMuted, fmt.Sprintf("%6d  ", n)))
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
		rendered = b.String()
	} else if showNumbers {
		rendered = addLineNumbers(rendered, start, style)
	}
	if rendered != "" && !strings.HasSuffix(rendered, "\n") {
		rendered += "\n"
	}

	data := []byte(rendered)
	if !vf.noPager && (vf.pager || shouldPage(out, data)) {
		return pageThrough(out, data)
	}
	_, err = out.Write(data)
	return err
}

func sliceStructured(s string, start, end, max int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	lines = preview.SelectLines(lines, start, end, max)
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func addLineNumbers(s string, start int, style *theme.Style) string {
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var b strings.Builder
	for i, line := range lines {
		n := start + i
		if start == 0 {
			n = i + 1
		}
		b.WriteString(style.Paint(theme.RoleMuted, fmt.Sprintf("%6d  ", n)))
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func viewRaster(ctx context.Context, out io.Writer, vf *viewFlags, info preview.Info, style *theme.Style, env term.Env, imagesMode preview.ImagesMode) error {
	if vf.json {
		page := 0
		width, height := 0, 0
		var exif map[string]string
		if info.Kind == preview.KindPDF {
			page = vf.page
		} else {
			width, height, _ = preview.ImageSize(info.Path)
			exif = preview.ImageEXIF(info.Path)
		}
		return writeViewJSON(out, viewDoc{
			SchemaVersion: 1,
			Path:          info.Path,
			Kind:          info.Kind.String(),
			Size:          info.Size,
			MIME:          info.MIME,
			Width:         width,
			Height:        height,
			Page:          page,
			EXIF:          exif,
		})
	}

	var img image.Image
	var err error
	switch info.Kind {
	case preview.KindImage:
		img, err = preview.LoadImageFile(info.Path)
	case preview.KindPDF:
		img, err = preview.LoadPDFFile(ctx, info.Path, vf.page)
	}
	if err != nil {
		return err
	}

	if vf.output != "" {
		return writePNG(vf.output, img)
	}
	if style.Profile() != theme.TrueColor {
		return fmt.Errorf("image preview needs a truecolor terminal; use --output or --color=always")
	}
	if !env.TTY {
		return fmt.Errorf("image preview needs a terminal; use --output or --json")
	}

	width := vf.width
	if width <= 0 {
		width = env.Width
	}
	height := vf.height
	if height <= 0 {
		height = env.Height - 1
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("terminal size unavailable; use --width/--height or --output")
	}
	fit := preview.FitImage(img, width, height)
	rect := preview.Rect{X: fit.Left, Y: fit.Top, W: fit.Cols, H: fit.Rows}
	switch imagesMode {
	case preview.ImagesKitty:
		seq, err := preview.KittyPlace(1, img, rect)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(out, seq); err != nil {
			return err
		}
		fmt.Fprintf(out, "\x1b[%d;1H\n", rect.Y+rect.H+1)
	case preview.ImagesSixel:
		seq, err := preview.EncodeSixel(img, rect)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(out, seq); err != nil {
			return err
		}
		fmt.Fprintf(out, "\x1b[%d;1H\n", rect.Y+rect.H+1)
	default:
		lines := preview.RenderBlocks(img, width, height, style.Profile())
		if len(lines) == 0 {
			return fmt.Errorf("image preview needs a truecolor terminal; use --output")
		}
		for _, line := range lines {
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
	}
	return nil
}

func viewArchive(out io.Writer, vf *viewFlags, info preview.Info) error {
	if vf.output != "" {
		return usagef("--output only applies to images and PDFs")
	}
	if vf.json {
		entries, truncated, err := preview.ListArchive("", info.Path, vf.maxLines)
		if err != nil {
			return err
		}
		return writeViewJSON(out, viewDoc{
			SchemaVersion: 1,
			Path:          info.Path,
			Kind:          "archive",
			Size:          info.Size,
			MIME:          info.MIME,
			Truncated:     truncated,
			Entries:       entries,
		})
	}
	lines, truncated, err := preview.ArchiveLines("", info.Path, vf.maxLines)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	if truncated {
		fmt.Fprintln(out, "… archive listing truncated")
	}
	return nil
}

func viewMedia(ctx context.Context, out io.Writer, vf *viewFlags, info preview.Info) error {
	if vf.output != "" {
		if info.Kind == preview.KindVideo {
			return preview.VideoFrame(ctx, info.Path, vf.output)
		}
		return preview.AudioWaveform(ctx, info.Path, vf.output)
	}
	media, err := preview.ProbeMedia(ctx, info.Path)
	if err != nil {
		return err
	}
	if vf.json {
		return writeViewJSON(out, viewDoc{
			SchemaVersion: 1,
			Path:          info.Path,
			Kind:          info.Kind.String(),
			Size:          info.Size,
			MIME:          info.MIME,
			Media:         &media,
		})
	}
	lines := preview.MediaLines(media)
	if len(lines) == 0 {
		lines = []string{"no media metadata"}
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

func viewBinary(out io.Writer, vf *viewFlags, info preview.Info) error {
	if vf.json {
		return writeViewJSON(out, viewDoc{
			SchemaVersion: 1,
			Path:          info.Path,
			Kind:          "binary",
			Size:          info.Size,
			MIME:          info.MIME,
		})
	}
	if vf.output != "" {
		return usagef("--output only applies to images and PDFs")
	}
	return hexDump(out, info.Path, vf.maxLines)
}

func viewStdin(cmd *cobra.Command, vf *viewFlags, style *theme.Style, env term.Env, syntax viewSyntax, start, end int) error {
	_ = style
	_ = env
	_ = syntax
	if vf.json {
		return usagef("--json is not available for stdin")
	}
	if vf.output != "" {
		return usagef("--output is not available for stdin")
	}
	data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 4<<20))
	if err != nil {
		return err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return fmt.Errorf("stdin is binary")
	}
	lines := strings.Split(preview.SanitizeText(string(data)), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if start > 0 {
		if start-1 >= len(lines) {
			lines = nil
		} else {
			lines = lines[start-1:]
		}
	}
	if end > 0 {
		if end < len(lines) {
			lines = lines[:end]
		}
	}
	if len(lines) > vf.maxLines {
		lines = lines[:vf.maxLines]
	}
	out := cmd.OutOrStdout()
	_, err = io.WriteString(out, strings.Join(lines, "\n"))
	if err == nil && len(lines) > 0 {
		_, err = io.WriteString(out, "\n")
	}
	return err
}

func writeViewJSON(w io.Writer, doc viewDoc) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func hexDump(w io.Writer, path string, maxLines int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data := make([]byte, 16*maxLines)
	n, _ := io.ReadFull(f, data)
	data = data[:n]
	for off := 0; off < len(data); off += 16 {
		end := off + 16
		if end > len(data) {
			end = len(data)
		}
		chunk := data[off:end]
		var hex, ascii strings.Builder
		for i := 0; i < 16; i++ {
			if i < len(chunk) {
				fmt.Fprintf(&hex, "%02x ", chunk[i])
				if chunk[i] >= 0x20 && chunk[i] < 0x7f {
					ascii.WriteByte(chunk[i])
				} else {
					ascii.WriteByte('.')
				}
			} else {
				hex.WriteString("   ")
				ascii.WriteByte(' ')
			}
		}
		fmt.Fprintf(w, "%08x  %s |%s|\n", off, hex.String(), ascii.String())
	}
	return nil
}

type viewSyntax uint8

const (
	viewSyntaxAuto viewSyntax = iota
	viewSyntaxOn
	viewSyntaxOff
)

func parseViewSyntax(s string) (viewSyntax, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return viewSyntaxAuto, nil
	case "on", "always":
		return viewSyntaxOn, nil
	case "off", "never", "none":
		return viewSyntaxOff, nil
	}
	return viewSyntaxAuto, fmt.Errorf("want auto, on or off")
}

func parseViewKind(s string) (preview.Kind, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return preview.KindText, nil // marker; caller checks vf.kind
	case "text":
		return preview.KindText, nil
	case "image":
		return preview.KindImage, nil
	case "pdf":
		return preview.KindPDF, nil
	case "archive", "zip", "tar":
		return preview.KindArchive, nil
	case "audio":
		return preview.KindAudio, nil
	case "video":
		return preview.KindVideo, nil
	case "binary", "bin", "hex":
		return preview.KindBinary, nil
	}
	return preview.KindText, fmt.Errorf("want auto, text, image, pdf, archive, audio, video or binary")
}

func parseLineRange(s string) (int, int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, nil
	}
	parts := strings.SplitN(s, ":", 2)
	if len(parts) == 1 {
		n, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || n <= 0 {
			return 0, 0, fmt.Errorf("want a positive line number or A:B")
		}
		return n, n, nil
	}
	var start, end int
	var err error
	if strings.TrimSpace(parts[0]) != "" {
		start, err = strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || start <= 0 {
			return 0, 0, fmt.Errorf("invalid start line")
		}
	}
	if strings.TrimSpace(parts[1]) != "" {
		end, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || end <= 0 {
			return 0, 0, fmt.Errorf("invalid end line")
		}
	}
	if start == 0 && end == 0 {
		return 0, 0, fmt.Errorf("empty range")
	}
	if start > 0 && end > 0 && end < start {
		return 0, 0, fmt.Errorf("end line is before start")
	}
	return start, end, nil
}
