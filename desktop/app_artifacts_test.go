package main

import (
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
