package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// MediaInfo is the useful subset of ffprobe metadata.
type MediaInfo struct {
	Duration   float64 `json:"duration_seconds,omitempty"`
	BitRate    int64   `json:"bit_rate,omitempty"`
	VideoCodec string  `json:"video_codec,omitempty"`
	Width      int     `json:"width,omitempty"`
	Height     int     `json:"height,omitempty"`
	AudioCodec string  `json:"audio_codec,omitempty"`
	SampleRate int     `json:"sample_rate,omitempty"`
	Channels   int     `json:"channels,omitempty"`
	Title      string  `json:"title,omitempty"`
	Artist     string  `json:"artist,omitempty"`
	Album      string  `json:"album,omitempty"`
}

// ProbeMedia reads audio/video metadata with ffprobe.
func ProbeMedia(ctx context.Context, path string) (MediaInfo, error) {
	bin, err := exec.LookPath("ffprobe")
	if err != nil {
		if runtime.GOOS == "darwin" {
			return probeMDLS(path)
		}
		return MediaInfo{}, errors.New("media metadata needs ffprobe (install ffmpeg)")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", abs)
	configureProcess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("ffprobe: %w", err)
	}
	var doc struct {
		Format struct {
			Duration string            `json:"duration"`
			BitRate  string            `json:"bit_rate"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			Width      int    `json:"width"`
			Height     int    `json:"height"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return MediaInfo{}, err
	}
	info := MediaInfo{
		Duration: parseFloat(doc.Format.Duration),
		BitRate:  parseInt(doc.Format.BitRate),
		Title:    tag(doc.Format.Tags, "title"),
		Artist:   tag(doc.Format.Tags, "artist"),
		Album:    tag(doc.Format.Tags, "album"),
	}
	for _, s := range doc.Streams {
		switch s.CodecType {
		case "video":
			if info.VideoCodec == "" {
				info.VideoCodec = s.CodecName
				info.Width, info.Height = s.Width, s.Height
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = s.CodecName
				info.SampleRate = int(parseInt(s.SampleRate))
				info.Channels = s.Channels
			}
		}
	}
	return info, nil
}

// probeMDLS is the macOS fallback when ffprobe is not installed.
func probeMDLS(path string) (MediaInfo, error) {
	bin, err := exec.LookPath("mdls")
	if err != nil {
		return MediaInfo{}, errors.New("media metadata needs ffprobe or mdls")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-json", abs)
	configureProcess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("mdls: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		return MediaInfo{}, errors.New("no media metadata")
	}
	info := MediaInfo{
		Duration:   asFloat(doc["kMDItemDurationSeconds"]),
		Width:      int(asFloat(doc["kMDItemPixelWidth"])),
		Height:     int(asFloat(doc["kMDItemPixelHeight"])),
		Title:      asString(doc["kMDItemTitle"]),
		Album:      asString(doc["kMDItemAlbum"]),
		Artist:     strings.Join(asStrings(doc["kMDItemAuthors"]), ", "),
		SampleRate: int(asFloat(doc["kMDItemAudioSampleRate"])),
		Channels:   int(asFloat(doc["kMDItemAudioChannelCount"])),
	}
	codecs := asStrings(doc["kMDItemCodecs"])
	if len(codecs) > 0 {
		info.VideoCodec = codecs[0]
	}
	if len(codecs) > 1 {
		info.AudioCodec = codecs[1]
	}
	if info.Duration == 0 && info.Width == 0 && info.VideoCodec == "" && info.Title == "" {
		return MediaInfo{}, errors.New("no media metadata")
	}
	return info, nil
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		if len(x) > 0 {
			return fmt.Sprint(x[0])
		}
	}
	return ""
}

func asStrings(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		return []string{x}
	}
	return nil
}

// MediaLines formats media metadata for the explorer or a text preview.
func MediaLines(info MediaInfo) []string {
	var lines []string
	if info.Duration > 0 {
		lines = append(lines, "Duration: "+formatDuration(info.Duration))
	}
	if info.VideoCodec != "" {
		v := "Video: " + info.VideoCodec
		if info.Width > 0 && info.Height > 0 {
			v += fmt.Sprintf(" %dx%d", info.Width, info.Height)
		}
		lines = append(lines, v)
	}
	if info.AudioCodec != "" {
		a := "Audio: " + info.AudioCodec
		if info.SampleRate > 0 {
			a += fmt.Sprintf(" %d Hz", info.SampleRate)
		}
		if info.Channels > 0 {
			a += fmt.Sprintf(" %dch", info.Channels)
		}
		lines = append(lines, a)
	}
	if info.BitRate > 0 {
		lines = append(lines, fmt.Sprintf("Bit rate: %.0f kbps", float64(info.BitRate)/1000))
	}
	for _, kv := range [][2]string{{"Title", info.Title}, {"Artist", info.Artist}, {"Album", info.Album}} {
		if kv[1] != "" {
			lines = append(lines, kv[0]+": "+kv[1])
		}
	}
	return lines
}

// VideoFrame extracts the first frame to a PNG. On macOS it falls back to
// Quick Look when ffmpeg is not installed.
func VideoFrame(ctx context.Context, path, output string) error {
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		return runMedia(ctx, "ffmpeg", "-v", "error", "-y", "-i", path, "-frames:v", "1", output)
	}
	if runtime.GOOS == "darwin" {
		dir, err := os.MkdirTemp("", "lsdx-frame-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		abs, aerr := filepath.Abs(path)
		if aerr != nil {
			abs = path
		}
		if err := runMedia(ctx, "qlmanage", "-t", "-s", "1024", "-o", dir, abs); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.Base(abs)+".png"))
		if err != nil {
			return err
		}
		return os.WriteFile(output, data, 0o644)
	}
	return fmt.Errorf("video thumbnails need ffmpeg")
}

// AudioWaveform renders a waveform PNG with ffmpeg.
func AudioWaveform(ctx context.Context, path, output string) error {
	return runMedia(ctx, "ffmpeg", "-v", "error", "-y", "-i", path,
		"-filter_complex", "showwavespic=s=1200x400:colors=white", "-frames:v", "1", output)
}

func runMedia(ctx context.Context, name string, args ...string) error {
	bin, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("%s is required (install ffmpeg)", name)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	configureProcess(cmd)
	var stderr cappedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s timed out", name)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%s: %v: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ImageEXIF returns EXIF fields from exiftool when it is installed.
func ImageEXIF(path string) map[string]string {
	bin, err := exec.LookPath("exiftool")
	if err != nil {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-json", "-s", abs)
	configureProcess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var docs []map[string]any
	if err := json.Unmarshal(out, &docs); err != nil || len(docs) == 0 {
		return nil
	}
	result := map[string]string{}
	for k, v := range docs[0] {
		switch x := v.(type) {
		case string:
			result[k] = x
		case float64:
			result[k] = strconv.FormatFloat(x, 'f', -1, 64)
		case int:
			result[k] = strconv.Itoa(x)
		}
	}
	return result
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func parseInt(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}

func tag(tags map[string]string, key string) string {
	for k, v := range tags {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func formatDuration(seconds float64) string {
	if seconds < 60 {
		return fmt.Sprintf("%.1fs", seconds)
	}
	m := int(seconds) / 60
	s := int(seconds) % 60
	if m < 60 {
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	h := m / 60
	m %= 60
	return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
}
