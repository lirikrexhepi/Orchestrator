package antigravity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/domain"
	"composer/internal/logger"
)

const (
	identityPinFileName = ".orchestrator-identity"
	signInPendingName   = ".orchestrator-signin-pending"
	signInPendingMaxAge = 30 * time.Minute
	keepSuffix          = ".keep"
	foreignSuffix       = ".foreign"
	forceFileTokenEnv   = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"
)

type IdentityMismatchError struct {
	AccountID string
	Expected  string
	Actual    string
}

func (e *IdentityMismatchError) Error() string {
	return fmt.Sprintf("This Antigravity account belongs to %s but its saved sign-in is %s. Sign in again in Settings to fix it", e.Expected, e.Actual)
}

func ResolveAccountGeminiDir(accountID, geminiDir string) string {
	geminiDir = strings.TrimSpace(geminiDir)
	if geminiDir != "" {
		if !filepath.IsAbs(geminiDir) {
			if abs, err := filepath.Abs(geminiDir); err == nil {
				geminiDir = abs
			}
		}
		return filepath.Clean(geminiDir)
	}
	if domain.NormalizeAccount(accountID) == domain.DefaultAccountID {
		return DefaultGeminiDir()
	}
	return ""
}

func applyAccountIsolation(args []string, env map[string]string, geminiDir string) []string {
	env[forceFileTokenEnv] = "1"
	if geminiDir == "" {
		return append(args, "--app-data-dir", acpAppDataDirName)
	}
	env["ANTIGRAVITY_GEMINI_DIR"] = geminiDir
	env["GEMINI_DIR"] = geminiDir
	env["AGY_GEMINI_DIR"] = geminiDir
	return append(args, "--gemini-dir", geminiDir, "--app-data-dir", acpAppDataDirName)
}

func identityPinPath(geminiDir string) string {
	acpDir := AccountACPDir(geminiDir)
	if acpDir == "" {
		return ""
	}
	return filepath.Join(acpDir, identityPinFileName)
}

func PinnedAccountEmail(geminiDir string) string {
	path := identityPinPath(geminiDir)
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func writePinnedEmail(geminiDir, email string) error {
	path := identityPinPath(geminiDir)
	email = strings.TrimSpace(email)
	if path == "" || email == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, []byte(email+"\n"))
}

type tokenFile struct {
	path    string
	raw     []byte
	email   string
	modTime time.Time
}

func readTokenFiles(geminiDir string) []tokenFile {
	var out []tokenFile
	for _, p := range accountTokenPaths(geminiDir) {
		raw, err := os.ReadFile(p)
		if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
			continue
		}
		tok := tokenFile{path: p, raw: raw, email: strings.TrimSpace(ExtractEmail(string(raw)))}
		if info, statErr := os.Stat(p); statErr == nil {
			tok.modTime = info.ModTime()
		}
		out = append(out, tok)
	}
	return out
}

func signInPendingPath(geminiDir string) string {
	acpDir := AccountACPDir(geminiDir)
	if acpDir == "" {
		return ""
	}
	return filepath.Join(acpDir, signInPendingName)
}

func BeginAccountSignIn(geminiDir string) error {
	geminiDir = strings.TrimSpace(geminiDir)
	path := signInPendingPath(geminiDir)
	if path == "" {
		return nil
	}
	mu := lockTokenDir(geminiDir)
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	previous := PinnedAccountEmail(geminiDir)
	if previous == "" {
		for _, tok := range readTokenFiles(geminiDir) {
			if tok.email != "" {
				previous = tok.email
				break
			}
		}
	}
	started := nowFunc()
	if err := writeFileAtomic(path, []byte(previous)); err != nil {
		return err
	}
	return os.Chtimes(path, started, started)
}

func CancelAccountSignIn(geminiDir string) {
	path := signInPendingPath(strings.TrimSpace(geminiDir))
	if path == "" {
		return
	}
	mu := lockTokenDir(geminiDir)
	mu.Lock()
	defer mu.Unlock()
	_ = os.Remove(path)
}

func resolvePendingSignIn(geminiDir string, tokens []tokenFile) (adopted string, pending bool) {
	path := signInPendingPath(geminiDir)
	if path == "" {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	raw, _ := os.ReadFile(path)
	previous := strings.TrimSpace(string(raw))
	startedAt := info.ModTime()
	var newest *tokenFile
	for i := range tokens {
		tok := &tokens[i]
		if tok.email == "" || sameEmail(tok.email, previous) || !tok.modTime.After(startedAt) {
			continue
		}
		if newest == nil || tok.modTime.After(newest.modTime) {
			newest = tok
		}
	}
	if newest != nil {
		_ = os.Remove(path)
		return newest.email, false
	}
	if nowFunc().Sub(startedAt) > signInPendingMaxAge {
		_ = os.Remove(path)
		return "", false
	}
	return "", true
}

func sameEmail(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func keyringProfileEmail(normID string) string {
	if quotaKeyringStore == nil {
		return ""
	}
	sec, err := quotaKeyringStore.GetExplicitProfileSecret(normID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(ExtractEmail(sec))
}

func secretExpiry(raw string) int64 {
	var payload rawTokenPayload
	if err := json.Unmarshal([]byte(decodeGoKeyringSecret(raw)), &payload); err != nil {
		return 0
	}
	rawExpiry := payload.Expiry
	if payload.Token != nil && payload.Token.Expiry != nil {
		rawExpiry = payload.Token.Expiry
	}
	if t, ok := parseExpiry(rawExpiry); ok {
		return t.UnixMilli()
	}
	return 0
}

func repairCandidate(normID, geminiDir, expected string, current []tokenFile) string {
	var candidates []string
	for _, tok := range current {
		if sameEmail(tok.email, expected) {
			candidates = append(candidates, string(tok.raw))
		}
	}
	for _, p := range accountTokenPaths(geminiDir) {
		if raw, err := os.ReadFile(p + keepSuffix); err == nil {
			candidates = append(candidates, string(raw))
		}
	}
	if quotaKeyringStore != nil {
		if sec, err := quotaKeyringStore.GetExplicitProfileSecret(normID); err == nil {
			candidates = append(candidates, sec)
		}
		if sec, err := quotaKeyringStore.GetActiveSecret(); err == nil {
			candidates = append(candidates, sec)
		}
	}
	best := ""
	var bestExpiry int64 = -1
	for _, cand := range candidates {
		decoded := strings.TrimSpace(decodeGoKeyringSecret(cand))
		if decoded == "" || (expected != "" && !sameEmail(ExtractEmail(decoded), expected)) {
			continue
		}
		if exp := secretExpiry(decoded); exp > bestExpiry {
			best, bestExpiry = decoded, exp
		}
	}
	return best
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return os.WriteFile(path, data, 0o600)
	}
	return nil
}

func syncVerifiedBackups(normID string, tokens []tokenFile, expected string) {
	for _, tok := range tokens {
		if !sameEmail(tok.email, expected) {
			continue
		}
		keepPath := tok.path + keepSuffix
		if existing, err := os.ReadFile(keepPath); err != nil || string(existing) != string(tok.raw) {
			_ = writeFileAtomic(keepPath, tok.raw)
		}
	}
	if normID != domain.DefaultAccountID || quotaKeyringStore == nil || len(tokens) == 0 {
		return
	}
	freshest := ""
	var freshestExpiry int64 = -1
	for _, tok := range tokens {
		if !sameEmail(tok.email, expected) {
			continue
		}
		if exp := secretExpiry(string(tok.raw)); exp > freshestExpiry {
			freshest, freshestExpiry = string(tok.raw), exp
		}
	}
	if freshest == "" {
		return
	}
	saved, err := quotaKeyringStore.GetExplicitProfileSecret(domain.DefaultAccountID)
	if err == nil && sameEmail(ExtractEmail(saved), expected) && (saved == freshest || secretExpiry(saved) >= freshestExpiry) {
		return
	}
	_ = quotaKeyringStore.SetProfileSecret(domain.DefaultAccountID, freshest)
}

func initialIdentity(normID string, tokens []tokenFile) string {
	tokenEmail := ""
	for _, tok := range tokens {
		if tok.email != "" {
			tokenEmail = tok.email
			break
		}
	}
	if normID != domain.DefaultAccountID {
		if tokenEmail != "" {
			return tokenEmail
		}
		return keyringProfileEmail(normID)
	}
	if email := keyringProfileEmail(domain.DefaultAccountID); email != "" {
		return email
	}
	if tokenEmail != "" {
		return tokenEmail
	}
	if quotaKeyringStore != nil {
		if sec, err := quotaKeyringStore.GetActiveSecret(); err == nil {
			return strings.TrimSpace(ExtractEmail(sec))
		}
	}
	return ""
}

func EnsureAccountCredentials(accountID, geminiDir string) (string, error) {
	normID := domain.NormalizeAccount(accountID)
	dir := ResolveAccountGeminiDir(normID, geminiDir)
	if dir == "" {
		return "", nil
	}
	if normID != domain.DefaultAccountID {
		_ = MigrateLegacyKeyringToDir(normID, dir)
	}

	mu := lockTokenDir(dir)
	mu.Lock()
	defer mu.Unlock()

	if adopted, pending := resolvePendingSignIn(dir, readTokenFiles(dir)); pending {
		for _, tok := range readTokenFiles(dir) {
			if tok.email != "" {
				return tok.email, nil
			}
		}
		return "", nil
	} else if adopted != "" {
		_ = writePinnedEmail(dir, adopted)
	}

	tokens := readTokenFiles(dir)
	expected := PinnedAccountEmail(dir)
	if expected == "" {
		expected = initialIdentity(normID, tokens)
		if expected != "" {
			_ = writePinnedEmail(dir, expected)
		}
	}

	if len(tokens) == 0 {
		if expected == "" && normID != domain.DefaultAccountID {
			return "", nil
		}
		if cand := repairCandidate(normID, dir, expected, nil); cand != "" {
			paths := accountTokenPaths(dir)
			target := paths[len(paths)-1]
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return expected, err
			}
			if err := writeFileAtomic(target, []byte(cand)); err != nil {
				return expected, err
			}
			logger.Warnf("Antigravity", "restored missing sign-in for account %s from its verified backup", normID)
		}
		return expected, nil
	}
	if expected == "" {
		return "", nil
	}

	var foreign []tokenFile
	for _, tok := range tokens {
		if tok.email != "" && !sameEmail(tok.email, expected) {
			foreign = append(foreign, tok)
		}
	}
	if len(foreign) == 0 {
		syncVerifiedBackups(normID, tokens, expected)
		return expected, nil
	}

	cand := repairCandidate(normID, dir, expected, tokens)
	if cand == "" {
		return expected, &IdentityMismatchError{AccountID: normID, Expected: expected, Actual: foreign[0].email}
	}
	for _, tok := range foreign {
		_ = writeFileAtomic(tok.path+foreignSuffix, tok.raw)
		if err := writeFileAtomic(tok.path, []byte(cand)); err != nil {
			return expected, fmt.Errorf("repair Antigravity sign-in for %s: %w", expected, err)
		}
		logger.Warnf("Antigravity", "account %s token at %s belonged to %s; restored %s", normID, tok.path, tok.email, expected)
	}
	syncVerifiedBackups(normID, readTokenFiles(dir), expected)
	InvalidateAccountModels(normID)
	return expected, nil
}
