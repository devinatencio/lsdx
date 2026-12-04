package entry

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// SortKey is the primary ordering field.
type SortKey uint8

const (
	SortName SortKey = iota
	SortSize
	SortTime
	SortType
	SortExt
	SortNone
	SortCtime
	SortBirthtime
	SortAtime
)

var sortKeys = map[string]SortKey{
	"name":      SortName,
	"size":      SortSize,
	"time":      SortTime,
	"date":      SortTime,
	"mtime":     SortTime,
	"ctime":     SortCtime,
	"changed":   SortCtime,
	"birthtime": SortBirthtime,
	"birth":     SortBirthtime,
	"created":   SortBirthtime,
	"atime":     SortAtime,
	"access":    SortAtime,
	"type":      SortType,
	"ext":       SortExt,
	"none":      SortNone,
	"raw":       SortNone,
}

// ParseSortKey accepts the spelling used on the command line.
func ParseSortKey(s string) (SortKey, error) {
	k, ok := sortKeys[strings.ToLower(strings.TrimSpace(s))]
	if !ok {
		return SortName, fmt.Errorf("unknown sort key %q (want name, size, time, ctime, birthtime, type, ext, none)", s)
	}
	return k, nil
}

// ParseSortKeys parses a comma-separated key list: "type,name". The first key
// is primary; every key after it breaks ties. Duplicate keys are harmless.
func ParseSortKeys(s string) ([]SortKey, error) {
	parts := strings.Split(s, ",")
	keys := make([]SortKey, 0, len(parts))
	for _, p := range parts {
		k, err := ParseSortKey(p)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("sort needs at least one key")
	}
	return keys, nil
}

func (k SortKey) String() string {
	switch k {
	case SortSize:
		return "size"
	case SortTime:
		return "time"
	case SortCtime:
		return "ctime"
	case SortBirthtime:
		return "birthtime"
	case SortAtime:
		return "atime"
	case SortType:
		return "type"
	case SortExt:
		return "ext"
	case SortNone:
		return "none"
	default:
		return "name"
	}
}

// Sort describes a total ordering. Ties are always broken by name, so output
// is deterministic no matter how the underlying filesystem returns rows.
// Key is the primary sort key; Keys overrides it when set for multi-key sorts.
type Sort struct {
	Key       SortKey
	Keys      []SortKey
	Reverse   bool
	DirsFirst bool
}

// SortEntries orders es in place.
func SortEntries(es []Entry, so Sort) {
	if len(es) < 2 {
		return
	}
	if so.Key == SortNone && len(so.Keys) == 0 && !so.DirsFirst {
		if so.Reverse {
			for i, j := 0, len(es)-1; i < j; i, j = i+1, j-1 {
				es[i], es[j] = es[j], es[i]
			}
		}
		return
	}
	sort.SliceStable(es, func(i, j int) bool { return less(&es[i], &es[j], so) })
}

// Less exposes the total order so other packages can sort synthesized rows
// (git ghosts, explorer inserts) exactly like the scanner does.
func Less(a, b *Entry, so Sort) bool { return less(a, b, so) }

func less(a, b *Entry, so Sort) bool {
	if so.DirsFirst {
		ad, bd := a.Kind == KindDir, b.Kind == KindDir
		if ad != bd {
			if so.Reverse {
				return bd // directories last when the whole order is reversed
			}
			return ad
		}
	}
	if len(so.Keys) == 0 {
		if so.Key == SortNone {
			return false
		}
		if c := comparePrimary(a, b, so.Key); c != 0 {
			if so.Reverse {
				return c > 0
			}
			return c < 0
		}
		return compareAndReverse(a, b, so.Reverse)
	}
	var c int
	for _, k := range so.Keys {
		if k == SortNone {
			continue
		}
		c = comparePrimary(a, b, k)
		if c != 0 {
			break
		}
	}
	if c == 0 {
		c = compareNames(a.Name, b.Name)
	}
	if so.Reverse {
		return c > 0
	}
	return c < 0
}

// compareAndReverse applies the name tiebreak for the single-key path.
func compareAndReverse(a, b *Entry, reverse bool) bool {
	c := compareNames(a.Name, b.Name)
	if reverse {
		return c > 0
	}
	return c < 0
}

func comparePrimary(a, b *Entry, k SortKey) int {
	switch k {
	case SortSize:
		return cmpInt64(a.Size(), b.Size())
	case SortTime:
		return cmpTime(a.Meta.ModTime, b.Meta.ModTime)
	case SortCtime:
		return cmpTime(FallbackTime(a.Meta.Ctime, a.Meta.ModTime), FallbackTime(b.Meta.Ctime, b.Meta.ModTime))
	case SortBirthtime:
		return cmpTime(FallbackTime(a.Meta.BirthTime, a.Meta.ModTime), FallbackTime(b.Meta.BirthTime, b.Meta.ModTime))
	case SortAtime:
		return cmpTime(FallbackTime(a.Meta.Atime, a.Meta.ModTime), FallbackTime(b.Meta.Atime, b.Meta.ModTime))
	case SortType:
		if a.Kind != b.Kind {
			return cmpInt64(int64(a.Kind), int64(b.Kind))
		}
		return compareNames(extOf(a.Name), extOf(b.Name))
	case SortExt:
		if c := compareNames(extOf(a.Name), extOf(b.Name)); c != 0 {
			return c
		}
		return 0
	default:
		return compareNames(a.Name, b.Name)
	}
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	default:
		return 0
	}
}

// FallbackTime uses an optional timestamp when the platform did not provide
// it, keeping birth/change sorts usable on filesystems that lack them.
func FallbackTime(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t
}

// compareNames is a natural, case-insensitive ordering with a byte-wise
// tie-break so that the order is total. "file2" sorts before "file10", and
// "A" groups with "a".
func compareNames(a, b string) int {
	if c := compareNaturalFold(a, b); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func compareNaturalFold(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if isASCIIDigit(ca) && isASCIIDigit(cb) {
			ja, jb := ia, ib
			for ja < len(a) && isASCIIDigit(a[ja]) {
				ja++
			}
			for jb < len(b) && isASCIIDigit(b[jb]) {
				jb++
			}
			na := strings.TrimLeft(a[ia:ja], "0")
			nb := strings.TrimLeft(b[ib:jb], "0")
			if len(na) != len(nb) {
				return cmpInt64(int64(len(na)), int64(len(nb)))
			}
			if na != nb {
				return strings.Compare(na, nb)
			}
			// Same numeric value: the number with fewer leading zeros wins,
			// then the raw digits decide.
			if ja-ia != jb-ib {
				return cmpInt64(int64(ja-ia), int64(jb-ib))
			}
			ia, ib = ja, jb
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a[ia:])
		rb, sb := utf8.DecodeRuneInString(b[ib:])
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la != lb {
			return cmpInt64(int64(la), int64(lb))
		}
		ia += sa
		ib += sb
	}
	return cmpInt64(int64(len(a)-ia), int64(len(b)-ib))
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

// extOf returns the lower-case extension without the dot. Dotfiles such as
// .gitignore have no extension; an empty string sorts last on its own.
func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

// Ext exposes the same definition used for sorting.
func Ext(name string) string { return extOf(name) }
