package cli

import (
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/devinatencio/lsdx/internal/entry"
)

// queryDSL is a parsed `find` query such as:
//
//	ext:go size:>1M mtime:<7d -path:vendor type:file
//
// Every term must match (logical AND). A leading "-" negates a term. Bare
// terms match the base name or the root-relative path, case-insensitively.
// Recognized fields are ext, size, mtime, path and type; any other token is
// treated as a bare term so ordinary names containing a colon still work.
type queryDSL struct {
	terms []queryTerm
	needs entry.Needs
}

type queryTermKind uint8

const (
	termText queryTermKind = iota
	termExt
	termSize
	termMtime
	termPath
	termType
)

func (k queryTermKind) String() string {
	switch k {
	case termExt:
		return "ext"
	case termSize:
		return "size"
	case termMtime:
		return "mtime"
	case termPath:
		return "path"
	case termType:
		return "type"
	default:
		return "text"
	}
}

type queryTerm struct {
	kind   queryTermKind
	negate bool

	text string
	glob bool

	exts []string

	cmp  string
	size int64
	age  time.Duration

	kinds map[entry.Kind]bool
}

// parseQueryDSL tokenizes and validates a query. It returns (nil, nil) when
// the string contains no recognized field, which keeps the existing literal,
// glob and regex find modes unchanged. An invalid value for a recognized
// field is an error rather than a silent fallback.
func parseQueryDSL(s string) (*queryDSL, error) {
	if !hasDSLFieldPrefix(s) {
		return nil, nil
	}
	tokens, err := splitQuery(s)
	if err != nil {
		return nil, err
	}
	q := &queryDSL{}
	fields := 0
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		negate := false
		if len(tok) > 1 && tok[0] == '-' {
			negate = true
			tok = tok[1:]
		}
		field, value, hasColon := strings.Cut(tok, ":")
		if hasColon {
			switch strings.ToLower(field) {
			case "ext":
				t, err := parseExtTerm(value)
				if err != nil {
					return nil, err
				}
				t.negate = negate
				q.terms = append(q.terms, t)
				fields++
				continue
			case "size":
				t, err := parseSizeTerm(value)
				if err != nil {
					return nil, err
				}
				t.negate = negate
				q.terms = append(q.terms, t)
				q.needs |= entry.NeedSize
				fields++
				continue
			case "mtime":
				t, err := parseMtimeTerm(value)
				if err != nil {
					return nil, err
				}
				t.negate = negate
				q.terms = append(q.terms, t)
				q.needs |= entry.NeedMtime
				fields++
				continue
			case "path":
				t, err := parseTextTerm(termPath, value)
				if err != nil {
					return nil, err
				}
				t.negate = negate
				q.terms = append(q.terms, t)
				fields++
				continue
			case "type":
				t, err := parseTypeTerm(value)
				if err != nil {
					return nil, err
				}
				t.negate = negate
				q.terms = append(q.terms, t)
				fields++
				continue
			}
		}
		// Unknown field or a plain word: keep it literal.
		t, err := parseTextTerm(termText, tok)
		if err != nil {
			return nil, err
		}
		t.negate = negate
		q.terms = append(q.terms, t)
	}
	if fields == 0 {
		return nil, nil
	}
	return q, nil
}

// hasDSLFieldPrefix reports whether a whitespace-delimited token starts with
// a recognized field (optionally negated). Plain queries, including names with
// colons or unbalanced quotes, never enter the DSL parser.
func hasDSLFieldPrefix(s string) bool {
	fields := []string{"ext:", "size:", "mtime:", "path:", "type:"}
	for i := 0; i < len(s); i++ {
		if i > 0 && s[i-1] != ' ' && s[i-1] != '\t' && s[i-1] != '\n' && s[i-1] != '\r' {
			continue
		}
		rest := strings.TrimPrefix(s[i:], "-")
		lower := strings.ToLower(rest)
		for _, f := range fields {
			if strings.HasPrefix(lower, f) {
				return true
			}
		}
	}
	return false
}

func parseTextTerm(kind queryTermKind, value string) (queryTerm, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return queryTerm{}, fmt.Errorf("empty %s term", kind)
	}
	return queryTerm{
		kind: kind,
		text: value,
		glob: strings.ContainsAny(value, "*?["),
	}, nil
}

func parseExtTerm(value string) (queryTerm, error) {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '|' })
	exts := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		p = strings.TrimPrefix(p, ".")
		if p == "" {
			continue
		}
		exts = append(exts, p)
	}
	if len(exts) == 0 {
		return queryTerm{}, fmt.Errorf("ext: needs an extension, for example ext:go")
	}
	return queryTerm{kind: termExt, exts: exts}, nil
}

func parseSizeTerm(value string) (queryTerm, error) {
	op, rest := splitComparator(strings.TrimSpace(value), "=")
	n, err := parseByteSize(rest)
	if err != nil {
		return queryTerm{}, fmt.Errorf("size:%s: %w", value, err)
	}
	return queryTerm{kind: termSize, cmp: op, size: n}, nil
}

func parseMtimeTerm(value string) (queryTerm, error) {
	op, rest := splitComparator(strings.TrimSpace(value), "<=")
	d, err := parseAge(rest)
	if err != nil {
		return queryTerm{}, fmt.Errorf("mtime:%s: %w", value, err)
	}
	return queryTerm{kind: termMtime, cmp: op, age: d}, nil
}

func parseTypeTerm(value string) (queryTerm, error) {
	if strings.TrimSpace(value) == "" {
		return queryTerm{}, fmt.Errorf("type: needs a kind, for example type:file")
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '|' })
	kinds := map[entry.Kind]bool{}
	valid := 0
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		switch p {
		case "", "all", "any":
			if p != "" {
				valid++
			}
			continue
		case "file", "f", "regular":
			kinds[entry.KindFile] = true
		case "dir", "d", "directory":
			kinds[entry.KindDir] = true
		case "symlink", "link", "l":
			kinds[entry.KindSymlink] = true
			kinds[entry.KindBrokenSymlink] = true
			kinds[entry.KindExternalSymlink] = true
		case "broken-symlink", "broken":
			kinds[entry.KindBrokenSymlink] = true
		case "external-symlink", "external":
			kinds[entry.KindExternalSymlink] = true
		case "socket":
			kinds[entry.KindSocket] = true
		case "fifo", "pipe":
			kinds[entry.KindFIFO] = true
		case "device", "dev":
			kinds[entry.KindDevice] = true
		case "char-device", "char":
			kinds[entry.KindCharDevice] = true
		default:
			return queryTerm{}, fmt.Errorf("type:%s: unknown kind (file, dir, symlink, socket, fifo, device)", p)
		}
		valid++
	}
	if valid == 0 {
		return queryTerm{}, fmt.Errorf("type: needs a kind, for example type:file")
	}
	return queryTerm{kind: termType, kinds: kinds}, nil
}

func splitComparator(s, bare string) (string, string) {
	for _, op := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(s, op) {
			return op, strings.TrimSpace(s[len(op):])
		}
	}
	return bare, s
}

// parseByteSize accepts 10, 1K, 1KB, 1KiB, 1.5M and so on. It follows the
// binary units used by the rest of the tool.
func parseByteSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	i := numericPrefix(s)
	if i == 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	num, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	mult, err := sizeMultiplier(s[i:])
	if err != nil {
		return 0, err
	}
	v := num * float64(mult)
	if math.IsInf(v, 0) || math.IsNaN(v) || v > math.MaxInt64 {
		return 0, fmt.Errorf("size too large")
	}
	return int64(v), nil
}

func sizeMultiplier(unit string) (int64, error) {
	switch unit {
	case "", "b", "byte", "bytes":
		return 1, nil
	case "k", "kb", "kib":
		return 1 << 10, nil
	case "m", "mb", "mib":
		return 1 << 20, nil
	case "g", "gb", "gib":
		return 1 << 30, nil
	case "t", "tb", "tib":
		return 1 << 40, nil
	default:
		return 0, fmt.Errorf("unknown size unit %q (use B, K, M, G or T)", unit)
	}
}

// parseAge accepts 30s, 15m, 2h, 7d and 2w.
func parseAge(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty age")
	}
	i := numericPrefix(s)
	if i == 0 {
		return 0, fmt.Errorf("invalid age %q", s)
	}
	num, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid age %q", s)
	}
	var mult time.Duration
	switch s[i:] {
	case "s", "sec", "secs", "second", "seconds":
		mult = time.Second
	case "m", "min", "mins", "minute", "minutes":
		mult = time.Minute
	case "h", "hr", "hrs", "hour", "hours":
		mult = time.Hour
	case "d", "day", "days":
		mult = 24 * time.Hour
	case "w", "week", "weeks":
		mult = 7 * 24 * time.Hour
	default:
		return 0, fmt.Errorf("unknown time unit %q (use s, m, h, d or w)", s[i:])
	}
	v := num * float64(mult)
	if math.IsInf(v, 0) || math.IsNaN(v) || v > float64(math.MaxInt64) {
		return 0, fmt.Errorf("age too large")
	}
	return time.Duration(v), nil
}

func numericPrefix(s string) int {
	i := 0
	seenDot := false
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' {
			i++
			continue
		}
		if c == '.' && !seenDot {
			seenDot = true
			i++
			continue
		}
		break
	}
	return i
}

// splitQuery splits on whitespace while honoring single quotes, double quotes
// and backslash escapes, so path values can contain spaces.
func splitQuery(s string) ([]string, error) {
	var out []string
	var b strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			b.WriteRune(r)
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case ' ', '\t', '\n', '\r':
			flush()
		default:
			b.WriteRune(r)
		}
	}
	if escaped {
		b.WriteRune('\\')
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in query")
	}
	flush()
	return out, nil
}

// match applies every term. The score is informational and used by the JSON
// document; positive terms raise it, negated terms only filter.
func (q *queryDSL) match(e *entry.Entry) (int, bool) {
	score := 1000
	for _, t := range q.terms {
		ok := t.match(e)
		if t.negate {
			ok = !ok
		}
		if !ok {
			return 0, false
		}
		if !t.negate {
			score += 100
		}
	}
	return score, true
}

func (t queryTerm) match(e *entry.Entry) bool {
	switch t.kind {
	case termText:
		return t.matchText(e.Name) || t.matchText(e.Rel)
	case termPath:
		if t.glob {
			return globMatch(t.text, e.Rel)
		}
		return strings.Contains(strings.ToLower(e.Rel), strings.ToLower(t.text))
	case termExt:
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(e.Name), "."))
		for _, x := range t.exts {
			if ext == x {
				return true
			}
		}
		return false
	case termType:
		if len(t.kinds) == 0 {
			return true
		}
		return t.kinds[e.Kind]
	case termSize:
		return compareInt(e.Size(), t.cmp, t.size)
	case termMtime:
		if e.Has&entry.NeedMtime == 0 {
			return false
		}
		return compareDuration(time.Since(e.Meta.ModTime), t.cmp, t.age)
	}
	return false
}

func (t queryTerm) matchText(s string) bool {
	if t.glob {
		return globMatch(t.text, s)
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(t.text))
}

func compareInt(v int64, op string, x int64) bool {
	switch op {
	case ">":
		return v > x
	case ">=":
		return v >= x
	case "<":
		return v < x
	case "<=":
		return v <= x
	default:
		return v == x
	}
}

func compareDuration(v time.Duration, op string, x time.Duration) bool {
	switch op {
	case ">":
		return v > x
	case ">=":
		return v >= x
	case "<":
		return v < x
	case "<=":
		return v <= x
	default:
		// Exact durations are not meaningful; treat "=" as "at most".
		return v <= x
	}
}
