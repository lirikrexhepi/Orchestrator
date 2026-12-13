//go:build windows

package bots

import (
	"os/exec"
	"syscall"
)

const (
	createNoWindow    = 0x08000000
	idlePriorityClass = 0x00000040
)

func hideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow | idlePriorityClass
}
