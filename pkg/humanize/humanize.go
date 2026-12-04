// Package humanize formats sizes and times for terminal output.
//
// The formats are fixed-width by design: columns must align without measuring
// strings twice, and tests must pin exact output across locales.
package humanize

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const units = "BKMGTPE"

// Bytes formats n using binary multiples with at most one decimal for values
// below 10, e.g. "0B", "999B", "1.0K", "12K", "1.5M", "2.4G".
// Negative input is treated as zero: sizes from the filesystem are never
// negative, and a stray -1 (unknown) should not render as "-1B".
func Bytes(n int64) string {
	if n <= 0 {
		return "0B"
	}
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f%c", v, units[i])
	}
	return fmt.Sprintf("%.0f%c", v, units[i])
}

// BytesBlock formats n rounded up to a multiple of blockSize bytes, then
// humanized. When blockSize is 0 or 1, it falls back to Bytes. Negative input
// is treated as zero.
func BytesBlock(n int64, blockSize int64) string {
	if n <= 0 {
		return "0B"
	}
	if blockSize <= 1 {
		return Bytes(n)
	}
	blocks := n / blockSize
	if n%blockSize != 0 {
		blocks++
	}
	return Bytes(blocks * blockSize)
}

// BytesSI formats n using decimal (SI) multiples with at most one decimal for
// values below 10, e.g. "0B", "999B", "1.0kB", "12kB", "1.5MB", "2.4GB".
func BytesSI(n int64) string {
	if n <= 0 {
		return "0B"
	}
	siUnits := "BkMGTPE"
	v := float64(n)
	i := 0
	for v >= 1000 && i < len(siUnits)-1 {
		v /= 1000
		i++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f%s", v, siUnits[i:i+1])
	}
	return fmt.Sprintf("%.0f%s", v, siUnits[i:i+1])
}

// Align right-aligns s in a field of width w. Strings longer than w are
// returned unchanged so that no data is silently lost.
func Align(s string, w int) string {
	if n := w - len(s); n > 0 {
		return pad(n) + s
	}
	return s
}

// AlignLeft left-aligns s in a field of width w.
func AlignLeft(s string, w int) string {
	if n := w - len(s); n > 0 {
		return s + pad(n)
	}
	return s
}

func pad(n int) string {
	const spaces = "                                                                "
	if n <= len(spaces) {
		return spaces[:n]
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// Stamp formats a modification time in a fixed 12-column field: "Nov 28 21:51"
// for the current year, "2024-05-01" for older entries. now is passed in so
// tests are deterministic.
func Stamp(t, now time.Time) string {
	if t.IsZero() {
		return "           ?"
	}
	if t.Year() == now.Year() {
		return t.Format("Jan _2 15:04")
	}
	return t.Format("2006-01-02")
}

// TimeStyle is the parsed form of --time-style. The zero value is the default
// ls-like stamp.
type TimeStyle struct {
	kind   timeStyleKind
	layout string
}

type timeStyleKind uint8

const (
	styleDefault timeStyleKind = iota
	styleISO
	styleLongISO
	styleFullISO
	styleLongDate
	styleRelative
	styleCustom
)

// ParseTimeStyle accepts default, iso, long-iso, full-iso, long, relative, or a
// strftime-style "+FORMAT" (for example "+%Y-%m-%d %H:%M").
func ParseTimeStyle(s string) (TimeStyle, error) {
	raw := strings.TrimSpace(s)
	switch strings.ToLower(raw) {
	case "", "default":
		return TimeStyle{}, nil
	case "iso":
		return TimeStyle{kind: styleISO}, nil
	case "long-iso":
		return TimeStyle{kind: styleLongISO}, nil
	case "full-iso", "full":
		return TimeStyle{kind: styleFullISO}, nil
	case "long", "full-date":
		return TimeStyle{kind: styleLongDate}, nil
	case "relative", "age":
		return TimeStyle{kind: styleRelative}, nil
	}
	if strings.HasPrefix(raw, "+") && len(raw) > 1 {
		return TimeStyle{kind: styleCustom, layout: raw[1:]}, nil
	}
	return TimeStyle{}, fmt.Errorf("time style %q (want default, iso, long-iso, full-iso, long, relative or +FORMAT)", s)
}

// Format renders t in the style. now is used by relative and default stamps.
func (s TimeStyle) Format(t, now time.Time) string {
	if t.IsZero() {
		return "?"
	}
	switch s.kind {
	case styleISO:
		return t.Format("2006-01-02")
	case styleLongISO:
		return t.Format("2006-01-02 15:04")
	case styleFullISO:
		return t.Format("2006-01-02 15:04:05 -0700")
	case styleLongDate:
		return t.Format("Mon Jan _2 15:04:05 2006")
	case styleRelative:
		return Age(t, now)
	case styleCustom:
		return strftime(t, s.layout)
	default:
		return Stamp(t, now)
	}
}

func (s TimeStyle) String() string {
	switch s.kind {
	case styleISO:
		return "iso"
	case styleLongISO:
		return "long-iso"
	case styleFullISO:
		return "full-iso"
	case styleLongDate:
		return "long"
	case styleRelative:
		return "relative"
	case styleCustom:
		return "+" + s.layout
	default:
		return "default"
	}
}

// strftime implements the common GNU ls directives without a dependency. It
// deliberately works on bytes: format strings are ASCII in practice, and an
// unknown directive is emitted literally.
func strftime(t time.Time, layout string) string {
	var b strings.Builder
	for i := 0; i < len(layout); i++ {
		if layout[i] != '%' || i+1 >= len(layout) {
			b.WriteByte(layout[i])
			continue
		}
		i++
		switch layout[i] {
		case 'Y':
			fmt.Fprintf(&b, "%04d", t.Year())
		case 'y':
			fmt.Fprintf(&b, "%02d", t.Year()%100)
		case 'm':
			fmt.Fprintf(&b, "%02d", int(t.Month()))
		case 'd':
			fmt.Fprintf(&b, "%02d", t.Day())
		case 'e':
			fmt.Fprintf(&b, "%2d", t.Day())
		case 'H':
			fmt.Fprintf(&b, "%02d", t.Hour())
		case 'I':
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			fmt.Fprintf(&b, "%02d", h)
		case 'M':
			fmt.Fprintf(&b, "%02d", t.Minute())
		case 'S':
			fmt.Fprintf(&b, "%02d", t.Second())
		case 'p':
			if t.Hour() < 12 {
				b.WriteString("AM")
			} else {
				b.WriteString("PM")
			}
		case 'b', 'h':
			b.WriteString(t.Format("Jan"))
		case 'B':
			b.WriteString(t.Format("January"))
		case 'a':
			b.WriteString(t.Format("Mon"))
		case 'A':
			b.WriteString(t.Format("Monday"))
		case 'z':
			b.WriteString(t.Format("-0700"))
		case 'Z':
			b.WriteString(t.Format("MST"))
		case 'j':
			fmt.Fprintf(&b, "%03d", t.YearDay())
		case 's':
			fmt.Fprintf(&b, "%d", t.Unix())
		case 'F':
			b.WriteString(strftime(t, "%Y-%m-%d"))
		case 'T':
			b.WriteString(strftime(t, "%H:%M:%S"))
		case 'R':
			b.WriteString(strftime(t, "%H:%M"))
		case 'D':
			b.WriteString(strftime(t, "%m/%d/%y"))
		case 'n', 't':
			b.WriteByte(' ')
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(layout[i])
		}
	}
	return b.String()
}

const (
	minute = time.Minute
	hour   = time.Hour
	day    = 24 * time.Hour
	week   = 7 * day
	month  = 30 * day
	year   = 365 * day
)

// Age renders how long ago t was, compactly: "now", "3m", "5h", "2d", "6w",
// "4mo", "2y". Future timestamps render as "now".
func Age(t, now time.Time) string {
	if t.IsZero() {
		return "?"
	}
	d := now.Sub(t)
	if d < minute {
		return "now"
	}
	switch {
	case d < hour:
		return fmt.Sprintf("%dm", int(d/minute))
	case d < day:
		return fmt.Sprintf("%dh", int(d/hour))
	case d < week:
		return fmt.Sprintf("%dd", int(d/day))
	case d < month:
		return fmt.Sprintf("%dw", int(d/week))
	case d < year:
		return fmt.Sprintf("%dmo", int(d/month))
	default:
		return fmt.Sprintf("%dy", int(d/year))
	}
}

// Percent renders a 0..1 ratio as a whole percentage, clamped.
func Percent(ratio float64) string {
	if math.IsNaN(ratio) || ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(ratio*100)))
}

// Count formats an integer with thousands separators: 1234567 -> "1,234,567".
func Count(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var b []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ',')
		}
		b = append(b, c)
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
