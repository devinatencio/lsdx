package gitx

import (
	"strings"
	"testing"
)

func porcelain(records ...string) []byte {
	return []byte(strings.Join(records, "\x00") + "\x00")
}

func TestParsePorcelainV2(t *testing.T) {
	data := porcelain(
		"# branch.oid 0123456789abcdef",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"1 .M N... 100644 100644 100644 aaa bbb src/tracked.txt",
		"1 A. N... 000000 100644 100644 aaa bbb added.txt",
		"1 .D N... 100644 100644 000000 aaa bbb removed.txt",
		"1 M. N... 100644 100644 100644 aaa bbb staged.txt",
		"2 R. N... 100644 100644 100644 aaa bbb R100 new name.txt",
		"old name.txt",
		"u UU N... 100644 100644 100644 100644 aaa bbb ccc conflict.txt",
		"? untracked.txt",
		"? dir/with\nnewline.txt",
		"! ignored.log",
	)
	info, statuses, err := parseStatus(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.branch != "main" || info.upstream != "origin/main" || info.ahead != 2 || info.behind != 1 {
		t.Fatalf("info=%+v", info)
	}
	cases := []struct {
		path  string
		state State
	}{
		{"src/tracked.txt", Modified},
		{"added.txt", Staged},
		{"removed.txt", Deleted},
		{"staged.txt", Staged},
		{"new name.txt", Renamed},
		{"conflict.txt", Conflict},
		{"untracked.txt", Untracked},
		{"dir/with\nnewline.txt", Untracked},
	}
	for _, tc := range cases {
		code, ok := statuses[tc.path]
		if !ok {
			t.Errorf("%q missing", tc.path)
			continue
		}
		if got := code.State(); got != tc.state {
			t.Errorf("%q state=%v want %v", tc.path, got, tc.state)
		}
	}
	if c := statuses["removed.txt"]; !c.IsDeleted() {
		t.Error("removed.txt should report IsDeleted")
	}
	if c := statuses["conflict.txt"]; !c.Unmerged {
		t.Error("conflict.txt should be unmerged")
	}
	if c := statuses["ignored.log"]; !c.Ignored {
		t.Error("ignored.log should be ignored")
	}
}

func TestParseDetachedAndUnborn(t *testing.T) {
	info, _, err := parseStatus(porcelain("# branch.oid (initial)", "# branch.head (detached)"))
	if err != nil {
		t.Fatal(err)
	}
	if !(Repo{Branch: info.branch}).Detached() {
		t.Fatalf("branch=%q should be detached", info.branch)
	}
}

func TestParseMalformed(t *testing.T) {
	if _, _, err := parseStatus(porcelain("1 .M too-short")); err == nil {
		t.Fatal("expected an error for a malformed type-1 record")
	}
}

func TestScanRel(t *testing.T) {
	for _, tc := range []struct {
		path, prefix string
		want         string
		ok           bool
	}{
		{"src/a.go", "", "src/a.go", true},
		{"src/a.go", "src/", "a.go", true},
		{"src/sub/a.go", "src/", "sub/a.go", true},
		{"other/a.go", "src/", "", false},
		{"src", "src/", "", false},
		{"", "", "", false},
	} {
		got, ok := scanRel(tc.path, tc.prefix)
		if got != tc.want || ok != tc.ok {
			t.Errorf("scanRel(%q,%q)=(%q,%v) want (%q,%v)", tc.path, tc.prefix, got, ok, tc.want, tc.ok)
		}
	}
}

func TestWorse(t *testing.T) {
	if worse(Clean, Modified) != Modified || worse(Conflict, Deleted) != Conflict {
		t.Fatal("priority order broken")
	}
}

func TestStateSymbolsAreSingleCell(t *testing.T) {
	for _, s := range []State{Clean, Staged, Untracked, Renamed, Modified, Deleted, Conflict} {
		sym := s.Symbol()
		if strings.ContainsAny(sym, "\n\t") || len([]rune(sym)) != 1 {
			t.Errorf("state %v symbol %q is not one cell", s, sym)
		}
	}
}
