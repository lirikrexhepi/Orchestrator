package process

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLedgerRegistersUnregistersAndReapsOrphans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "process_ledger.json")
	SetLedgerPath(path)
	t.Cleanup(func() { SetLedgerPath("") })

	var spec Spec
	if runtime.GOOS == "windows" {
		spec = Spec{Command: "cmd", Args: []string{"/c", "ping -n 3 127.0.0.1 >nul"}}
	} else {
		spec = Spec{Command: "sh", Args: []string{"-c", "sleep 2"}}
	}

	proc, err := Start(context.Background(), spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := proc.PID()

	entries := readLedgerLocked(path)
	if len(entries) != 1 || entries[0].PID != pid || entries[0].StartTime == 0 {
		t.Fatalf("expected active PID %d in ledger, got %+v", pid, entries)
	}

	_ = proc.Shutdown(2 * time.Second)
	<-proc.Done()

	// Give the Wait goroutine a brief moment to clean up the ledger entry.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(readLedgerLocked(path)) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if left := readLedgerLocked(path); len(left) != 0 {
		t.Fatalf("expected empty ledger after exit, got %+v", left)
	}

	// Simulate an orphaned process whose start time differs from a stale entry (PID reuse safety).
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "ping -n 10 127.0.0.1 >nul")
	} else {
		cmd = exec.Command("sh", "-c", "sleep 10")
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("orphan cmd.Start: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}()

	orphanPID := cmd.Process.Pid
	liveStart, alive := processStartTime(orphanPID)
	if !alive || liveStart == 0 {
		t.Fatalf("expected orphan PID %d to report live start time", orphanPID)
	}

	// Wrong start time must NOT kill the process (PID-reuse protection).
	rawWrong, _ := json.Marshal([]ledgerEntry{{PID: orphanPID, Command: "stale", StartTime: liveStart + 12345}})
	_ = os.WriteFile(path, rawWrong, 0o600)
	if reaped := ReapOrphans(path); reaped != 0 {
		t.Fatalf("expected 0 reaped on start-time mismatch, got %d", reaped)
	}
	if _, stillAlive := processStartTime(orphanPID); !stillAlive {
		t.Fatal("mismatched start time killed unrelated process")
	}

	// Matching start time MUST reap the orphan.
	rawMatch, _ := json.Marshal([]ledgerEntry{{PID: orphanPID, Command: "stale", StartTime: liveStart}})
	_ = os.WriteFile(path, rawMatch, 0o600)
	if reaped := ReapOrphans(path); reaped != 1 {
		t.Fatalf("expected 1 reaped orphan, got %d", reaped)
	}
	_, _ = cmd.Process.Wait()
}
