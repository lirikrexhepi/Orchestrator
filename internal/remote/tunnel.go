package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"composer/internal/logger"
)

// DiscoveredTailnetPeer is an online machine seen via `tailscale status --json`.
type DiscoveredTailnetPeer struct {
	HostName string `json:"hostName"`
	DNSName  string `json:"dnsName"`
	IP       string `json:"ip"`
	OS       string `json:"os"`
	Online   bool   `json:"online"`
}

type TunnelManager struct {
	mu           sync.RWMutex
	port         int
	publicURL    string
	serveURL     string
	tailscaleIP  string
	startedFun   bool
	startedServe bool
	connecting   bool
	lastError    string
	// stop ends a KeepPublicTunnel retry loop; replaced on every start.
	stop chan struct{}
}

func NewTunnelManager(port int) *TunnelManager {
	return &TunnelManager{port: port}
}

var funnelURLRegex = regexp.MustCompile(`https://[A-Za-z0-9.-]+\.ts\.net`)

// StartPublicTunnel publishes the remote server through Tailscale Funnel.
// The Funnel URL is stable across restarts, unlike ephemeral quick tunnels.
// It is started automatically with the remote server and torn down on Stop.
// When Funnel is unavailable on the tailnet, it falls back to private
// `tailscale serve` so tailnet peers still get HTTPS.
func (tm *TunnelManager) StartPublicTunnel(ctx context.Context) {
	tm.mu.Lock()
	tm.connecting = true
	tm.lastError = ""
	tm.mu.Unlock()

	if _, err := exec.LookPath("tailscale"); err != nil {
		tm.mu.Lock()
		tm.connecting = false
		tm.lastError = "Tailscale is not installed. Install it from tailscale.com/download, sign in, then retry."
		tm.mu.Unlock()
		return
	}

	if ip := detectTailscaleIP(ctx); ip != "" {
		tm.mu.Lock()
		tm.tailscaleIP = ip
		tm.mu.Unlock()
	}

	target := fmt.Sprintf("http://127.0.0.1:%d", tm.port)

	if url := funnelStatusURL(ctx, target); url != "" {
		tm.mu.Lock()
		tm.publicURL = url
		tm.connecting = false
		tm.mu.Unlock()
		logger.Infof("RemoteTunnel", "Tailscale Funnel already serving: %s", url)
		return
	}

	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	funnelCmd := exec.CommandContext(runCtx, "tailscale", "funnel", "--bg", target)
	setSysProcAttr(funnelCmd)
	out, err := funnelCmd.CombinedOutput()
	output := string(out)
	if err != nil {
		// Fall back to private Tailscale Serve when Funnel isn't enabled, so
		// linked desktop peers still get HTTPS over the private tailnet.
		if serveURL := tm.tryStartServeLockedSafe(ctx, target); serveURL != "" {
			tm.mu.Lock()
			tm.serveURL = serveURL
			tm.startedServe = true
			tm.connecting = false
			tm.lastError = funnelFailure(strings.TrimSpace(output), target)
			tm.mu.Unlock()
			logger.Infof("RemoteTunnel", "Tailscale Serve (private tailnet) serving: %s", serveURL)
			return
		}
		msg := funnelFailure(strings.TrimSpace(output), target)
		if msg == "" {
			msg = err.Error()
		}
		tm.mu.Lock()
		tm.connecting = false
		tm.lastError = msg
		tm.mu.Unlock()
		logger.Errorf("RemoteTunnel", "Failed to start Tailscale Funnel: %s", msg)
		return
	}

	if match := funnelURLRegex.FindString(output); match != "" {
		tm.mu.Lock()
		tm.publicURL = match
		tm.startedFun = true
		tm.connecting = false
		tm.mu.Unlock()
		logger.Infof("RemoteTunnel", "Tailscale Funnel established: %s", match)
		return
	}

	if url := funnelStatusURL(ctx, target); url != "" {
		tm.mu.Lock()
		tm.publicURL = url
		tm.startedFun = true
		tm.connecting = false
		tm.mu.Unlock()
		logger.Infof("RemoteTunnel", "Tailscale Funnel established: %s", url)
		return
	}

	tm.mu.Lock()
	tm.connecting = false
	tm.lastError = "Tailscale Funnel started but no public URL was found"
	tm.mu.Unlock()
}

func (tm *TunnelManager) tryStartServeLockedSafe(ctx context.Context, target string) string {
	if url := funnelStatusURL(ctx, target); url != "" {
		return url
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "tailscale", "serve", "--bg", target)
	setSysProcAttr(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	if match := funnelURLRegex.FindString(string(out)); match != "" {
		return match
	}
	return funnelStatusURL(ctx, target)
}

func detectTailscaleIP(ctx context.Context) string {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "tailscale", "ip", "-4")
	setSysProcAttr(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		ip := strings.TrimSpace(line)
		if ip != "" {
			return ip
		}
	}
	return ""
}

// DiscoverTailnetPeers returns machines on the local Tailscale tailnet using
// `tailscale status --json`. Returns an empty slice when Tailscale is absent or stopped.
func DiscoverTailnetPeers(ctx context.Context) []DiscoveredTailnetPeer {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return []DiscoveredTailnetPeer{}
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "tailscale", "status", "--json")
	setSysProcAttr(cmd)
	out, err := cmd.Output()
	if err != nil {
		return []DiscoveredTailnetPeer{}
	}
	return parseTailnetPeers(out)
}

func parseTailnetPeers(data []byte) []DiscoveredTailnetPeer {
	var st struct {
		Peer map[string]struct {
			HostName     string   `json:"HostName"`
			DNSName      string   `json:"DNSName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
			OS           string   `json:"OS"`
			Online       bool     `json:"Online"`
			ShareeNode   bool     `json:"ShareeNode"`
			Tags         []string `json:"Tags"`
		} `json:"Peer"`
	}
	if json.Unmarshal(data, &st) != nil {
		return []DiscoveredTailnetPeer{}
	}
	peers := make([]DiscoveredTailnetPeer, 0, len(st.Peer))
	for _, p := range st.Peer {
		if p.ShareeNode {
			continue
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(p.HostName)), "funnel-ingress") {
			continue
		}
		isIngress := false
		for _, tag := range p.Tags {
			if tag == "tag:ingress" {
				isIngress = true
				break
			}
		}
		if isIngress {
			continue
		}
		if strings.TrimSpace(p.DNSName) == "" && strings.TrimSpace(p.OS) == "" {
			continue
		}
		ip := ""
		for _, candidate := range p.TailscaleIPs {
			if !strings.Contains(candidate, ":") {
				ip = candidate
				break
			}
		}
		if ip == "" && len(p.TailscaleIPs) > 0 {
			ip = p.TailscaleIPs[0]
		}
		dns := strings.TrimSuffix(p.DNSName, ".")
		if p.HostName == "" && dns == "" && ip == "" {
			continue
		}
		peers = append(peers, DiscoveredTailnetPeer{
			HostName: p.HostName,
			DNSName:  dns,
			IP:       ip,
			OS:       p.OS,
			Online:   p.Online,
		})
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Online != peers[j].Online {
			return peers[i].Online
		}
		nameOf := func(p DiscoveredTailnetPeer) string {
			if p.HostName != "" {
				return strings.ToLower(p.HostName)
			}
			if p.DNSName != "" {
				return strings.ToLower(p.DNSName)
			}
			return strings.ToLower(p.IP)
		}
		return nameOf(peers[i]) < nameOf(peers[j])
	})
	return peers
}

var tailscaleStateRegex = regexp.MustCompile(`unexpected state: (\w+)`)

func funnelFailure(output, target string) string {
	if strings.Contains(output, "Funnel is not enabled") {
		return "Funnel is not enabled on your tailnet. Run: tailscale funnel --bg " + target + " once in PowerShell after approving it in the Tailscale admin console."
	}
	state := ""
	if m := tailscaleStateRegex.FindStringSubmatch(output); m != nil {
		state = m[1]
	} else if strings.Contains(output, "is Tailscale running") || strings.Contains(output, "failed to connect to local tailscaled") {
		state = "NoState"
	}
	switch state {
	case "NoState", "Starting":
		return "Tailscale isn't running on this PC yet, so your phone can't reach it. Tailscale waits for someone to sign in to Windows unless it runs unattended: open the Tailscale tray icon, Preferences, and turn on Run unattended."
	case "NeedsLogin":
		return "Tailscale is signed out on this PC, so your phone can't reach it. Sign in to Tailscale from its tray icon."
	case "NeedsMachineAuth":
		return "This PC is waiting for approval in the Tailscale admin console, so your phone can't reach it yet."
	case "Stopped":
		return "Tailscale is disconnected on this PC, so your phone can't reach it. Click Connect in the Tailscale tray icon."
	}
	return output
}

// funnelStatusURL reads `tailscale serve status --json` and returns the public
// Funnel/Serve URL whose handler proxies the given target, or "" if none.
func funnelStatusURL(ctx context.Context, target string) string {
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	statusCmd := exec.CommandContext(runCtx, "tailscale", "serve", "status", "--json")
	setSysProcAttr(statusCmd)
	out, err := statusCmd.Output()
	if err != nil {
		return ""
	}
	var status struct {
		Web map[string]struct {
			Handlers map[string]struct {
				Proxy string `json:"Proxy"`
			} `json:"Handlers"`
		} `json:"Web"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return ""
	}
	for hostport, svc := range status.Web {
		for _, h := range svc.Handlers {
			if h.Proxy == target {
				host := hostport
				if i := strings.LastIndex(host, ":"); i >= 0 {
					host = host[:i]
				}
				return "https://" + host
			}
		}
	}
	return ""
}

// KeepPublicTunnel retries StartPublicTunnel until Funnel reports a URL, the
// context ends, or Stop is called. After a remote power-on the app can start
// before Tailscale has connected, and a single attempt would leave the phone
// locked out until someone restarts the app at the PC.
func (tm *TunnelManager) KeepPublicTunnel(ctx context.Context) {
	stop := make(chan struct{})
	tm.mu.Lock()
	tm.stop = stop
	tm.mu.Unlock()

	delay := 5 * time.Second
	for {
		tm.StartPublicTunnel(ctx)
		tm.mu.RLock()
		up := tm.publicURL != "" || tm.serveURL != ""
		tm.mu.RUnlock()
		if up {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-time.After(delay):
		}
		if delay < time.Minute {
			delay *= 2
		}
		logger.Infof("RemoteTunnel", "Retrying Tailscale Funnel")
	}
}

func (tm *TunnelManager) Stop() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.stop != nil {
		close(tm.stop)
		tm.stop = nil
	}
	if tm.publicURL != "" && tm.startedFun {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		offCmd := exec.CommandContext(ctx, "tailscale", "funnel", "--https=443", "off")
		setSysProcAttr(offCmd)
		_ = offCmd.Run()
	} else if tm.serveURL != "" && tm.startedServe {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		offCmd := exec.CommandContext(ctx, "tailscale", "serve", "--https=443", "off")
		setSysProcAttr(offCmd)
		_ = offCmd.Run()
	}
	tm.publicURL = ""
	tm.serveURL = ""
	tm.startedFun = false
	tm.startedServe = false
	tm.connecting = false
}

func (tm *TunnelManager) Status(token string) (public, best string, connecting, downloading bool, lastError string) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	withToken := func(baseURL string) string {
		if baseURL == "" {
			return ""
		}
		sep := "?"
		if strings.Contains(baseURL, "?") {
			sep = "&"
		}
		return fmt.Sprintf("%s%stoken=%s", baseURL, sep, token)
	}

	public = withToken(tm.publicURL)
	if public != "" {
		best = public
	} else if tm.serveURL != "" {
		best = withToken(tm.serveURL)
	}

	return public, best, tm.connecting, false, tm.lastError
}

// RefreshEndpoints checks Tailscale IP and existing Funnel/Serve URL quickly
// in parallel if either is not yet cached.
func (tm *TunnelManager) RefreshEndpoints(ctx context.Context) {
	tm.mu.RLock()
	needURL := tm.publicURL == "" && tm.serveURL == ""
	needIP := tm.tailscaleIP == ""
	port := tm.port
	tm.mu.RUnlock()
	if (!needURL && !needIP) || port <= 0 {
		return
	}
	if _, err := exec.LookPath("tailscale"); err != nil {
		return
	}
	qCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	var wg sync.WaitGroup
	var gotIP, gotURL string
	if needIP {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gotIP = detectTailscaleIP(qCtx)
		}()
	}
	if needURL {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gotURL = funnelStatusURL(qCtx, fmt.Sprintf("http://127.0.0.1:%d", port))
		}()
	}
	wg.Wait()

	if gotIP == "" && gotURL == "" {
		return
	}
	tm.mu.Lock()
	if gotIP != "" && tm.tailscaleIP == "" {
		tm.tailscaleIP = gotIP
	}
	if gotURL != "" && tm.publicURL == "" && tm.serveURL == "" {
		tm.publicURL = gotURL
	}
	tm.mu.Unlock()
}

// TailscaleEndpoints returns the current Tailscale HTTPS URL (Funnel or Serve) and Tailscale IPv4.
func (tm *TunnelManager) TailscaleEndpoints() (httpsURL, ip string) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	if tm.publicURL != "" {
		httpsURL = tm.publicURL
	} else if tm.serveURL != "" {
		httpsURL = tm.serveURL
	}
	return httpsURL, tm.tailscaleIP
}
