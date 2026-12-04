package ignore

import "testing"

func mustRoot(t *testing.T, patterns ...string) *Rules {
	t.Helper()
	r, err := Root(patterns)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExplicitBaseNameMatchesAnyDepth(t *testing.T) {
	r := mustRoot(t, "node_modules")
	for _, rel := range []string{"node_modules", "a/node_modules", "a/b/node_modules"} {
		if !r.Match(rel, true) {
			t.Errorf("%q should be ignored", rel)
		}
	}
	if r.Match("src/node_modules.ts", false) {
		t.Error("substring must not match")
	}
}

func TestExplicitPathPatternIsRooted(t *testing.T) {
	r := mustRoot(t, "build/*.o")
	if !r.Match("build/main.o", false) {
		t.Error("direct match should be ignored")
	}
	if r.Match("src/build/main.o", false) {
		t.Error("path pattern must not float")
	}
	if r.Match("build/nested/main.o", false) {
		t.Error("* must not cross a slash")
	}
}

func TestDoubleStar(t *testing.T) {
	r := mustRoot(t, "**/testdata/**")
	if !r.Match("testdata/a.txt", false) || !r.Match("a/b/testdata/c/d.txt", false) {
		t.Error("**/testdata/** should match at any depth")
	}
	r = mustRoot(t, "logs/**")
	if r.Match("logs", true) {
		t.Error("trailing /** should not match the directory itself")
	}
	if !r.Match("logs/a/b.txt", false) {
		t.Error("trailing /** should match everything inside")
	}
	r = mustRoot(t, "a/**/b")
	if !r.Match("a/b", false) || !r.Match("a/x/y/b", false) {
		t.Error("** should match zero or more segments")
	}
}

func TestAnchoredBaseName(t *testing.T) {
	r := mustRoot(t, "/secret")
	if !r.Match("secret", false) {
		t.Error("anchored name should match a direct child")
	}
	if r.Match("sub/secret", false) {
		t.Error("anchored name must not match deeper")
	}
}

func TestDirectoryOnly(t *testing.T) {
	r := mustRoot(t, "cache/")
	if !r.Match("cache", true) {
		t.Error("directory should match")
	}
	if r.Match("cache", false) {
		t.Error("file with the same name must not match")
	}
}

func TestNegationLastWins(t *testing.T) {
	r := mustRoot(t, "*.log", "!keep.log")
	if !r.Match("a.log", false) {
		t.Error("a.log should be ignored")
	}
	if r.Match("keep.log", false) {
		t.Error("keep.log should be re-included")
	}
	r = mustRoot(t, "!keep.log", "*.log")
	if !r.Match("keep.log", false) {
		t.Error("order matters: the later pattern should win")
	}
}

func TestGitignoreParsing(t *testing.T) {
	r := mustRoot(t).Child("", []byte(`
# comment
   # indented comment is a pattern of spaces? no: leading spaces are literal
*.tmp
build/
\#literal
`))
	if !r.Match("a.tmp", false) {
		t.Error("*.tmp should match")
	}
	if !r.Match("build", true) {
		t.Error("build/ should match a directory")
	}
	if r.Match("build", false) {
		t.Error("build/ should not match a file")
	}
	if !r.Match("#literal", false) {
		t.Error("escaped # should be literal")
	}
}

func TestGitignoreNestedOverride(t *testing.T) {
	root := mustRoot(t).Child("", []byte("*.log\n"))
	sub := root.Child("src", []byte("!keep.log\n"))
	if !root.Match("src/a.log", false) {
		t.Error("parent rule should apply below src")
	}
	if sub.Match("src/keep.log", false) {
		t.Error("nested negation should re-include")
	}
	// The child rule set must not leak into a sibling directory.
	if !sub.Match("other/keep.log", false) {
		t.Error("nested rules are scoped to their base")
	}
}

func TestGitignoreScopedPath(t *testing.T) {
	root := mustRoot(t).Child("", []byte("/dist\n"))
	if !root.Match("dist", true) {
		t.Error("/dist should match the root-level dist")
	}
	if root.Match("pkg/dist", true) {
		t.Error("/dist should not match a nested dist")
	}
	root = root.Child("pkg", []byte("dist\n"))
	if !root.Match("pkg/dist", true) {
		t.Error("nested rule should match pkg/dist")
	}
}

func TestMalformedGitignoreIsIgnored(t *testing.T) {
	r := mustRoot(t).Child("", []byte("bad[pattern\nok.txt\n"))
	if r == nil {
		t.Fatal("rules should still exist")
	}
	if !r.Match("ok.txt", false) {
		t.Error("valid patterns after a malformed one should still apply")
	}
}

func TestValidate(t *testing.T) {
	if err := Validate([]string{"*.log", "**/vendor"}); err != nil {
		t.Fatalf("valid patterns rejected: %v", err)
	}
	if err := Validate([]string{"["}); err == nil {
		t.Fatal("malformed pattern accepted")
	}
}

func TestRootEmpty(t *testing.T) {
	r, err := Root(nil)
	if err != nil || r != nil {
		t.Fatalf("Root(nil)=%v, %v; want nil, nil", r, err)
	}
	if r.Match("anything", false) {
		t.Fatal("nil rules must not match")
	}
}

func TestTrailingSpaces(t *testing.T) {
	r := mustRoot(t).Child("", []byte("file.txt   \nspace\\ \n"))
	if !r.Match("file.txt", false) {
		t.Error("unescaped trailing spaces are insignificant")
	}
	if !r.Match("space ", false) {
		t.Error("escaped trailing space is part of the name")
	}
}
