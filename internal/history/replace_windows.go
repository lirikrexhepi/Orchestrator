//go:build windows

package history

import (
	"time"

	"golang.org/x/sys/windows"
)

func replaceFile(tempPath, destPath string) error {
	from, err := windows.UTF16PtrFromString(tempPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(destPath)
	if err != nil {
		return err
	}
	var moveErr error
	for attempt := 0; attempt < 10; attempt++ {
		moveErr = windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if moveErr == nil {
			return nil
		}
		time.Sleep(time.Duration(15*(attempt+1)) * time.Millisecond)
	}
	return moveErr
}
