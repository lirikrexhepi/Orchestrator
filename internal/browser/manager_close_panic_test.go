package browser

import (
	"encoding/json"
	"sync"
	"testing"
)

func TestSubscribeAfterCloseReturnsErrTabNotFound(t *testing.T) {
	mgr := NewManager("")
	tb := &tab{
		id:          "tab-closed-sub",
		threadID:    "th-close",
		subscribers: make(map[chan tabEvent]struct{}),
	}
	mgr.mu.Lock()
	mgr.tabs[tb.id] = tb
	mgr.mu.Unlock()

	if err := mgr.Close(tb.id); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	mgr.mu.Lock()
	mgr.tabs[tb.id] = tb
	mgr.mu.Unlock()

	_, _, _, _, err := mgr.Subscribe(tb.id)
	if err != ErrTabNotFound {
		t.Fatalf("expected ErrTabNotFound on closed tab, got %v", err)
	}
}

func TestSubscribeWithNilSubscribersReturnsErrTabNotFound(t *testing.T) {
	mgr := NewManager("")
	tb := &tab{
		id:       "tab-nil-sub",
		threadID: "th-nil",
	}
	mgr.mu.Lock()
	mgr.tabs[tb.id] = tb
	mgr.mu.Unlock()

	_, _, _, _, err := mgr.Subscribe(tb.id)
	if err != ErrTabNotFound {
		t.Fatalf("expected ErrTabNotFound with nil subscribers, got %v", err)
	}
}

func TestConcurrentCloseAndBroadcastNoPanic(t *testing.T) {
	frameParams, err := json.Marshal(map[string]any{
		"data": "AAAA",
	})
	if err != nil {
		t.Fatal(err)
	}

	for iter := 0; iter < 400; iter++ {
		mgr := NewManager("")
		tb := &tab{
			id:          "tab-race",
			threadID:    "th-race",
			subscribers: make(map[chan tabEvent]struct{}),
		}
		mgr.mu.Lock()
		mgr.tabs[tb.id] = tb
		mgr.mu.Unlock()

		var cancels []func()
		for i := 0; i < 4; i++ {
			_, _, _, cancel, subErr := mgr.Subscribe(tb.id)
			if subErr != nil {
				t.Fatalf("iter %d: Subscribe failed: %v", iter, subErr)
			}
			cancels = append(cancels, cancel)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = mgr.Close(tb.id)
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 50; i++ {
				mgr.broadcastState(tb)
			}
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 50; i++ {
				mgr.broadcastAgentAction(tb, AgentAction{Kind: "click", X: 1, Y: 2})
			}
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 50; i++ {
				mgr.handleTabCDPEvent(tb, "Page.screencastFrame", frameParams)
			}
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 20; i++ {
				if _, _, _, cancel, subErr := mgr.Subscribe(tb.id); subErr == nil {
					cancel()
				}
			}
		}()

		close(start)
		wg.Wait()

		for _, cancel := range cancels {
			cancel()
		}
	}
}

func TestConcurrentCloseAllAndBroadcastNoPanic(t *testing.T) {
	for iter := 0; iter < 200; iter++ {
		mgr := NewManager("")
		tb := &tab{
			id:          "tab-all-race",
			threadID:    "th-all",
			subscribers: make(map[chan tabEvent]struct{}),
		}
		mgr.mu.Lock()
		mgr.tabs[tb.id] = tb
		mgr.mu.Unlock()

		_, _, _, cancel, err := mgr.Subscribe(tb.id)
		if err != nil {
			t.Fatalf("Subscribe failed: %v", err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			mgr.CloseAll()
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 50; i++ {
				mgr.broadcastState(tb)
				mgr.broadcastAgentAction(tb, AgentAction{Kind: "move", X: 5, Y: 6})
			}
		}()

		close(start)
		wg.Wait()
		cancel()
	}
}
