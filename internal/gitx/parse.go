package gitx

import (
	"fmt"
	"strconv"
	"strings"
)

// Code is one `git status --porcelain=v2` entry. X is the index state, Y the
// worktree state; both use git's letters ('.' means unchanged).
type Code struct {
	X, Y      byte
	Untracked bool
	Ignored   bool
	Unmerged  bool
}

// IsDeleted reports a removal in the index or the worktree.
func (c Code) IsDeleted() bool { return c.X == 'D' || c.Y == 'D' }

// State collapses porcelain codes into the one symbol a listing shows.
// The numeric order is the aggregation priority used for directories.
type State uint8

const (
	Clean State = iota
	Staged
	Untracked
	Renamed
	Modified
	Deleted
	Conflict
)

// Symbol is the single-cell marker used in listings.
func (s State) Symbol() string {
	switch s {
	case Staged:
		return "▲"
	case Untracked:
		return "+"
	case Renamed:
		return "»"
	case Modified:
		return "●"
	case Deleted:
		return "-"
	case Conflict:
		return "!"
	default:
		return "✓"
	}
}

// String is the stable word used in JSON output.
func (s State) String() string {
	switch s {
	case Staged:
		return "staged"
	case Untracked:
		return "untracked"
	case Renamed:
		return "renamed"
	case Modified:
		return "modified"
	case Deleted:
		return "deleted"
	case Conflict:
		return "conflict"
	default:
		return "clean"
	}
}

// State maps a porcelain code to a display state. Worktree changes win over
// index-only changes; conflicts and deletions win over everything else.
func (c Code) State() State {
	switch {
	case c.Unmerged:
		return Conflict
	case c.Untracked:
		return Untracked
	case c.IsDeleted():
		return Deleted
	case c.X == 'R' || c.Y == 'R':
		return Renamed
	case c.Y != '.' && c.Y != 0:
		return Modified
	case c.X != '.' && c.X != 0:
		return Staged
	default:
		return Clean
	}
}

func worse(a, b State) State {
	if a > b {
		return a
	}
	return b
}

// Repo describes the repository and where the listing sits inside it.
type Repo struct {
	Root     string // absolute toplevel
	Prefix   string // path from root to the listed directory, "" at root
	Branch   string
	Upstream string
	Head     string // commit id, useful when detached
	Ahead    int
	Behind   int
}

// Detached reports whether HEAD is not on a branch.
func (r Repo) Detached() bool {
	return r.Branch == "" || r.Branch == "(detached)"
}

// Result is one status collection for a repository, plus the perspective of
// the directory that was listed.
type Result struct {
	Repo   Repo
	Status map[string]Code // keyed by repo-relative slash path
}

// repoInfo is the subset parsed from status headers.
type repoInfo struct {
	branch, upstream, head string
	ahead, behind          int
}

// parseStatus parses `git status --porcelain=v2 -z --branch` output. Records
// are NUL-terminated (including headers), and renamed entries carry the
// original path in the following NUL field.
func parseStatus(data []byte) (repoInfo, map[string]Code, error) {
	var info repoInfo
	statuses := map[string]Code{}

	fields := splitNUL(data)
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			parseHeader(rec, &info)
		case '1':
			parts := strings.SplitN(rec, " ", 9)
			if len(parts) != 9 {
				return info, nil, fmt.Errorf("malformed type-1 status record %q", rec)
			}
			code := codeFromXY(parts[1])
			statuses[parts[8]] = code
		case '2':
			parts := strings.SplitN(rec, " ", 10)
			if len(parts) != 10 {
				return info, nil, fmt.Errorf("malformed type-2 status record %q", rec)
			}
			code := codeFromXY(parts[1])
			code.X = 'R' // rename or copy; v2 does not distinguish in the code
			statuses[parts[9]] = code
			i++ // original path is the next NUL field
		case 'u':
			parts := strings.SplitN(rec, " ", 11)
			if len(parts) != 11 {
				return info, nil, fmt.Errorf("malformed unmerged status record %q", rec)
			}
			code := codeFromXY(parts[1])
			code.Unmerged = true
			statuses[parts[10]] = code
		case '?':
			statuses[rec[2:]] = Code{Untracked: true}
		case '!':
			statuses[rec[2:]] = Code{Ignored: true}
		default:
			// Future record types are ignored rather than failing the listing.
		}
	}
	return info, statuses, nil
}

func parseHeader(rec string, info *repoInfo) {
	body := strings.TrimPrefix(rec, "# ")
	key, val, ok := strings.Cut(body, " ")
	if !ok {
		return
	}
	switch key {
	case "branch.head":
		info.branch = val
	case "branch.upstream":
		info.upstream = val
	case "branch.oid":
		info.head = val
	case "branch.ab":
		// "+N -M"
		f := strings.Fields(val)
		if len(f) == 2 {
			info.ahead = atoiSigned(f[0])
			info.behind = atoiSigned(f[1])
		}
	}
}

func atoiSigned(s string) int {
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		n, err := strconv.Atoi(s[1:])
		if err != nil {
			return 0
		}
		return n
	}
	n, _ := strconv.Atoi(s)
	return n
}

func codeFromXY(xy string) Code {
	if len(xy) != 2 {
		return Code{X: '.', Y: '.'}
	}
	return Code{X: xy[0], Y: xy[1]}
}

// splitNUL splits NUL-terminated records, dropping the trailing empty field.
func splitNUL(data []byte) []string {
	s := string(data)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\x00")
	if n := len(parts); n > 0 && parts[n-1] == "" {
		parts = parts[:n-1]
	}
	return parts
}
