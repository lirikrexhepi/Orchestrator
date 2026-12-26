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

// TLSConfigForRoute returns standard CA verification for Tailscale HTTPS/WSS
// endpoints (which carry Let's Encrypt certs), pinned self-signed verification
// for LAN HTTPS/WSS endpoints, and nil for non-TLS schemes.
func TLSConfigForRoute(rawURL, fingerprint string) *tls.Config {
	u, err := url.Parse(rawURL)
	if err != nil {
		return NewPinnedTLSConfig(fingerprint)
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "wss":
		if IsTailnetHost(u.Hostname()) {
			return &tls.Config{MinVersion: tls.VersionTLS12}
		}
		return NewPinnedTLSConfig(fingerprint)
	default:
		return nil
	}
}

func newHTTPClient(baseURL, fingerprint string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig:     TLSConfigForRoute(baseURL, fingerprint),
			DialContext:         (&net.Dialer{Timeout: 3500 * time.Millisecond, KeepAlive: 30 * time.Second}).DialContext,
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
		if clean == "" || clean == "relay" || seen[clean] {
			return
		}
		if !strings.HasPrefix(clean, "http://") && !strings.HasPrefix(clean, "https://") {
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
	client := newHTTPClient(clean, tlsFingerprint, timeout)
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

// VerifyAndSelectRoute races all candidate routes in parallel, prefers the
// highest-priority route that responds cleanly within a brief grace window, and
// returns the first verified URL matching peer.ID.
func VerifyAndSelectRoute(ctx context.Context, peer PeerRecord) (string, remote.IdentityInfo, error) {
	candidates := orderedCandidates(peer)
	if len(candidates) == 0 {
		return "", remote.IdentityInfo{}, errors.New("no routes configured for device")
	}

	type probeResult struct {
		index int
		url   string
		info  remote.IdentityInfo
		err   error
	}

	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan probeResult, len(candidates))
	for i, candidate := range candidates {
		go func(idx int, target string) {
			timeout := 5 * time.Second
			if u, err := url.Parse(target); err == nil && IsLoopbackHost(u.Hostname()) {
				timeout = 2500 * time.Millisecond
			}
			pCtx, pCancel := context.WithTimeout(raceCtx, timeout)
			info, err := ProbeIdentity(pCtx, target, peer.TLSFingerprint, timeout)
			pCancel()
			if err == nil && peer.ID != "" && info.DeviceID != peer.ID {
				err = fmt.Errorf("%w: expected %s, got %s at %s", ErrIdentityMismatch, peer.ID, info.DeviceID, target)
			}
			ch <- probeResult{index: idx, url: target, info: info, err: err}
		}(i, candidate)
	}

	var bestOK *probeResult
	var priorityErr error
	var lastErr error
	var graceTimer *time.Timer
	var graceCh <-chan time.Time
	defer func() {
		if graceTimer != nil {
			graceTimer.Stop()
		}
	}()

	stopGrace := func() {
		if graceTimer != nil {
			if !graceTimer.Stop() {
				select {
				case <-graceTimer.C:
				default:
				}
			}
			graceTimer = nil
			graceCh = nil
		}
	}

	remaining := len(candidates)
	for remaining > 0 {
		select {
		case res := <-ch:
			remaining--
			if res.err == nil {
				if bestOK == nil || res.index < bestOK.index {
					copyRes := res
					bestOK = &copyRes
				}
				if bestOK.index == 0 {
					stopGrace()
					cancel()
					return bestOK.url, bestOK.info, nil
				}
				if graceTimer == nil && remaining > 0 {
					graceTimer = time.NewTimer(200 * time.Millisecond)
					graceCh = graceTimer.C
				}
				continue
			}
			lastErr = res.err
			if errors.Is(res.err, ErrIdentityMismatch) || errors.Is(res.err, ErrCertFingerprintMismatch) {
				priorityErr = res.err
			}
		case <-graceCh:
			if bestOK != nil {
				cancel()
				return bestOK.url, bestOK.info, nil
			}
			graceTimer = nil
			graceCh = nil
		}
	}

	if bestOK != nil {
		return bestOK.url, bestOK.info, nil
	}
	if priorityErr != nil {
		return "", remote.IdentityInfo{}, priorityErr
	}
	if lastErr == nil {
		lastErr = errors.New("device unreachable")
	}
	name := strings.TrimSpace(peer.Name)
	if name == "" {
		name = "the other computer"
	}
	return "", remote.IdentityInfo{}, fmt.Errorf("could not reach %s directly. Create the link on the computer with Tailscale and paste it on %s instead: %w", name, name, lastErr)
}
