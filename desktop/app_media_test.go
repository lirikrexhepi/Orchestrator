package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"composer/internal/domain"
	"composer/internal/history"
	"composer/internal/mcp"
	"composer/internal/provider"
	"composer/internal/session"
)

func TestShownMediaServerSecurityAndRanges(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "sample.png")
	vidPath := filepath.Join(dir, "sample.mp4")
	imgData := []byte("0123456789abcdef")
	vidData := []byte("abcdefghijklmnopqrstuvwxyz0123456789")
	if err := os.WriteFile(imgPath, imgData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vidPath, vidData, 0o600); err != nil {
		t.Fatal(err)
	}

	app := &App{}
	srv := newArtifactMediaServer(app)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())

	ep := srv.Endpoint()
	srv.RegisterShownMedia("img-1", imgPath)
	srv.RegisterShownMedia("vid-1", vidPath)

	resp, err := http.Get(ep.BaseURL + "/shown-media?id=img-1&token=wrong")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", resp.StatusCode)
	}

	for _, badID := range []string{"unknown", "../secret", "..\\secret", url.QueryEscape(imgPath)} {
		u := ep.BaseURL + "/shown-media?id=" + badID + "&token=" + url.QueryEscape(ep.Token)
		r, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 for id=%q, got %d", badID, r.StatusCode)
		}
	}

	imgURL := srv.ShownMediaURL("img-1")
	r, err := http.Get(imgURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for registered image, got %d", r.StatusCode)
	}
	if ct := r.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png, got %q", ct)
	}
	if !bytes.Equal(body, imgData) {
		t.Fatalf("image body mismatch")
	}

	req, _ := http.NewRequest(http.MethodGet, srv.ShownMediaURL("vid-1"), nil)
	req.Header.Set("Range", "bytes=4-9")
	r, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content for video range request, got %d", r.StatusCode)
	}
	if cr := r.Header.Get("Content-Range"); cr != "bytes 4-9/36" {
		t.Fatalf("unexpected Content-Range %q", cr)
	}
	if string(body) != "efghij" {
		t.Fatalf("expected range body %q, got %q", "efghij", string(body))
	}
}

func TestShowMediaPersistenceAndResolveAfterRestart(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "frame.png")
	if err := os.WriteFile(imgPath, []byte("png-content"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := history.New(filepath.Join(dir, "history"))
	defer store.Close()
	recorder := history.NewRecorder(store)
	reg := provider.NewRegistry()
	mgr := session.NewManager(reg)
	mgr.SetRecorder(recorder)
	ws := session.NewWorkspaces()
	w := ws.Create("Test", "prompt", dir)
	recorder.OpenWorkspace(*w, "")
	task, _ := ws.AddTask(w.ID, domain.Task{
		ThreadID:    "th-1",
		WorkspaceID: w.ID,
		Title:       "Chat",
		Driver:      domain.DriverClaude,
	})
	recorder.TrackTask(*task)

	app := &App{
		manager:      mgr,
		workspaces:   ws,
		historyStore: store,
		recorder:     recorder,
	}
	app.artifactSrv = newArtifactMediaServer(app)
	if err := app.artifactSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer app.artifactSrv.Close(context.Background())

	file, err := mcp.ValidateMediaFile(imgPath, "")
	if err != nil {
		t.Fatal(err)
	}
	backend := &appMCPBackend{app: app}
	res, err := backend.ShowMedia(context.Background(), "th-1", mcp.ShowMediaRequest{
		Files:   []mcp.MediaFile{file},
		Caption: "Look here",
	})
	if err != nil {
		t.Fatalf("ShowMedia failed: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID == "" {
		t.Fatalf("unexpected ShowMedia result: %+v", res)
	}
	mediaID := res.Items[0].ID

	reloaded, err := store.Load(w.ID)
	if err != nil {
		t.Fatalf("history load failed: %v", err)
	}
	foundEvent := false
	for _, ev := range reloaded.Transcripts["th-1"] {
		if ev.Kind == domain.EventMedia && ev.Media != nil && len(ev.Media.Items) == 1 && ev.Media.Items[0].ID == mediaID {
			foundEvent = true
			if ev.Media.Caption != "Look here" {
				t.Fatalf("unexpected persisted caption %q", ev.Media.Caption)
			}
		}
	}
	if !foundEvent {
		t.Fatalf("expected persisted EventMedia in transcript")
	}

	restarted := &App{
		manager:      session.NewManager(provider.NewRegistry()),
		workspaces:   ws,
		historyStore: store,
	}
	restarted.artifactSrv = newArtifactMediaServer(restarted)
	if err := restarted.artifactSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer restarted.artifactSrv.Close(context.Background())

	if _, err := restarted.ResolveShownMedia("th-1", "forged-id"); err == nil {
		t.Fatal("expected unregistered media ID to be rejected")
	}

	resolvedURL, err := restarted.ResolveShownMedia("th-1", mediaID)
	if err != nil {
		t.Fatalf("ResolveShownMedia after restart failed: %v", err)
	}
	r, err := http.Get(resolvedURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != http.StatusOK || string(body) != "png-content" {
		t.Fatalf("unexpected response after restart: status=%d body=%q", r.StatusCode, string(body))
	}
}
