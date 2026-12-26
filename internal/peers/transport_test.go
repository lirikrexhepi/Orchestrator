package peers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"composer/internal/remote"
)

func TestTLSConfigForRoute(t *testing.T) {
	tsCfg := TLSConfigForRoute("https://studio-pc.tail954a7b.ts.net/api/identity", "deadbeef")
	if tsCfg == nil {
		t.Fatal("expected non-nil TLS config for tailscale https")
	}
	if tsCfg.InsecureSkipVerify {
		t.Fatal("tailscale https must use standard CA verification, not pinned self-signed config")
	}

	wsCfg := TLSConfigForRoute("wss://studio-pc.tail954a7b.ts.net/api/ws", "deadbeef")
	if wsCfg == nil || wsCfg.InsecureSkipVerify {
		t.Fatal("tailscale wss must use standard CA verification")
	}

	lanCfg := TLSConfigForRoute("https://192.168.1.3:4547/api/identity", "deadbeef")
	if lanCfg == nil || !lanCfg.InsecureSkipVerify || lanCfg.VerifyPeerCertificate == nil {
		t.Fatal("LAN https must use pinned self-signed verification")
	}

	if httpCfg := TLSConfigForRoute("http://100.88.163.16:4545", "deadbeef"); httpCfg != nil {
		t.Fatal("plain http route must return nil TLS config")
	}
}

func TestVerifyAndSelectRouteParallel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/identity" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(remote.IdentityInfo{
			DeviceID: "dev-fast",
			Name:     "Studio PC",
			OS:       "windows",
		})
	}))
	defer srv.Close()

	// Unreachable TEST-NET address sits at higher priority; parallel racing must
	// still return the live loopback route quickly rather than stalling 5s+.
	rec := PeerRecord{
		ID:   "dev-fast",
		Name: "Studio PC",
		Routes: []remote.PeerRoute{
			{Kind: "tailscale_ip", URL: "http://100.64.0.1:4545"},
			{Kind: "loopback", URL: srv.URL},
		},
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	gotURL, info, err := VerifyAndSelectRoute(ctx, rec)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("expected fallback route to succeed, got error: %v", err)
	}
	if gotURL != srv.URL {
		t.Fatalf("expected %s, got %s", srv.URL, gotURL)
	}
	if info.DeviceID != "dev-fast" {
		t.Fatalf("unexpected device id: %s", info.DeviceID)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("parallel route race took too long: %v", elapsed)
	}
}
