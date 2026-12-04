//go:build !windows

package history

import "os"

func replaceFile(tempPath, destPath string) error {
	return os.Rename(tempPath, destPath)
}
