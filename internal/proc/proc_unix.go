//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
	"time"
)

// Handle tracks a child process group for clean shutdown.
type Handle struct {
	pid int
}

// ResolveExecutable resolves bin via PATH.
func ResolveExecutable(bin string) (string, error) {
	return exec.LookPath(bin)
}

// Configure isolates a tracked subprocess in its own process group.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 5 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
}

// StartTracked starts cmd in its own process group.
func StartTracked(cmd *exec.Cmd) (*Handle, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	return &Handle{pid: pid}, nil
}

// Close kills any remaining processes in the child process group.
func (h *Handle) Close() {
	if h == nil || h.pid <= 0 {
		return
	}
	_ = syscall.Kill(-h.pid, syscall.SIGKILL)
	h.pid = 0
}
