//go:build windows
// +build windows

package sysutil

import (
	"io"
	"os/exec"
	"strconv"
	"syscall"
)

// SetCmdLine sets the raw command line for Windows to avoid escaping issues
func SetCmdLine(cmd *exec.Cmd, cmdLine string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = cmdLine
}

// HideConsoleWindow configures the command to run hidden without popping up a console window
func HideConsoleWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}

// ConfigureBackgroundProcess hides any spawned console window on Windows.
func ConfigureBackgroundProcess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	HideConsoleWindow(cmd)
}

// KillProcessTree terminates a started process and its child tree on Windows.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if pid > 0 {
		killCmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
		HideConsoleWindow(killCmd)
		killCmd.Stdout = io.Discard
		killCmd.Stderr = io.Discard
		_ = killCmd.Run()
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

