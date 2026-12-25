package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"composer/internal/domain"
)

func TestMidTaskNote(t *testing.T) {
	child := []domain.Task{{ThreadID: "task-2-abc"}}
	if got := midTaskNote("hello", false, nil); got != "" {
		t.Fatalf("idle thread should get no note, got %q", got)
	}
	if got := midTaskNote("/compact", true, child); got != "" {
		t.Fatalf("slash command must stay untouched, got %q", got)
	}
	got := midTaskNote("how close are we?", true, child)
	if !strings.Contains(got, "answer that first") || !strings.Contains(got, "task-2-abc") || !strings.Contains(got, "were not stopped") {
		t.Fatalf("note misses guidance: %q", got)
	}
	if got := midTaskNote("hi", false, child); strings.Contains(got, "answer that first") || !strings.Contains(got, "task-2-abc") {
		t.Fatalf("idle parent with running children: %q", got)
	}
}

func TestViewableMediaAllowsImagesButNotOtherFiles(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]bool{"sofa.jpg": true, "clip.mp4": true, "token.txt": false, "id_rsa": false} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := viewableMedia(p); got != want {
			t.Errorf("viewableMedia(%s) = %v, want %v", name, got, want)
		}
	}
	if viewableMedia(`\\server\share\sofa.jpg`) {
		t.Error("network paths must stay blocked")
	}
}
