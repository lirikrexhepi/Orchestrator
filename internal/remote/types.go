package remote

import "composer/internal/domain"

// RemoteInfo describes the running remote server status and pairing details.
type RemoteInfo struct {
	Enabled       bool     `json:"enabled"`
	Port          int      `json:"port"`
	Token         string   `json:"token"`
	PIN           string   `json:"pin"`
	LocalURL      string   `json:"localUrl,omitempty"`
	TailscaleURL  string   `json:"tailscaleUrl,omitempty"`
	PublicURL     string   `json:"publicUrl,omitempty"`
	BestURL       string   `json:"bestUrl"`
	QRCodeSVG     string   `json:"qrCodeSvg"`
	ActiveClients int      `json:"activeClients"`
	Hostname      string   `json:"hostname"`
	LANIPs        []string `json:"lanIps,omitempty"`
	Connecting    bool     `json:"connecting"`
	Downloading   bool     `json:"downloading"`
	Error         string   `json:"error,omitempty"`
}

// PeerRPCRequest carries a tunneled HTTP API call from a host down a peer's
// already-open outbound WebSocket (so the peer needs zero open ports or LAN).
type PeerRPCRequest struct {
	ID      string            `json:"id"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    []byte            `json:"body,omitempty"`
}

// PeerRPCResponse carries the tunneled HTTP API response back up the WebSocket.
type PeerRPCResponse struct {
	ID          string `json:"id"`
	Status      int    `json:"status"`
	ContentType string `json:"contentType,omitempty"`
	Body        []byte `json:"body,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ClientMessage is sent from the phone or desktop peer to the orchestrator over WebSocket.
type ClientMessage struct {
	Action    string                `json:"action"` // "send_coordinator", "interrupt_coordinator", "execute_plan", "send_agent", "stop_agent", "new_chat", "approve", "answer_question", "peer_rpc_resp", "peer_events"
	Text      string                `json:"text,omitempty"`
	ThreadID  string                `json:"threadId,omitempty"`
	Model     string                `json:"model,omitempty"`
	Driver    string                `json:"driver,omitempty"`
	Tasks     []PlanTaskItem        `json:"tasks,omitempty"`
	Decision  string                `json:"decision,omitempty"`
	RequestID string                `json:"requestId,omitempty"`
	Answers   []string              `json:"answers,omitempty"`
	Visible   bool                  `json:"visible,omitempty"`
	KeepAwake bool                  `json:"keepAwake,omitempty"`
	Logs      []PhoneLogItem        `json:"logs,omitempty"`
	RPCResp   *PeerRPCResponse      `json:"rpcResp,omitempty"`
	Events    []domain.RuntimeEvent `json:"events,omitempty"`
}

// PlanTaskItem represents a task dispatched from the phone.
type PlanTaskItem struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Cwd    string `json:"cwd,omitempty"`
	Model  string `json:"model,omitempty"`
}

// ServerMessage is sent from the orchestrator to the phone or desktop peer over WebSocket.
type ServerMessage struct {
	Type   string               `json:"type"` // "event", "events", "agents", "status", "pong", "error", "peer_rpc_req", "peer_relay_events"
	Event  *domain.RuntimeEvent `json:"event,omitempty"`
	// Events is a batch of runtime events, oldest first.
	Events      []domain.RuntimeEvent `json:"events,omitempty"`
	Agents      []RemoteAgentView     `json:"agents,omitempty"`
	Status      *RemoteStatus         `json:"status,omitempty"`
	Error       string                `json:"error,omitempty"`
	RPC         *PeerRPCRequest       `json:"rpc,omitempty"`
	RelayEvents *bool                 `json:"relayEvents,omitempty"`
}

type RemoteStatus struct {
	Project       string `json:"project"`
	ActiveModel   string `json:"activeModel"`
	ActiveDriver  string `json:"activeDriver"`
	TotalAgents   int    `json:"totalAgents"`
	RunningAgents int    `json:"runningAgents"`
	// CanPowerOff is true when the app runs headless and the phone may shut
	// the PC down.
	CanPowerOff bool   `json:"canPowerOff,omitempty"`
	DeviceName  string `json:"deviceName,omitempty"`
	DeviceOS    string `json:"deviceOS,omitempty"`
}

type RemoteAgentView struct {
	ThreadID   string           `json:"threadId"`
	Title      string           `json:"title"`
	Driver     string           `json:"driver"`
	Model      string           `json:"model"`
	State      domain.TaskState `json:"state"`
	Cwd        string           `json:"cwd"`
	ProjectCwd string           `json:"projectCwd,omitempty"`
	Branch     string           `json:"branch,omitempty"`
	Live       bool             `json:"live"`
}
