//go:build !windows

package verify

import (
	"os"
	"os/exec"
	"syscall"
)

// prepareProcessGroup puts the gate command in its own process group so the
// whole tree (npm -> node, npx -> playwright, ...) can be killed on timeout.
func prepareProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

type processTree struct {
	proc *os.Process
}

func attachProcessTree(cmd *exec.Cmd) *processTree {
	return &processTree{proc: cmd.Process}
}

// Kill terminates the gate command and all descendants in its process group.
func (p *processTree) Kill() {
	if p == nil || p.proc == nil {
		return
	}
	// Negative PID signals the whole process group.
	_ = syscall.Kill(-p.proc.Pid, syscall.SIGKILL)
	_ = p.proc.Kill()
}

// Close is a no-op on Unix (no OS handle held).
func (p *processTree) Close() {}
