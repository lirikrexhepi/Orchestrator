package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/mcp"
	"composer/internal/provider"
	"composer/internal/session"
)

func TestSecretBrokerRedactsEventsAndHistory(t *testing.T) {
	reg := provider.NewRegistry()
	mgr := session.NewManager(reg)
	app := &App{manager: mgr}
	app.secrets = newSecretBroker(app)

	secretVal := "super-secret-token-xyz-987"

	// Redact request_secret tool.result output at the session.Manager layer.
	mgr.RecordBridgedEvent(domain.RuntimeEvent{
		Kind:     domain.EventToolCall,
		ThreadID: "th-1",
		Tool: &domain.ToolCall{
			ID:     "tool-sec-1",
			Name:   "mcp__orchestrator__request_secret",
			Status: domain.ToolInProgress,
		},
	})
	mgr.RecordBridgedEvent(domain.RuntimeEvent{
		Kind:     domain.EventToolResult,
		ThreadID: "th-1",
		Tool: &domain.ToolCall{
			ID:     "tool-sec-1",
			Name:   "mcp__orchestrator__request_secret",
			Status: domain.ToolCompleted,
			Output: secretVal,
		},
	})

	hist := mgr.History("th-1")
	for _, ev := range hist {
		if ev.Tool != nil && strings.Contains(ev.Tool.Output, secretVal) {
			t.Fatalf("raw secret leaked into manager history: %q", ev.Tool.Output)
		}
	}

	// Verify live Request/SubmitSecret flow emits secret events without leaking the value.
	ch, unsub := mgr.Bus().Subscribe()
	defer unsub()

	type outcome struct {
		res mcp.SecretRequestResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := app.secrets.Request(context.Background(), "th-1", mcp.SecretRequestInput{
			Name:        "OpenAI Key",
			Description: "Used for integration test",
			EnvVar:      "OPENAI_API_KEY",
		})
		done <- outcome{res: res, err: err}
	}()

	var requestID string
	deadline := time.After(2 * time.Second)
	for requestID == "" {
		select {
		case ev := <-ch:
			if ev.Kind == domain.EventSecretRequest && ev.Secret != nil {
				requestID = ev.Secret.RequestID
			}
		case <-deadline:
			t.Fatal("timed out waiting for EventSecretRequest")
		}
	}

	if err := app.SubmitSecret(requestID, secretVal); err != nil {
		t.Fatalf("SubmitSecret failed: %v", err)
	}

	out := <-done
	if out.err != nil {
		t.Fatalf("Request failed: %v", out.err)
	}
	if out.res.Value != secretVal || out.res.Cancelled {
		t.Fatalf("unexpected Request result: %+v", out.res)
	}

	// Ensure neither emitted events nor history (including echoed or chunked thoughts) contain the submitted value.
	mgr.RecordBridgedEvent(domain.RuntimeEvent{
		Kind:     domain.EventAgentThought,
		ThreadID: "th-1",
		TurnID:   "turn-sec",
		ItemID:   "item-sec",
		Text:     "Thinking about " + secretVal,
	})
	// Chunked token deltas across the same item that reassemble secretVal must also be scrubbed.
	parts := []string{secretVal[:6], secretVal[6:15], secretVal[15:]}
	for _, part := range parts {
		mgr.RecordBridgedEvent(domain.RuntimeEvent{
			Kind:     domain.EventAgentThought,
			ThreadID: "th-1",
			TurnID:   "turn-sec",
			ItemID:   "item-chunk",
			Delta:    true,
			Text:     part,
		})
	}
	for _, ev := range mgr.History("th-1") {
		if strings.Contains(ev.Text, secretVal) {
			t.Fatalf("secret leaked in event text: %+v", ev)
		}
	}
}
