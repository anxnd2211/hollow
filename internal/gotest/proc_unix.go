//go:build unix

package gotest

import (
	"os/exec"
	"syscall"
)

// setProcessGroup runs the go command in its own process group so that a
// deadline kills the test binary it spawned, not just the go command.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
