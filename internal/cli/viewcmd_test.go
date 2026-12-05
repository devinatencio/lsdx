package cli

import "testing"

func TestParseLineRange(t *testing.T) {
	for _, tc := range []struct {
		in         string
		start, end int
	}{
		{"", 0, 0},
		{"3", 3, 3},
		{"2:5", 2, 5},
		{"2:", 2, 0},
		{":5", 0, 5},
	} {
		start, end, err := parseLineRange(tc.in)
		if err != nil || start != tc.start || end != tc.end {
			t.Errorf("parseLineRange(%q)=%d,%d,%v want %d,%d", tc.in, start, end, err, tc.start, tc.end)
		}
	}
	for _, in := range []string{"0", "5:2", "x:y", ":"} {
		if _, _, err := parseLineRange(in); err == nil {
			t.Errorf("parseLineRange(%q) should fail", in)
		}
	}
}

func TestParseViewModes(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want viewSyntax
		err  bool
	}{
		{"auto", viewSyntaxAuto, false},
		{"on", viewSyntaxOn, false},
		{"off", viewSyntaxOff, false},
		{"bogus", viewSyntaxAuto, true},
	} {
		got, err := parseViewSyntax(tc.in)
		if (err != nil) != tc.err || (!tc.err && got != tc.want) {
			t.Errorf("parseViewSyntax(%q)=%v,%v", tc.in, got, err)
		}
	}
	for _, in := range []string{"auto", "text", "image", "pdf", "archive", "audio", "video", "binary"} {
		if _, err := parseViewKind(in); err != nil {
			t.Errorf("parseViewKind(%q): %v", in, err)
		}
	}
	if _, err := parseViewKind("bogus"); err == nil {
		t.Fatal("parseViewKind(bogus) should fail")
	}
}
