package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClearMarkedCachesKeepsSignIns(t *testing.T) {
	base := t.TempDir()
	t.Setenv("AppData", base)
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("ORCHESTRATOR_PROFILE", "cachetest")
	marked := filepath.Join(configRoot(), "browser-webview2", "EBWebView", "Default")
	unmarked := filepath.Join(configRoot(), "browser-profile", "Default")
	for _, profile := range []string{marked, unmarked} {
		for _, dir := range []string{"Cache/Cache_Data", "Code Cache/js", "Network"} {
			if err := os.MkdirAll(filepath.Join(profile, dir), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(profile, dir, "data"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if cacheBytes(marked) != 2 {
		t.Fatalf("cache size = %d, want only the two cache files", cacheBytes(marked))
	}
	if err := os.WriteFile(filepath.Join(marked, cacheMarkerFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	clearMarkedCaches()

	gone := func(path string) bool { _, err := os.Stat(path); return os.IsNotExist(err) }
	deadline := time.Now().Add(5 * time.Second)
	for !gone(filepath.Join(marked, "Code Cache"+staleCacheSuffix)) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !gone(filepath.Join(marked, "Cache")) || !gone(filepath.Join(marked, "Code Cache")) || !gone(filepath.Join(marked, cacheMarkerFile)) {
		t.Fatal("marked caches were not cleared")
	}
	if gone(filepath.Join(marked, "Network", "data")) || gone(filepath.Join(unmarked, "Cache", "Cache_Data", "data")) {
		t.Fatal("cleared something other than the marked caches")
	}
}
