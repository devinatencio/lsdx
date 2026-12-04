package render

import (
	"strconv"

	"github.com/devinatencio/lsdx/internal/entry"
	"github.com/devinatencio/lsdx/internal/gitx"
	"github.com/devinatencio/lsdx/internal/theme"
)

// gitMarkerWidth is fixed whether the state is clean or dirty, so names never
// move when a file becomes modified.
const gitMarkerWidth = 2

func gitRole(s gitx.State) theme.Role {
	switch s {
	case gitx.Modified, gitx.Renamed:
		return theme.RoleGitModified
	case gitx.Untracked:
		return theme.RoleGitUntracked
	case gitx.Deleted, gitx.Conflict:
		return theme.RoleGitDeleted
	default:
		return theme.RoleGitClean
	}
}

// addGitMarker writes the one-cell status followed by a space and reports the
// columns used (0 when git integration is off).
func addGitMarker(ln *line, e *entry.Entry, o Options) int {
	if o.Git == nil {
		return 0
	}
	st := o.Git.State(e)
	ln.add(gitRole(st), st.Symbol()+" ")
	return gitMarkerWidth
}

// repoLine is the branch/ahead-behind line shown above a listing.
func repoLine(o Options) *line {
	if o.Git == nil || o.Git.Repo.Root == "" {
		return nil
	}
	r := o.Git.Repo
	name := r.Branch
	if r.Detached() {
		if len(r.Head) >= 7 {
			name = "detached@" + r.Head[:7]
		} else {
			name = "detached HEAD"
		}
	}
	l := &line{}
	l.add(theme.RoleHeader, name)
	if r.Upstream != "" {
		l.add(theme.RoleMuted, " → "+r.Upstream)
	}
	if r.Ahead > 0 {
		l.add(noRole, " ")
		l.add(theme.RoleGitModified, "↑"+strconv.Itoa(r.Ahead))
	}
	if r.Behind > 0 {
		l.add(noRole, " ")
		l.add(theme.RoleGitModified, "↓"+strconv.Itoa(r.Behind))
	}
	return l
}

func emitRepoHeader(em *emitter, o Options) error {
	l := repoLine(o)
	if l == nil {
		return nil
	}
	if err := em.emit(l); err != nil {
		return err
	}
	return em.emit(&line{})
}
