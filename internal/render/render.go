// Package render turns a snapshot into text.
//
// Renderers are pure functions of (snapshot, options, width). They never touch
// the filesystem or the terminal: that is what makes golden-file tests possible
// and what keeps the interactive explorer free to reuse the same data.
package render

import (
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/devinatencio/lsdx/internal/detect"
	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/filetype"
	"github.com/devinatencio/lsdx/internal/gitx"
	"github.com/devinatencio/lsdx/internal/icons"
	"github.com/devinatencio/lsdx/internal/lscolors"
	"github.com/devinatencio/lsdx/internal/text"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/usage"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

// Options is the presentation contract shared by all layouts.
type Options struct {
	Width int // 0 = unlimited (piped output)
	Style *theme.Style
	// Across fills grid rows left-to-right instead of column-first (ls -x).
	Across bool
	// LSColors, when non-nil, colors entry names from LS_COLORS instead of
	// the theme's name roles.
	LSColors     *lscolors.Table
	Long         bool // tree: show the long metadata columns
	HideOwner    bool
	NumericOwner bool
	SizeColor    bool
	SizeSI       bool
	SizeBlock    int64 // block size in bytes; 0 means human-readable
	Bars         bool
	DirSizes     bool
	Now          time.Time

	// Optional decoration. Detect is keyed by entry.Rel and is only populated
	// when the user asked for it (--smart).
	Detect map[string]detect.Info
	Mime   bool
	Home   string // used to shorten paths in visual headers
	Depth  int    // scan depth limit; 0 means unlimited
	Git    *gitx.View
	Usage  *usage.Result
	// GitExcluded announces that .git was skipped from the usage totals.
	GitExcluded bool
	// Top is the heatmap ranking depth (only used by heatmap-json metadata).
	Top int
	// Summary prints only the total and path, like `du -s`.
	Summary bool
	// Presentation parity with ls.
	Classify  theme.Mode
	Hyperlink bool
	Root      string // snapshot root, used to build file:// links
	Inode     bool
	Links     bool
	Blocks    bool
	Total     bool
	TimeStyle humanize.TimeStyle
	// TimeField selects which timestamp long views display (default: modification).
	TimeField TimeField
	// QuotingStyle controls how filenames with special characters are rendered.
	QuotingStyle QuotingStyle
	// MetaText renders long-view metadata (permissions, owner/group, date)
	// in the theme's body-text color instead of its quieter role colors.
	MetaText bool

	// UserName and GroupName are injectable so golden tests do not depend on
	// the machine's passwd database.
	UserName  func(uid uint32) string
	GroupName func(gid uint32) string
	// FixedLong gives long rows stable column widths. Find uses it so streamed
	// rows align across the whole result set.
	FixedLong bool
}

func (o *Options) style() *theme.Style {
	if o.Style != nil {
		return o.Style
	}
	return &theme.Style{}
}

func (o *Options) now() time.Time {
	if o.Now.IsZero() {
		return time.Now()
	}
	return o.Now
}

// metaRole picks the role for a metadata column. MetaText collapses those
// columns onto the body-text color so they read as normal foreground; names
// and risk accents keep their own roles.
func (o Options) metaRole(r theme.Role) theme.Role {
	if o.MetaText {
		return theme.RoleFile
	}
	return r
}

// Renderer is one layout. Needs depends on options because `--tree --long`
// costs more metadata than plain `--tree`.
type Renderer struct {
	Name   string
	Needs  func(o Options) entry.Needs
	Render func(w io.Writer, snap *entry.Snapshot, o Options) error
}

// TimeField selects which timestamp long views display.
type TimeField uint8

const (
	TimeModTime TimeField = iota
	TimeAccessTime
	TimeChangeTime
	TimeBirthTime
)

// QuotingStyle controls how filenames with special characters are rendered.
type QuotingStyle uint8

const (
	QuoteLiteral QuotingStyle = iota
	QuoteShell
	QuoteShellEscape
	QuoteCEscape
	QuoteEscape
)

var registry = map[string]Renderer{}

// Register is called by layout files' init functions.
func Register(r Renderer) { registry[r.Name] = r }

// Get resolves a layout by name.
func Get(name string) (Renderer, bool) {
	r, ok := registry[name]
	return r, ok
}

// Names lists registered layouts (sorted by the caller if needed).
func Names() []string {
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	return out
}

// segment is a run of text sharing one role, optional raw SGR style (from
// LS_COLORS), and optional OSC 8 link.
type segment struct {
	role  theme.Role
	style string
	text  string
	link  string
}

// line is one output row. Segments with the same role are merged so that a row
// emits as few escape sequences as possible.
type line struct {
	segs []segment
}

const noRole theme.Role = ""

func (l *line) add(role theme.Role, s string) {
	l.addLink(role, s, "")
}

func (l *line) addLink(role theme.Role, s, link string) {
	l.addStyled("", role, s, link)
}

// addStyled appends text with an optional raw SGR prefix that takes precedence
// over the role. It is how LS_COLORS colors reach the output.
func (l *line) addStyled(style string, role theme.Role, s, link string) {
	if s == "" {
		return
	}
	if n := len(l.segs); n > 0 && l.segs[n-1].role == role && l.segs[n-1].style == style && l.segs[n-1].link == link {
		l.segs[n-1].text += s
		return
	}
	l.segs = append(l.segs, segment{role: role, style: style, text: s, link: link})
}

func (l *line) width() int {
	n := 0
	for _, s := range l.segs {
		n += displayWidth(s.text)
	}
	return n
}

// reset keeps the segment array for the next row.
func (l *line) reset() { l.segs = l.segs[:0] }

// emitter streams rows through one reusable byte buffer. On a 100k-entry
// directory this keeps allocations proportional to the row, not the listing.
type emitter struct {
	w   io.Writer
	st  *theme.Style
	buf []byte
}

func newEmitter(w io.Writer, st *theme.Style) *emitter {
	return &emitter{w: w, st: st, buf: make([]byte, 0, 512)}
}

func (e *emitter) emit(l *line) error {
	e.buf = e.buf[:0]
	for _, s := range l.segs {
		if s.link != "" {
			e.buf = append(e.buf, "\x1b]8;;"...)
			e.buf = append(e.buf, s.link...)
			e.buf = append(e.buf, "\x1b\\"...)
		}
		if p := s.style; p != "" {
			e.buf = append(e.buf, p...)
			e.buf = append(e.buf, s.text...)
			e.buf = append(e.buf, "\x1b[0m"...)
		} else if p := e.st.Prefix(s.role); p != "" {
			e.buf = append(e.buf, p...)
			e.buf = append(e.buf, s.text...)
			e.buf = append(e.buf, "\x1b[0m"...)
		} else {
			e.buf = append(e.buf, s.text...)
		}
		if s.link != "" {
			e.buf = append(e.buf, "\x1b]8;;\x1b\\"...)
		}
	}
	for len(e.buf) > 0 && e.buf[len(e.buf)-1] == ' ' {
		e.buf = e.buf[:len(e.buf)-1]
	}
	e.buf = append(e.buf, '\n')
	_, err := e.w.Write(e.buf)
	return err
}

// Thin aliases keep the renderer's hot path readable while the actual
// measurement lives in internal/text, shared with the explorer.
func displayWidth(s string) int           { return text.Width(s) }
func truncate(s string, w int) string     { return text.Truncate(s, w) }
func truncateLeft(s string, w int) string { return text.TruncateLeft(s, w) }
func spaces(n int) string                 { return text.Spaces(n) }
func padLeft(s string, w int) string      { return text.PadLeft(s, w) }
func padRight(s string, w int) string     { return text.PadRight(s, w) }

// nameModeNeeds reports whether short layouts need mode bits to color names.
// Executable names are only recognizable from their mode, and an uncolored
// listing cannot show the distinction. Scanners already stat entries to
// resolve links, so this marks those bits rather than adding syscalls.
func nameModeNeeds(o Options) entry.Needs {
	if o.style().Profile() == theme.NoColor {
		return 0
	}
	return entry.NeedMode
}

// nameRole chooses the color role for a file name.
func nameRole(e *entry.Entry) theme.Role {
	if e.Deleted {
		return theme.RoleGitDeleted
	}
	switch e.Kind {
	case entry.KindDir:
		return theme.RoleDirType
	case entry.KindSymlink, entry.KindExternalSymlink:
		return theme.RoleSymlink
	case entry.KindBrokenSymlink:
		return theme.RoleBroken
	case entry.KindFIFO:
		return theme.RoleFIFO
	case entry.KindSocket:
		return theme.RoleSocket
	case entry.KindDevice, entry.KindCharDevice:
		return theme.RoleDevice
	}
	if e.Has&entry.NeedMode != 0 && e.Meta.Mode&0o111 != 0 {
		return theme.RoleExec
	}
	if isBackupName(e.Name) {
		return theme.RoleMuted
	}
	if t, ok := filetype.Lookup(e.Name); ok {
		return categoryRole(t.Category)
	}
	return theme.RoleFile
}

func categoryRole(c filetype.Category) theme.Role {
	switch c {
	case filetype.Code:
		return theme.RoleCode
	case filetype.Config, filetype.Lock:
		return theme.RoleConfig
	case filetype.Archive:
		return theme.RoleArchive
	case filetype.Image, filetype.Audio, filetype.Video, filetype.Font:
		return theme.RoleMedia
	case filetype.PDF, filetype.Doc, filetype.Sheet, filetype.Slides:
		return theme.RoleDocument
	case filetype.Binary:
		return theme.RoleBinary
	default:
		return theme.RoleFile
	}
}

func isBackupName(name string) bool {
	l := strings.ToLower(name)
	if strings.HasSuffix(l, "~") {
		return true
	}
	for _, suffix := range []string{".bak", ".tmp", ".old", ".orig", ".swp", ".swo", ".save"} {
		if strings.HasSuffix(l, suffix) {
			return true
		}
	}
	return false
}

// label is the display name. suffix appends ls -F style type markers; callers
// decide when they are wanted (auto, --classify, or --no-classify).
func label(e *entry.Entry, suffix bool) string {
	name := e.Name
	if !suffix {
		return name
	}
	switch e.Kind {
	case entry.KindDir:
		return name + "/"
	case entry.KindSymlink, entry.KindExternalSymlink:
		return name + "@"
	case entry.KindBrokenSymlink:
		return name + "@"
	case entry.KindSocket:
		return name + "="
	case entry.KindFIFO:
		return name + "|"
	}
	return name
}

// nameLook returns the role and optional raw SGR prefix for a name. When
// LS_COLORS is active and classifies the entry, its prefix replaces the theme
// role; otherwise the theme role is used.
func nameLook(e *entry.Entry, o Options) (theme.Role, string) {
	if o.LSColors != nil {
		if s, ok := o.LSColors.Lookup(e); ok {
			return noRole, s
		}
	}
	return nameRole(e), ""
}

// addName appends icon + (possibly truncated) name and reports the width added.
func addName(l *line, e *entry.Entry, st *theme.Style, budget int, suffix bool, o Options) int {
	w := 0
	role, style := nameLook(e, o)
	if st.Icons() {
		ic := icons.For(e.Kind, e.Name) + " "
		l.addStyled(style, role, ic, "")
		w += displayWidth(ic)
		budget -= displayWidth(ic)
	}
	name := truncate(label(e, suffix), budget)
	name = quoteName(name, o.QuotingStyle)
	link := o.linkFor(e)
	l.addStyled(style, role, name, link)
	return w + displayWidth(name)
}

// quoteName applies quoting to s according to style. Literal returns s
// unchanged.
func quoteName(s string, style QuotingStyle) string {
	switch style {
	case QuoteLiteral:
		return s
	case QuoteShell:
		return shellQuote(s)
	case QuoteShellEscape:
		return "'" + shellQuote(s) + "'"
	case QuoteCEscape:
		return cQuote(s)
	case QuoteEscape:
		return escapeQuote(s)
	}
	return s
}

// shellQuote returns s quoted for a POSIX shell. If s contains no special
// characters, it is returned unchanged; otherwise it is wrapped in single
// quotes with embedded single quotes escaped.
func shellQuote(s string) string {
	needsQuote := false
	for _, r := range s {
		if !isShellSafe(r) {
			needsQuote = true
			break
		}
	}
	if !needsQuote {
		return s
	}
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if r == '\'' {
			b.WriteString("'\\''")
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func isShellSafe(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
	case r >= 'A' && r <= 'Z':
	case r >= '0' && r <= '9':
	case r == '_' || r == '-' || r == '.' || r == '/' || r == '@' || r == ',' || r == ':':
	default:
		return false
	}
	return true
}

// cQuote returns s quoted as a C string literal (including surrounding
// double quotes). Non-printable and special characters are escaped.
func cQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		case '\r':
			b.WriteString("\\r")
		default:
			if r < 32 || r > 126 {
				fmt.Fprintf(&b, "\\x%02x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// escapeQuote returns s with non-printable characters escaped using
// backslash notation, without surrounding quotes.
func escapeQuote(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString("\\n")
		case '\t':
			b.WriteString("\\t")
		case '\r':
			b.WriteString("\\r")
		case '\\':
			b.WriteString("\\\\")
		default:
			if r < 32 || r > 126 {
				fmt.Fprintf(&b, "\\x%02x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// classifySuffix resolves the tri-state -F flag. Auto preserves the historic
// behavior: suffixes appear when icons are unavailable.
func (o Options) classifySuffix(st *theme.Style) bool {
	switch o.Classify {
	case theme.Always:
		return true
	case theme.Never:
		return false
	default:
		return !st.Icons()
	}
}

// linkFor builds the file:// target for a name. OSC 8 hyperlinks are opt-in
// and resolved by the CLI; an empty Root (tests, direct callers) disables them.
func (o Options) linkFor(e *entry.Entry) string {
	if !o.Hyperlink || o.Root == "" || e.Rel == "" || e.Deleted {
		return ""
	}
	abs := filepath.Join(o.Root, filepath.FromSlash(e.Rel))
	u := url.URL{Scheme: "file", Path: abs}
	return u.String()
}
