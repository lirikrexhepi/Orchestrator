//go:build windows

package process

import (
	"os/exec"
	"syscall"
)

const belowNormalPriorityClass = 0x00004000

func configureSysProcAttr(cmd *exec.Cmd, lowPriority bool) {
	flags := uint32(syscall.CREATE_NEW_PROCESS_GROUP | 0x08000000)
	if lowPriority {
		flags |= belowNormalPriorityClass
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: flags,
	}
}

// Windows has no SIGTERM. Terminate the entire Job Object when KillTree is
// active (killing grandchild Node processes behind .cmd shims), falling back
// to killing the direct child process.
func terminate(p *Process) {
	if terminateJob(p) {
		return
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}
