package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"composer/internal/logger"
	"composer/internal/storage/sqlite"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	wallpaperRoutePrefix      = "/user-wallpapers/"
	wallpaperSelectedPrefKey  = "wallpaper_selected"
	wallpaperDimPrefKey       = "wallpaper_dim"
	maxCustomWallpaperBytes   = 25 << 20
	maxCustomFontBytes        = 20 << 20
	maxStoredCustomWallpapers = 24
	defaultWallpaperDim       = 74
)

type CustomWallpaper struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

type WallpaperConfig struct {
	Custom     []CustomWallpaper `json:"custom"`
	SelectedID string            `json:"selectedId"`
	Dim        int               `json:"dim"`
	HasDim     bool              `json:"hasDim"`
}

type PickedFontFile struct {
	Name       string `json:"name"`
	DataBase64 string `json:"dataBase64"`
}

func wallpaperURL(id string) string {
	return wallpaperRoutePrefix + url.PathEscape(id)
}

func isValidWallpaperID(id string) bool {
	if !strings.HasPrefix(id, "custom-") || len(id) < 8 || len(id) > 96 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func isAllowedWallpaperMIME(mimeType string) bool {
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/avif":
		return true
	default:
		return false
	}
}

func detectWallpaperMIME(filePath string, data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	if ext == ".svg" || ext == ".svgz" {
		return "", false
	}
	// Reject XML/SVG payloads before any fallback check so scripts can never run on same-origin.
	trimmed := bytes.TrimSpace(data[:min(len(data), 512)])
	lowerHead := bytes.ToLower(trimmed)
	if bytes.HasPrefix(lowerHead, []byte("<svg")) || bytes.Contains(lowerHead, []byte("<svg")) {
		return "", false
	}

	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "image/png", true
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg", true
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", true
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return "image/bmp", true
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		major := string(data[8:12])
		if major == "avif" || major == "avis" {
			return "image/avif", true
		}
		if major == "mif1" || major == "msf1" {
			boxEnd := min(len(data), 64)
			if bytes.Contains(data[12:boxEnd], []byte("avif")) || bytes.Contains(data[12:boxEnd], []byte("avis")) {
				return "image/avif", true
			}
		}
	}

	detected := strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0])
	if isAllowedWallpaperMIME(detected) {
		return detected, true
	}
	return "", false
}

func newCustomWallpaperID() string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	return "custom-" + strconv.FormatInt(time.Now().UnixMilli(), 36) + "-" + hex.EncodeToString(buf[:])
}

func cleanWallpaperLabel(filePath string) string {
	base := filepath.Base(strings.TrimSpace(filePath))
	ext := filepath.Ext(base)
	label := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if label == "" {
		return "Custom"
	}
	return label
}

func clampWallpaperDim(dim int) int {
	if dim < 0 {
		return 0
	}
	if dim > 100 {
		return 100
	}
	return dim
}

func (a *App) wallpaperContext() context.Context {
	if a != nil && a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) saveWallpaperFromPath(filePath string) (*CustomWallpaper, error) {
	if a == nil || a.wallpaperRepo == nil {
		return nil, errors.New("wallpaper storage unavailable")
	}
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return nil, nil
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("That file is not a supported image.")
	}
	if info.Size() <= 0 {
		return nil, errors.New("That image file is empty.")
	}
	if info.Size() > maxCustomWallpaperBytes {
		return nil, fmt.Errorf("Image is too large (max %d MB).", maxCustomWallpaperBytes/(1<<20))
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	mimeType, ok := detectWallpaperMIME(filePath, data)
	if !ok {
		return nil, errors.New("That file is not a supported image.")
	}

	id := newCustomWallpaperID()
	label := cleanWallpaperLabel(filePath)
	ctx := a.wallpaperContext()
	if err := a.wallpaperRepo.Save(ctx, sqlite.WallpaperRecord{
		WallpaperMeta: sqlite.WallpaperMeta{
			ID:        id,
			Label:     label,
			MimeType:  mimeType,
			CreatedAt: time.Now().UTC(),
		},
		Data: data,
	}); err != nil {
		return nil, err
	}
	if err := a.wallpaperRepo.PruneOldest(ctx, maxStoredCustomWallpapers, id); err != nil {
		logger.Warnf("App", "Failed to prune old custom wallpapers: %v", err)
	}
	if a.prefService != nil {
		if err := a.SetUserPreference(wallpaperSelectedPrefKey, id); err != nil {
			logger.Warnf("App", "Failed to save selected wallpaper preference: %v", err)
		}
	}
	return &CustomWallpaper{
		ID:    id,
		Label: label,
		URL:   wallpaperURL(id),
	}, nil
}

func (a *App) GetWallpaperConfig() (WallpaperConfig, error) {
	cfg := WallpaperConfig{
		Custom: make([]CustomWallpaper, 0),
		Dim:    defaultWallpaperDim,
	}
	if a != nil && a.wallpaperRepo != nil {
		metas, err := a.wallpaperRepo.List(a.wallpaperContext())
		if err != nil {
			return cfg, err
		}
		for _, m := range metas {
			cfg.Custom = append(cfg.Custom, CustomWallpaper{
				ID:    m.ID,
				Label: m.Label,
				URL:   wallpaperURL(m.ID),
			})
		}
	}
	if a != nil && a.prefService != nil {
		if sel, err := a.GetUserPreference(wallpaperSelectedPrefKey); err == nil {
			cfg.SelectedID = strings.TrimSpace(sel)
		}
		if rawDim, err := a.GetUserPreference(wallpaperDimPrefKey); err == nil && strings.TrimSpace(rawDim) != "" {
			if parsed, err := strconv.Atoi(strings.TrimSpace(rawDim)); err == nil {
				cfg.Dim = clampWallpaperDim(parsed)
				cfg.HasDim = true
			}
		}
	}
	return cfg, nil
}

func (a *App) ChooseWallpaper() (*CustomWallpaper, error) {
	picked, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose a wallpaper image",
		Filters: []runtime.FileFilter{
			{DisplayName: "Images (*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp;*.avif)", Pattern: "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp;*.avif"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(picked) == "" {
		return nil, nil
	}
	return a.saveWallpaperFromPath(picked)
}

func (a *App) ImportCustomWallpaper(id, label, dataURL string) (*CustomWallpaper, error) {
	if a == nil || a.wallpaperRepo == nil {
		return nil, errors.New("wallpaper storage unavailable")
	}
	raw := strings.TrimSpace(dataURL)
	if !strings.HasPrefix(raw, "data:") {
		return nil, errors.New("Invalid image data.")
	}
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		return nil, errors.New("Invalid image data.")
	}
	meta := strings.ToLower(raw[5:comma])
	if !strings.Contains(meta, ";base64") {
		return nil, errors.New("Invalid image data.")
	}
	declaredMIME := strings.TrimSpace(strings.Split(meta, ";")[0])
	if declaredMIME == "image/svg+xml" {
		return nil, errors.New("That file is not a supported image.")
	}
	data, err := base64.StdEncoding.DecodeString(raw[comma+1:])
	if err != nil {
		return nil, errors.New("Could not decode image data.")
	}
	if len(data) == 0 {
		return nil, errors.New("That image file is empty.")
	}
	if len(data) > maxCustomWallpaperBytes {
		return nil, fmt.Errorf("Image is too large (max %d MB).", maxCustomWallpaperBytes/(1<<20))
	}
	mimeType, ok := detectWallpaperMIME("", data)
	if !ok {
		return nil, errors.New("That file is not a supported image.")
	}

	targetID := strings.TrimSpace(id)
	if !isValidWallpaperID(targetID) {
		targetID = newCustomWallpaperID()
	}
	cleanLabel := strings.TrimSpace(label)
	if cleanLabel == "" {
		cleanLabel = "Custom"
	}

	ctx := a.wallpaperContext()
	if err := a.wallpaperRepo.Save(ctx, sqlite.WallpaperRecord{
		WallpaperMeta: sqlite.WallpaperMeta{
			ID:        targetID,
			Label:     cleanLabel,
			MimeType:  mimeType,
			CreatedAt: time.Now().UTC(),
		},
		Data: data,
	}); err != nil {
		return nil, err
	}
	if err := a.wallpaperRepo.PruneOldest(ctx, maxStoredCustomWallpapers, targetID); err != nil {
		logger.Warnf("App", "Failed to prune old custom wallpapers: %v", err)
	}
	return &CustomWallpaper{
		ID:    targetID,
		Label: cleanLabel,
		URL:   wallpaperURL(targetID),
	}, nil
}

func (a *App) SelectWallpaper(id string) error {
	return a.SetUserPreference(wallpaperSelectedPrefKey, strings.TrimSpace(id))
}

func (a *App) SetWallpaperDim(dim int) error {
	return a.SetUserPreference(wallpaperDimPrefKey, strconv.Itoa(clampWallpaperDim(dim)))
}

func (a *App) DeleteCustomWallpaper(id string) error {
	if a == nil || a.wallpaperRepo == nil {
		return errors.New("wallpaper storage unavailable")
	}
	id = strings.TrimSpace(id)
	if !isValidWallpaperID(id) {
		return errors.New("invalid wallpaper id")
	}
	ctx := a.wallpaperContext()
	if err := a.wallpaperRepo.Delete(ctx, id); err != nil {
		return err
	}
	if a.prefService != nil {
		if sel, err := a.GetUserPreference(wallpaperSelectedPrefKey); err == nil && strings.TrimSpace(sel) == id {
			_ = a.SetUserPreference(wallpaperSelectedPrefKey, "")
		}
	}
	return nil
}

func isAllowedFontExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".otf", ".woff", ".woff2":
		return true
	default:
		return false
	}
}

func (a *App) ChooseFontFiles() ([]PickedFontFile, error) {
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose font files",
		Filters: []runtime.FileFilter{
			{DisplayName: "Fonts (*.ttf;*.otf;*.woff;*.woff2)", Pattern: "*.ttf;*.otf;*.woff;*.woff2"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return nil, err
	}
	files := make([]PickedFontFile, 0, len(paths))
	for _, p := range paths {
		if !isAllowedFontExt(p) {
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxCustomFontBytes {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		files = append(files, PickedFontFile{
			Name:       filepath.Base(p),
			DataBase64: base64.StdEncoding.EncodeToString(data),
		})
	}
	return files, nil
}

func (a *App) wallpaperAssetMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, wallpaperRoutePrefix) {
			if next != nil {
				next.ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rawID := strings.TrimPrefix(r.URL.Path, wallpaperRoutePrefix)
		id, err := url.PathUnescape(rawID)
		if err != nil || !isValidWallpaperID(id) || a == nil || a.wallpaperRepo == nil {
			http.NotFound(w, r)
			return
		}
		rec, err := a.wallpaperRepo.Get(r.Context(), id)
		if err != nil || rec == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", rec.MimeType)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, rec.ID, rec.CreatedAt, bytes.NewReader(rec.Data))
	})
}
