package explorer

import (
	"strings"
	"testing"
)

func TestEditCurrentMissingEditor(t *testing.T) {
	m := testModel(t)
	load(m, file("a.txt"))
	m.cursor = 0
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "definitely-not-an-editor-binary")
	if cmd := m.editCurrent(); cmd != nil {
		t.Fatal("missing editor should not start a process")
	}
	if !strings.Contains(m.statusMsg, "editor") {
		t.Fatalf("status=%q", m.statusMsg)
	}
}

func TestEditCurrentDirectory(t *testing.T) {
	m := testModel(t)
	load(m, dir("sub"))
	m.cursor = 0
	if cmd := m.editCurrent(); cmd != nil {
		t.Fatal("directory should not open in editor")
	}
	if !strings.Contains(m.statusMsg, "file") {
		t.Fatalf("status=%q", m.statusMsg)
	}
}
