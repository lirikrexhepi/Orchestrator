package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
	"composer/internal/logger"
	"composer/internal/mcp"
)

type pendingSecret struct {
	threadID string
	req      mcp.SecretRequestInput
	ch       chan mcp.SecretRequestResult
	done     bool
}

type secretBroker struct {
	app     *App
	mu      sync.Mutex
	seq     uint64
	pending map[string]*pendingSecret
}

func newSecretBroker(app *App) *secretBroker {
	return &secretBroker{
		app:     app,
		pending: make(map[string]*pendingSecret),
	}
}

// Request emits a masked secret prompt event into the caller thread and blocks
// until the user submits or cancels, or the MCP request context ends.
// Neither emitted events nor logs ever carry the secret value.
func (b *secretBroker) Request(ctx context.Context, threadID string, req mcp.SecretRequestInput) (mcp.SecretRequestResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return mcp.SecretRequestResult{}, fmt.Errorf("secret name is required")
	}
	req.Name = name

	b.mu.Lock()
	b.seq++
	requestID := fmt.Sprintf("sec-%d-%d", time.Now().UnixMilli(), b.seq)
	ps := &pendingSecret{
		threadID: threadID,
		req:      req,
		ch:       make(chan mcp.SecretRequestResult, 1),
	}
	b.pending[requestID] = ps
	b.mu.Unlock()

	logger.Infof("Secrets", "Prompt requested: requestID=%s threadID=%s name=%q", requestID, threadID, req.Name)
	b.emitEvent(domain.RuntimeEvent{
		Kind:     domain.EventSecretRequest,
		ThreadID: threadID,
		At:       time.Now().UnixMilli(),
		Secret: &domain.SecretRequest{
			RequestID:   requestID,
			Name:        req.Name,
			Description: req.Description,
			Placeholder: req.Placeholder,
			EnvVar:      req.EnvVar,
			Status:      "pending",
		},
	})

	select {
	case res := <-ps.ch:
		return res, nil
	case <-ctx.Done():
		_, _ = b.resolve(requestID, "cancelled", mcp.SecretRequestResult{Cancelled: true})
		return mcp.SecretRequestResult{Cancelled: true}, nil
	}
}

func (b *secretBroker) resolve(requestID, status string, res mcp.SecretRequestResult) (bool, error) {
	b.mu.Lock()
	ps, ok := b.pending[requestID]
	if !ok || ps.done {
		b.mu.Unlock()
		return false, fmt.Errorf("secret request %q not found or already resolved", requestID)
	}
	ps.done = true
	delete(b.pending, requestID)
	threadID := ps.threadID
	req := ps.req
	b.mu.Unlock()

	logger.Infof("Secrets", "Prompt resolved: requestID=%s status=%s", requestID, status)
	if status == "submitted" && res.Value != "" && b.app != nil && b.app.manager != nil {
		b.app.manager.RegisterThreadSecret(threadID, res.Value)
	}
	b.emitEvent(domain.RuntimeEvent{
		Kind:     domain.EventSecretResolved,
		ThreadID: threadID,
		At:       time.Now().UnixMilli(),
		Secret: &domain.SecretRequest{
			RequestID:   requestID,
			Name:        req.Name,
			Description: req.Description,
			Placeholder: req.Placeholder,
			EnvVar:      req.EnvVar,
			Status:      status,
		},
	})

	select {
	case ps.ch <- res:
	default:
	}
	return true, nil
}

func (b *secretBroker) emitEvent(ev domain.RuntimeEvent) {
	if b.app != nil && b.app.manager != nil {
		b.app.manager.RecordBridgedEvent(ev)
	}
}

// SubmitSecret fulfills a pending request_secret MCP call from the UI without
// logging or persisting the secret value.
func (a *App) SubmitSecret(requestID, value string) error {
	if a.secrets == nil {
		return fmt.Errorf("secret broker unavailable")
	}
	if strings.TrimSpace(requestID) == "" {
		return fmt.Errorf("requestId is required")
	}
	_, err := a.secrets.resolve(requestID, "submitted", mcp.SecretRequestResult{Value: value})
	return err
}

// CancelSecretRequest dismisses a pending request_secret MCP call as cancelled.
func (a *App) CancelSecretRequest(requestID string) error {
	if a.secrets == nil {
		return fmt.Errorf("secret broker unavailable")
	}
	if strings.TrimSpace(requestID) == "" {
		return fmt.Errorf("requestId is required")
	}
	_, err := a.secrets.resolve(requestID, "cancelled", mcp.SecretRequestResult{Cancelled: true})
	return err
}
