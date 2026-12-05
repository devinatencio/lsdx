package preview

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectMedia(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(dir, "song.mp3")
	video := filepath.Join(dir, "clip.mp4")
	for _, p := range []string{audio, video} {
		if err := os.WriteFile(p, []byte("not really media"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := DetectFile(audio)
	if err != nil || a.Kind != KindAudio {
		t.Fatalf("audio: kind=%v err=%v", a.Kind, err)
	}
	v, err := DetectFile(video)
	if err != nil || v.Kind != KindVideo {
		t.Fatalf("video: kind=%v err=%v", v.Kind, err)
	}
}

func TestMediaLines(t *testing.T) {
	lines := MediaLines(MediaInfo{
		Duration:   90,
		VideoCodec: "h264",
		Width:      1920,
		Height:     1080,
		AudioCodec: "aac",
		SampleRate: 48000,
		Channels:   2,
		BitRate:    5_000_000,
		Title:      "Demo",
	})
	out := strings.Join(lines, "\n")
	for _, want := range []string{"1m30s", "h264 1920x1080", "aac 48000 Hz 2ch", "5000 kbps", "Title: Demo"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestProbeMedia(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	// A fixture would be needed for a real probe; this test only verifies the
	// error path for an invalid file when ffprobe is present.
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.mp4")
	if err := os.WriteFile(path, []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ProbeMedia(t.Context(), path); err == nil {
		t.Fatal("expected invalid media to fail")
	}
}
