package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"composer/internal/logger"
)

const (
	cacheLimitBytes  = 250 << 20
	cacheMarkerFile  = "clear-cache.marker"
	staleCacheSuffix = ".stale"
)

var clearableCaches = []string{"Cache", "Code Cache"}

func cacheProfiles() []string {
	root := configRoot()
	profiles := []string{
		filepath.Join(root, "browser-webview2", "EBWebView", "Default"),
		filepath.Join(root, "browser-profile", "Default"),
	}
	if profileSuffix() != "" {
		return append(profiles, filepath.Join(root, "webview2", "EBWebView", "Default"))
	}
	dir, dirErr := os.UserConfigDir()
	exe, exeErr := os.Executable()
	if dirErr == nil && exeErr == nil {
		profiles = append(profiles, filepath.Join(dir, filepath.Base(exe), "EBWebView", "Default"))
	}
	return profiles
}

func cacheBytes(profile string) int64 {
	var total int64
	for _, name := range clearableCaches {
		_ = filepath.WalkDir(filepath.Join(profile, name), func(_ string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if info, infoErr := entry.Info(); infoErr == nil {
				total += info.Size()
			}
			return nil
		})
	}
	return total
}

func markLargeCaches() {
	for _, profile := range cacheProfiles() {
		if size := cacheBytes(profile); size > cacheLimitBytes {
			logger.Infof("Caches", "%s holds %d MB of browser cache; clearing it on the next start", filepath.Base(filepath.Dir(profile)), size>>20)
			_ = os.WriteFile(filepath.Join(profile, cacheMarkerFile), nil, 0o644)
		}
	}
}

func clearMarkedCaches() {
	var stale []string
	for _, profile := range cacheProfiles() {
		marker := filepath.Join(profile, cacheMarkerFile)
		if _, err := os.Stat(marker); err != nil {
			continue
		}
		moved := true
		for _, name := range clearableCaches {
			from := filepath.Join(profile, name)
			to := from + staleCacheSuffix
			if _, err := os.Stat(to); err == nil {
				stale = append(stale, to)
				moved = false
				continue
			}
			err := os.Rename(from, to)
			if err == nil {
				stale = append(stale, to)
			} else if !os.IsNotExist(err) {
				moved = false
			}
		}
		if moved {
			_ = os.Remove(marker)
		}
	}
	if len(stale) == 0 {
		return
	}
	go func() {
		for _, dir := range stale {
			if strings.HasSuffix(dir, staleCacheSuffix) {
				_ = os.RemoveAll(dir)
			}
		}
	}()
}
