//go:build !linux && !darwin

package preview

import "os/exec"

func configureProcess(cmd *exec.Cmd) {}
