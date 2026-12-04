package humanize

import (
	"testing"
	"time"
)

func TestBytes(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{-5, "0B"},
		{0, "0B"},
		{1, "1B"},
		{999, "999B"},
		{1023, "1023B"},
		{1024, "1.0K"},
		{1536, "1.5K"},
		{10240, "10K"},
		{1048576, "1.0M"},
		{1288490188, "1.2G"},
		{5 * 1024 * 1024 * 1024 * 1024, "5.0T"},
	} {
		if got := Bytes(tc.n); got != tc.want {
			t.Errorf("Bytes(%d)=%q want %q", tc.n, got, tc.want)
		}
	}
}

func TestStamp(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	if got, want := Stamp(time.Date(2026, 11, 28, 21, 51, 0, 0, time.UTC), now), "Nov 28 21:51"; got != want {
		t.Errorf("same year: got %q want %q", got, want)
	}
	if got, want := Stamp(time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), now), "2024-05-01"; got != want {
		t.Errorf("older: got %q want %q", got, want)
	}
	if got := Stamp(time.Time{}, now); len(got) != 12 {
		t.Errorf("zero time should be padded to 12 cells, got %q", got)
	}
}

func TestTimeStyle(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ts := time.Date(2026, 5, 1, 8, 30, 15, 0, time.UTC)
	for _, tc := range []struct {
		spec string
		want string
	}{
		{"", "May  1 08:30"},
		{"default", "May  1 08:30"},
		{"iso", "2026-05-01"},
		{"long-iso", "2026-05-01 08:30"},
		{"full-iso", "2026-05-01 08:30:15 +0000"},
		{"long", "Fri May  1 08:30:15 2026"},
		{"+%Y/%m/%d %H:%M", "2026/05/01 08:30"},
		{"+%F %T", "2026-05-01 08:30:15"},
		{"+%b %e %H:%M", "May  1 08:30"},
	} {
		style, err := ParseTimeStyle(tc.spec)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		if got := style.Format(ts, now); got != tc.want {
			t.Errorf("%q: Format=%q want %q", tc.spec, got, tc.want)
		}
	}
	style, _ := ParseTimeStyle("relative")
	if got := style.Format(now.Add(-90*time.Minute), now); got != "1h" {
		t.Errorf("relative=%q", got)
	}
	if got := style.Format(time.Time{}, now); got != "?" {
		t.Errorf("zero=%q", got)
	}
}

func TestParseTimeStyleErrors(t *testing.T) {
	if _, err := ParseTimeStyle("nope"); err == nil {
		t.Fatal("unknown style accepted")
	}
	if _, err := ParseTimeStyle("+"); err == nil {
		t.Fatal("empty custom style accepted")
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "now"},
		{5 * time.Minute, "5m"},
		{2 * time.Hour, "2h"},
		{3 * 24 * time.Hour, "3d"},
		{10 * 24 * time.Hour, "1w"},
		{40 * 24 * time.Hour, "1mo"},
		{400 * 24 * time.Hour, "1y"},
	} {
		if got := Age(now.Add(-tc.ago), now); got != tc.want {
			t.Errorf("Age(%v)=%q want %q", tc.ago, got, tc.want)
		}
	}
}

func TestCount(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{0, "0"}, {999, "999"}, {1000, "1,000"}, {1234567, "1,234,567"}, {-1234, "-1,234"},
	} {
		if got := Count(tc.n); got != tc.want {
			t.Errorf("Count(%d)=%q want %q", tc.n, got, tc.want)
		}
	}
}

func TestAlign(t *testing.T) {
	if got := Align("1K", 4); got != "  1K" {
		t.Errorf("Align=%q", got)
	}
	if got := Align("12345", 4); got != "12345" {
		t.Errorf("Align should not truncate: %q", got)
	}
}
