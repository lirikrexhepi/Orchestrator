//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
)

func copyImageBytesToClipboard(_ []byte) error {
	return errors.New("image clipboard copy is currently implemented on Windows")
}

func openInFileExplorer(path string) error {
	dir := filepath.Dir(path)
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}
