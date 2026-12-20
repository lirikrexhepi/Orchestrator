package process

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type ledgerEntry struct {
	PID       int    `json:"pid"`
	Command   string `json:"command"`
	StartTime int64  `json:"startTime"`
	Recorded  int64  `json:"recordedAt"`
}

var (
	ledgerMu   sync.Mutex
	ledgerPath string
)

// SetLedgerPath configures the on-disk PID ledger used to track spawned child processes.
func SetLedgerPath(path string) {
	ledgerMu.Lock()
	ledgerPath = path
	ledgerMu.Unlock()
}

// ReapOrphans sets the ledger path, terminates any surviving CLI child processes whose
// recorded start time still matches the live OS process (preventing PID-reuse kills),
// and clears stale entries. Returns the number of orphaned processes reaped.
func ReapOrphans(path string) int {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	ledgerPath = path
	if path == "" {
		return 0
	}
	entries := readLedgerLocked(path)
	if len(entries) == 0 {
		return 0
	}

	reaped := 0
	selfPID := os.Getpid()
	for _, entry := range entries {
		if entry.PID <= 0 || entry.PID == selfPID {
			continue
		}
		liveStart, alive := processStartTime(entry.PID)
		if !alive {
			continue
		}
		if entry.StartTime != 0 && liveStart != 0 && liveStart != entry.StartTime {
			// PID was reused by an unrelated process.
			continue
		}
		if entry.StartTime == 0 {
			// Without a verified start time, avoid blind PID kills.
			continue
		}
		if killPID(entry.PID) {
			reaped++
		}
	}
	_ = writeLedgerLocked(path, nil)
	return reaped
}

func registerLedgerProcess(pid int, command string) {
	if pid <= 0 {
		return
	}
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	if ledgerPath == "" {
		return
	}
	startTime, alive := processStartTime(pid)
	if !alive || startTime == 0 {
		return
	}
	entries := readLedgerLocked(ledgerPath)
	kept := make([]ledgerEntry, 0, len(entries)+1)
	for _, e := range entries {
		if e.PID != pid {
			kept = append(kept, e)
		}
	}
	kept = append(kept, ledgerEntry{
		PID:       pid,
		Command:   filepath.Base(command),
		StartTime: startTime,
		Recorded:  time.Now().UnixMilli(),
	})
	_ = writeLedgerLocked(ledgerPath, kept)
}

func unregisterLedgerProcess(pid int) {
	if pid <= 0 {
		return
	}
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	if ledgerPath == "" {
		return
	}
	entries := readLedgerLocked(ledgerPath)
	if len(entries) == 0 {
		return
	}
	kept := make([]ledgerEntry, 0, len(entries))
	changed := false
	for _, e := range entries {
		if e.PID == pid {
			changed = true
			continue
		}
		kept = append(kept, e)
	}
	if changed {
		_ = writeLedgerLocked(ledgerPath, kept)
	}
}

func readLedgerLocked(path string) []ledgerEntry {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	var entries []ledgerEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

func writeLedgerLocked(path string, entries []ledgerEntry) error {
	if len(entries) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
