package preview

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ArchiveEntry is one member of a zip or tar archive.
type ArchiveEntry struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Mode  string `json:"mode,omitempty"`
	IsDir bool   `json:"dir,omitempty"`
}

const archiveMaxEntries = 5000

// ArchiveLines renders an archive member table.
func ArchiveLines(rootPath, path string, max int) ([]string, bool, error) {
	entries, truncated, err := ListArchive(rootPath, path, max)
	if err != nil {
		return nil, false, err
	}
	lines := make([]string, 0, len(entries)+1)
	lines = append(lines, "     SIZE  NAME")
	for _, e := range entries {
		name := e.Name
		if e.IsDir && !strings.HasSuffix(name, "/") {
			name += "/"
		}
		lines = append(lines, fmt.Sprintf("%9s  %s", humanBytes(e.Size), name))
	}
	return lines, truncated, nil
}

// ListArchive lists a zip or tar archive without extracting it. rootPath may
// be empty for an explicitly named file.
func ListArchive(rootPath, path string, max int) ([]ArchiveEntry, bool, error) {
	if max <= 0 || max > archiveMaxEntries {
		max = archiveMaxEntries
	}
	f, err := openPreviewFile(rootPath, path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	head := make([]byte, 512)
	n, _ := f.Read(head)
	head = head[:n]
	if _, err := f.Seek(0, 0); err != nil {
		return nil, false, err
	}

	switch {
	case isZip(head, path):
		return listZip(f, fi.Size(), max)
	case isTarGz(head, path):
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, false, err
		}
		defer gz.Close()
		return listTar(gz, max)
	case isTarBz2(head, path):
		return listTar(bzip2.NewReader(f), max)
	case isTar(head, path):
		return listTar(f, max)
	default:
		return nil, false, fmt.Errorf("archive listing supports zip and tar (including .tar.gz and .tar.bz2)")
	}
}

func openPreviewFile(rootPath, path string) (*os.File, error) {
	if rootPath == "" {
		return os.Open(path)
	}
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return nil, fmt.Errorf("outside the explorer root")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(filepath.FromSlash(rel))
}

func listZip(f *os.File, size int64, max int) ([]ArchiveEntry, bool, error) {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return nil, false, err
	}
	var out []ArchiveEntry
	for _, zf := range zr.File {
		if len(out) >= max {
			return out, true, nil
		}
		out = append(out, ArchiveEntry{
			Name:  zf.Name,
			Size:  int64(zf.UncompressedSize64),
			Mode:  zf.Mode().String(),
			IsDir: zf.FileInfo().IsDir(),
		})
	}
	return out, false, nil
}

func listTar(r io.Reader, max int) ([]ArchiveEntry, bool, error) {
	tr := tar.NewReader(r)
	var out []ArchiveEntry
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out, false, nil
		}
		if err != nil {
			return out, false, err
		}
		if len(out) >= max {
			return out, true, nil
		}
		out = append(out, ArchiveEntry{
			Name:  h.Name,
			Size:  h.Size,
			Mode:  h.FileInfo().Mode().String(),
			IsDir: h.FileInfo().IsDir(),
		})
	}
}

func looksLikeArchive(head []byte) bool {
	switch {
	case len(head) >= 4 && (string(head[:4]) == "PK\x03\x04" || string(head[:4]) == "PK\x05\x06"):
		return true
	case len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		return true
	case len(head) >= 3 && string(head[:3]) == "BZh":
		return true
	case len(head) >= 6 && string(head[:6]) == "\xfd7zXZ\x00":
		return true
	case len(head) >= 6 && string(head[:6]) == "7z\xbc\xaf\x27\x1c":
		return true
	case len(head) >= 7 && string(head[:7]) == "Rar!\x1a\x07\x00":
		return true
	case len(head) >= 262 && string(head[257:262]) == "ustar":
		return true
	default:
		return false
	}
}

func isZip(head []byte, path string) bool {
	if len(head) >= 4 && (string(head[:4]) == "PK\x03\x04" || string(head[:4]) == "PK\x05\x06") {
		return true
	}
	return strings.EqualFold(filepath.Ext(path), ".zip")
}

func isTar(head []byte, path string) bool {
	if len(head) >= 262 && string(head[257:262]) == "ustar" {
		return true
	}
	ext := strings.ToLower(path)
	return strings.HasSuffix(ext, ".tar")
}

func isTarGz(head []byte, path string) bool {
	ext := strings.ToLower(path)
	return (len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b) ||
		strings.HasSuffix(ext, ".tar.gz") || strings.HasSuffix(ext, ".tgz")
}

func isTarBz2(head []byte, path string) bool {
	ext := strings.ToLower(path)
	return (len(head) >= 3 && string(head[:3]) == "BZh") ||
		strings.HasSuffix(ext, ".tar.bz2") || strings.HasSuffix(ext, ".tbz2")
}
