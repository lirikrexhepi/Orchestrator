package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/domain"
)

func TestParseModelsConsolidatesOrchestratorVariants(t *testing.T) {
	stdout := strings.Join([]string{
		"Fetching models...",
		"gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)",
		"gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)",
		"gemini-pro-orchestrator-argon\tOrchestrator (Argon)",
		"gemini-pro-orchestrator\tOrchestrator (Carbon)",
		"gemini-pro-orchestrator-neon\tOrchestrator (Neon)",
		"claude-opus-5-5-high\tClaude Opus 5.5 (High)",
	}, "\n")

	models := ParseModels(stdout)
	if len(models) != 3 {
		t.Fatalf("len(models) = %d, want 3: %+v", len(models), models)
	}
	if models[0].ID != "gemini-4-hydrogen" || models[1].ID != "gemini-pro-orchestrator" || models[2].ID != "claude-opus-5-5" {
		t.Fatalf("unexpected model order/ids: %+v", models)
	}
	orch := models[1]
	if orch.DisplayName != "Orchestrator" {
		t.Fatalf("DisplayName = %q, want Orchestrator", orch.DisplayName)
	}
	if len(orch.Options) != 2 || orch.Options[0].ID != domain.OptionPlannerModel || orch.Options[1].ID != domain.OptionExecutorModel {
		t.Fatalf("expected plannerModel and executorModel options on Orchestrator, got %+v", orch.Options)
	}
	execChoices := orch.Options[1].Choices
	if len(execChoices) == 0 || execChoices[0].ID != "hydrogen" || !execChoices[0].Default {
		t.Fatalf("expected hydrogen default executor choice, got %+v", execChoices)
	}
	choices := orch.Options[0].Choices
	if len(choices) != 3 {
		t.Fatalf("expected 3 planner choices, got %+v", choices)
	}
	if choices[0].ID != "neon" || !choices[0].Default || choices[1].ID != "carbon" || choices[2].ID != "argon" {
		t.Fatalf("unexpected planner choices: %+v", choices)
	}
}

func TestSplitModelSelectionOrchestratorAndLegacy(t *testing.T) {
	cases := []struct {
		name       string
		model      string
		opts       domain.ModelOptions
		wantBase   string
		wantEffort string
	}{
		{
			name:     "neon option",
			model:    "gemini-pro-orchestrator",
			opts:     domain.ModelOptions{domain.OptionPlannerModel: "neon", domain.OptionEffort: "high"},
			wantBase: "gemini-pro-orchestrator-neon",
		},
		{
			name:     "carbon option",
			model:    "gemini-pro-orchestrator",
			opts:     domain.ModelOptions{domain.OptionPlannerModel: "carbon"},
			wantBase: "gemini-pro-orchestrator",
		},
		{
			name:     "argon option",
			model:    "gemini-pro-orchestrator",
			opts:     domain.ModelOptions{domain.OptionPlannerModel: "argon"},
			wantBase: "gemini-pro-orchestrator-argon",
		},
		{
			name:     "legacy argon without planner option stays intact",
			model:    "gemini-pro-orchestrator-argon",
			wantBase: "gemini-pro-orchestrator-argon",
		},
		{
			name:       "regular tiered model keeps effort",
			model:      "gemini-4-neon",
			opts:       domain.ModelOptions{domain.OptionEffort: "xhigh"},
			wantBase:   "gemini-4-neon",
			wantEffort: "xhigh",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotBase, gotEffort := SplitModelSelection(tc.model, tc.opts)
			if gotBase != tc.wantBase || gotEffort != tc.wantEffort {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotBase, gotEffort, tc.wantBase, tc.wantEffort)
			}
		})
	}
}

func TestAccountModelsCacheIsolationAndFreshness(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	t.Cleanup(func() {
		InitAccountModelsCache("")
		InvalidateAccountModels("")
	})

	now := time.Now().UnixMilli()
	stale := time.Now().Add(-2 * accountModelsTTL).UnixMilli()
	seed := map[string]cachedAccountModels{
		"default": {
			Models:    []domain.Model{{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen"}},
			FetchedAt: now,
			Email:     "primary@example.com",
			Version:   accountModelsCacheVersion,
		},
		"work": {
			Models: []domain.Model{
				{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"},
				{ID: "gemini-pro-orchestrator", DisplayName: "Orchestrator"},
			},
			FetchedAt: stale,
			Email:     "work@example.com",
			Version:   accountModelsCacheVersion,
		},
		"unverified": {
			Models:    []domain.Model{{ID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"}},
			FetchedAt: now,
		},
		"api:default": {
			Models:    []domain.Model{{ID: "gemini-2.5-pro", DisplayName: "Gemini 2.5 Pro"}},
			FetchedAt: now,
		},
	}
	data, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, data, 0o644); err != nil {
		t.Fatal(err)
	}

	InitAccountModelsCache(cacheFile)

	defModels := CachedAccountModels("", "keyring")
	if len(defModels) != 1 || defModels[0].ID != "gemini-4-hydrogen" {
		t.Fatalf("default keyring cache mismatch: %+v", defModels)
	}
	workModels := CachedAccountModels("work", "keyring")
	if len(workModels) != 2 || workModels[0].ID != "gemini-4-neon" {
		t.Fatalf("work keyring cache mismatch: %+v", workModels)
	}
	apiModels := CachedAccountModels("default", "api_key")
	if len(apiModels) != 1 || apiModels[0].ID != "gemini-2.5-pro" {
		t.Fatalf("api_key cache leaked: %+v", apiModels)
	}
	if !IsAccountModelsFresh("default", "keyring") {
		t.Fatal("expected fresh default cache")
	}
	if IsAccountModelsFresh("work", "keyring") {
		t.Fatal("expected stale work cache to report not fresh")
	}
	if got := CachedAccountModels("unverified", "keyring"); len(got) != 0 {
		t.Fatalf("cache entry without a verified account email must be dropped, got %+v", got)
	}
}

func TestCatalogWithRealProfile(t *testing.T) {
	if os.Getenv("CI") != "" || testing.Short() {
		t.Skip("skipping live agy profile test in CI/short mode")
	}
	if _, err := exec.LookPath("agy"); err != nil {
		t.Skip("agy CLI not found on PATH")
	}
	profileDir := ""
	if cfgDir, err := os.UserConfigDir(); err == nil {
		candidate := filepath.Join(cfgDir, "composer", "accounts", "antigravity-lirikrexhepiii-neon")
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			profileDir = candidate
		}
	}
	if profileDir == "" && (quotaKeyringStore == nil || !quotaKeyringStore.HasProfile("lirikrexhepiii-neon")) {
		t.Skip("lirikrexhepiii-neon profile not present on this machine")
	}
	InvalidateAccountModels("")
	models, err := FetchAccountModels(context.Background(), "agy", "lirikrexhepiii-neon", "keyring", "", profileDir)
	if err != nil {
		t.Fatalf("FetchAccountModels error: %v", err)
	}
	t.Logf("Fetched %d models:", len(models))
	for i, m := range models {
		choices := ""
		if len(m.Options) > 0 {
			for _, opt := range m.Options {
				if opt.ID == "effort" {
					for _, c := range opt.Choices {
						choices += c.ID + " "
					}
				}
			}
		}
		t.Logf("[%d] ID=%q DisplayName=%q Efforts=[%s]", i, m.ID, m.DisplayName, strings.TrimSpace(choices))
	}
}

func TestParseACPModelsAndIsolatedProfileMigration(t *testing.T) {
	rawModels := json.RawMessage(`{
		"availableModels": [
			{"modelId": "gemini-4-neon-high", "name": "Gemini 4 Neon (High)"},
			{"modelId": "gemini-pro-orchestrator-neon", "name": "Orchestrator (Neon)"}
		]
	}`)
	cfgOpts := []acpConfigOption{
		{
			ID:       "model",
			Category: "model",
			Options: []acpConfigOptionChoice{
				{Value: "gemini-4-neon-medium", Name: "Gemini 4 Neon (Medium)"},
				{Value: "gemini-pro-orchestrator-argon", Name: "Orchestrator (Argon)"},
			},
		},
	}

	models := ParseACPModels(rawModels, cfgOpts)
	if len(models) != 2 {
		t.Fatalf("len(ParseACPModels) = %d, want 2: %+v", len(models), models)
	}
	if models[0].ID != "gemini-4-neon" || models[1].ID != "gemini-pro-orchestrator" {
		t.Fatalf("unexpected models: %+v", models)
	}

	// Verify MigrateLegacyKeyringToDir migrates read-only into <dir>/antigravity-acp without mutating active keyring slot.
	origStore := quotaKeyringStore
	mock := newMockKeyring()
	_ = mock.Set(KeyringService, ProfileAccountPrefix+"neon-acc", `{"email":"neon@example.com","access_token":"tok"}`)
	_ = mock.Set(KeyringService, KeyringAccount, "active-unchanged")
	quotaKeyringStore = NewKeyringStore(mock)
	t.Cleanup(func() { quotaKeyringStore = origStore })

	isoDir := filepath.Join(t.TempDir(), "isolated-neon")
	if err := MigrateLegacyKeyringToDir("neon-acc", isoDir); err != nil {
		t.Fatalf("MigrateLegacyKeyringToDir: %v", err)
	}
	hasAuth, email := AccountHasAuth(isoDir)
	if !hasAuth || email != "neon@example.com" {
		t.Fatalf("AccountHasAuth = (%v, %q), want (true, neon@example.com)", hasAuth, email)
	}
	if active, _ := mock.Get(KeyringService, KeyringAccount); active != "active-unchanged" {
		t.Fatalf("MigrateLegacyKeyringToDir mutated active keyring slot to %q", active)
	}
}

func TestMigrateLegacyKeyringRecoversCrossAccountContaminationAndRespectsMarker(t *testing.T) {
	origStore := quotaKeyringStore
	origHome := userHomeDirFunc
	home := t.TempDir()
	userHomeDirFunc = func() (string, error) { return home, nil }

	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	now := time.Now().UnixMilli()
	seed, _ := json.Marshal(map[string]cachedAccountModels{
		"neon-acc": {
			Models:    []domain.Model{{ID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen"}},
			FetchedAt: now,
		},
	})
	if err := os.WriteFile(cacheFile, seed, 0o644); err != nil {
		t.Fatal(err)
	}
	InitAccountModelsCache(cacheFile)

	mock := newMockKeyring()
	_ = mock.Set(KeyringService, KeyringAccount, `{"id_token_email":"default@example.com","access_token":"def-tok"}`)
	_ = mock.Set(KeyringService, ProfileAccountPrefix+"default", `{"id_token_email":"default@example.com","access_token":"def-snap"}`)
	_ = mock.Set(KeyringService, ProfileAccountPrefix+"neon-acc", `{"id_token_email":"neon@example.com","access_token":"neon-tok"}`)
	quotaKeyringStore = NewKeyringStore(mock)

	t.Cleanup(func() {
		quotaKeyringStore = origStore
		userHomeDirFunc = origHome
		InitAccountModelsCache("")
		InvalidateAccountModels("")
	})

	isoDir := filepath.Join(t.TempDir(), "neon-dir")
	acpDir := AccountACPDir(isoDir)
	if err := os.MkdirAll(acpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Simulate pre-fix contamination where agy wrote default@example.com into neon-dir.
	tokPath := filepath.Join(acpDir, "antigravity-oauth-token")
	if err := os.WriteFile(tokPath, []byte(`{"id_token_email":"default@example.com","access_token":"wrong"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := MigrateLegacyKeyringToDir("neon-acc", isoDir); err != nil {
		t.Fatalf("MigrateLegacyKeyringToDir: %v", err)
	}
	hasAuth, email := AccountHasAuth(isoDir)
	if !hasAuth || email != "neon@example.com" {
		t.Fatalf("after contamination recovery: hasAuth=%v email=%q, want (true, neon@example.com)", hasAuth, email)
	}
	if cached := CachedAccountModels("neon-acc", "keyring"); len(cached) != 0 {
		t.Fatalf("expected poisoned model cache to be invalidated, got %+v", cached)
	}

	// Simulate a deliberate re-login after migration; marker must prevent overwriting it.
	if err := os.WriteFile(tokPath, []byte(`{"id_token_email":"default@example.com","access_token":"intentional"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyKeyringToDir("neon-acc", isoDir); err != nil {
		t.Fatalf("second MigrateLegacyKeyringToDir: %v", err)
	}
	if _, afterEmail := AccountHasAuth(isoDir); afterEmail != "default@example.com" {
		t.Fatalf("expected marker to preserve post-migration login, got %q", afterEmail)
	}
}

func TestIsolatedACPLaunchSpec(t *testing.T) {
	home := t.TempDir()
	origHome := userHomeDirFunc
	userHomeDirFunc = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDirFunc = origHome })

	t.Setenv("ANTIGRAVITY_GEMINI_DIR", `C:\stale`)
	t.Setenv("JETSKI_APP_DATA_DIR", `C:\stale-jetski`)
	t.Setenv("GEMINI_HOME", `C:\stale-home`)

	defDir := filepath.Join(home, ".gemini")
	defArgs, defEnv := isolatedACPLaunchSpec(domain.DefaultAccountID, "keyring", "", "")
	if !strings.Contains(strings.Join(defArgs, " "), "--gemini-dir "+defDir+" --app-data-dir "+acpAppDataDirName) {
		t.Fatalf("default spec must pin --gemini-dir %s: %v", defDir, defArgs)
	}
	if defEnv["AGY_CLI_FORCE_FILE_TOKEN_STORAGE"] != "1" || defEnv["ANTIGRAVITY_GEMINI_DIR"] != defDir {
		t.Fatalf("default spec must force file token storage in %s: %+v", defDir, defEnv)
	}
	for _, k := range []string{"JETSKI_APP_DATA_DIR", "GEMINI_HOME"} {
		if defEnv[k] != "" {
			t.Fatalf("ambient %s leaked into default catalog env: %q", k, defEnv[k])
		}
	}

	isoDir := filepath.Join(t.TempDir(), "iso")
	isoArgs, isoEnv := isolatedACPLaunchSpec("neon-acc", "keyring", "", isoDir)
	if !strings.Contains(strings.Join(isoArgs, " "), "--gemini-dir "+isoDir) {
		t.Fatalf("isolated spec missing --gemini-dir: %v", isoArgs)
	}
	if isoEnv["AGY_CLI_FORCE_FILE_TOKEN_STORAGE"] != "1" || isoEnv["ANTIGRAVITY_GEMINI_DIR"] != isoDir {
		t.Fatalf("isolated spec missing file token storage env: %+v", isoEnv)
	}
}

func TestResolveOrchestratorPlannerSlugEffort(t *testing.T) {
	if got := ResolveOrchestratorPlannerSlug("gemini-pro-orchestrator-neon", domain.ModelOptions{domain.OptionEffort: "medium"}); got != "gemini-4-neon-medium" {
		t.Fatalf("expected gemini-4-neon-medium, got %q", got)
	}
	if got := LookupModelEnum("gemini-4-neon-medium"); got != "MODEL_PLACEHOLDER_M533" {
		t.Fatalf("expected MODEL_PLACEHOLDER_M533 for gemini-4-neon-medium, got %q", got)
	}
	if got := ResolveOrchestratorPlannerSlug("gemini-pro-orchestrator-neon", nil); got != "gemini-4-neon-high" {
		t.Fatalf("expected default gemini-4-neon-high, got %q", got)
	}
	if got := ResolveOrchestratorPlannerSlug("gemini-pro-orchestrator", domain.ModelOptions{domain.OptionEffort: "xhigh"}); got != "gemini-4-carbon-high" {
		t.Fatalf("expected carbon xhigh clamped to gemini-4-carbon-high, got %q", got)
	}
}

func TestModelInCatalogOrchestratorVariants(t *testing.T) {
	heliumHydrogenOnly := []domain.Model{
		{ID: "gemini-helium", DisplayName: "Gemini Helium"},
		{ID: "gemini-4-hydrogen", DisplayName: "Gemini Hydrogen"},
	}
	if ModelInCatalog(heliumHydrogenOnly, "gemini-pro-orchestrator-neon", nil) {
		t.Fatal("expected gemini-pro-orchestrator-neon rejected on Helium/Hydrogen-only account")
	}
	if !ModelInCatalog(heliumHydrogenOnly, "gemini-4-hydrogen", domain.ModelOptions{domain.OptionEffort: "high"}) {
		t.Fatal("expected gemini-4-hydrogen with effort allowed")
	}
	if !ModelInCatalog(heliumHydrogenOnly, "gemini-4-hydrogen-medium", nil) {
		t.Fatal("expected gemini-4-hydrogen-medium suffix allowed")
	}
	if ModelInCatalog(nil, "gemini-helium", nil) {
		t.Fatal("expected empty catalog to return false")
	}

	carbonOnlyOrch := []domain.Model{
		{
			ID:          "gemini-pro-orchestrator",
			DisplayName: "Orchestrator",
			Options: []domain.OptionDescriptor{
				{
					ID: domain.OptionPlannerModel,
					Choices: []domain.OptionChoice{
						{ID: "carbon", Label: "Carbon", Default: true},
					},
				},
			},
		},
	}
	if ModelInCatalog(carbonOnlyOrch, "gemini-pro-orchestrator-neon", nil) {
		t.Fatal("expected neon variant rejected when only carbon planner choice exists")
	}
	if ModelInCatalog(carbonOnlyOrch, "gemini-pro-orchestrator", domain.ModelOptions{domain.OptionPlannerModel: "argon"}) {
		t.Fatal("expected argon planner option rejected when only carbon exists")
	}
	if !ModelInCatalog(carbonOnlyOrch, "gemini-pro-orchestrator", domain.ModelOptions{domain.OptionPlannerModel: "carbon"}) {
		t.Fatal("expected carbon planner option allowed")
	}
	if !ModelInCatalog(carbonOnlyOrch, "gemini-pro-orchestrator", nil) {
		t.Fatal("expected bare gemini-pro-orchestrator (carbon) allowed")
	}

	neonAndCarbon := []domain.Model{
		{
			ID:          "gemini-pro-orchestrator",
			DisplayName: "Orchestrator",
			Options: []domain.OptionDescriptor{
				{
					ID: domain.OptionPlannerModel,
					Choices: []domain.OptionChoice{
						{ID: "neon", Label: "Neon", Default: true},
						{ID: "carbon", Label: "Carbon"},
					},
				},
			},
		},
	}
	if !ModelInCatalog(neonAndCarbon, "gemini-pro-orchestrator-neon", nil) {
		t.Fatal("expected neon variant allowed when present in planner choices")
	}
	if ModelInCatalog(neonAndCarbon, "gemini-pro-orchestrator-argon", nil) {
		t.Fatal("expected argon variant rejected when absent from planner choices")
	}

	bareOrchNoOpts := []domain.Model{{ID: "gemini-pro-orchestrator", DisplayName: "Orchestrator"}}
	if !ModelInCatalog(bareOrchNoOpts, "gemini-pro-orchestrator", nil) {
		t.Fatal("expected bare legacy orchestrator allowed")
	}
	if ModelInCatalog(bareOrchNoOpts, "gemini-pro-orchestrator-neon", nil) {
		t.Fatal("expected -neon rejected when bare orchestrator model has no planner choices")
	}

	unconsolidated := []domain.Model{{ID: "gemini-pro-orchestrator-argon", DisplayName: "Orchestrator (Argon)"}}
	if !ModelInCatalog(unconsolidated, "gemini-pro-orchestrator-argon", nil) {
		t.Fatal("expected unconsolidated argon slug allowed")
	}
	if ModelInCatalog(unconsolidated, "gemini-pro-orchestrator-neon", nil) {
		t.Fatal("expected neon rejected on unconsolidated argon-only list")
	}
}
