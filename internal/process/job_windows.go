//go:build windows

package process

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type jobObject struct {
	handle windows.Handle
}

const (
	jobObjectLimitPriorityClass      = 0x00000020
	jobObjectCpuRateControlInfoClass = 15
	jobObjectCpuRateControlEnable    = 0x00000001
	jobObjectCpuRateControlHardCap   = 0x00000004
	// Cap background bot process trees (including go test, vite/tsc, node, git) to 15% total CPU
	// at IDLE priority so foreground apps and live interactive agents never lag.
	lowPriorityCPURateCap = 1500
)

type jobObjectCPURateControlInfo struct {
	ControlFlags uint32
	CpuRate      uint32
}

func attachJob(p *Process, ownProcessOnly bool, lowPriority bool) {
	if p.cmd.Process == nil {
		return
	}

	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}

	flags := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	if ownProcessOnly {
		flags |= windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK
	}
	basic := windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
		LimitFlags: flags,
	}
	if lowPriority {
		basic.LimitFlags |= jobObjectLimitPriorityClass
		basic.PriorityClass = windows.IDLE_PRIORITY_CLASS
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: basic,
	}
	if _, err := windows.SetInformationJobObject(
		handle,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(handle)
		return
	}

	if lowPriority {
		rate := jobObjectCPURateControlInfo{
			ControlFlags: jobObjectCpuRateControlEnable | jobObjectCpuRateControlHardCap,
			CpuRate:      lowPriorityCPURateCap,
		}
		_, _ = windows.SetInformationJobObject(
			handle,
			jobObjectCpuRateControlInfoClass,
			uintptr(unsafe.Pointer(&rate)),
			uint32(unsafe.Sizeof(rate)),
		)
	}

	target, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(p.cmd.Process.Pid),
	)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return
	}
	defer windows.CloseHandle(target)

	if err := windows.AssignProcessToJobObject(handle, target); err != nil {
		_ = windows.CloseHandle(handle)
		return
	}

	p.mu.Lock()
	p.job = &jobObject{handle: handle}
	p.mu.Unlock()
}

func terminateJob(p *Process) bool {
	p.mu.Lock()
	job, _ := p.job.(*jobObject)
	p.mu.Unlock()

	if job == nil {
		return false
	}
	return windows.TerminateJobObject(job.handle, 1) == nil
}

func closeJob(p *Process) bool {
	p.mu.Lock()
	job, _ := p.job.(*jobObject)
	p.job = nil
	p.mu.Unlock()

	if job == nil {
		return false
	}
	_ = windows.CloseHandle(job.handle)
	return true
}
