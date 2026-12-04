//go:build !linux && !darwin

package explorer

import "os/exec"

func configureProcess(cmd *exec.Cmd) {}
