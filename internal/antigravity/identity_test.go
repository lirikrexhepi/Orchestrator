package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"composer/internal/domain"
)

const (
	primaryEmail = "primary@example.com"
	otherEmail   = "other@example.com"
)

func tokenFor(email, access, expiry string) string {
	return `{"token":{"access_token":"` + access + `","refresh_token":"rt-` + access + `","expiry":"` + expiry + `"},"id_token_email":"` + email + `"}`
}

type identityEnv struct {
	home    string
	defDir  string
	mock    *mockKeyring
	store   *KeyringStore
	tokPath string
}

func newIdentityEnv(t *testing.T) *identityEnv {
	t.Helper()
	home := t.TempDir()
	mock := newMockKeyring()
	store := NewKeyringStore(mock)
	origHome, origStore, origNow := userHomeDirFunc, quotaKeyringStore, nowFunc
	userHomeDirFunc = func() (string, error) { return home, nil }
	quotaKeyringStore = store
	nowFunc = time.Now
	cacheFile := filepath.Join(t.TempDir(), "account_models.json")
	InitAccountModelsCache(cacheFile)
	InvalidateAccountModels("")
	t.Cleanup(func() {
		userHomeDirFunc = origHome
		quotaKeyringStore = origStore
		nowFunc = origNow
		InitAccountModelsCache("")
		InvalidateAccountModels("")
	})
	defDir := filepath.Join(home, ".gemini")
	return &identityEnv{
		home:    home,
		defDir:  defDir,
		mock:    mock,
		store:   store,
		tokPath: filepath.Join(AccountACPDir(defDir), "antigravity-oauth-token"),
	}
}

func writeToken(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fileEmail(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return ExtractEmail(string(raw))
}

func TestEnsureRepairsDefaultTokenSwappedToOtherAccount(t *testing.T) {
	env := newIdentityEnv(t)
	otherTok := tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z")
	writeToken(t, env.tokPath, otherTok)
	writeToken(t, env.tokPath+keepSuffix, otherTok)
	_ = env.mock.Set(KeyringService, KeyringAccount, otherTok)
	_ = env.mock.Set(KeyringService, ProfileAccountPrefix+domain.DefaultAccountID, tokenFor(primaryEmail, "primary", "2026-01-01T00:00:00Z"))

	accountModelsMu.Lock()
	accountModelsCache["default"] = cachedAccountModels{Models: []domain.Model{{ID: "gemini-4-neon"}}, FetchedAt: time.Now().UnixMilli(), Email: otherEmail, Version: accountModelsCacheVersion}
	accountModelsMu.Unlock()

	got, err := EnsureAccountCredentials(domain.DefaultAccountID, "")
	if err != nil {
		t.Fatalf("EnsureAccountCredentials: %v", err)
	}
	if got != primaryEmail {
		t.Fatalf("identity = %q, want %q", got, primaryEmail)
	}
	if email := fileEmail(t, env.tokPath); email != primaryEmail {
		t.Fatalf("default token file still belongs to %q", email)
	}
	if pinned := PinnedAccountEmail(env.defDir); pinned != primaryEmail {
		t.Fatalf("pinned identity = %q", pinned)
	}
	if email := fileEmail(t, env.tokPath+keepSuffix); email != primaryEmail {
		t.Fatalf("shadow backup still belongs to %q", email)
	}
	if email := fileEmail(t, env.tokPath+foreignSuffix); email != otherEmail {
		t.Fatalf("swapped-in token was not preserved aside, got %q", email)
	}
	if active, _ := env.mock.Get(KeyringService, KeyringAccount); active != otherTok {
		t.Fatal("the shared OS keyring slot must never be modified")
	}
	if cached := CachedAccountModels(domain.DefaultAccountID, "keyring"); len(cached) != 0 {
		t.Fatalf("models fetched for the wrong account must be dropped, got %+v", cached)
	}

	again, err := EnsureAccountCredentials(domain.DefaultAccountID, env.defDir)
	if err != nil || again != primaryEmail {
		t.Fatalf("second ensure = %q, %v", again, err)
	}
}

func TestEnsureRefusesToLaunchWhenNoCopyOfPinnedAccountExists(t *testing.T) {
	env := newIdentityEnv(t)
	otherTok := tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z")
	writeToken(t, env.tokPath, otherTok)
	if err := writePinnedEmail(env.defDir, primaryEmail); err != nil {
		t.Fatal(err)
	}
	_ = env.mock.Set(KeyringService, KeyringAccount, otherTok)

	_, err := EnsureAccountCredentials(domain.DefaultAccountID, "")
	var mismatch *IdentityMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected IdentityMismatchError, got %v", err)
	}
	if mismatch.Expected != primaryEmail || mismatch.Actual != otherEmail {
		t.Fatalf("mismatch = %+v", mismatch)
	}
	if email := fileEmail(t, env.tokPath); email != otherEmail {
		t.Fatalf("token must be left alone when it cannot be repaired, got %q", email)
	}

	if _, _, qerr := FetchQuota(context.Background(), domain.DefaultAccountID, nil); !errors.As(qerr, &mismatch) {
		t.Fatalf("usage must report the mismatch instead of another account's numbers, got %v", qerr)
	}
	if _, merr := FetchAccountModelsFresh(context.Background(), filepath.Join(env.home, "missing-agy"), domain.DefaultAccountID, "keyring", "", true); !errors.As(merr, &mismatch) {
		t.Fatalf("model list must report the mismatch instead of another account's models, got %v", merr)
	}
}

func TestEnsurePinsIsolatedAccountAndRepairsFromVerifiedBackup(t *testing.T) {
	newIdentityEnv(t)
	dir := filepath.Join(t.TempDir(), "work")
	tokPath := filepath.Join(AccountACPDir(dir), "antigravity-oauth-token")
	writeToken(t, tokPath, tokenFor(primaryEmail, "work", "2099-01-01T00:00:00Z"))
	if err := MarkIsolatedAuth(dir); err != nil {
		t.Fatal(err)
	}

	if got, err := EnsureAccountCredentials("work", dir); err != nil || got != primaryEmail {
		t.Fatalf("first ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, tokPath+keepSuffix); email != primaryEmail {
		t.Fatalf("verified backup missing, got %q", email)
	}

	writeToken(t, tokPath, tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z"))
	if got, err := EnsureAccountCredentials("work", dir); err != nil || got != primaryEmail {
		t.Fatalf("repair ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, tokPath); email != primaryEmail {
		t.Fatalf("isolated token not repaired, got %q", email)
	}
}

func TestForeignShadowBackupIsNeverRestored(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath+keepSuffix, tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z"))
	if err := writePinnedEmail(env.defDir, primaryEmail); err != nil {
		t.Fatal(err)
	}
	if ok, _ := AccountHasAuth(env.defDir); ok {
		t.Fatal("a shadow backup of another account must never be restored")
	}
	if _, err := os.Stat(env.tokPath); !os.IsNotExist(err) {
		t.Fatalf("token file must stay absent, stat err=%v", err)
	}

	writeToken(t, env.tokPath+keepSuffix, tokenFor(primaryEmail, "primary", "2099-01-01T00:00:00Z"))
	if ok, email := AccountHasAuth(env.defDir); !ok || email != primaryEmail {
		t.Fatalf("matching shadow backup should restore, got %v %q", ok, email)
	}
}

func TestSignInAdoptsTheNewlySignedInAccount(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath, tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z"))
	_ = env.mock.Set(KeyringService, ProfileAccountPrefix+domain.DefaultAccountID, tokenFor(otherEmail, "other", "2099-06-01T00:00:00Z"))
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != otherEmail {
		t.Fatalf("baseline ensure = %q, %v", got, err)
	}

	if err := BeginAccountSignIn(env.defDir); err != nil {
		t.Fatal(err)
	}
	if pinned := PinnedAccountEmail(env.defDir); pinned != otherEmail {
		t.Fatalf("starting a sign-in must not drop the current pin, got %q", pinned)
	}
	if email := fileEmail(t, env.tokPath+keepSuffix); email != otherEmail {
		t.Fatalf("starting a sign-in must not delete verified backups, got %q", email)
	}

	writeToken(t, env.tokPath, tokenFor(otherEmail, "other-refreshed", "2099-02-01T00:00:00Z"))
	soon := time.Now().Add(time.Second)
	if err := os.Chtimes(env.tokPath, soon, soon); err != nil {
		t.Fatal(err)
	}
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != otherEmail {
		t.Fatalf("ensure after a background refresh = %q, %v", got, err)
	}
	if _, err := os.Stat(signInPendingPath(env.defDir)); err != nil {
		t.Fatal("a refresh of the previous account must not complete the pending sign-in")
	}

	writeToken(t, env.tokPath, tokenFor(primaryEmail, "primary", "2099-01-01T00:00:00Z"))
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(env.tokPath, later, later); err != nil {
		t.Fatal(err)
	}
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != primaryEmail {
		t.Fatalf("ensure after login = %q, %v", got, err)
	}
	if email := fileEmail(t, env.tokPath); email != primaryEmail {
		t.Fatalf("fresh login was reverted to %q", email)
	}
	if pinned := PinnedAccountEmail(env.defDir); pinned != primaryEmail {
		t.Fatalf("new login not pinned, got %q", pinned)
	}
	if email := fileEmail(t, env.tokPath+keepSuffix); email != primaryEmail {
		t.Fatalf("verified backup not moved to the new login, got %q", email)
	}
	if saved, _ := env.store.GetExplicitProfileSecret(domain.DefaultAccountID); ExtractEmail(saved) != primaryEmail {
		t.Fatalf("default snapshot not replaced by the new login, got %q", ExtractEmail(saved))
	}
}

func TestCancelledSignInLeavesIdentityUntouched(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath, tokenFor(primaryEmail, "primary", "2099-01-01T00:00:00Z"))
	if _, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil {
		t.Fatal(err)
	}
	if err := BeginAccountSignIn(env.defDir); err != nil {
		t.Fatal(err)
	}
	CancelAccountSignIn(env.defDir)
	writeToken(t, env.tokPath, tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z"))
	later := time.Now().Add(time.Second)
	_ = os.Chtimes(env.tokPath, later, later)
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != primaryEmail {
		t.Fatalf("ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, env.tokPath); email != primaryEmail {
		t.Fatalf("swap after a cancelled sign-in must still be repaired, got %q", email)
	}
}

func TestRepairUsesTheAccountsOtherVerifiedTokenFile(t *testing.T) {
	newIdentityEnv(t)
	dir := filepath.Join(t.TempDir(), "work")
	paths := accountTokenPaths(dir)
	if err := MarkIsolatedAuth(dir); err != nil {
		t.Fatal(err)
	}
	writeToken(t, paths[0], tokenFor(otherEmail, "stale", "2099-01-01T00:00:00Z"))
	writeToken(t, paths[1], tokenFor(primaryEmail, "fresh", "2099-01-01T00:00:00Z"))
	if err := writePinnedEmail(dir, primaryEmail); err != nil {
		t.Fatal(err)
	}
	if got, err := EnsureAccountCredentials("work", dir); err != nil || got != primaryEmail {
		t.Fatalf("ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, paths[0]); email != primaryEmail {
		t.Fatalf("leftover token file of another account was not repaired, got %q", email)
	}
}

func TestIsolatedFolderLoginWinsOverStaleKeyringProfile(t *testing.T) {
	env := newIdentityEnv(t)
	dir := filepath.Join(t.TempDir(), "work")
	tokPath := filepath.Join(AccountACPDir(dir), "antigravity-oauth-token")
	writeToken(t, tokPath, tokenFor(primaryEmail, "work", "2099-01-01T00:00:00Z"))
	if err := MarkIsolatedAuth(dir); err != nil {
		t.Fatal(err)
	}
	_ = env.mock.Set(KeyringService, ProfileAccountPrefix+"work", tokenFor(otherEmail, "legacy", "2099-12-01T00:00:00Z"))
	if got, err := EnsureAccountCredentials("work", dir); err != nil || got != primaryEmail {
		t.Fatalf("ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, tokPath); email != primaryEmail {
		t.Fatalf("folder login was replaced by a stale keyring profile: %q", email)
	}
}

func TestModelCacheServesTokensWithoutEmail(t *testing.T) {
	newIdentityEnv(t)
	dir := filepath.Join(t.TempDir(), "work")
	writeToken(t, filepath.Join(AccountACPDir(dir), "antigravity-oauth-token"), `{"token":{"access_token":"x","expiry":"2099-01-01T00:00:00Z"}}`)
	if err := MarkIsolatedAuth(dir); err != nil {
		t.Fatal(err)
	}
	accountModelsMu.Lock()
	accountModelsCache["work"] = cachedAccountModels{Models: []domain.Model{{ID: "gemini-helium"}}, FetchedAt: time.Now().UnixMilli(), Version: accountModelsCacheVersion}
	accountModelsMu.Unlock()
	models, err := FetchAccountModels(context.Background(), filepath.Join(t.TempDir(), "missing-agy"), "work", "keyring", "", dir)
	if err != nil || len(models) != 1 || models[0].ID != "gemini-helium" {
		t.Fatalf("fresh cache for an email-less token must be served, got %+v, %v", models, err)
	}
}

func TestAbandonedSignInExpires(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath, tokenFor(primaryEmail, "primary", "2099-01-01T00:00:00Z"))
	if err := BeginAccountSignIn(env.defDir); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * signInPendingMaxAge)
	if err := os.Chtimes(signInPendingPath(env.defDir), past, past); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(env.tokPath, past.Add(-time.Minute), past.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != primaryEmail {
		t.Fatalf("ensure after abandoned sign-in = %q, %v", got, err)
	}
	if pinned := PinnedAccountEmail(env.defDir); pinned != primaryEmail {
		t.Fatalf("expected identity re-pinned after abandoned sign-in, got %q", pinned)
	}
	if _, err := os.Stat(signInPendingPath(env.defDir)); !os.IsNotExist(err) {
		t.Fatal("abandoned sign-in marker must be cleared")
	}
}

func TestEnsureSeedsKeyringOnlyDefaultAccountIntoFile(t *testing.T) {
	env := newIdentityEnv(t)
	_ = env.mock.Set(KeyringService, KeyringAccount, tokenFor(primaryEmail, "primary", "2099-01-01T00:00:00Z"))
	if got, err := EnsureAccountCredentials(domain.DefaultAccountID, ""); err != nil || got != primaryEmail {
		t.Fatalf("ensure = %q, %v", got, err)
	}
	if email := fileEmail(t, env.tokPath); email != primaryEmail {
		t.Fatalf("keyring-only default account was not seeded into its token file, got %q", email)
	}
}

func TestStartSessionNeverLaunchesOnTheWrongAccount(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath, tokenFor(otherEmail, "other", "2099-01-01T00:00:00Z"))
	if err := writePinnedEmail(env.defDir, primaryEmail); err != nil {
		t.Fatal(err)
	}
	adapter := NewAdapter(domain.ProviderSettings{BinaryPath: filepath.Join(env.home, "missing-agy")}, &eventRecorder{})
	_, err := adapter.StartSession(context.Background(), domain.SessionStartInput{ThreadID: "t1", Cwd: t.TempDir()})
	var mismatch *IdentityMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected StartSession to refuse with IdentityMismatchError, got %v", err)
	}

	_, err = adapter.StartSession(context.Background(), domain.SessionStartInput{ThreadID: "t2", Cwd: t.TempDir(), Account: "orphan"})
	if err == nil || !strings.Contains(err.Error(), "sign-in folder") {
		t.Fatalf("non-default account without a folder must never fall back to the shared profile, got %v", err)
	}
}

func TestEveryLaunchSpecPinsAccountAndForcesFileTokens(t *testing.T) {
	env := newIdentityEnv(t)
	workDir := filepath.Join(t.TempDir(), "work")
	cases := []struct {
		name    string
		account string
		dir     string
		want    string
	}{
		{"default", "", "", env.defDir},
		{"default-explicit", domain.DefaultAccountID, "", env.defDir},
		{"isolated", "work", workDir, workDir},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			specs := map[string][]string{}
			var envs []map[string]string
			catArgs, catEnv := isolatedACPLaunchSpec(domain.NormalizeAccount(tc.account), "keyring", "", tc.dir)
			specs["catalog"] = catArgs
			envs = append(envs, catEnv)
			settings := domain.ProviderSettings{}
			if tc.dir != "" {
				settings.Env = map[string]string{"GEMINI_DIR": tc.dir}
			}
			sessArgs, sessEnv, _, _ := prepareProcessSpec(settings, domain.SessionStartInput{Cwd: t.TempDir(), Account: tc.account})
			specs["session"] = sessArgs
			envs = append(envs, sessEnv)
			for kind, args := range specs {
				if !strings.Contains(strings.Join(args, " "), "--gemini-dir "+tc.want+" --app-data-dir "+acpAppDataDirName) {
					t.Fatalf("%s launch is not pinned to %s: %v", kind, tc.want, args)
				}
			}
			for _, e := range envs {
				if e[forceFileTokenEnv] != "1" {
					t.Fatalf("launch env must set %s=1 or agy reads the shared OS keyring slot: %+v", forceFileTokenEnv, e)
				}
			}
		})
	}
}

func TestAgyLaunchesOnlyGoThroughGuardedBuilders(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(info os.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	argBuilders := map[string]bool{"prepareProcessSpec": true, "isolatedACPLaunchSpec": true}
	launchers := map[string]bool{"StartSession": true, "discoverModelsViaACP": true, "defaultRefreshTokenViaACP": true}
	ensured := map[string]bool{}
	isolated := map[string]bool{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				name := fn.Name.Name
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch node := n.(type) {
					case *ast.BasicLit:
						if node.Kind == token.STRING && node.Value == `"acp"` && !argBuilders[name] {
							t.Errorf("%s builds an agy acp command outside the guarded launch builders", name)
						}
					case *ast.CallExpr:
						switch fun := node.Fun.(type) {
						case *ast.SelectorExpr:
							if ident, ok := fun.X.(*ast.Ident); ok && ident.Name == "process" && fun.Sel.Name == "Start" && !launchers[name] {
								t.Errorf("%s starts a process outside the guarded agy launchers", name)
							}
						case *ast.Ident:
							if fun.Name == "EnsureAccountCredentials" {
								ensured[name] = true
							}
							if fun.Name == "applyAccountIsolation" {
								isolated[name] = true
							}
						}
					}
					return true
				})
			}
		}
	}
	for name := range argBuilders {
		if !isolated[name] {
			t.Errorf("%s must build its args with applyAccountIsolation", name)
		}
	}
	for _, name := range []string{"StartSession", "FetchAccountModelsFresh", "resolveCredentialsForDirWithBinary"} {
		if !ensured[name] {
			t.Errorf("%s must verify the account identity with EnsureAccountCredentials before using credentials", name)
		}
	}
}

func TestModelsAndUsageResolveTheSameAccountAsSessions(t *testing.T) {
	env := newIdentityEnv(t)
	writeToken(t, env.tokPath, tokenFor(otherEmail, "other-tok", "2099-01-01T00:00:00Z"))
	_ = env.mock.Set(KeyringService, KeyringAccount, tokenFor(otherEmail, "other-tok", "2099-01-01T00:00:00Z"))
	_ = env.mock.Set(KeyringService, ProfileAccountPrefix+domain.DefaultAccountID, tokenFor(primaryEmail, "primary-tok", "2099-01-01T00:00:00Z"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch {
		case strings.HasSuffix(r.URL.Path, ":fetchAvailableModels") && auth == "Bearer primary-tok":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{
				"gemini-helium": map[string]any{"displayName": "Gemini Helium"},
			}})
		case strings.HasSuffix(r.URL.Path, ":fetchAvailableModels") && auth == "Bearer other-tok":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{
				"gemini-4-neon": map[string]any{"displayName": "Gemini Neon"},
			}})
		case strings.HasSuffix(r.URL.Path, ":retrieveUserQuotaSummary") && auth == "Bearer primary-tok":
			_ = json.NewEncoder(w).Encode(map[string]any{"buckets": []any{map[string]any{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 1.0}}})
		case strings.HasSuffix(r.URL.Path, ":retrieveUserQuotaSummary") && auth == "Bearer other-tok":
			_ = json.NewEncoder(w).Encode(map[string]any{"buckets": []any{map[string]any{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.0}}})
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	withTestQuotaEnv(t, env.home, env.store, srv.URL, srv.URL, "", time.Now())

	models, err := FetchAccountModelsFresh(context.Background(), filepath.Join(env.home, "missing-agy"), domain.DefaultAccountID, "keyring", "", true)
	if err != nil {
		t.Fatalf("FetchAccountModelsFresh: %v", err)
	}
	for _, m := range models {
		if strings.Contains(m.ID, "neon") {
			t.Fatalf("default account listed a model only the other account has: %+v", models)
		}
	}
	if len(models) == 0 {
		t.Fatal("expected the primary account's models")
	}

	limits, _, err := FetchQuota(context.Background(), domain.DefaultAccountID, nil)
	if err != nil {
		t.Fatalf("FetchQuota: %v", err)
	}
	if len(limits) != 1 || *limits[0].UsedPercent != 0 {
		t.Fatalf("usage must be the primary account's, got %+v", limits)
	}

	_, sessEnv, _, _ := prepareProcessSpec(domain.ProviderSettings{}, domain.SessionStartInput{Cwd: t.TempDir()})
	if email := fileEmail(t, filepath.Join(AccountACPDir(sessEnv["ANTIGRAVITY_GEMINI_DIR"]), "antigravity-oauth-token")); email != primaryEmail {
		t.Fatalf("sessions would launch as %q", email)
	}
}
