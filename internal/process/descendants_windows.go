//go:build windows

package process

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func StartedLaterWork(pid int, grace time.Duration) bool {
	rootStart, ok := processStartTime(pid)
	if !ok {
		return true
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(snapshot)

	children := make(map[uint32][]uint32)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}

	seen := map[uint32]bool{uint32(pid): true}
	queue := []uint32{uint32(pid)}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, child := range children[parent] {
			if seen[child] {
				continue
			}
			seen[child] = true
			started, alive := processStartTime(int(child))
			if !alive || started < rootStart {
				continue
			}
			if started-rootStart > grace.Nanoseconds() {
				return true
			}
			queue = append(queue, child)
		}
	}
	return false
}
