//go:build !windows

package main

func setWindowIcon(_, _ []byte) error {
	return nil
}

func primaryWindowHWND() uintptr {
	return 0
}
