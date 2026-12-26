package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"composer/internal/domain"
	"composer/internal/provider"
)

type fakePeerBackend struct {
	devices       []DeviceInfo
	prefs         DeviceControlResult
	delegatedTo   string
	delegatedSync bool
}

func (f *fakePeerBackend) ListProviders(ctx context.Context) ([]ProviderInfo, error) {
	return []ProviderInfo{}, nil
}
func (f *fakePeerBackend) ListThreads(ctx context.Context, limit int) ([]ThreadSummary, error) {
	return []ThreadSummary{}, nil
}
func (f *fakePeerBackend) GetThread(ctx context.Context, threadID string) (ThreadSummary, bool, error) {
	return ThreadSummary{}, false, nil
}
func (f *fakePeerBackend) DelegateTask(ctx context.Context, req DelegateRequest) (DelegateResult, error) {
	return DelegateResult{ThreadID: "local-1", Title: req.Title, Driver: string(req.Driver), Status: "running"}, nil
}
func (f *fakePeerBackend) ReadThread(ctx context.Context, threadID, view string, limit, maxChars int) (ThreadReadResult, error) {
	return ThreadReadResult{Thread: ThreadSummary{ThreadID: threadID}, Items: []ThreadReadItem{}}, nil
}
func (f *fakePeerBackend) SendToThread(ctx context.Context, callerThreadID, targetThreadID, message string) error {
	return nil
}
func (f *fakePeerBackend) StopThread(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error {
	return nil
}

func (f *fakePeerBackend) HostDeviceInfo(ctx context.Context) (DeviceInfo, error) {
	return DeviceInfo{ID: "self", Name: "Laptop", OS: "windows", IsSelf: true, Online: true, AcceptingDelegations: true}, nil
}

func (f *fakePeerBackend) ListDevices(ctx context.Context) ([]DeviceInfo, error) {
	return f.devices, nil
}

func (f *fakePeerBackend) DeviceControl(ctx context.Context, update DeviceControlUpdate) (DeviceControlResult, error) {
	if update.AcceptingDelegations != nil {
		f.prefs.AcceptingDelegations = *update.AcceptingDelegations
	}
	if update.PreferredOffloadDevice != nil {
		f.prefs.PreferredOffloadDevice = *update.PreferredOffloadDevice
	}
	if update.KeepAwakeForPeers != nil {
		f.prefs.KeepAwakeForPeers = *update.KeepAwakeForPeers
	}
	return f.prefs, nil
}

func (f *fakePeerBackend) DelegateTaskRemote(ctx context.Context, scope CallerScope, device string, syncWorkingTree bool, req DelegateRequest) (DelegateResult, error) {
	f.delegatedTo = device
	f.delegatedSync = syncWorkingTree
	return DelegateResult{ThreadID: "remote-1", Title: req.Title, Driver: string(req.Driver), Status: "running"}, nil
}

func (f *fakePeerBackend) ListThreadsOnDevice(ctx context.Context, device string, limit int) ([]ThreadSummary, error) {
	return []ThreadSummary{{ThreadID: "rt-1", Title: "Remote thread", Driver: "claude", Status: "idle"}}, nil
}

func (f *fakePeerBackend) SearchThreadsOnDevice(ctx context.Context, device, query, cwd string, limit int) ([]ThreadSearchMatch, error) {
	return []ThreadSearchMatch{}, nil
}

func (f *fakePeerBackend) ReadThreadOnDevice(ctx context.Context, device, threadID, view string, limit, maxChars int) (ThreadReadResult, error) {
	return ThreadReadResult{Thread: ThreadSummary{ThreadID: threadID}, Items: []ThreadReadItem{}}, nil
}

func (f *fakePeerBackend) SendToThreadOnDevice(ctx context.Context, scope CallerScope, device, targetThreadID, message string) error {
	return nil
}

func (f *fakePeerBackend) StopThreadOnDevice(ctx context.Context, scope CallerScope, device, targetThreadID string, interruptOnly bool) error {
	return nil
}

func findTool(tools []Tool, name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

func TestBuildHostRuntimeNoteDynamic(t *testing.T) {
	if strings.Contains(provider.RuntimeInstructions, "Ready Orchestrator providers: antigravity, claude, opencode") {
		t.Fatal("RuntimeInstructions must not hardcode ready providers")
	}

	noPeers := provider.BuildHostRuntimeNote("Travel Laptop", "darwin", []string{"codex"}, false)
	for _, want := range []string{"Travel Laptop", "darwin", "codex"} {
		if !strings.Contains(noPeers, want) {
			t.Fatalf("note missing %q: %s", want, noPeers)
		}
	}
	if strings.Contains(noPeers, "list_devices") {
		t.Fatalf("note should not mention list_devices when no peers linked: %s", noPeers)
	}

	withPeers := provider.BuildHostRuntimeNote("Desktop PC", "windows", []string{"claude", "antigravity"}, true)
	for _, want := range []string{"Desktop PC", "windows", "claude, antigravity", "list_devices", "syncWorkingTree"} {
		if !strings.Contains(withPeers, want) {
			t.Fatalf("note missing %q: %s", want, withPeers)
		}
	}
}

func TestToolsForScopePeerVisibilityAndOriginFencing(t *testing.T) {
	noPeers := ToolsForScope(CallerScope{ThreadID: "t1", Driver: domain.DriverClaude, HasLinkedDevices: false})
	if _, ok := findTool(noPeers, "list_devices"); ok {
		t.Fatal("list_devices must be hidden when no peers are linked")
	}
	if _, ok := findTool(noPeers, "device_control"); ok {
		t.Fatal("device_control must be hidden when no peers are linked")
	}
	dtNoPeers, ok := findTool(noPeers, "delegate_task")
	if !ok {
		t.Fatal("delegate_task missing")
	}
	if _, hasDevice := dtNoPeers.InputSchema.Properties["device"]; hasDevice {
		t.Fatal("delegate_task must omit device field when no peers are linked")
	}
	if _, hasSync := dtNoPeers.InputSchema.Properties["syncWorkingTree"]; hasSync {
		t.Fatal("delegate_task must omit syncWorkingTree field when no peers are linked")
	}

	withPeers := ToolsForScope(CallerScope{ThreadID: "t1", Driver: domain.DriverClaude, HasLinkedDevices: true})
	if _, ok := findTool(withPeers, "list_devices"); !ok {
		t.Fatal("list_devices must be visible when peers are linked")
	}
	if _, ok := findTool(withPeers, "device_control"); !ok {
		t.Fatal("device_control must be visible when peers are linked")
	}
	dtWithPeers, _ := findTool(withPeers, "delegate_task")
	if _, hasDevice := dtWithPeers.InputSchema.Properties["device"]; !hasDevice {
		t.Fatal("delegate_task must expose device field when peers are linked")
	}
	if _, hasSync := dtWithPeers.InputSchema.Properties["syncWorkingTree"]; !hasSync {
		t.Fatal("delegate_task must expose syncWorkingTree field when peers are linked")
	}

	chained := ToolsForScope(CallerScope{ThreadID: "t2", Driver: domain.DriverClaude, HasLinkedDevices: true, OriginHostID: "laptop-1"})
	if _, ok := findTool(chained, "list_devices"); ok {
		t.Fatal("list_devices must be hidden inside a remotely delegated session")
	}
	if _, ok := findTool(chained, "device_control"); ok {
		t.Fatal("device_control must be hidden inside a remotely delegated session")
	}
	dtChained, _ := findTool(chained, "delegate_task")
	if _, hasDevice := dtChained.InputSchema.Properties["device"]; hasDevice {
		t.Fatal("delegate_task must hide device field inside a remotely delegated session")
	}
}

func TestExecuteToolAntiChainingAndDeviceControl(t *testing.T) {
	ctx := context.Background()
	backend := &fakePeerBackend{
		devices: []DeviceInfo{
			{ID: "self", Name: "Laptop", IsSelf: true, Online: true},
			{ID: "pc-1", Name: "PC", IsSelf: false, Online: true, AcceptingDelegations: true},
		},
		prefs: DeviceControlResult{AcceptingDelegations: true},
	}

	originScope := CallerScope{
		ThreadID:         "t-hop",
		Driver:           domain.DriverClaude,
		HasLinkedDevices: true,
		OriginHostID:     "host-a",
	}
	for _, call := range []struct {
		name string
		args string
	}{
		{"list_devices", `{}`},
		{"device_control", `{"acceptingDelegations":false}`},
		{"delegate_task", `{"title":"t","task":"run","device":"C"}`},
		{"list_threads", `{"device":"C"}`},
	} {
		res := executeTool(ctx, backend, originScope, call.name, json.RawMessage(call.args))
		if !res.IsError {
			t.Fatalf("expected %s to fail when OriginHostID is set, got %+v", call.name, res)
		}
	}

	normalScope := CallerScope{
		ThreadID:         "t-local",
		Driver:           domain.DriverClaude,
		HasLinkedDevices: true,
	}
	res := executeTool(ctx, backend, normalScope, "device_control", json.RawMessage(`{"acceptingDelegations":false,"preferredOffloadDevice":"pc-1","keepAwakeForPeers":true}`))
	if res.IsError {
		t.Fatalf("device_control failed: %+v", res)
	}
	if backend.prefs.AcceptingDelegations || backend.prefs.PreferredOffloadDevice != "pc-1" || !backend.prefs.KeepAwakeForPeers {
		t.Fatalf("unexpected prefs: %+v", backend.prefs)
	}

	for _, bad := range []string{`{"pairCode":"1234"}`, `{"token":"abc"}`, `{"scope":"full"}`} {
		badRes := executeTool(ctx, backend, normalScope, "device_control", json.RawMessage(bad))
		if !badRes.IsError {
			t.Fatalf("expected device_control to reject %s", bad)
		}
	}
}
