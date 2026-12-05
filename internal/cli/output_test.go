package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteChosen(t *testing.T) {
	var b bytes.Buffer
	if err := writeChosen(&b, []string{"a", "b c"}, false); err != nil {
		t.Fatal(err)
	}
	if b.String() != "a\nb c\n" {
		t.Fatalf("newline output=%q", b.String())
	}
	b.Reset()
	if err := writeChosen(&b, []string{"a", "b c"}, true); err != nil {
		t.Fatal(err)
	}
	if b.String() != "a\x00b c\x00" {
		t.Fatalf("print0 output=%q", b.String())
	}
}

func TestPagerEnvAddsPrivateUseRanges(t *testing.T) {
	env := pagerEnv(nil, []string{"PATH=/bin"})
	want := "LESSUTFCHARDEF=" + puaPrintable
	for _, e := range env {
		if e == want {
			return
		}
	}
	t.Fatalf("LESSUTFCHARDEF missing from %v", env)
}

func TestPagerEnvRespectsExplicitDefinition(t *testing.T) {
	env := []string{"LESSUTFCHARDEF=2500-257F:p"}
	got := pagerEnv(nil, env)
	if len(got) != len(env) || got[0] != env[0] {
		t.Fatalf("explicit LESSUTFCHARDEF should be unchanged: %v", got)
	}
}

func TestPrivateUseRangesCoverNerdFonts(t *testing.T) {
	for _, r := range []string{"E000-F8FF:p", "F0000-FFFFD:p", "100000-10FFFD:p"} {
		if !strings.Contains(puaPrintable, r) {
			t.Fatalf("%q missing from %q", r, puaPrintable)
		}
	}
}
