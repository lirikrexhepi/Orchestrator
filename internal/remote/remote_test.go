package remote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthManager(t *testing.T) {
	auth := NewAuthManager()

	token := auth.Token()
	if len(token) < 32 {
		t.Fatalf("expected token of at least 32 characters, got %d", len(token))
	}

	pin := auth.PIN()
	if len(pin) != pinDigits {
		t.Fatalf("expected %d-digit PIN, got %q", pinDigits, pin)
	}

	if !auth.Validate(token) {
		t.Error("expected valid token to validate")
	}
	if !auth.Validate(pin) {
		t.Error("expected valid PIN to validate")
	}
	for i := 0; i < maxFailures; i++ {
		auth.Validate("wrong")
	}
	if auth.Validate(pin) {
		t.Error("expected PIN to be refused once the failure budget is spent")
	}
	if !auth.Validate(token) {
		t.Error("expected token to keep working while PIN logins are locked")
	}
	if auth.Validate("wrong-token") {
		t.Error("expected invalid token to fail")
	}

	// Test request authentication
	req := httptest.NewRequest("GET", "/?token="+token, nil)
	if !auth.AuthenticateRequest(req) {
		t.Error("expected query token to authenticate")
	}

	reqHeader := httptest.NewRequest("GET", "/", nil)
	reqHeader.Header.Set("Authorization", "Bearer "+token)
	if !auth.AuthenticateRequest(reqHeader) {
		t.Error("expected bearer token to authenticate")
	}

	reqCookie := httptest.NewRequest("GET", "/", nil)
	reqCookie.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	if !auth.AuthenticateRequest(reqCookie) {
		t.Error("expected cookie to authenticate")
	}

	reqBad := httptest.NewRequest("GET", "/", nil)
	if auth.AuthenticateRequest(reqBad) {
		t.Error("expected empty request to fail authentication")
	}
}

func TestGenerateQRCode(t *testing.T) {
	dataURI, err := GenerateQRCodePNG("https://example.com/?token=123")
	if err != nil {
		t.Fatalf("failed to generate QR code: %v", err)
	}
	if !strings.HasPrefix(dataURI, "data:image/png;base64,") {
		t.Fatalf("expected base64 PNG data URI, got prefix: %s", dataURI[:30])
	}
}

func TestTunnelManager(t *testing.T) {
	tm := NewTunnelManager(4545)
	tm.publicURL = "https://test-machine.tail00000.ts.net"
	public, best, _, _, _ := tm.Status("secret")

	if !strings.Contains(public, "token=secret") {
		t.Errorf("expected token in public url, got %s", public)
	}
	if best == "" {
		t.Errorf("expected best url to be populated")
	}
}

func TestFunnelFailureExplainsTailscaleState(t *testing.T) {
	target := "http://127.0.0.1:4545"
	cases := map[string]string{
		"unexpected state: NoState":                                    "Run unattended",
		"failed to connect to local tailscaled; is Tailscale running?": "Run unattended",
		"unexpected state: NeedsLogin":                                 "signed out",
		"unexpected state: Stopped":                                    "disconnected",
		"unexpected state: NeedsMachineAuth":                           "admin console",
		"Funnel is not enabled on your tailnet":                        "tailscale funnel --bg " + target,
		"something else went wrong":                                    "something else went wrong",
	}
	for output, want := range cases {
		if got := funnelFailure(output, target); !strings.Contains(got, want) {
			t.Errorf("funnelFailure(%q) = %q, want it to mention %q", output, got, want)
		}
	}
}

func TestParseTailnetPeersFiltersIngressNodes(t *testing.T) {
	payload := `{
		"Peer": {
			"nodekey:ingress1": {
				"HostName": "funnel-ingress-node",
				"DNSName": "",
				"TailscaleIPs": ["fd7a:115c:a1e0::9d01:a6ac"],
				"OS": "",
				"Online": true,
				"ShareeNode": true,
				"Tags": ["tag:ingress"]
			},
			"nodekey:ingress2": {
				"HostName": "custom-edge",
				"DNSName": "edge.tail123.ts.net.",
				"TailscaleIPs": ["fd7a:115c:a1e0::1fd:693d"],
				"OS": "linux",
				"Online": true,
				"ShareeNode": false,
				"Tags": ["tag:ingress"]
			},
			"nodekey:linux": {
				"HostName": "workstation",
				"DNSName": "workstation.tail123.ts.net.",
				"TailscaleIPs": ["fd7a:115c:a1e0::100", "100.64.0.10"],
				"OS": "linux",
				"Online": false,
				"ShareeNode": false,
				"Tags": []
			},
			"nodekey:mac": {
				"HostName": "macbook",
				"DNSName": "macbook.tail123.ts.net.",
				"TailscaleIPs": ["fd7a:115c:a1e0::200", "100.64.0.20"],
				"OS": "macOS",
				"Online": true,
				"ShareeNode": false,
				"Tags": []
			}
		}
	}`

	peers := parseTailnetPeers([]byte(payload))
	if len(peers) != 2 {
		t.Fatalf("expected 2 real peers, got %d: %+v", len(peers), peers)
	}
	if peers[0].HostName != "macbook" || !peers[0].Online || peers[0].IP != "100.64.0.20" || peers[0].DNSName != "macbook.tail123.ts.net" {
		t.Errorf("unexpected first peer: %+v", peers[0])
	}
	if peers[1].HostName != "workstation" || peers[1].Online || peers[1].IP != "100.64.0.10" || peers[1].DNSName != "workstation.tail123.ts.net" {
		t.Errorf("unexpected second peer: %+v", peers[1])
	}
}

func TestRemoteHTTPHandlers(t *testing.T) {
	auth := NewAuthManager()
	token := auth.Token()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if !auth.AuthenticateRequest(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// Unauthorized call
	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", w.Code)
	}

	// Authorized call
	reqAuth := httptest.NewRequest("GET", "/api/status?token="+token, nil)
	wAuth := httptest.NewRecorder()
	mux.ServeHTTP(wAuth, reqAuth)
	if wAuth.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wAuth.Code)
	}
}
