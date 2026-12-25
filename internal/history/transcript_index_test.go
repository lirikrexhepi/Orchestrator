package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"composer/internal/domain"
)

func indexedStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	store := New(root)
	meta := Meta{Workspace: domain.Workspace{ID: "ws-1", Title: "Chat", Cwd: root}, Tasks: []domain.Task{{ThreadID: "task-1", Title: "Chat", Driver: domain.DriverClaude, Cwd: root}}}
	if err := store.SaveMeta(meta); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "ws-1", "task-1"+transcriptExt)
	line := `{"kind":"agent.message","threadId":"task-1","driver":"claude","model":"opus","seq":1,"at":1,"text":"hi"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return store, path
}

func TestIndexSurvivesRestartAndSkipsUnchangedTranscripts(t *testing.T) {
	store, path := indexedStore(t)
	first, err := store.List()
	if err != nil || len(first) != 1 || first[0].Tasks[0].Model != "opus" {
		t.Fatalf("first list = %+v, %v", first, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := New(store.root)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := reopened.indexEntry(path)
	if !ok || entry.Size != info.Size() || entry.Offset != info.Size() {
		t.Fatalf("index entry after restart = %+v, found=%v", entry, ok)
	}
	garbled := strings.Repeat("x", int(info.Size())-1) + "\n"
	if err := os.WriteFile(path, []byte(garbled), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	drivers, _ := reopened.scanDriversAndModels(path, nil, nil)
	if len(drivers) != 1 || drivers[0] != domain.DriverClaude {
		t.Fatalf("unchanged transcript was read again: drivers = %v", drivers)
	}
}

func TestIndexPicksUpAppendedAndRewrittenTranscripts(t *testing.T) {
	store, path := indexedStore(t)
	if _, err := store.List(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString(`{"kind":"agent.message","threadId":"task-1","driver":"codex","seq":2,"at":2}` + "\n")
	_ = file.Close()
	drivers, _ := store.scanDriversAndModels(path, nil, nil)
	if len(drivers) != 2 {
		t.Fatalf("appended provider missing: %v", drivers)
	}
	if err := os.WriteFile(path, []byte(`{"kind":"x","driver":"opencode"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drivers, _ = store.scanDriversAndModels(path, nil, nil)
	if len(drivers) != 1 || drivers[0] != domain.DriverOpenCode {
		t.Fatalf("rewritten transcript kept old providers: %v", drivers)
	}
}

func TestDamagedIndexIsRebuilt(t *testing.T) {
	store, _ := indexedStore(t)
	if err := os.WriteFile(store.indexPath(), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	metas, err := store.List()
	if err != nil || len(metas) != 1 || metas[0].Tasks[0].Model != "opus" {
		t.Fatalf("list with damaged index = %+v, %v", metas, err)
	}
}

func TestTrimForDisplayShortensOnlyLongOutput(t *testing.T) {
	long := strings.Repeat("é", 20_000)
	event := func(name, output string) domain.RuntimeEvent {
		return domain.RuntimeEvent{Tool: &domain.ToolCall{Name: name, Output: output}}
	}
	session := Session{Transcripts: map[string][]domain.RuntimeEvent{"a": {event("Bash", long), event("Bash", "short"), event("delegate_task", long)}}}
	got := TrimForDisplay(session).Transcripts["a"]
	if len(got[0].Tool.Output) > displayOutputLimit || !strings.Contains(got[0].Tool.Output, "KB hidden") || strings.ContainsRune(got[0].Tool.Output, '\uFFFD') {
		t.Fatalf("long output not shortened cleanly: %d bytes", len(got[0].Tool.Output))
	}
	if got[1].Tool.Output != "short" || got[2].Tool.Output != long {
		t.Fatal("short output or delegate result changed")
	}
}
