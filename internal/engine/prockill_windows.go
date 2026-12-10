//go:build windows

package engine

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

const (
	jobObjectExtendedLimitInformationClass = 9
	jobObjectLimitKillOnJobClose           = 0x00002000
	processTerminate                       = 0x0001
	processSetQuota                        = 0x0100
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// prepareProcessGroup is a no-op on Windows; process-tree tracking is attached
// via a Win32 Job Object right after cmd.Start().
func prepareProcessGroup(cmd *exec.Cmd) {}

type processTree struct {
	mu   sync.Mutex
	proc *os.Process
	job  syscall.Handle
}

// attachProcessTree assigns the started process to a Win32 Job Object with
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so all descendants are terminated together
// without relying on external taskkill.exe. Falls back to taskkill if the host
// denies Job Object assignment.
func attachProcessTree(cmd *exec.Cmd) *processTree {
	pt := &processTree{proc: cmd.Process}
	if cmd.Process == nil {
		return pt
	}

	jobHandle, _, _ := procCreateJobObjectW.Call(0, 0)
	if jobHandle == 0 {
		return pt
	}
	job := syscall.Handle(jobHandle)

	var info jobObjectExtendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r, _, _ := procSetInformationJobObject.Call(
		uintptr(job),
		jobObjectExtendedLimitInformationClass,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r == 0 {
		_ = syscall.CloseHandle(job)
		return pt
	}

	procHandle, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = syscall.CloseHandle(job)
		return pt
	}
	defer func() { _ = syscall.CloseHandle(procHandle) }()

	r, _, _ = procAssignProcessToJobObject.Call(uintptr(job), uintptr(procHandle))
	if r == 0 {
		_ = syscall.CloseHandle(job)
		return pt
	}

	pt.job = job
	return pt
}

// Kill terminates the gate command and all its descendants.
func (p *processTree) Kill() {
	if p == nil {
		return
	}
	p.mu.Lock()
	job := p.job
	proc := p.proc
	p.mu.Unlock()

	if job != 0 {
		_, _, _ = procTerminateJobObject.Call(uintptr(job), 1)
		return
	}
	if proc == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(proc.Pid), "/T", "/F")
	_ = kill.Run()
	_ = proc.Kill()
}

// Close releases the Job Object handle (also ensuring no orphan descendants remain).
func (p *processTree) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	job := p.job
	p.job = 0
	p.mu.Unlock()

	if job != 0 {
		_ = syscall.CloseHandle(job)
	}
}
