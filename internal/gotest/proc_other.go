//go:build !unix

package gotest

import "os/exec"

// setProcessGroup is a no-op where process groups are unavailable; the
// deadline then only kills the go command itself.
func setProcessGroup(cmd *exec.Cmd) {}
