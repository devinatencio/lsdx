package fs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestNoWriteSyscalls is an architectural guard, not a behaviour test. The
// scanner must remain read-only; a future change that introduces a mutating
// call fails here even if every other test still passes.
func TestNoWriteSyscalls(t *testing.T) {
	forbidden := map[string]bool{
		"Create": true, "OpenFile": true, "WriteFile": true, "Remove": true,
		"RemoveAll": true, "Rename": true, "Chmod": true, "Chown": true,
		"Mkdir": true, "MkdirAll": true, "Symlink": true, "Link": true,
		"Truncate": true, "Chdir": true,
	}
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, entry.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || x.Name != "os" {
				return true
			}
			if forbidden[sel.Sel.Name] {
				t.Errorf("%s: forbidden read-only violation os.%s", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "os/exec") {
				t.Errorf("%s: scanner must not execute programs", fset.Position(imp.Pos()))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no source files checked; guard is broken")
	}
}
