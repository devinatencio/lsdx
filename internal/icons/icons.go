// Package icons maps entries to Nerd Font glyphs.
//
// Only Font Awesome / Octicons codepoints from Nerd Fonts v3 are used: they are
// single-width, present in every patched font, and stable across releases.
// Language-specific glyphs are deliberately not used yet — a wrong codepoint
// renders as tofu, which is worse than a correct generic icon. The table is
// small and reviewable, and falls back to category glyphs for unknown types.
//
// The extension -> category mapping lives in internal/filetype so that
// detection and icons can never disagree.
package icons

import (
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/filetype"
)

// Glyphs. Codepoints are documented here so the table can be audited without a
// cheat-sheet lookup.
const (
	GlyphDir      = "\uf07b" // nf-fa-folder
	GlyphFile     = "\uf15b" // nf-fa-file
	GlyphCode     = "\uf1c9" // nf-fa-file_code_o
	GlyphText     = "\uf15c" // nf-fa-file_text_o
	GlyphImage    = "\uf1c5" // nf-fa-file_image_o
	GlyphArchive  = "\uf1c6" // nf-fa-file_archive_o
	GlyphAudio    = "\uf1c7" // nf-fa-file_audio_o
	GlyphVideo    = "\uf1c8" // nf-fa-file_video_o
	GlyphPDF      = "\uf1c1" // nf-fa-file_pdf_o
	GlyphDoc      = "\uf1c2" // nf-fa-file_word_o
	GlyphSheet    = "\uf1c3" // nf-fa-file_excel_o
	GlyphSlides   = "\uf1c4" // nf-fa-file_powerpoint_o
	GlyphExec     = "\uf120" // nf-fa-terminal
	GlyphLink     = "\uf0c1" // nf-fa-link
	GlyphBroken   = "\uf127" // nf-fa-chain_broken
	GlyphSocket   = "\uf1e6" // nf-fa-plug
	GlyphFIFO     = "\uf0ec" // nf-fa-exchange
	GlyphDevice   = "\uf0a0" // nf-fa-hdd_o
	GlyphCharDev  = "\uf2db" // nf-fa-microchip
	GlyphGit      = "\ue702" // nf-dev-git
	GlyphLock     = "\uf023" // nf-fa-lock
	GlyphQuestion = "\uf128" // nf-fa-question

	// Well-known directory glyphs, in the spirit of lsd's folder icons.
	GlyphHome      = "\uf015" // nf-fa-home
	GlyphDesktop   = "\uf108" // nf-fa-desktop
	GlyphDocuments = "\uf0f6" // nf-fa-file_text_o
	GlyphDownload  = "\uf019" // nf-fa-download
	GlyphMusic     = "\uf001" // nf-fa-music
	GlyphPicture   = "\uf03e" // nf-fa-picture_o
	GlyphFilm      = "\uf008" // nf-fa-film
	GlyphGlobe     = "\uf0ac" // nf-fa-globe
	GlyphBook      = "\uf02d" // nf-fa-book
	GlyphCodeDir   = "\uf121" // nf-fa-code
	GlyphGrid      = "\uf0c9" // nf-fa-th_large
	GlyphClone     = "\uf24d" // nf-fa-clone
	GlyphTrash     = "\uf1f8" // nf-fa-trash
	GlyphCog       = "\uf013" // nf-fa-cog
	GlyphKey       = "\uf084" // nf-fa-key
	GlyphCube      = "\uf1b2" // nf-fa-cube
	GlyphDatabase  = "\uf1c0" // nf-fa-database
	GlyphFlask     = "\uf0c3" // nf-fa-flask
)

// dirGlyphs gives familiar folders their own glyph. Keys are lower-case base
// names; lookup is case-insensitive, so "Downloads" and "downloads" match.
// Anything unknown falls back to the plain folder.
var dirGlyphs = map[string]string{
	"home":         GlyphHome,
	"desktop":      GlyphDesktop,
	"documents":    GlyphDocuments,
	"document":     GlyphDocuments,
	"downloads":    GlyphDownload,
	"download":     GlyphDownload,
	"music":        GlyphMusic,
	"pictures":     GlyphPicture,
	"picture":      GlyphPicture,
	"photos":       GlyphPicture,
	"videos":       GlyphFilm,
	"movies":       GlyphFilm,
	"public":       GlyphGlobe,
	"share":        GlyphGlobe,
	"library":      GlyphBook,
	"docs":         GlyphBook,
	"doc":          GlyphBook,
	"applications": GlyphGrid,
	"templates":    GlyphClone,
	"trash":        GlyphTrash,
	".trash":       GlyphTrash,
	".config":      GlyphCog,
	"config":       GlyphCog,
	".ssh":         GlyphKey,
	"ssh":          GlyphKey,
	".git":         GlyphGit,
	".github":      GlyphGit,
	".cache":       GlyphDatabase,
	"cache":        GlyphDatabase,
	"node_modules": GlyphCube,
	"vendor":       GlyphCube,
	"target":       GlyphCube,
	"pkg":          GlyphCube,
	"lib":          GlyphCube,
	"code":         GlyphCodeDir,
	"src":          GlyphCodeDir,
	"source":       GlyphCodeDir,
	"projects":     GlyphCodeDir,
	"dev":          GlyphCodeDir,
	"go":           GlyphCodeDir,
	"bin":          GlyphExec,
	"cmd":          GlyphExec,
	"scripts":      GlyphExec,
	"tests":        GlyphFlask,
	"test":         GlyphFlask,
	"spec":         GlyphFlask,
	"specs":        GlyphFlask,
	"assets":       GlyphPicture,
	"images":       GlyphPicture,
	"img":          GlyphPicture,
	"logs":         GlyphDocuments,
}

// For returns the glyph for an entry. kind is the scanner's classification;
// name refines regular files by extension or well-known filename.
func For(kind entry.Kind, name string) string {
	switch kind {
	case entry.KindDir:
		if g, ok := dirGlyphs[strings.ToLower(name)]; ok {
			return g
		}
		return GlyphDir
	case entry.KindSymlink:
		return GlyphLink
	case entry.KindBrokenSymlink:
		return GlyphBroken
	case entry.KindExternalSymlink:
		return GlyphLink
	case entry.KindSocket:
		return GlyphSocket
	case entry.KindFIFO:
		return GlyphFIFO
	case entry.KindDevice:
		return GlyphDevice
	case entry.KindCharDevice:
		return GlyphCharDev
	}
	switch filetype.CategoryOf(name) {
	case filetype.Code:
		return GlyphCode
	case filetype.Text:
		return GlyphText
	case filetype.Config:
		return GlyphText
	case filetype.Image:
		return GlyphImage
	case filetype.Archive:
		return GlyphArchive
	case filetype.Audio:
		return GlyphAudio
	case filetype.Video:
		return GlyphVideo
	case filetype.PDF:
		return GlyphPDF
	case filetype.Doc:
		return GlyphDoc
	case filetype.Sheet:
		return GlyphSheet
	case filetype.Slides:
		return GlyphSlides
	case filetype.Lock:
		return GlyphLock
	case filetype.Binary:
		return GlyphExec
	case filetype.Font:
		return GlyphText
	}
	return GlyphFile
}
