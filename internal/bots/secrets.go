package bots

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// SecretVault stores bot/trigger credentials (such as FALACY_API_KEY) locally with
// OS-level encryption (Windows DPAPI) and 0600 file permissions. Raw secret values are
// never returned to UI callers — only key names.
type SecretVault struct {
	mu   sync.RWMutex
	path string
}

func NewSecretVault(path string) *SecretVault {
	return &SecretVault{path: path}
}

func (v *SecretVault) loadLocked() map[string]string {
	if v == nil || v.path == "" {
		return map[string]string{}
	}
	data, err := os.ReadFile(v.path)
	if err != nil {
		return map[string]string{}
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return map[string]string{}
	}
	return raw
}

func (v *SecretVault) saveLocked(m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(v.path, data, 0o600)
}

// Set encrypts and stores a secret under a normalized key name (e.g. FALACY_API_KEY).
func (v *SecretVault) Set(name, value string) error {
	key := strings.TrimSpace(name)
	val := strings.TrimSpace(value)
	if key == "" || val == "" {
		return fmt.Errorf("secret name and value are required")
	}
	sealed, err := sealSecret([]byte(val))
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	store := v.loadLocked()
	store[key] = base64.StdEncoding.EncodeToString(sealed)
	return v.saveLocked(store)
}

// Get decrypts and returns a secret for backend-only use (triggers/runners).
func (v *SecretVault) Get(name string) (string, bool) {
	key := strings.TrimSpace(name)
	if key == "" {
		return "", false
	}
	v.mu.RLock()
	store := v.loadLocked()
	encoded, ok := store[key]
	v.mu.RUnlock()
	if !ok || encoded == "" {
		if envVal := strings.TrimSpace(os.Getenv(key)); envVal != "" {
			return envVal, true
		}
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	plain, err := unsealSecret(raw)
	if err != nil {
		return "", false
	}
	return string(plain), true
}

// Delete removes a secret from the vault.
func (v *SecretVault) Delete(name string) error {
	key := strings.TrimSpace(name)
	v.mu.Lock()
	defer v.mu.Unlock()
	store := v.loadLocked()
	delete(store, key)
	return v.saveLocked(store)
}

// ListNames returns sorted key names only (never values).
func (v *SecretVault) ListNames() []string {
	v.mu.RLock()
	store := v.loadLocked()
	v.mu.RUnlock()
	names := make([]string, 0, len(store))
	for k := range store {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
