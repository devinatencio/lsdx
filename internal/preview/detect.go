package preview

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/devinatencio/lsdx/internal/filetype"
)

// Kind is the broad preview type selected by content and name.
type Kind uint8

const (
	KindText Kind = iota
	KindImage
	KindPDF
	KindArchive
	KindAudio
	KindVideo
	KindBinary
)

func (k Kind) String() string {
	switch k {
	case KindImage:
		return "image"
	case KindPDF:
		return "pdf"
	case KindArchive:
		return "archive"
	case KindAudio:
		return "audio"
	case KindVideo:
		return "video"
	case KindBinary:
		return "binary"
	default:
		return "text"
	}
}

// Info describes a file for `view --json` and dispatch.
type Info struct {
	Path   string
	Name   string
	Kind   Kind
	Size   int64
	MIME   string
	Type   filetype.Type
	Format string // markdown, json, yaml, toml or csv
}

// DetectFile inspects path without running external converters.
func DetectFile(path string) (Info, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	if !fi.Mode().IsRegular() {
		return Info{}, fmt.Errorf("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	info := Info{
		Path: path,
		Name: filepath.Base(path),
		Size: fi.Size(),
	}
	switch strings.ToLower(filepath.Ext(info.Name)) {
	case ".md", ".markdown", ".mdx":
		info.Format = "markdown"
	case ".json":
		info.Format = "json"
	case ".yaml", ".yml":
		info.Format = "yaml"
	case ".toml":
		info.Format = "toml"
	case ".csv":
		info.Format = "csv"
	}
	if t, ok := filetype.Lookup(info.Name); ok {
		info.Type = t
		info.MIME = t.MIME
	}

	buf := make([]byte, 8192)
	n, _ := io.ReadFull(f, buf)
	head := buf[:n]
	if bytes.Contains(head, []byte("%PDF-")) {
		info.Kind = KindPDF
		if info.MIME == "" {
			info.MIME = "application/pdf"
		}
		return info, nil
	}
	if info.Type.Category == filetype.Archive || looksLikeArchive(head) {
		info.Kind = KindArchive
		if info.MIME == "" {
			info.MIME = "application/octet-stream"
		}
		return info, nil
	}
	if info.Type.Category == filetype.Audio {
		info.Kind = KindAudio
		return info, nil
	}
	if info.Type.Category == filetype.Video {
		info.Kind = KindVideo
		return info, nil
	}

	if _, err := f.Seek(0, 0); err == nil {
		if cfg, _, derr := image.DecodeConfig(f); derr == nil && cfg.Width > 0 && cfg.Height > 0 {
			info.Kind = KindImage
			if info.MIME == "" {
				info.MIME = "image/*"
			}
			return info, nil
		}
	}
	if info.Type.Category == filetype.Image {
		info.Kind = KindImage
		return info, nil
	}

	if bytes.IndexByte(head, 0) < 0 && utf8.Valid(head) {
		info.Kind = KindText
		if info.MIME == "" {
			info.MIME = "text/plain"
		}
		return info, nil
	}
	info.Kind = KindBinary
	if info.MIME == "" {
		info.MIME = "application/octet-stream"
	}
	return info, nil
}
