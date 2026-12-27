package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"composer/internal/domain"
)

func TestHandleModelsIncludesAccountModelsAndAuthMode(t *testing.T) {
	s := &Server{}
	s.SetHooks(Hooks{
		Providers: func(force bool) []domain.ProviderSnapshot {
			return []domain.ProviderSnapshot{
				{
					Driver:       domain.DriverAntigravity,
					DisplayName:  "Antigravity",
					Availability: domain.AvailabilityReady,
					Models: []domain.Model{
						{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen", Default: true},
					},
					Accounts: []domain.Account{
						{
							ID:       "default",
							Name:     "Default",
							AuthMode: "keyring",
							Models:   []domain.Model{{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen", Default: true}},
						},
						{
							ID:       "neon",
							Name:     "Neon",
							AuthMode: "api_key",
							Models:   []domain.Model{{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"}},
						},
					},
				},
			}
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/models", nil)
	rec := httptest.NewRecorder()
	s.handleModels(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got []struct {
		Driver   string `json:"driver"`
		Accounts []struct {
			ID       string            `json:"id"`
			Name     string            `json:"name"`
			AuthMode string            `json:"authMode"`
			Models   []remoteModelInfo `json:"models"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || len(got[0].Accounts) != 2 {
		t.Fatalf("unexpected response: %+v", got)
	}
	if got[0].Accounts[1].AuthMode != "api_key" {
		t.Fatalf("authMode = %q, want api_key", got[0].Accounts[1].AuthMode)
	}
	if len(got[0].Accounts[1].Models) != 1 || got[0].Accounts[1].Models[0].ID != "gemini-4-neon" {
		t.Fatalf("account models mismatch: %+v", got[0].Accounts[1].Models)
	}
}

func TestHandleAccountModels(t *testing.T) {
	var gotDriver, gotAccount string
	var gotRefresh bool
	s := &Server{}
	s.SetHooks(Hooks{
		AccountModels: func(ctx context.Context, driver, account string, refresh bool) ([]domain.Model, error) {
			gotDriver, gotAccount, gotRefresh = driver, account, refresh
			if driver == "broken" {
				return nil, errors.New("boom")
			}
			return []domain.Model{{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"}}, nil
		},
	})

	rec := httptest.NewRecorder()
	s.handleAccountModels(rec, httptest.NewRequest(http.MethodGet, "/api/models/account", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing driver status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	s.handleAccountModels(rec, httptest.NewRequest(http.MethodGet, "/api/models/account?driver=antigravity&account=neon&refresh=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotDriver != "antigravity" || gotAccount != "neon" || !gotRefresh {
		t.Fatalf("hook args = (%q, %q, %v), want (antigravity, neon, true)", gotDriver, gotAccount, gotRefresh)
	}
	var models []remoteModelInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &models); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(models) != 1 || models[0].ID != "gemini-4-neon" || models[0].Name != "Gemini 4 Neon" {
		t.Fatalf("models = %+v", models)
	}

	rec = httptest.NewRecorder()
	s.handleAccountModels(rec, httptest.NewRequest(http.MethodGet, "/api/models/account?driver=broken&account=default", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("error status = %d, want 500", rec.Code)
	}
	var errBody map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody["error"] != "boom" {
		t.Fatalf("error body = %s, err = %v", rec.Body.String(), err)
	}
}
