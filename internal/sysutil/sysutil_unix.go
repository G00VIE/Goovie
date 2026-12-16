//go:build !windows
// +build !windows

package sysutil

import (
	"os/exec"
	"syscall"
)

// SetCmdLine is a no-op on non-Windows platforms
func SetCmdLine(cmd *exec.Cmd, cmdLine string) {
	// Not applicable on non-Windows systems
}

// HideConsoleWindow is a no-op on non-Windows platforms
func HideConsoleWindow(cmd *exec.Cmd) {
}

// ConfigureBackgroundProcess places the child command into its own process group
// so its entire tree can be terminated cleanly on shutdown.
func ConfigureBackgroundProcess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// KillProcessTree terminates a started process and all of its descendants.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

