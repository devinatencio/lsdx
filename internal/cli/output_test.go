package cli

import (
	"strings"
	"testing"
)

func TestPagerEnvAddsPrivateUseRanges(t *testing.T) {
	env := pagerEnv([]string{"PATH=/bin"})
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
	got := pagerEnv(env)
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
