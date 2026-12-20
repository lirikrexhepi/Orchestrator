//go:build !windows

package process

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func processStartTime(pid int) (int64, bool) {
	if pid <= 0 {
		return 0, false
	}
	if err := syscall.Kill(pid, 0); err != nil {
		return 0, false
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, true
	}
	raw := string(data)
	idx := strings.LastIndex(raw, ") ")
	if idx < 0 {
		return 0, true
	}
	fields := strings.Fields(raw[idx+2:])
	// Field 22 in /proc/[pid]/stat is starttime (index 19 after ') ').
	if len(fields) <= 19 {
		return 0, true
	}
	v, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil {
		return 0, true
	}
	return v, true
}

func killPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err == nil {
		return true
	}
	return syscall.Kill(pid, syscall.SIGKILL) == nil
}
