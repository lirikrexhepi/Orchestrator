package main

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"composer/internal/service"
	"composer/internal/storage/sqlite"
)

func newTestWallpaperApp(t *testing.T) *App {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	prefRepo := sqlite.NewPreferenceRepo(db)
	provRepo := sqlite.NewProviderRepo(db)
	return &App{
		db:            db,
		prefRepo:      prefRepo,
		prefService:   service.NewPreferenceService(prefRepo, provRepo),
		wallpaperRepo: sqlite.NewWallpaperRepo(db),
	}
}

func TestSaveWallpaperPersistsAfterSourceDeleted(t *testing.T) {
	app := newTestWallpaperApp(t)
	jpegBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	src := filepath.Join(t.TempDir(), "Desktop Photo.jpeg")
	if err := os.WriteFile(src, jpegBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	saved, err := app.saveWallpaperFromPath(src)
	if err != nil {
		t.Fatalf("saveWallpaperFromPath: %v", err)
	}
	if saved == nil || !isValidWallpaperID(saved.ID) || saved.Label != "Desktop Photo" {
		t.Fatalf("unexpected saved wallpaper: %+v", saved)
	}

	// Delete the source file to verify SQLite holds the full copy independently.
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}

	cfg, err := app.GetWallpaperConfig()
	if err != nil {
		t.Fatalf("GetWallpaperConfig: %v", err)
	}
	if len(cfg.Custom) != 1 || cfg.Custom[0].ID != saved.ID || cfg.SelectedID != saved.ID {
		t.Fatalf("unexpected wallpaper config: %+v", cfg)
	}

	handler := app.wallpaperAssetMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	req := httptest.NewRequest(http.MethodGet, saved.URL, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), jpegBytes) {
		t.Fatalf("served bytes mismatch")
	}

	// Non-wallpaper paths must pass straight through.
	passReq := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	passRec := httptest.NewRecorder()
	handler.ServeHTTP(passRec, passReq)
	if passRec.Code != http.StatusTeapot {
		t.Fatalf("expected passthrough 418, got %d", passRec.Code)
	}
}

func TestSaveWallpaperRejectsSVGAndText(t *testing.T) {
	app := newTestWallpaperApp(t)
	dir := t.TempDir()

	svgPath := filepath.Join(dir, "bad.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.saveWallpaperFromPath(svgPath); err == nil {
		t.Fatal("expected svg file to be rejected")
	}

	txtPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.saveWallpaperFromPath(txtPath); err == nil {
		t.Fatal("expected text file to be rejected")
	}
}

func TestImportSelectDimAndDeleteWallpaper(t *testing.T) {
	app := newTestWallpaperApp(t)
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0D}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)

	imported, err := app.ImportCustomWallpaper("custom-legacy1", "Legacy Wall", dataURL)
	if err != nil {
		t.Fatalf("ImportCustomWallpaper: %v", err)
	}
	if imported.ID != "custom-legacy1" || imported.Label != "Legacy Wall" {
		t.Fatalf("unexpected imported wallpaper: %+v", imported)
	}

	if err := app.SelectWallpaper(imported.ID); err != nil {
		t.Fatalf("SelectWallpaper: %v", err)
	}
	if err := app.SetWallpaperDim(150); err != nil {
		t.Fatalf("SetWallpaperDim(150): %v", err)
	}
	cfg, err := app.GetWallpaperConfig()
	if err != nil {
		t.Fatalf("GetWallpaperConfig: %v", err)
	}
	if cfg.SelectedID != imported.ID || !cfg.HasDim || cfg.Dim != 100 {
		t.Fatalf("unexpected config after select/dim(150): %+v", cfg)
	}

	if err := app.SetWallpaperDim(-12); err != nil {
		t.Fatalf("SetWallpaperDim(-12): %v", err)
	}
	cfg, err = app.GetWallpaperConfig()
	if err != nil {
		t.Fatalf("GetWallpaperConfig: %v", err)
	}
	if !cfg.HasDim || cfg.Dim != 0 {
		t.Fatalf("expected dim clamped to 0, got %+v", cfg)
	}

	if err := app.DeleteCustomWallpaper(imported.ID); err != nil {
		t.Fatalf("DeleteCustomWallpaper: %v", err)
	}
	cfg, err = app.GetWallpaperConfig()
	if err != nil {
		t.Fatalf("GetWallpaperConfig after delete: %v", err)
	}
	if len(cfg.Custom) != 0 || cfg.SelectedID != "" {
		t.Fatalf("expected empty list and cleared selection, got %+v", cfg)
	}

	handler := app.wallpaperAssetMiddleware(http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodGet, imported.URL, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", rec.Code)
	}
}
