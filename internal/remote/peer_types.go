package remote

import "composer/internal/domain"

// CurrentProtocolVersion is advertised by /api/identity so clients gracefully
// degrade when connected to older Orchestrator versions.
const CurrentProtocolVersion = 1

// DefaultCapabilities lists the peer protocol features supported by this build.
var DefaultCapabilities = []string{
	"sync_worktree",
	"terminal_ws",
	"git_write",
	"media_proxy",
	"slash_commands",
	"device_control",
}

// PeerRoute is one reachable transport endpoint for a device.
type PeerRoute struct {
	Kind string `json:"kind"` // "tailscale_https" | "tailscale_ip" | "lan_tls" | "loopback"
	URL  string `json:"url"`
}

// IdentityInfo is returned unauthenticated by GET /api/identity so connecting
// peers verify device identity BEFORE sending credentials.
type IdentityInfo struct {
	DeviceID             string   `json:"deviceId"`
	Name                 string   `json:"name"`
	OS                   string   `json:"os"`
	ProtocolVersion      int      `json:"protocolVersion"`
	Capabilities         []string `json:"capabilities"`
	TLSFingerprint       string   `json:"tlsFingerprint,omitempty"`
	AcceptingDelegations bool     `json:"acceptingDelegations"`
	Routes               []PeerRoute `json:"routes,omitempty"`
}

// PairExchangeRequest is sent by a pairing device to POST /api/pair/exchange.
type PairExchangeRequest struct {
	PairCode             string      `json:"pairCode"`
	ClientDeviceID       string      `json:"clientDeviceId"`
	ClientName           string      `json:"clientName"`
	ClientOS             string      `json:"clientOs"`
	ClientKind           ClientKind  `json:"clientKind"`
	Mutual               bool        `json:"mutual,omitempty"`
	ClientRoutes         []PeerRoute `json:"clientRoutes,omitempty"`
	ClientTLSFingerprint string      `json:"clientTlsFingerprint,omitempty"`
	ReverseToken         string      `json:"reverseToken,omitempty"`
	ClientCapabilities   []string    `json:"clientCapabilities,omitempty"`
	ClientProtoVersion   int         `json:"clientProtocolVersion,omitempty"`
}

// PairExchangeResponse is returned by POST /api/pair/exchange.
type PairExchangeResponse struct {
	DeviceID             string      `json:"deviceId"`
	Name                 string      `json:"name"`
	OS                   string      `json:"os"`
	Token                string      `json:"token"`
	ClientID             string      `json:"clientId"`
	Scope                ClientScope `json:"scope"`
	Routes               []PeerRoute `json:"routes"`
	TLSFingerprint       string      `json:"tlsFingerprint,omitempty"`
	ProtocolVersion      int         `json:"protocolVersion"`
	Capabilities         []string    `json:"capabilities"`
	AcceptingDelegations bool        `json:"acceptingDelegations"`
}

// MutualPairInfo notifies the host's PeerManager to store the reverse peer
// entry during a 1-step mutual pairing exchange.
type MutualPairInfo struct {
	DeviceID             string
	Name                 string
	OS                   string
	Routes               []PeerRoute
	TLSFingerprint       string
	Token                string
	Scope                ClientScope
	ProtocolVersion      int
	Capabilities         []string
}

// DeviceStatusPayload is returned by GET /api/device/status.
type DeviceStatusPayload struct {
	DeviceID             string `json:"deviceId"`
	Name                 string `json:"name"`
	OS                   string `json:"os"`
	AcceptingDelegations bool   `json:"acceptingDelegations"`
	KeepAwakeForPeers    bool   `json:"keepAwakeForPeers"`
	ActiveAgents         int    `json:"activeAgents"`
}

// DevicePrefsUpdate is accepted by POST /api/device/prefs.
type DevicePrefsUpdate struct {
	AcceptingDelegations *bool `json:"acceptingDelegations,omitempty"`
	KeepAwakeForPeers    *bool `json:"keepAwakeForPeers,omitempty"`
}

// WorktreeProbeRequest locates a matching git repo on a peer and fetches its
// recent commit SHAs so the sender can build a minimal bundle.
type WorktreeProbeRequest struct {
	GitRemote string `json:"gitRemote,omitempty"`
	Path      string `json:"path,omitempty"`
}

// WorktreeProbeResponse describes the peer's matching repo for sync_worktree.
type WorktreeProbeResponse struct {
	Found         bool     `json:"found"`
	ProjectPath   string   `json:"projectPath,omitempty"`
	DefaultBranch string   `json:"defaultBranch,omitempty"`
	KnownSHAs     []string `json:"knownShas,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// SyncWorktreeRequest transfers a bounded read-only snapshot of uncommitted
// edits and unpushed commits into a disposable isolated worktree on the peer.
type SyncWorktreeRequest struct {
	GitRemote      string `json:"gitRemote,omitempty"`
	ProjectPath    string `json:"projectPath,omitempty"`
	BaseSHA        string `json:"baseSha"`
	HeadSHA        string `json:"headSha,omitempty"`
	Branch         string `json:"branch,omitempty"`
	BundleBase64   string `json:"bundleBase64,omitempty"`
	TrackedDiff    string `json:"trackedDiff,omitempty"`
	UntrackedTarGz string `json:"untrackedTarGz,omitempty"`
	Label          string `json:"label,omitempty"`
}

// SyncWorktreeResponse returns the isolated worktree created on the peer.
type SyncWorktreeResponse struct {
	WorktreePath string `json:"worktreePath"`
	Branch       string `json:"branch"`
	HeadSHA      string `json:"headSha"`
}

// PeerDelegateRequest is sent to POST /api/peer/mcp/delegate.
type PeerDelegateRequest struct {
	IdempotencyKey string                `json:"idempotencyKey,omitempty"`
	CallerHostID   string                `json:"callerHostId"`
	CallerThreadID string                `json:"callerThreadId"`
	Title          string                `json:"title"`
	Prompt         string                `json:"prompt"`
	Driver         domain.DriverKind     `json:"driver"`
	Model          string                `json:"model,omitempty"`
	Cwd            string                `json:"cwd,omitempty"`
	GitRemote      string                `json:"gitRemote,omitempty"`
	UseWorktree    bool                  `json:"useWorktree,omitempty"`
	Permission     domain.PermissionMode `json:"permissionMode,omitempty"`
	WorktreePath   string                `json:"worktreePath,omitempty"` // Pre-synced isolated worktree path
}

// PeerDelegateResponse mirrors mcp.DelegateResult without creating an import cycle.
type PeerDelegateResponse struct {
	ThreadID string `json:"threadId"`
	Title    string `json:"title"`
	Driver   string `json:"driver"`
	Model    string `json:"model,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Status   string `json:"status"`
}
