package antigravity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
)

var (
	tokenFileMu    sync.Mutex
	tokenFileLocks = make(map[string]*sync.Mutex)
)

func lockTokenDir(geminiDir string) *sync.Mutex {
	key := strings.ToLower(filepath.Clean(geminiDir))
	tokenFileMu.Lock()
	defer tokenFileMu.Unlock()
	m, ok := tokenFileLocks[key]
	if !ok {
		m = &sync.Mutex{}
		tokenFileLocks[key] = m
	}
	return m
}

const (
	acpAppDataDirName     = "antigravity-acp"
	keyringMigratedMarker = ".keyring-migrated"
)

// DefaultGeminiDir returns the default ~/.gemini directory when resolvable.
func DefaultGeminiDir() string {
	home, err := userHomeDirFunc()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini")
}

// AccountGeminiDir returns the isolated Gemini directory for account.
// Non-default accounts use their own ConfigDir; the default account uses ~/.gemini.
func AccountGeminiDir(account domain.Account) string {
	if !account.IsDefault() && strings.TrimSpace(account.ConfigDir) != "" {
		return filepath.Clean(account.ConfigDir)
	}
	return DefaultGeminiDir()
}

// AccountACPDir returns the antigravity-acp app-data directory inside geminiDir.
func AccountACPDir(geminiDir string) string {
	geminiDir = strings.TrimSpace(geminiDir)
	if geminiDir == "" {
		return ""
	}
	return filepath.Join(geminiDir, acpAppDataDirName)
}

func accountTokenPaths(geminiDir string) []string {
	acpDir := AccountACPDir(geminiDir)
	if acpDir == "" {
		return nil
	}
	return []string{
		filepath.Join(acpDir, "acp_token.json"),
		filepath.Join(acpDir, "antigravity-oauth-token"),
	}
}

func readExistingTokenFile(geminiDir string) ([]byte, string) {
	mu := lockTokenDir(geminiDir)
	mu.Lock()
	defer mu.Unlock()
	for _, p := range accountTokenPaths(geminiDir) {
		data, err := os.ReadFile(p)
		if err == nil && len(strings.TrimSpace(string(data))) > 0 {
			// Keep a quiet shadow backup so concurrent probes/refreshes cannot strand a profile empty.
			keepPath := p + ".keep"
			if _, statErr := os.Stat(keepPath); statErr != nil {
				_ = os.WriteFile(keepPath, data, 0o600)
			}
			return data, p
		}
	}
	for _, p := range accountTokenPaths(geminiDir) {
		keepPath := p + ".keep"
		if data, err := os.ReadFile(keepPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
			_ = os.WriteFile(p, data, 0o600)
			return data, p
		}
	}
	return nil, ""
}

// AccountHasAuth checks whether the isolated geminiDir holds Antigravity OAuth
// credentials and extracts the associated email address when present.
func AccountHasAuth(geminiDir string) (bool, string) {
	data, _ := readExistingTokenFile(geminiDir)
	if len(data) == 0 {
		return false, ""
	}
	return true, ExtractEmail(string(data))
}

// MarkIsolatedAuth records that geminiDir uses isolated file-based auth so legacy
// keyring migration will never overwrite subsequent logins in that directory.
func MarkIsolatedAuth(geminiDir string) error {
	acpDir := AccountACPDir(geminiDir)
	if acpDir == "" {
		return nil
	}
	if err := os.MkdirAll(acpDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(acpDir, keyringMigratedMarker), []byte("1\n"), 0o600)
}

func defaultAccountEmails() []string {
	var emails []string
	add := func(email string) {
		email = strings.TrimSpace(email)
		if email == "" {
			return
		}
		for _, existing := range emails {
			if strings.EqualFold(existing, email) {
				return
			}
		}
		emails = append(emails, email)
	}
	if _, email := AccountHasAuth(DefaultGeminiDir()); email != "" {
		add(email)
	}
	if quotaKeyringStore != nil {
		if sec, err := quotaKeyringStore.GetActiveSecret(); err == nil {
			add(ExtractEmail(sec))
		}
		if email, err := quotaKeyringStore.GetProfileEmail(domain.DefaultAccountID); err == nil {
			add(email)
		}
	}
	return emails
}

func matchesAnyEmail(email string, candidates []string) bool {
	if email == "" || len(candidates) == 0 {
		return false
	}
	for _, c := range candidates {
		if strings.EqualFold(email, c) {
			return true
		}
	}
	return false
}

// MigrateLegacyKeyringToDir performs a one-time read-only migration from a legacy
// OS keyring profile into <geminiDir>/antigravity-acp/antigravity-oauth-token.
// If an earlier un-isolated build populated the directory with the default account's
// credentials while a distinct legacy keyring profile exists for accountID, it repairs
// the file and invalidates the poisoned account model cache. It never mutates the
// active OS keyring slot.
func MigrateLegacyKeyringToDir(accountID, geminiDir string) error {
	if strings.TrimSpace(geminiDir) == "" {
		return nil
	}
	normID := domain.NormalizeAccount(accountID)
	if normID == domain.DefaultAccountID {
		return nil
	}
	acpDir := AccountACPDir(geminiDir)
	markerPath := filepath.Join(acpDir, keyringMigratedMarker)
	existingData, _ := readExistingTokenFile(geminiDir)
	if _, err := os.Stat(markerPath); err == nil && len(existingData) > 0 {
		return nil
	}
	if quotaKeyringStore == nil {
		return nil
	}
	secret, err := quotaKeyringStore.GetProfileSecret(normID)
	if err != nil || strings.TrimSpace(secret) == "" {
		if len(existingData) > 0 {
			_ = MarkIsolatedAuth(geminiDir)
		}
		return nil
	}

	contaminated := false
	if len(existingData) > 0 {
		existingEmail := strings.TrimSpace(ExtractEmail(string(existingData)))
		legacyEmail := strings.TrimSpace(ExtractEmail(secret))
		if existingEmail != "" && legacyEmail != "" && !strings.EqualFold(existingEmail, legacyEmail) {
			defEmails := defaultAccountEmails()
			if len(defEmails) == 0 || matchesAnyEmail(existingEmail, defEmails) {
				contaminated = true
			}
		}
		if !contaminated {
			_ = MarkIsolatedAuth(geminiDir)
			return nil
		}
	}

	if err := os.MkdirAll(acpDir, 0o700); err != nil {
		return err
	}
	target := filepath.Join(acpDir, "antigravity-oauth-token")
	tmp, err := os.CreateTemp(acpDir, ".oauth-token-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(secret); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		// Chmod may fail or be limited on Windows; continue safely.
		_ = err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	for attempt := 0; attempt < 3; attempt++ {
		if err := os.Rename(tmpName, target); err == nil {
			cleanup = false
			_ = MarkIsolatedAuth(geminiDir)
			if contaminated {
				InvalidateAccountModels(normID)
			}
			return nil
		}
		if contaminated {
			// Windows os.Rename may fail if target exists depending on stdlib/FS; replace safely.
			if err := os.WriteFile(target, []byte(secret), 0o600); err == nil {
				_ = MarkIsolatedAuth(geminiDir)
				InvalidateAccountModels(normID)
				return nil
			}
		} else if _, statErr := os.Stat(target); statErr == nil {
			// Another goroutine won the migration race.
			_ = MarkIsolatedAuth(geminiDir)
			return nil
		}
		if !errors.Is(err, os.ErrExist) {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
		}
	}
	return nil
}
