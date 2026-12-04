package text

import "testing"

func TestWidth(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"src/main.go", 11},
		{"日本語", 6},
		{"한글", 4},
		{"🙂", 2},
		{"e\u0301", 1},   // combining acute
		{"a\u200bb", 2},  // zero-width space
		{"ｆｕｌｌ", 8},      // fullwidth forms
		{"tab\there", 7}, // control chars take no cell
	} {
		if got := Width(tc.in); got != tc.want {
			t.Errorf("Width(%q)=%d want %d", tc.in, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w    int
		want string
	}{
		{"abcdef", 4, "abc…"},
		{"abc", 10, "abc"},
		{"abcd", 4, "abcd"},
		{"abcdef", 0, "abcdef"},
		{"abcdef", 1, "…"},
		{"日本語", 4, "日…"},
		{"日本語", 7, "日本語"},
		{"a", 2, "a"},
	} {
		got := Truncate(tc.in, tc.w)
		if got != tc.want {
			t.Errorf("Truncate(%q,%d)=%q want %q", tc.in, tc.w, got, tc.want)
		}
		if tc.w > 0 && Width(got) > tc.w {
			t.Errorf("Truncate(%q,%d)=%q exceeds width %d", tc.in, tc.w, got, tc.w)
		}
	}
}

func TestRuneWidth(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want int
	}{
		{'a', 1}, {0x7f, 0}, {0x1b, 0}, {0x0301, 0}, {0x200d, 0},
		{0x4e16, 2}, {0xac00, 2}, {0x1f642, 2}, {0xff21, 2},
	} {
		if got := RuneWidth(tc.r); got != tc.want {
			t.Errorf("RuneWidth(%U)=%d want %d", tc.r, got, tc.want)
		}
	}
}
