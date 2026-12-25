package browser

import (
	"encoding/json"
	"testing"
)

func TestFileChooserIsReportedToAgentInsteadOfShown(t *testing.T) {
	mgr, tb, caller := newDialogDownloadTestTab(t)

	mgr.MarkAgentActivity(tb.id)
	mgr.MarkAgentActivity(tb.id)
	call := caller.waitForMethod(t, "Page.setInterceptFileChooserDialog")
	if call.params["enabled"] != true {
		t.Fatalf("expected interception to be enabled, got %+v", call.params)
	}
	enabled := 0
	caller.mu.Lock()
	for _, c := range caller.calls {
		if c.method == "Page.setInterceptFileChooserDialog" {
			enabled++
		}
	}
	caller.mu.Unlock()
	if enabled != 1 {
		t.Fatalf("expected one enable while the guard is active, got %d", enabled)
	}

	mgr.handleTabCDPEvent(tb, "Page.fileChooserOpened", json.RawMessage(`{"mode":"selectSingle"}`))
	events := mgr.DrainNewDialogs(tb.id)
	if len(events) != 1 || events[0].Type != "filechooser" || events[0].Action != "blocked" {
		t.Fatalf("unexpected dialog events: %+v", events)
	}
}
