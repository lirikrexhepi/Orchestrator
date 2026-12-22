package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"composer/internal/domain"
)

type fakeMediaBackend struct {
	mockBackend
	lastThread string
	lastReq    ShowMediaRequest
	result     ShowMediaResult
	err        error
}

func (f *fakeMediaBackend) ShowMedia(ctx context.Context, callerThreadID string, req ShowMediaRequest) (ShowMediaResult, error) {
	f.lastThread = callerThreadID
	f.lastReq = req
	if f.err != nil {
		return ShowMediaResult{}, f.err
	}
	return f.result, nil
}

func TestShowMediaToolsForScope(t *testing.T) {
	scopes := []CallerScope{
		{ThreadID: "t-agent", Permission: domain.PermissionDefault},
		{ThreadID: "t-sub", Permission: domain.PermissionDefault, IsSubagent: true},
		{ThreadID: "t-coord", Permission: domain.PermissionDefault, IsBot: true, BotMode: "coordinator"},
		{ThreadID: "t-worker", Permission: domain.PermissionDefault, IsBot: true, BotMode: "worker"},
	}
	for _, scope := range scopes {
		found := false
		for _, tool := range ToolsForScope(scope) {
			if tool.Name == "show_media" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected show_media in ToolsForScope for %+v", scope)
		}
	}
	if !IsKnownTool("show_media") {
		t.Fatal("expected IsKnownTool(\"show_media\") to be true")
	}
}

func TestValidateMediaFile(t *testing.T) {
	dir := t.TempDir()

	writeFile := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	validCases := []struct {
		name string
		kind string
		mime string
	}{
		{"a.png", "image", "image/png"},
		{"b.jpg", "image", "image/jpeg"},
		{"c.JPEG", "image", "image/jpeg"},
		{"d.gif", "image", "image/gif"},
		{"e.webp", "image", "image/webp"},
		{"f.mp4", "video", "video/mp4"},
		{"g.webm", "video", "video/webm"},
		{"h.mov", "video", "video/quicktime"},
	}
	for _, tc := range validCases {
		p := writeFile(tc.name, []byte("payload"))
		got, err := ValidateMediaFile(p, "")
		if err != nil {
			t.Fatalf("expected %s to be valid, got err=%v", tc.name, err)
		}
		if got.Kind != tc.kind || got.MimeType != tc.mime {
			t.Fatalf("%s: got kind=%q mime=%q, want kind=%q mime=%q", tc.name, got.Kind, got.MimeType, tc.kind, tc.mime)
		}
		if got.Size != int64(len("payload")) {
			t.Fatalf("%s: got size=%d, want %d", tc.name, got.Size, len("payload"))
		}
	}

	rel, err := ValidateMediaFile("a.png", dir)
	if err != nil {
		t.Fatalf("expected relative path to resolve against cwd: %v", err)
	}
	if !filepath.IsAbs(rel.Path) {
		t.Fatalf("expected absolute path, got %q", rel.Path)
	}

	if _, err := ValidateMediaFile(filepath.Join(dir, "missing.png"), ""); err == nil {
		t.Fatal("expected missing file to fail")
	}

	if _, err := ValidateMediaFile(dir, ""); err == nil {
		t.Fatal("expected directory to fail")
	}

	badExt := writeFile("notes.txt", []byte("hi"))
	if _, err := ValidateMediaFile(badExt, ""); err == nil {
		t.Fatal("expected unsupported extension to fail")
	}

	bigImg := writeFile("big.png", make([]byte, 32))
	if _, err := ValidateMediaFileWithLimits(bigImg, "", 16, 64); err == nil {
		t.Fatal("expected oversized image to fail")
	}

	bigVid := writeFile("big.mp4", make([]byte, 80))
	if _, err := ValidateMediaFileWithLimits(bigVid, "", 16, 64); err == nil {
		t.Fatal("expected oversized video to fail")
	}

	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "trick.png")
		if err := os.Symlink(badExt, link); err == nil {
			if _, err := ValidateMediaFile(link, ""); err == nil {
				t.Fatal("expected symlink to disallowed extension to fail")
			}
		}
	}
}

func TestExecuteShowMedia(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "shot.png")
	vid := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(img, []byte("imgbytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vid, []byte("vidbytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	fb := &fakeMediaBackend{
		result: ShowMediaResult{
			Items: []ShowMediaItem{
				{ID: "m1", Path: img, Name: "shot.png", Kind: "image", MimeType: "image/png", Size: 8},
			},
			Caption: "Preview",
		},
	}
	scope := CallerScope{ThreadID: "th-media", Cwd: dir, Permission: domain.PermissionDefault}

	res := executeTool(context.Background(), fb, scope, "show_media", json.RawMessage(`{"path":"shot.png","caption":"Preview"}`))
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	if fb.lastThread != "th-media" || len(fb.lastReq.Files) != 1 || fb.lastReq.Caption != "Preview" {
		t.Fatalf("unexpected backend call: thread=%q req=%+v", fb.lastThread, fb.lastReq)
	}

	res = executeTool(context.Background(), fb, scope, "show_media", json.RawMessage(`{"paths":["shot.png","clip.mp4"]}`))
	if res.IsError {
		t.Fatalf("unexpected error for paths array: %+v", res)
	}
	if len(fb.lastReq.Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(fb.lastReq.Files))
	}

	res = executeTool(context.Background(), fb, scope, "show_media", json.RawMessage(`{}`))
	if !res.IsError {
		t.Fatal("expected error when neither path nor paths is provided")
	}

	res = executeTool(context.Background(), fb, scope, "show_media", json.RawMessage(`{"path":"missing.png"}`))
	if !res.IsError {
		t.Fatal("expected error for missing file")
	}

	res = executeTool(context.Background(), fb, scope, "show_media", json.RawMessage(`{"path":"shot.png","extra":1}`))
	if !res.IsError || !strings.Contains(res.Content[0].Text, "unknown argument") {
		t.Fatalf("expected unknown argument error, got %+v", res)
	}
}
