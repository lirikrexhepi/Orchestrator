package peers

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"composer/internal/remote"
)

var (
	// ErrInsecureTransport is returned when a route tries to send bearer credentials
	// over plain HTTP on a non-loopback, non-Tailscale host.
	ErrInsecureTransport = errors.New("refusing to send credentials over unencrypted non-tailnet HTTP")
	// ErrIdentityMismatch is returned when a route answers with a different deviceId.
	ErrIdentityMismatch = errors.New("device identity mismatch on route")
	// ErrCertFingerprintMismatch is returned when a pinned LAN TLS cert does not match.
	ErrCertFingerprintMismatch = errors.New("TLS certificate fingerprint mismatch")
)

var tailnetCIDR = func() *net.IPNet {
	_, ipNet, _ := net.ParseCIDR("100.64.0.0/10")
	return ipNet
}()

// IsTailnetHost reports whether host is a Tailscale CGNAT IPv4 or `.ts.net` name.
func IsTailnetHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if strings.HasSuffix(h, ".ts.net") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	v4 := ip.To4()
	return v4 != nil && tailnetCIDR != nil && tailnetCIDR.Contains(v4)
}

// IsLoopbackHost reports whether host points to localhost/loopback.
func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ValidateRouteTransport checks that credentials can safely travel over rawURL.
// Plain http:// is allowed ONLY on loopback or Tailscale (WireGuard-encrypted).
func ValidateRouteTransport(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid route URL: %w", err)
	}
	switch u.Scheme {
	case "https", "wss":
		return nil
	case "http", "ws":
		host := u.Hostname()
		if IsLoopbackHost(host) || IsTailnetHost(host) {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrInsecureTransport, u.Host)
	default:
		return fmt.Errorf("unsupported route scheme: %s", u.Scheme)
	}
}

// NewPinnedTLSConfig returns a TLS config pinning the peer's SHA-256 leaf DER
// fingerprint when provided, or standard system verification when empty.
func NewPinnedTLSConfig(fingerprint string) *tls.Config {
	fp := strings.ToLower(strings.TrimSpace(fingerprint))
	if fp == "" {
		return &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// Self-signed LAN certs are verified strictly by pinned SHA-256 fingerprint.
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return ErrCertFingerprintMismatch
			}
			sum := sha256.Sum256(rawCerts[0])
			actual := hex.EncodeToString(sum[:])
			if subtle.ConstantTimeCompare([]byte(actual), []byte(fp)) != 1 {
				return ErrCertFingerprintMismatch
			}
			return nil
		},
	}
}

func newHTTPClient(fingerprint string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig:     NewPinnedTLSConfig(fingerprint),
			DialContext:         (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func orderedCandidates(peer PeerRecord) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(u string) {
		clean := strings.TrimRight(strings.TrimSpace(u), "/")
		if clean == "" || seen[clean] {
			return
		}
		seen[clean] = true
		out = append(out, clean)
	}
	if peer.LastWorkingRoute != "" {
		add(peer.LastWorkingRoute)
	}
	priority := []string{"tailscale_https", "tailscale_ip", "lan_tls", "loopback"}
	for _, kind := range priority {
		for _, r := range peer.Routes {
			if r.Kind == kind {
				add(r.URL)
			}
		}
	}
	for _, r := range peer.Routes {
		add(r.URL)
	}
	return out
}

// ProbeIdentity calls unauthenticated GET /api/identity on baseURL to confirm
// transport reachability and pinned TLS before any bearer token is transmitted.
func ProbeIdentity(ctx context.Context, baseURL, tlsFingerprint string, timeout time.Duration) (remote.IdentityInfo, error) {
	clean := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if err := ValidateRouteTransport(clean); err != nil {
		return remote.IdentityInfo{}, err
	}
	client := newHTTPClient(tlsFingerprint, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clean+"/api/identity", nil)
	if err != nil {
		return remote.IdentityInfo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return remote.IdentityInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return remote.IdentityInfo{}, fmt.Errorf("identity probe returned HTTP %d", resp.StatusCode)
	}
	var info remote.IdentityInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return remote.IdentityInfo{}, err
	}
	return info, nil
}

// VerifyAndSelectRoute tries last-working then priority-ordered routes and
// returns the first URL that proves its identity matches peer.ID.
func VerifyAndSelectRoute(ctx context.Context, peer PeerRecord) (string, remote.IdentityInfo, error) {
	candidates := orderedCandidates(peer)
	if len(candidates) == 0 {
		return "", remote.IdentityInfo{}, errors.New("no routes configured for device")
	}
	var lastErr error
	for _, candidate := range candidates {
		timeout := 6 * time.Second
		if u, err := url.Parse(candidate); err == nil && IsLoopbackHost(u.Hostname()) {
			timeout = 3 * time.Second
		}
		pCtx, cancel := context.WithTimeout(ctx, timeout)
		info, err := ProbeIdentity(pCtx, candidate, peer.TLSFingerprint, timeout)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		if peer.ID != "" && info.DeviceID != peer.ID {
			lastErr = fmt.Errorf("%w: expected %s, got %s at %s", ErrIdentityMismatch, peer.ID, info.DeviceID, candidate)
			continue
		}
		return candidate, info, nil
	}
	if lastErr == nil {
		lastErr = errors.New("device unreachable")
	}
	return "", remote.IdentityInfo{}, lastErr
}
