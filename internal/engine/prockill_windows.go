//go:build windows

package engine

import (
	"os/exec"
	"strconv"
)

// prepareProcessGroup is a no-op on Windows; the tree kill goes through
// taskkill /T, which needs no process group.
func prepareProcessGroup(cmd *exec.Cmd) {}

// killProcessTree kills the gate command and all its descendants via
// taskkill /T (tree) /F (force).
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	_ = kill.Run()
}
