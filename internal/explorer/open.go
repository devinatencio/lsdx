package explorer

import (
	"os"
	osexec "os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/devinatencio/lsdx/internal/entry"
)

type execDoneMsg struct{ err error }

// openCurrent opens the current entry with the platform's default handler.
func (m *Model) openCurrent() tea.Cmd {
	n := m.current()
	if n == nil {
		return nil
	}
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name = "cmd"
		args = []string{"/c", "start", ""}
	default:
		name = "xdg-open"
	}
	cmd, err := execCommand(name, append(args, n.path)...)
	if err != nil {
		m.statusMsg = "open: " + err.Error()
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{err: err}
	})
}

// editCurrent opens a file in $VISUAL/$EDITOR.
func (m *Model) editCurrent() tea.Cmd {
	n := m.current()
	if n == nil || n.e.Kind == entry.KindDir {
		m.statusMsg = "select a file to edit"
		return nil
	}
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		if runtime.GOOS == "windows" {
			editor = "notepad"
		} else {
			editor = "vi"
		}
	}
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		m.statusMsg = "empty editor command"
		return nil
	}
	cmd, err := execCommand(fields[0], append(fields[1:], n.path)...)
	if err != nil {
		m.statusMsg = "editor: " + err.Error()
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{err: err}
	})
}

func execCommand(name string, args ...string) (*osexec.Cmd, error) {
	path, err := osexec.LookPath(name)
	if err != nil {
		return nil, err
	}
	return osexec.Command(path, args...), nil
}
