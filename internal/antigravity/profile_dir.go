package antigravity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/domain"
)

const acpAppDataDirName = "antigravity-acp"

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
	for _, p := range accountTokenPaths(geminiDir) {
		data, err := os.ReadFile(p)
		if err == nil && len(strings.TrimSpace(string(data))) > 0 {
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

// MigrateLegacyKeyringToDir performs a one-time read-only migration from a legacy
// OS keyring profile into <geminiDir>/antigravity-acp/antigravity-oauth-token.
// It never mutates the active OS keyring slot.
func MigrateLegacyKeyringToDir(accountID, geminiDir string) error {
	if strings.TrimSpace(geminiDir) == "" {
		return nil
	}
	if data, _ := readExistingTokenFile(geminiDir); len(data) > 0 {
		return nil
	}
	if quotaKeyringStore == nil {
		return nil
	}
	normID := domain.NormalizeAccount(accountID)
	secret, err := quotaKeyringStore.GetProfileSecret(normID)
	if err != nil || strings.TrimSpace(secret) == "" {
		return nil
	}

	acpDir := AccountACPDir(geminiDir)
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
			return nil
		} else if _, statErr := os.Stat(target); statErr == nil {
			// Another goroutine won the migration race.
			return nil
		} else if !errors.Is(err, os.ErrExist) {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
		}
	}
	return nil
}
