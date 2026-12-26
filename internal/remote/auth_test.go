package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"composer/internal/domain"
	"composer/internal/session"
)

func TestPerDeviceAuthAndScopes(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthManager(filepath.Join(dir, "remote_auth.json"))

	// Legacy phone token keeps working as ClientPhone / ScopeFull.
	legacyTok := auth.Token()
	c, ok := auth.ValidateClient(legacyTok)
	if !ok || c.Kind != ClientPhone || c.Scope != ScopeFull {
		t.Fatalf("legacy token mismatch: ok=%v client=%+v", ok, c)
	}

	// Register two desktop peers: one full, one read_only.
	desktopFull, tokFull := auth.RegisterClient("dev_1", "MacBook", "darwin", ClientDesktop, ScopeFull)
	desktopRO, tokRO := auth.RegisterClient("dev_2", "Monitor", "linux", ClientDesktop, ScopeReadOnly)

	// Revoking desktopFull must NOT kick legacy phone or desktopRO.
	if !auth.RevokeClient(desktopFull.ID) {
		t.Fatal("expected RevokeClient to succeed")
	}
	if auth.Validate(tokFull) {
		t.Fatal("revoked client token must be rejected")
	}
	if !auth.Validate(legacyTok) {
		t.Fatal("legacy phone token must still validate after revoking desktopFull")
	}
	gotRO, ok := auth.ValidateClient(tokRO)
	if !ok || gotRO.ID != desktopRO.ID || gotRO.Scope != ScopeReadOnly {
		t.Fatalf("read-only client validation failed: ok=%v got=%+v", ok, gotRO)
	}

	// Confirm raw tokens are never exposed in ListClients().
	views := auth.ListClients()
	rawJSON, _ := json.Marshal(views)
	if bytes.Contains(rawJSON, []byte(tokRO)) || bytes.Contains(rawJSON, []byte(tokFull)) {
		t.Fatal("ListClients must never expose raw tokens")
	}
	if bytes.Contains(rawJSON, []byte("tokenHash")) {
		t.Fatal("ListClients must never expose token hashes")
	}

	// Reload from disk and verify persistence.
	reloaded := NewAuthManager(filepath.Join(dir, "remote_auth.json"))
	if reloaded.Validate(tokFull) {
		t.Fatal("revoked token should stay revoked after reload")
	}
	if !reloaded.Validate(tokRO) {
		t.Fatal("active token should persist across reload")
	}
}

func TestPairingSingleUseAndWSTicket(t *testing.T) {
	auth := NewAuthManager()
	offer := auth.StartPairing(ScopeReadOnly)
	if offer.Code == "" || offer.ExpiresAt <= time.Now().UnixMilli() {
		t.Fatalf("invalid pairing offer: %+v", offer)
	}
	// Wrong code fails.
	if _, ok := auth.ConsumePairing("XXXX-YYYY-ZZZZ"); ok {
		t.Fatal("expected wrong pairing code to fail")
	}
	// First use succeeds and returns exact scope.
	scope, ok := auth.ConsumePairing(offer.Code)
	if !ok || scope != ScopeReadOnly {
		t.Fatalf("expected valid read_only pairing, got ok=%v scope=%s", ok, scope)
	}
	// Replay fails.
	if _, ok := auth.ConsumePairing(offer.Code); ok {
		t.Fatal("pairing code must be single-use")
	}

	// WS tickets are single-use and check revocation.
	cli, _ := auth.RegisterClient("dev_ws", "Laptop", "darwin", ClientDesktop, ScopeFull)
	ticket := auth.IssueWSTicket(&cli)
	got, ok := auth.ConsumeWSTicket(ticket)
	if !ok || got.ID != cli.ID {
		t.Fatalf("expected WS ticket to validate, got ok=%v client=%+v", ok, got)
	}
	if _, ok := auth.ConsumeWSTicket(ticket); ok {
		t.Fatal("WS ticket must be single-use")
	}
	ticket2 := auth.IssueWSTicket(&cli)
	auth.RevokeClient(cli.ID)
	if _, ok := auth.ConsumeWSTicket(ticket2); ok {
		t.Fatal("WS ticket for revoked client must fail")
	}
}

func TestReadOnlyScopeRejectedOnWriteRoutesAndSessionNotePhoneOnly(t *testing.T) {
	mgr := session.NewManager(nil)
	srv := NewServer(0, mgr, nil, nil, nil, nil, nil, nil)
	srv.SetDisableTunnel(true)

	_, tokRO := srv.Auth().RegisterClient("dev_ro", "Viewer", "linux", ClientDesktop, ScopeReadOnly)
	_, tokDesk := srv.Auth().RegisterClient("dev_desk", "Laptop", "darwin", ClientDesktop, ScopeFull)
	phoneTok := srv.Auth().Token()

	var seenNote string
	srv.SetHooks(Hooks{
		SendAgent: func(ctx context.Context, threadID, text string, files []domain.FileRef, choice *ModelChoice) error {
			if c, ok := ClientFromContext(ctx); ok && c.Kind == ClientPhone {
				seenNote = SessionNote
			} else {
				seenNote = ""
			}
			return nil
		},
	})

	mux := http.NewServeMux()
	srv.registerRoutes(mux)

	// Read-only client can GET /api/threads but gets 403 on POST /api/send.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/threads", nil)
	reqGet.Header.Set("Authorization", "Bearer "+tokRO)
	wGet := httptest.NewRecorder()
	mux.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("read-only GET /api/threads got %d, want 200", wGet.Code)
	}

	reqPost := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBufferString(`{"threadId":"t1","text":"hi"}`))
	reqPost.Header.Set("Authorization", "Bearer "+tokRO)
	wPost := httptest.NewRecorder()
	mux.ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusForbidden {
		t.Fatalf("read-only POST /api/send got %d, want 403", wPost.Code)
	}

	// Desktop client send does NOT carry phone SessionNote.
	reqDesk := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBufferString(`{"threadId":"t1","text":"hi"}`))
	reqDesk.Header.Set("Authorization", "Bearer "+tokDesk)
	wDesk := httptest.NewRecorder()
	mux.ServeHTTP(wDesk, reqDesk)
	if wDesk.Code != http.StatusOK {
		t.Fatalf("desktop POST /api/send got %d: %s", wDesk.Code, wDesk.Body.String())
	}
	if seenNote != "" {
		t.Fatalf("expected no SessionNote for desktop client, got %q", seenNote)
	}

	// Legacy phone client DOES get SessionNote.
	reqPhone := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBufferString(`{"threadId":"t1","text":"hi"}`))
	reqPhone.Header.Set("Authorization", "Bearer "+phoneTok)
	wPhone := httptest.NewRecorder()
	mux.ServeHTTP(wPhone, reqPhone)
	if wPhone.Code != http.StatusOK {
		t.Fatalf("phone POST /api/send got %d", wPhone.Code)
	}
	if seenNote != SessionNote {
		t.Fatalf("expected SessionNote for phone client, got %q", seenNote)
	}
}
