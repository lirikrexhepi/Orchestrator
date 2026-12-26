package peers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
	"composer/internal/remote"
)

// PeerProject is a cached saved project living on a paired peer.
type PeerProject struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	IsGit         bool   `json:"isGit,omitempty"`
	GitRemote     string `json:"gitRemote,omitempty"`
	TotalAgents   int    `json:"totalAgents,omitempty"`
	RunningAgents int    `json:"runningAgents,omitempty"`
	LastActivity  int64  `json:"lastActivity,omitempty"`
}

// PeerProvider summarizes a ready provider & its models on a paired peer.
type PeerProvider struct {
	Driver   string                     `json:"driver"`
	Name     string                     `json:"name"`
	Models   []domain.Model             `json:"models,omitempty"`
	Accounts []domain.Account           `json:"accounts,omitempty"`
}

// PeerRecord is one paired remote desktop device persisted in remote_peers.json.
type PeerRecord struct {
	ID                   string                   `json:"id"`
	Name                 string                   `json:"name"`
	OS                   string                   `json:"os"`
	Routes               []remote.PeerRoute       `json:"routes"`
	TLSFingerprint       string                   `json:"tlsFingerprint,omitempty"`
	Token                string                   `json:"token"`
	Scope                remote.ClientScope       `json:"scope"`
	Enabled              bool                     `json:"enabled"`
	AcceptingDelegations bool                     `json:"acceptingDelegations"`
	ProtocolVersion      int                      `json:"protocolVersion,omitempty"`
	Capabilities         []string                 `json:"capabilities,omitempty"`
	LastWorkingRoute     string                   `json:"lastWorkingRoute,omitempty"`
	LastSeenAt           int64                    `json:"lastSeenAt,omitempty"`
	AddedAt              int64                    `json:"addedAt"`
	CachedProjects       []PeerProject            `json:"cachedProjects,omitempty"`
	CachedProviders      []domain.ProviderSnapshot `json:"cachedProviders,omitempty"`
}

// LocalPreferences holds safe agent-controllable operational preferences.
// Trust-boundary settings (pairing, tokens, scopes) are strictly excluded.
type LocalPreferences struct {
	AcceptingDelegations   bool   `json:"acceptingDelegations"`
	PreferredOffloadDevice string `json:"preferredOffloadDevice,omitempty"`
	KeepAwakeForPeers      bool   `json:"keepAwakeForPeers"`
}

type peerStoreData struct {
	Peers []PeerRecord     `json:"peers"`
	Prefs LocalPreferences `json:"prefs"`
}

// Store persists paired peer records and local operational preferences atomically.
type Store struct {
	mu   sync.RWMutex
	path string
	data peerStoreData
}

func defaultPrefs() LocalPreferences {
	return LocalPreferences{
		AcceptingDelegations: true,
		KeepAwakeForPeers:    true,
	}
}

// NewStore loads or initializes <configDir>/remote_peers.json.
func NewStore(configDir string) *Store {
	s := &Store{
		data: peerStoreData{
			Peers: []PeerRecord{},
			Prefs: defaultPrefs(),
		},
	}
	if configDir != "" {
		s.path = filepath.Join(configDir, "remote_peers.json")
		if raw, err := os.ReadFile(s.path); err == nil {
			var loaded peerStoreData
			if json.Unmarshal(raw, &loaded) == nil {
				if loaded.Peers == nil {
					loaded.Peers = []PeerRecord{}
				}
				// Zero-value booleans on legacy files should keep sensible defaults only when file didn't contain prefs key.
				var probe map[string]json.RawMessage
				if json.Unmarshal(raw, &probe) == nil {
					if _, hasPrefs := probe["prefs"]; !hasPrefs {
						loaded.Prefs = defaultPrefs()
					}
				}
				s.data = loaded
			}
		}
	}
	return s
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, raw, 0o600)
}

func clonePeer(p PeerRecord) PeerRecord {
	cp := p
	cp.Routes = append([]remote.PeerRoute(nil), p.Routes...)
	cp.Capabilities = append([]string(nil), p.Capabilities...)
	cp.CachedProjects = append([]PeerProject(nil), p.CachedProjects...)
	cp.CachedProviders = append([]domain.ProviderSnapshot(nil), p.CachedProviders...)
	return cp
}

// List returns all paired peers.
func (s *Store) List() []PeerRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PeerRecord, 0, len(s.data.Peers))
	for _, p := range s.data.Peers {
		out = append(out, clonePeer(p))
	}
	return out
}

// Get returns a paired peer by device ID.
func (s *Store) Get(id string) (PeerRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Peers {
		if p.ID == id {
			return clonePeer(p), true
		}
	}
	return PeerRecord{}, false
}

// FindByNameOrID resolves a peer by exact ID or case-insensitive display name.
func (s *Store) FindByNameOrID(ref string) (PeerRecord, bool) {
	needle := strings.TrimSpace(ref)
	if needle == "" {
		return PeerRecord{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Peers {
		if p.ID == needle {
			return clonePeer(p), true
		}
	}
	for _, p := range s.data.Peers {
		if strings.EqualFold(p.Name, needle) {
			return clonePeer(p), true
		}
	}
	return PeerRecord{}, false
}

// Upsert inserts or updates a peer record and persists it.
func (s *Store) Upsert(rec PeerRecord) error {
	if rec.ID == "" {
		return nil
	}
	if rec.AddedAt == 0 {
		rec.AddedAt = time.Now().UnixMilli()
	}
	if rec.Scope == "" {
		rec.Scope = remote.ScopeFull
	}
	s.mu.Lock()
	found := false
	for i := range s.data.Peers {
		if s.data.Peers[i].ID == rec.ID {
			if rec.AddedAt == 0 {
				rec.AddedAt = s.data.Peers[i].AddedAt
			}
			s.data.Peers[i] = clonePeer(rec)
			found = true
			break
		}
	}
	if !found {
		s.data.Peers = append(s.data.Peers, clonePeer(rec))
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// Remove deletes a peer record by device ID.
func (s *Store) Remove(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.data.Peers[:0]
	removed := false
	for _, p := range s.data.Peers {
		if p.ID == id {
			removed = true
			continue
		}
		kept = append(kept, p)
	}
	if !removed {
		return false
	}
	s.data.Peers = kept
	if s.data.Prefs.PreferredOffloadDevice == id {
		s.data.Prefs.PreferredOffloadDevice = ""
	}
	_ = s.saveLocked()
	return true
}

// UpdateLastRoute records the last verified working route and timestamp.
func (s *Store) UpdateLastRoute(id, routeURL string, seenAt int64) {
	s.mu.Lock()
	for i := range s.data.Peers {
		if s.data.Peers[i].ID == id {
			s.data.Peers[i].LastWorkingRoute = routeURL
			if seenAt > 0 {
				s.data.Peers[i].LastSeenAt = seenAt
			}
			_ = s.saveLocked()
			break
		}
	}
	s.mu.Unlock()
}

// UpdateCache updates cached projects, providers, identity fields, and routes for a peer.
func (s *Store) UpdateCache(id string, fn func(*PeerRecord)) {
	s.mu.Lock()
	for i := range s.data.Peers {
		if s.data.Peers[i].ID == id {
			fn(&s.data.Peers[i])
			_ = s.saveLocked()
			break
		}
	}
	s.mu.Unlock()
}

// Prefs returns local operational preferences.
func (s *Store) Prefs() LocalPreferences {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Prefs
}

// UpdatePrefs atomically updates operational preferences and persists them.
func (s *Store) UpdatePrefs(fn func(*LocalPreferences)) (LocalPreferences, error) {
	s.mu.Lock()
	fn(&s.data.Prefs)
	out := s.data.Prefs
	err := s.saveLocked()
	s.mu.Unlock()
	return out, err
}

// HasPeers reports whether at least one enabled desktop peer is saved.
func (s *Store) HasPeers() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Peers {
		if p.Enabled {
			return true
		}
	}
	return false
}
