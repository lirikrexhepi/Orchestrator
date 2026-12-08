//go:build !windows

package browser

func newNativeHost(_ *Manager, _ string) nativeHostBackend {
	return nil
}
