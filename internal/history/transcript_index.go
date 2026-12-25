package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/domain"
)

const (
	transcriptIndexFile      = "transcript-index.json"
	transcriptIndexVersion   = 1
	transcriptIndexSaveEvery = time.Minute
	listWorkers              = 4
)

type transcriptIndexEntry struct {
	Size       int64               `json:"s"`
	ModTime    int64               `json:"m"`
	Offset     int64               `json:"o,omitempty"`
	Drivers    []domain.DriverKind `json:"d,omitempty"`
	Models     []string            `json:"l,omitempty"`
	GapSize    int64               `json:"gs,omitempty"`
	GapModTime int64               `json:"gm,omitempty"`
	Gaps       string              `json:"g,omitempty"`
}

type transcriptIndex struct {
	Version int                             `json:"version"`
	Entries map[string]transcriptIndexEntry `json:"entries"`
}

func (s *Store) indexPath() string {
	return filepath.Join(s.root, transcriptIndexFile)
}

func (s *Store) indexKey(path string) (string, bool) {
	rel, err := filepath.Rel(s.root, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (s *Store) loadIndexLocked() {
	if s.index != nil {
		return
	}
	s.index = make(map[string]transcriptIndexEntry)
	payload, err := os.ReadFile(s.indexPath())
	if err != nil {
		return
	}
	var stored transcriptIndex
	if json.Unmarshal(payload, &stored) != nil || stored.Version != transcriptIndexVersion || stored.Entries == nil {
		return
	}
	s.index = stored.Entries
}

func (s *Store) indexEntry(path string) (transcriptIndexEntry, bool) {
	key, ok := s.indexKey(path)
	if !ok {
		return transcriptIndexEntry{}, false
	}
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	s.loadIndexLocked()
	entry, found := s.index[key]
	return entry, found
}

func (s *Store) updateIndex(path string, change func(*transcriptIndexEntry)) {
	key, ok := s.indexKey(path)
	if !ok {
		return
	}
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	s.loadIndexLocked()
	entry := s.index[key]
	change(&entry)
	s.index[key] = entry
	s.indexDirty = true
}

func (s *Store) saveIndex(force bool) {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.disabled || !s.indexDirty || (!force && time.Since(s.indexSaved) < transcriptIndexSaveEvery) {
		return
	}
	for key := range s.index {
		if _, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(key))); os.IsNotExist(err) {
			delete(s.index, key)
		}
	}
	payload, err := json.Marshal(transcriptIndex{Version: transcriptIndexVersion, Entries: s.index})
	if err != nil {
		return
	}
	if writeAtomic(s.indexPath(), payload) == nil {
		s.indexDirty = false
		s.indexSaved = time.Now()
	}
}

func (s *Store) scanDriversAndModels(path string, existingDrivers []domain.DriverKind, existingModels []string) ([]domain.DriverKind, []string) {
	info, err := os.Stat(path)
	if err != nil {
		return existingDrivers, existingModels
	}
	size, modTime := info.Size(), info.ModTime().UnixNano()
	entry, _ := s.indexEntry(path)
	if size < entry.Offset {
		entry = transcriptIndexEntry{}
	}
	if entry.Size != size || entry.ModTime != modTime {
		scanned, err := scanTranscriptFrom(path, transcriptScan{offset: entry.Offset, drivers: entry.Drivers, models: entry.Models})
		if err != nil {
			return existingDrivers, existingModels
		}
		entry.Drivers, entry.Models = scanned.drivers, scanned.models
		s.updateIndex(path, func(stored *transcriptIndexEntry) {
			stored.Size, stored.ModTime, stored.Offset = size, modTime, scanned.offset
			stored.Drivers, stored.Models = scanned.drivers, scanned.models
		})
	}

	drivers := append([]domain.DriverKind(nil), existingDrivers...)
	for _, d := range entry.Drivers {
		if !containsDriver(drivers, d) {
			drivers = append(drivers, d)
		}
	}
	models := append([]string(nil), existingModels...)
	for _, m := range entry.Models {
		if !containsString(models, m) {
			models = append(models, m)
		}
	}
	return drivers, models
}

func taskGaps(t domain.Task, resumeID string) string {
	var gaps strings.Builder
	for _, gap := range []struct {
		code    byte
		missing bool
	}{
		{'d', t.Driver == ""},
		{'m', t.Model == ""},
		{'a', t.Account == ""},
		{'r', resumeID == ""},
		{'D', len(t.Drivers) == 0},
		{'M', len(t.Models) == 0},
	} {
		if gap.missing {
			gaps.WriteByte(gap.code)
		}
	}
	return gaps.String()
}

func (s *Store) gapsAlreadyChecked(path, gaps string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	entry, ok := s.indexEntry(path)
	return ok && entry.Gaps == gaps && entry.GapSize == info.Size() && entry.GapModTime == info.ModTime().UnixNano()
}

func (s *Store) noteGapsChecked(path, gaps string, size, modTime int64) {
	s.updateIndex(path, func(stored *transcriptIndexEntry) {
		stored.Gaps, stored.GapSize, stored.GapModTime = gaps, size, modTime
	})
}
