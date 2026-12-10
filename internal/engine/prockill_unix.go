//go:build !windows

package engine

import (
	"os/exec"
	"syscall"
)

// prepareProcessGroup puts the gate command in its own process group so the
// whole tree (npm -> node, npx -> playwright, ...) can be killed on timeout.
func prepareProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree kills the gate command and all its descendants.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	// Negative PID signals the whole process group.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
