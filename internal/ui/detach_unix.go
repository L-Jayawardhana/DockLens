//go:build !windows

package ui

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in its own session, so that closing DockLens's terminal
// doesn't also hang up the shell windows opened from it.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
