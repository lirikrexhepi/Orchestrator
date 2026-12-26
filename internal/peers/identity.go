package peers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"composer/internal/remote"
)

// CurrentProtocolVersion mirrors the advertised remote peer protocol version.
const CurrentProtocolVersion = remote.CurrentProtocolVersion

// DeviceIdentity is this machine's stable persistent identity, independent of
// hostname, IP address, or Tailscale node renames.
type DeviceIdentity struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	OS              string   `json:"os"`
	ProtocolVersion int      `json:"protocolVersion"`
	Capabilities    []string `json:"capabilities"`
}

// IdentityStore manages loading, renaming, and saving <configRoot>/device.json.
type IdentityStore struct {
	mu       sync.RWMutex
	path     string
	identity DeviceIdentity
}

// LoadIdentity loads or generates device.json inside configDir.
func LoadIdentity(configDir string) *IdentityStore {
	s := &IdentityStore{}
	if configDir != "" {
		s.path = filepath.Join(configDir, "device.json")
		if data, err := os.ReadFile(s.path); err == nil {
			var loaded DeviceIdentity
			if json.Unmarshal(data, &loaded) == nil && strings.HasPrefix(loaded.ID, "dev_") {
				if strings.TrimSpace(loaded.Name) == "" {
					loaded.Name = defaultDeviceName()
				}
				loaded.OS = runtime.GOOS
				loaded.ProtocolVersion = CurrentProtocolVersion
				loaded.Capabilities = append([]string(nil), remote.DefaultCapabilities...)
				s.identity = loaded
				return s
			}
		}
	}

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	s.identity = DeviceIdentity{
		ID:              "dev_" + hex.EncodeToString(b),
		Name:            defaultDeviceName(),
		OS:              runtime.GOOS,
		ProtocolVersion: CurrentProtocolVersion,
		Capabilities:    append([]string(nil), remote.DefaultCapabilities...),
	}
	_ = s.saveLocked()
	return s
}

func defaultDeviceName() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return "Orchestrator Device"
	}
	return strings.TrimSpace(host)
}

// Get returns a copy of this machine's identity.
func (s *IdentityStore) Get() DeviceIdentity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id := s.identity
	id.Capabilities = append([]string(nil), s.identity.Capabilities...)
	return id
}

// Rename updates this machine's display name and persists it atomically.
func (s *IdentityStore) Rename(name string) (DeviceIdentity, error) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		clean = defaultDeviceName()
	}
	s.mu.Lock()
	s.identity.Name = clean
	err := s.saveLocked()
	out := s.identity
	out.Capabilities = append([]string(nil), s.identity.Capabilities...)
	s.mu.Unlock()
	return out, err
}

func (s *IdentityStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.identity, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, data, 0o600)
}

// NormalizeGitRemote canonicalizes git remote URLs across SSH/HTTPS/case/trailing
// `.git` so clones on Windows, macOS, and Linux match deterministically.
func NormalizeGitRemote(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Handle SCP-like syntax: git@github.com:org/repo.git
	if !strings.Contains(s, "://") {
		if at := strings.Index(s, "@"); at >= 0 {
			s = s[at+1:]
		}
		if colon := strings.Index(s, ":"); colon >= 0 {
			s = s[:colon] + "/" + s[colon+1:]
		}
	} else if u, err := url.Parse(s); err == nil {
		host := strings.ToLower(u.Hostname())
		p := strings.Trim(u.Path, "/")
		if host != "" && p != "" {
			s = host + "/" + p
		}
	}
	s = strings.ToLower(strings.ReplaceAll(s, "\\", "/"))
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimPrefix(s, "www.")
	return s
}

// ProjectGitRemote returns the normalized `origin` remote for dir, or "" if none.
func ProjectGitRemote(ctx context.Context, dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "git", "-C", dir, "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return NormalizeGitRemote(string(out))
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
