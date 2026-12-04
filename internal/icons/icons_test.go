package icons

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/devinatencio/lsdx/internal/entry"
)

func TestGlyphsAreSingleRunes(t *testing.T) {
	glyphs := map[string]string{
		"dir": GlyphDir, "file": GlyphFile, "code": GlyphCode, "text": GlyphText,
		"image": GlyphImage, "archive": GlyphArchive, "audio": GlyphAudio,
		"video": GlyphVideo, "pdf": GlyphPDF, "doc": GlyphDoc, "sheet": GlyphSheet,
		"slides": GlyphSlides, "exec": GlyphExec, "link": GlyphLink,
		"broken": GlyphBroken, "socket": GlyphSocket, "fifo": GlyphFIFO,
		"device": GlyphDevice, "chardev": GlyphCharDev, "git": GlyphGit,
		"lock":      GlyphLock,
		"home":      GlyphHome,
		"desktop":   GlyphDesktop,
		"documents": GlyphDocuments,
		"download":  GlyphDownload,
		"music":     GlyphMusic,
		"picture":   GlyphPicture,
		"film":      GlyphFilm,
		"globe":     GlyphGlobe,
		"book":      GlyphBook,
		"codeDir":   GlyphCodeDir,
		"grid":      GlyphGrid,
		"clone":     GlyphClone,
		"trash":     GlyphTrash,
		"cog":       GlyphCog,
		"key":       GlyphKey,
		"cube":      GlyphCube,
		"database":  GlyphDatabase,
		"flask":     GlyphFlask,
	}
	for name, g := range glyphs {
		if g == "" {
			t.Errorf("%s glyph is empty", name)
			continue
		}
		if n := utf8.RuneCountInString(g); n != 1 {
			t.Errorf("%s glyph %q has %d runes", name, g, n)
		}
		if r, _ := utf8.DecodeRuneInString(g); r < 0xE000 {
			t.Errorf("%s glyph %q is not a private-use icon (rune %U)", name, g, r)
		}
	}
}

func TestForByKind(t *testing.T) {
	for _, tc := range []struct {
		kind entry.Kind
		want string
	}{
		{entry.KindDir, GlyphDir},
		{entry.KindSymlink, GlyphLink},
		{entry.KindBrokenSymlink, GlyphBroken},
		{entry.KindSocket, GlyphSocket},
		{entry.KindFIFO, GlyphFIFO},
		{entry.KindDevice, GlyphDevice},
		{entry.KindCharDevice, GlyphCharDev},
	} {
		if got := For(tc.kind, "whatever"); got != tc.want {
			t.Errorf("For(%v)=%q want %q", tc.kind, got, tc.want)
		}
	}
}

func TestDirectoryNameGlyphs(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"Downloads", GlyphDownload},
		{"downloads", GlyphDownload},
		{"DOWNLOADS", GlyphDownload},
		{"Desktop", GlyphDesktop},
		{"Documents", GlyphDocuments},
		{"Music", GlyphMusic},
		{"Pictures", GlyphPicture},
		{"Movies", GlyphFilm},
		{"Videos", GlyphFilm},
		{"Public", GlyphGlobe},
		{"Library", GlyphBook},
		{"Applications", GlyphGrid},
		{"Templates", GlyphClone},
		{"node_modules", GlyphCube},
		{"src", GlyphCodeDir},
		{"tests", GlyphFlask},
		{".git", GlyphGit},
		{".ssh", GlyphKey},
		{".config", GlyphCog},
		{".cache", GlyphDatabase},
		{"home", GlyphHome},
		{"elsewhere", GlyphDir},
	} {
		if got := For(entry.KindDir, tc.name); got != tc.want {
			t.Errorf("dir %q = %q want %q", tc.name, got, tc.want)
		}
	}
	// Name mappings are for directories only.
	if got := For(entry.KindFile, "Downloads"); got != GlyphFile {
		t.Errorf("file named Downloads should stay a file, got %q", got)
	}
	for name := range dirGlyphs {
		if name != strings.ToLower(name) {
			t.Errorf("map key %q must be lowercase", name)
		}
	}
}

func TestForByExtension(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"main.go", GlyphCode},
		{"README.md", GlyphText},
		{"photo.JPG", GlyphImage},
		{"archive.tar.gz", GlyphArchive},
		{"song.flac", GlyphAudio},
		{"clip.mkv", GlyphVideo},
		{"paper.pdf", GlyphPDF},
		{"sheet.xlsx", GlyphSheet},
		{"config.yaml", GlyphText},
		{"id_rsa.pem", GlyphLock},
		{"Dockerfile", GlyphCode},
		{"mystery.zzz", GlyphFile},
		{"noextension", GlyphFile},
	} {
		if got := For(entry.KindFile, tc.name); got != tc.want {
			t.Errorf("For(file,%q)=%q want %q", tc.name, got, tc.want)
		}
	}
}
