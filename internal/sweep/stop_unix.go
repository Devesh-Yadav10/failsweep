//go:build !windows

package sweep

import (
	"os/exec"
	"syscall"
)

// ownGroup lets the command be stopped together with everything it starts.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func stopAll(cmd *exec.Cmd) error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
