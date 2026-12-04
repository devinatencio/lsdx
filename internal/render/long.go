package render

import (
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/theme"
	"github.com/devinatencio/lsdx/internal/userlook"
	"github.com/devinatencio/lsdx/pkg/humanize"
)

func init() {
	needs := func(o Options) entry.Needs {
		n := entry.NeedSize | entry.NeedMode | entry.NeedMtime | entry.NeedOwner | entry.NeedLink
		if o.Blocks {
			n |= entry.NeedBlocks
		}
		return n
	}
	Register(Renderer{
		Name:  "long",
		Needs: needs,
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderLong(w, snap, o, false)
		},
	})
	Register(Renderer{
		Name:  "smart",
		Needs: needs,
		Render: func(w io.Writer, snap *entry.Snapshot, o Options) error {
			return renderLong(w, snap, o, true)
		},
	})
}

type longCols struct {
	modeW, ownerW, groupW, sizeW, dateW int
	inodeW, linksW, blocksW             int
	barW                                int
	owner, group, date                  bool
	inode, links, blocks                bool
}

func (c longCols) width() int {
	n := 0
	if c.inode {
		n += c.inodeW + 1
	}
	if c.blocks {
		n += c.blocksW + 1
	}
	n += c.modeW + 1
	if c.links {
		n += c.linksW + 1
	}
	n += c.sizeW + 1
	if c.barW > 0 {
		n += c.barW + 1
	}
	if c.date {
		n += c.dateW + 1
	}
	if c.owner {
		n += c.ownerW + 1
	}
	if c.group {
		n += c.groupW + 1
	}
	return n
}

// computeLong sizes the columns from the data, then drops optional columns if
// the terminal cannot fit them. Names keep at least 10 cells before the
// renderer truncates.
func computeLong(snap *entry.Snapshot, o Options) longCols {
	if o.FixedLong {
		c := longCols{
			modeW: 10, ownerW: 12, groupW: 12, sizeW: 6,
			owner: !o.HideOwner, group: !o.HideOwner, date: true,
		}
		c.dateW = displayWidth(o.TimeStyle.Format(o.now(), o.now()))
		if c.dateW < 4 {
			c.dateW = 4
		}
		return c
	}
	c := longCols{
		modeW: 10, sizeW: 4, dateW: 12,
		owner: !o.HideOwner, group: !o.HideOwner, date: true,
		inode: o.Inode, links: o.Links, blocks: o.Blocks,
	}
	if o.Bars && o.Width > sizeBarMinWidth {
		c.barW = sizeBarWidth
	}
	if c.date {
		c.dateW = 1
	}
	if c.inode {
		c.inodeW = 1
	}
	if c.links {
		c.linksW = 1
	}
	if c.blocks {
		c.blocksW = 1
	}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Has&entry.NeedSize != 0 {
			s := sizeOf(e)
			if o.SizeBlock > 0 || o.SizeSI {
				s = sizeBlock(e, o)
			}
			if e.Kind == entry.KindDir {
				s = "-"
			}
			if n := displayWidth(s); n > c.sizeW {
				c.sizeW = n
			}
		}
		if c.date {
			if n := displayWidth(stampOf(e, o)); n > c.dateW {
				c.dateW = n
			}
		}
		if c.inode {
			if n := displayWidth(inodeOf(e)); n > c.inodeW {
				c.inodeW = n
			}
		}
		if c.links {
			if n := displayWidth(linksOf(e)); n > c.linksW {
				c.linksW = n
			}
		}
		if c.blocks {
			if n := displayWidth(blocksOf(e)); n > c.blocksW {
				c.blocksW = n
			}
		}
	}
	iconW := 0
	if o.style().Icons() {
		iconW = 2
	}
	const nameMin = 10

	// Decide whether owner/group can exist at all using one-cell placeholders.
	// If not, they are dropped before any directory-service lookup happens.
	if o.Width > 0 && (c.owner || c.group) {
		pre := c
		pre.ownerW, pre.groupW = 1, 1
		dropOptionalColumns(&pre, iconW, nameMin, o.Width)
		c.owner, c.group, c.date = pre.owner, pre.group, pre.date
	}

	if c.owner || c.group {
		if o.NumericOwner {
			for i := range snap.Entries {
				e := &snap.Entries[i]
				if e.Has&entry.NeedOwner == 0 {
					continue
				}
				if c.owner {
					if n := displayWidth(strconv.FormatUint(uint64(e.Meta.UID), 10)); n > c.ownerW {
						c.ownerW = n
					}
				}
				if c.group {
					if n := displayWidth(strconv.FormatUint(uint64(e.Meta.GID), 10)); n > c.groupW {
						c.groupW = n
					}
				}
			}
		} else {
			if o.UserName == nil && o.GroupName == nil {
				prefetchOwners(snap, c.owner, c.group)
			}
			for i := range snap.Entries {
				e := &snap.Entries[i]
				if e.Has&entry.NeedOwner == 0 {
					continue
				}
				if c.owner {
					if n := displayWidth(o.userName(e.Meta.UID)); n > c.ownerW {
						c.ownerW = n
					}
				}
				if c.group {
					if n := displayWidth(o.groupName(e.Meta.GID)); n > c.groupW {
						c.groupW = n
					}
				}
			}
		}
		if c.ownerW > 12 {
			c.ownerW = 12
		}
		if c.groupW > 12 {
			c.groupW = 12
		}
		if c.ownerW == 0 {
			c.ownerW = 1
		}
		if c.groupW == 0 {
			c.groupW = 1
		}
	}

	if o.Width > 0 {
		dropOptionalColumns(&c, iconW, nameMin, o.Width)
	}
	return c
}

func dropOptionalColumns(c *longCols, iconW, nameMin, width int) {
	for c.width()+iconW+nameMin > width {
		switch {
		case c.barW > 0:
			c.barW = 0
		case c.group:
			c.group = false
		case c.owner:
			c.owner = false
		case c.date:
			c.date = false
		default:
			return
		}
	}
}

// prefetchOwners resolves distinct IDs concurrently so rendering never waits
// on them one at a time. It is skipped for numeric output and injected lookups.
func prefetchOwners(snap *entry.Snapshot, wantUsers, wantGroups bool) {
	users := map[uint32]struct{}{}
	groups := map[uint32]struct{}{}
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Has&entry.NeedOwner == 0 {
			continue
		}
		if wantUsers {
			users[e.Meta.UID] = struct{}{}
		}
		if wantGroups {
			groups[e.Meta.GID] = struct{}{}
		}
	}
	u := make([]uint32, 0, len(users))
	for id := range users {
		u = append(u, id)
	}
	g := make([]uint32, 0, len(groups))
	for id := range groups {
		g = append(g, id)
	}
	userlook.Prefetch(u, g, 8)
}

const (
	sizeBarWidth    = 6
	sizeBarMinWidth = 80      // below this, bars cost more than they communicate
	sizeColorFloor  = 1 << 20 // 1 MiB
	sizeWarmRatio   = 0.15
	sizeHotRatio    = 0.50
)

func maxFileSize(snap *entry.Snapshot) int64 {
	var max int64
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.Kind == entry.KindFile && !e.Deleted && e.Has&entry.NeedSize != 0 && e.Meta.Size > max {
			max = e.Meta.Size
		}
	}
	return max
}

func sizeHeatRole(e *entry.Entry, max int64) theme.Role {
	if e.Kind != entry.KindFile || e.Deleted || max <= 0 || e.Meta.Size < sizeColorFloor {
		return theme.RoleSize
	}
	ratio := float64(e.Meta.Size) / float64(max)
	switch {
	case ratio >= sizeHotRatio:
		return theme.RoleSizeHot
	case ratio >= sizeWarmRatio:
		return theme.RoleSizeWarm
	default:
		return theme.RoleSize
	}
}

func (o Options) sizeTextRole(e *entry.Entry, max int64) theme.Role {
	if !o.SizeColor {
		// Keep sizes readable but unheated; --size-color opts into the gradient.
		return theme.RoleSize
	}
	return sizeHeatRole(e, max)
}

func addSizeBar(ln *line, e *entry.Entry, max int64, width int, o Options) {
	if e.Kind != entry.KindFile || e.Deleted || e.Meta.Size <= 0 || max <= 0 {
		ln.add(noRole, spaces(width))
		return
	}
	filled := int(float64(e.Meta.Size)/float64(max)*float64(width) + 0.5)
	if filled < 1 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	role := sizeHeatRole(e, max)
	if role == theme.RoleSize {
		role = theme.RoleMuted
	}
	ln.add(role, strings.Repeat("█", filled)+strings.Repeat("░", width-filled))
}

func (o Options) userName(uid uint32) string {
	if o.UserName != nil {
		return o.UserName(uid)
	}
	return DefaultUserName(uid)
}

func (o Options) groupName(gid uint32) string {
	if o.GroupName != nil {
		return o.GroupName(gid)
	}
	return DefaultGroupName(gid)
}

func renderLong(w io.Writer, snap *entry.Snapshot, o Options, withDesc bool) error {
	st := o.style()
	cols := computeLong(snap, o)
	em := newEmitter(w, st)
	if err := emitRepoHeader(em, o); err != nil {
		return err
	}
	if o.Total {
		tl := &line{}
		tl.add(theme.RoleMuted, "total ")
		tl.add(theme.RoleSize, humanize.Bytes(snap.ApparentSize()))
		if err := em.emit(tl); err != nil {
			return err
		}
	}
	ln := &line{}
	maxSize := maxFileSize(snap)

	// The smart layout reserves a name column and a description column so that
	// the badges line up. Both shrink (and the description can disappear)
	// before the name is cut to nothing.
	iconW := 0
	if st.Icons() {
		iconW = 2
	}
	nameCol, descW := 0, 0
	if withDesc {
		for i := range snap.Entries {
			e := &snap.Entries[i]
			if n := iconW + displayWidth(quoteName(label(e, false), o.QuotingStyle)); n > nameCol {
				nameCol = n
			}
			if n := displayWidth(descriptionOf(e, o)); n > descW {
				descW = n
			}
		}
		if nameCol > 40 {
			nameCol = 40
		}
		if descW > 28 {
			descW = 28
		}
		if o.Width > 0 {
			fixed := cols.width() + 1
			if o.Git != nil {
				fixed += gitMarkerWidth
			}
			for descW > 0 && fixed+nameCol+2+descW > o.Width {
				if nameCol > 8 {
					nameCol--
					continue
				}
				descW--
			}
			if descW < 0 {
				descW = 0
			}
		}
	}

	for i := range snap.Entries {
		e := &snap.Entries[i]
		ln.reset()
		if cols.inode {
			ln.add(o.metaRole(theme.RoleMuted), padLeft(inodeOf(e), cols.inodeW))
			ln.add(noRole, " ")
		}
		if cols.blocks {
			ln.add(o.metaRole(theme.RoleMuted), padLeft(blocksOf(e), cols.blocksW))
			ln.add(noRole, " ")
		}
		addMode(ln, e, o)
		ln.add(noRole, " ")
		if cols.links {
			ln.add(o.metaRole(theme.RoleMuted), padLeft(linksOf(e), cols.linksW))
			ln.add(noRole, " ")
		}
		if cols.owner {
			ln.add(o.metaRole(theme.RoleOwner), padRight(truncate(ownerOf(e, o), cols.ownerW), cols.ownerW))
			ln.add(noRole, " ")
		}
		if cols.group {
			ln.add(o.metaRole(theme.RoleOwner), padRight(truncate(groupOf(e, o), cols.groupW), cols.groupW))
			ln.add(noRole, " ")
		}
		if cols.barW > 0 {
			addSizeBar(ln, e, maxSize, cols.barW, o)
			ln.add(noRole, " ")
		}
		sz := sizeOf(e)
		if o.SizeBlock > 0 || o.SizeSI {
			sz = sizeBlock(e, o)
		}
		ln.add(sizeRoleFor(sz, o.sizeTextRole(e, maxSize)), padLeft(sz, cols.sizeW))
		ln.add(noRole, " ")
		if cols.date {
			ln.add(o.metaRole(theme.RoleDate), padLeft(stampOf(e, o), cols.dateW))
			ln.add(noRole, " ")
		}
		addGitMarker(ln, e, o)
		warn := riskMarker(e)
		warnW := displayWidth(warn)

		budget := 0
		if o.Width > 0 {
			budget = o.Width - ln.width() - warnW
			if withDesc && budget > nameCol {
				budget = nameCol
			}
			if budget < 1 {
				budget = 1
			}
		}
		added := addName(ln, e, st, budget, false, o)
		if withDesc && descW > 0 {
			if desc := descriptionOf(e, o); desc != "" {
				pad := nameCol - added + 2
				if pad < 2 {
					pad = 2
				}
				desc = truncate(desc, descW)
				if o.Width == 0 || ln.width()+pad+displayWidth(desc) <= o.Width {
					ln.add(noRole, spaces(pad))
					ln.add(theme.RoleMuted, desc)
					ln.add(noRole, spaces(max(0, descW-displayWidth(desc))))
				}
			}
		}
		addTarget(ln, e, o, st)
		if warn != "" && (o.Width == 0 || ln.width()+warnW <= o.Width) {
			ln.add(theme.RoleWarn, warn)
		}
		if err := em.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

const ghostMode = "   deleted"

func addMode(ln *line, e *entry.Entry, o Options) {
	switch {
	case e.Deleted:
		ln.add(theme.RoleMuted, ghostMode)
	case e.Has&entry.NeedMode != 0:
		s := ModeString(e.Meta.Mode)
		if len(s) != 10 {
			ln.add(o.metaRole(theme.RolePerm), s)
			return
		}
		roles := modeRoles(e, s, o.metaRole(theme.RolePerm))
		for i := 0; i < len(s); i++ {
			ln.add(roles[i], s[i:i+1])
		}
	default:
		ln.add(theme.RoleMuted, "??????????")
	}
}

// modeRoles keeps the permission string readable instead of painting it one
// color: type by kind, execute bits green, group/other write and special bits
// warm, and placeholder dashes muted. Read bits use base, which is the normal
// perm role or the body-text role under meta_color: text.
func modeRoles(e *entry.Entry, s string, base theme.Role) []theme.Role {
	roles := make([]theme.Role, len(s))
	for i := range roles {
		roles[i] = base
	}
	if len(s) != 10 {
		return roles
	}
	switch s[0] {
	case 'd':
		roles[0] = theme.RoleDirType
	case 'l':
		roles[0] = theme.RoleSymlink
	case 's':
		roles[0] = theme.RoleSocket
	case 'p':
		roles[0] = theme.RoleFIFO
	case 'b', 'c':
		roles[0] = theme.RoleDevice
	default:
		roles[0] = theme.RoleMuted
	}
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '-':
			roles[i] = theme.RoleMuted
		case s[i] == 's' || s[i] == 'S' || s[i] == 't' || s[i] == 'T':
			roles[i] = theme.RoleWarn
		case s[i] == 'x':
			if e.Kind == entry.KindDir {
				roles[i] = theme.RoleDir
			} else {
				roles[i] = theme.RoleExec
			}
		case s[i] == 'w' && (i == 5 || i == 8):
			roles[i] = theme.RoleWarn
		}
	}
	return roles
}

// sizeRoleFor keeps real sizes in their accent but lets placeholders ("-",
// "?", "…") recede into the muted role, so directory rows do not compete with
// file sizes for attention.
func sizeRoleFor(text string, role theme.Role) theme.Role {
	switch text {
	case "-", "?", "…":
		return theme.RoleMuted
	}
	return role
}

func sizeOf(e *entry.Entry) string {
	if e.Deleted || e.Kind == entry.KindDir {
		// A directory's own inode size is meaningless as content size. Recursive
		// totals are available with --tree --sizes, --visual or --heatmap; long
		// stays shallow.
		return "-"
	}
	if e.Has&entry.NeedSize == 0 {
		return "?"
	}
	return humanize.Bytes(e.Size())
}

// sizeBlock formats e's size in units of o.SizeBlock bytes, or human-readable
// when o.SizeBlock is 0. When o.SizeSI is set, decimal (SI) units are used.
func sizeBlock(e *entry.Entry, o Options) string {
	if e.Deleted || e.Kind == entry.KindDir {
		return "-"
	}
	if e.Has&entry.NeedSize == 0 {
		return "?"
	}
	if o.SizeSI {
		return humanize.BytesSI(e.Size())
	}
	return humanize.BytesBlock(e.Size(), o.SizeBlock)
}

func ownerOf(e *entry.Entry, o Options) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedOwner == 0 {
		return "?"
	}
	if o.NumericOwner {
		return strconv.FormatUint(uint64(e.Meta.UID), 10)
	}
	return o.userName(e.Meta.UID)
}

func groupOf(e *entry.Entry, o Options) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedOwner == 0 {
		return "?"
	}
	if o.NumericOwner {
		return strconv.FormatUint(uint64(e.Meta.GID), 10)
	}
	return o.groupName(e.Meta.GID)
}

// descriptionOf selects the smart badge for an entry: MIME when requested,
// otherwise the human description from detection.
func descriptionOf(e *entry.Entry, o Options) string {
	if e.Kind == entry.KindDir {
		return ""
	}
	info, ok := o.Detect[e.Rel]
	if !ok {
		return ""
	}
	if o.Mime && info.MIME != "" {
		return info.MIME
	}
	if info.Description != "" {
		return info.Description
	}
	return info.Language
}

// riskMarker flags group/other write and setuid/setgid/sticky modes. It is a
// plain glyph so the warning survives --color=never.
func riskMarker(e *entry.Entry) string {
	if e.Deleted || e.Has&entry.NeedMode == 0 {
		return ""
	}
	// Symlink permission bits are meaningless (and normally 0777).
	if e.Kind != entry.KindFile && e.Kind != entry.KindDir {
		return ""
	}
	if e.Meta.Mode&0o022 != 0 || e.Meta.Mode&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
		return " ⚠"
	}
	return ""
}

func stampOf(e *entry.Entry, o Options) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedMtime == 0 {
		return "?"
	}
	t := e.Meta.ModTime
	switch o.TimeField {
	case TimeAccessTime:
		t = entry.FallbackTime(e.Meta.Atime, e.Meta.ModTime)
	case TimeChangeTime:
		t = entry.FallbackTime(e.Meta.Ctime, e.Meta.ModTime)
	case TimeBirthTime:
		t = entry.FallbackTime(e.Meta.BirthTime, e.Meta.ModTime)
	}
	return o.TimeStyle.Format(t, o.now())
}

func inodeOf(e *entry.Entry) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedOwner == 0 {
		return "?"
	}
	return strconv.FormatUint(e.Meta.Ino, 10)
}

func linksOf(e *entry.Entry) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedOwner == 0 {
		return "?"
	}
	return strconv.FormatUint(uint64(e.Meta.Nlink), 10)
}

func blocksOf(e *entry.Entry) string {
	if e.Deleted {
		return "-"
	}
	if e.Has&entry.NeedBlocks == 0 || e.Meta.Blocks < 0 {
		return "?"
	}
	return strconv.FormatInt(e.Meta.Blocks, 10)
}

// addTarget appends " → target" for links, truncated to the remaining width.
func addTarget(ln *line, e *entry.Entry, o Options, st *theme.Style) {
	if e.Has&entry.NeedLink == 0 || e.Meta.LinkTo == "" {
		return
	}
	role := theme.RoleMuted
	if e.Kind == entry.KindBrokenSymlink {
		role = theme.RoleBroken
	}
	target := e.Meta.LinkTo
	if o.Width > 0 {
		remain := o.Width - ln.width() - 3
		if remain >= 2 {
			target = truncate(target, remain)
		} else {
			return
		}
	}
	ln.add(role, " → ")
	ln.add(role, target)
}
