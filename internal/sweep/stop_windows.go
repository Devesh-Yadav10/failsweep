package sweep

import (
	"os/exec"
	"strconv"
)

func ownGroup(*exec.Cmd) {}

// stopAll stops the command and everything that it started.
func stopAll(cmd *exec.Cmd) error {
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() == nil {
		return nil
	}
	return cmd.Process.Kill()
}
