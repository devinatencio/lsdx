//go:build linux || darwin

package explorer

import (
	osexec "os/exec"
	"syscall"
)

// configureProcess puts the renderer in its own process group so a timeout
// kills any helper processes it spawned, not just the top-level command.
func configureProcess(cmd *osexec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
