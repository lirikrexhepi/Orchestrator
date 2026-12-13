package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"composer/internal/domain"
)

func TestArtifactWatcher_UserFacingMetadataOpensOnResult(t *testing.T) {
	var w artifactWatcher
	path := `C:\Users\PC\AppData\Roaming\composer\accounts\test\brain\conv-1\plan.md`

	if _, ok := w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolCall,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:       "call-1",
			Name:     "write_file",
			Category: domain.ToolCategoryWrite,
			Input: map[string]any{
				"Path": path,
				"ArtifactMetadata": map[string]any{
					"UserFacing": true,
					"Summary":    "Plan",
				},
			},
		},
	}); ok {
		t.Fatal("expected EventToolCall not to emit immediately")
	}

	item, ok := w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolResult,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:     "call-1",
			Name:   "write_file",
			Status: domain.ToolCompleted,
		},
	})
	if !ok {
		t.Fatal("expected EventToolResult to emit artifact")
	}
	if item.threadID != "thread-1" || item.path != path || item.title != "plan.md" {
		t.Fatalf("unexpected artifact item: %+v", item)
	}
}

func TestArtifactWatcher_NonUserFacingMetadataDoesNotOpen(t *testing.T) {
	var w artifactWatcher
	path := `C:\Users\PC\AppData\Roaming\composer\accounts\test\brain\conv-1\internal.md`

	w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolCall,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:   "call-2",
			Name: "write_file",
			Input: map[string]any{
				"Path": path,
				"ArtifactMetadata": map[string]any{
					"UserFacing": false,
				},
			},
		},
	})

	if _, ok := w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolResult,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:     "call-2",
			Name:   "write_file",
			Status: domain.ToolCompleted,
		},
	}); ok {
		t.Fatal("expected non-user-facing artifact not to auto-open")
	}
}

func TestArtifactWatcher_BrainScratchAndRepoFilesDoNotOpen(t *testing.T) {
	var w artifactWatcher

	cases := []string{
		`C:\Users\PC\AppData\Roaming\composer\brain\conv-1\scratch\shot.png`,
		`C:\Users\PC\AppData\Roaming\composer\brain\conv-1\.system_generated\out.txt`,
		`C:\Users\PC\Projects\hobby\orchestrator\desktop\app.go`,
	}
	for i, path := range cases {
		id := "call-skip-" + string(rune('a'+i))
		w.observe(domain.RuntimeEvent{
			Kind:     domain.EventToolCall,
			ThreadID: "thread-1",
			Tool: &domain.ToolCall{
				ID:    id,
				Name:  "write_file",
				Input: map[string]any{"Path": path},
			},
		})
		if _, ok := w.observe(domain.RuntimeEvent{
			Kind:     domain.EventToolResult,
			ThreadID: "thread-1",
			Tool: &domain.ToolCall{
				ID:     id,
				Name:   "write_file",
				Status: domain.ToolCompleted,
			},
		}); ok {
			t.Fatalf("expected %s not to auto-open", path)
		}
	}
}

func TestArtifactWatcher_FailedWriteDoesNotOpen(t *testing.T) {
	var w artifactWatcher
	path := `C:\Users\PC\AppData\Roaming\composer\brain\conv-1\report.md`

	w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolCall,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:    "call-fail",
			Name:  "write_file",
			Input: map[string]any{"Path": path},
		},
	})
	if _, ok := w.observe(domain.RuntimeEvent{
		Kind:     domain.EventToolResult,
		ThreadID: "thread-1",
		Tool: &domain.ToolCall{
			ID:     "call-fail",
			Name:   "write_file",
			Status: domain.ToolFailed,
		},
	}); ok {
		t.Fatal("expected failed write not to auto-open")
	}
}

func TestResolveArtifact_AllowsAppDataComposerBrainPath(t *testing.T) {
	fakeHome := filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "orchestrator-fake-home")
	fakeRoaming := filepath.Join(fakeHome, "AppData", "Roaming")
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("HOME", fakeHome)
	t.Setenv("APPDATA", fakeRoaming)
	t.Setenv("XDG_CONFIG_HOME", fakeRoaming)
	t.Setenv("COMPOSER_PROFILE", "custom-test-profile")

	app := &App{}
	roots := app.allowedArtifactRoots("")

	brainImg := filepath.Join(fakeRoaming, "composer", "accounts", "acct-1", "brain", "conv-1", "bots-overview.png")
	allowed := false
	for _, r := range roots {
		if pathWithinRoot(brainImg, r) {
			allowed = true
			break
		}
	}
	if !allowed {
		t.Fatalf("expected brain path %s to be within allowedArtifactRoots %v", brainImg, roots)
	}

	outside := filepath.Join(fakeHome, "unrelated-secrets", "token.txt")
	for _, r := range roots {
		if pathWithinRoot(outside, r) {
			t.Fatalf("expected outside path %s not to match root %s", outside, r)
		}
	}
}

func TestResolveArtifact_HTMLSVGAndStripLeadingSlashDrivePath(t *testing.T) {
	tmp := t.TempDir()
	htmlPath := filepath.Join(tmp, "preview.html")
	svgPath := filepath.Join(tmp, "diagram.svg")

	if err := os.WriteFile(htmlPath, []byte("<h1>Hello</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}

	app := &App{}
	htmlInfo, err := app.ResolveArtifact(htmlPath, tmp)
	if err != nil {
		t.Fatalf("ResolveArtifact html failed: %v", err)
	}
	if htmlInfo.Kind != "html" || htmlInfo.Content != "<h1>Hello</h1>" {
		t.Fatalf("unexpected html artifact info: %+v", htmlInfo)
	}

	svgInfo, err := app.ResolveArtifact(svgPath, tmp)
	if err != nil {
		t.Fatalf("ResolveArtifact svg failed: %v", err)
	}
	if svgInfo.Kind != "svg" || svgInfo.Content == "" {
		t.Fatalf("unexpected svg artifact info: %+v", svgInfo)
	}

	if runtime.GOOS == "windows" {
		got := stripFileURIAndAnchor("/C:/Users/PC/AppData/Roaming/composer/brain/1/shot.png")
		want := `C:\Users\PC\AppData\Roaming\composer\brain\1\shot.png`
		if got != want {
			t.Fatalf("stripFileURIAndAnchor leading-slash drive path = %q, want %q", got, want)
		}
	}
}
