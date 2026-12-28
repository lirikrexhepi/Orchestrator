package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"composer/internal/domain"
)

type ProviderInfo struct {
	Driver string   `json:"driver"`
	Models []string `json:"models,omitempty"`
}

type ThreadSummary struct {
	ThreadID   string                `json:"threadId"`
	Title      string                `json:"title"`
	Driver     string                `json:"driver"`
	Model      string                `json:"model,omitempty"`
	Cwd        string                `json:"cwd,omitempty"`
	Status     string                `json:"status"` // "running", "idle", "closed", "failed"
	Permission domain.PermissionMode `json:"permissionMode"`
	IsSubagent bool                  `json:"isSubagent,omitempty"`
}

type ThreadSearchMatch struct {
	ThreadID  string   `json:"threadId"`
	Title     string   `json:"title"`
	Driver    string   `json:"driver"`
	Model     string   `json:"model,omitempty"`
	Cwd       string   `json:"cwd,omitempty"`
	Status    string   `json:"status"`
	UpdatedAt int64    `json:"updatedAt,omitempty"`
	Snippets  []string `json:"snippets,omitempty"`
}

type DelegateRequest struct {
	CallerThreadID string
	Title          string
	Prompt         string
	Driver         domain.DriverKind
	Model          string
	Cwd            string
	UseWorktree    bool
	Permission     domain.PermissionMode
}

type DelegateResult struct {
	ThreadID string `json:"threadId"`
	Title    string `json:"title"`
	Driver   string `json:"driver"`
	Model    string `json:"model,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Status   string `json:"status"`
}

type ThreadReadItem struct {
	Index  int    `json:"i"`
	Kind   string `json:"k"` // "user", "assistant", "tool", "error"
	Tool   string `json:"tool,omitempty"`
	Target string `json:"target,omitempty"`
	Status string `json:"status,omitempty"`
	Text   string `json:"text,omitempty"`
}

type ThreadReadResult struct {
	Thread    ThreadSummary    `json:"thread"`
	Items     []ThreadReadItem `json:"items"`
	Truncated bool             `json:"truncated,omitempty"`
}

type Backend interface {
	ListProviders(ctx context.Context) ([]ProviderInfo, error) // ready providers only
	ListThreads(ctx context.Context, limit int) ([]ThreadSummary, error)
	GetThread(ctx context.Context, threadID string) (ThreadSummary, bool, error)
	DelegateTask(ctx context.Context, req DelegateRequest) (DelegateResult, error)
	ReadThread(ctx context.Context, threadID string, view string, limit int, maxChars int) (ThreadReadResult, error)
	SendToThread(ctx context.Context, callerThreadID, targetThreadID, message string) error
	StopThread(ctx context.Context, callerThreadID, targetThreadID string, interruptOnly bool) error
}

// SearchBackend is an optional extension of Backend for keyword and content search across threads.
type SearchBackend interface {
	SearchThreads(ctx context.Context, query string, cwd string, limit int) ([]ThreadSearchMatch, error)
}

// ScopedProviderBackend is an optional extension of Backend that resolves provider
// capabilities (such as per-account Antigravity model catalogs) for the caller's scope.
type ScopedProviderBackend interface {
	ListProvidersForScope(ctx context.Context, scope CallerScope) ([]ProviderInfo, error)
}

type SecretRequestInput struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	EnvVar      string `json:"envVar,omitempty"`
}

type SecretRequestResult struct {
	Value     string `json:"value,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

// SecretBackend is an optional extension of Backend for prompting the user
// with a masked input card to supply a secret without pasting it in chat.
type SecretBackend interface {
	RequestSecret(ctx context.Context, callerThreadID string, req SecretRequestInput) (SecretRequestResult, error)
}

type Tool struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema ToolInputSchema  `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

type ToolInputSchema struct {
	Type       string                    `json:"type"`
	Properties map[string]PropertySchema `json:"properties,omitempty"`
	Required   []string                  `json:"required,omitempty"`
}

type PropertySchema struct {
	Type        string          `json:"type"`
	Description string          `json:"description,omitempty"`
	Enum        []string        `json:"enum,omitempty"`
	Items       *PropertySchema `json:"items,omitempty"`
}

type ContentItem struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

type CallToolResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type CallerInfo struct {
	ThreadID       string                `json:"threadId"`
	Driver         string                `json:"driver"`
	Cwd            string                `json:"cwd"`
	PermissionMode domain.PermissionMode `json:"permissionMode"`
	IsSubagent     bool                  `json:"isSubagent,omitempty"`
}

type CapabilitiesResult struct {
	Caller        CallerInfo     `json:"caller"`
	Providers     []ProviderInfo `json:"providers"`
	Host          *DeviceInfo    `json:"host,omitempty"`
	LinkedDevices int            `json:"linkedDevices,omitempty"`
}

// DeviceInfo describes this machine or a paired peer returned by list_devices.
type DeviceInfo struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	OS                   string         `json:"os"`
	IsSelf               bool           `json:"isSelf"`
	Online               bool           `json:"online"`
	Scope                string         `json:"scope"`
	AcceptingDelegations bool           `json:"acceptingDelegations"`
	ActiveAgents         int            `json:"activeAgents"`
	ConnectedRoute       string         `json:"connectedRoute,omitempty"`
	LatencyMs            int64          `json:"latencyMs,omitempty"`
	Providers            []ProviderInfo `json:"providers,omitempty"`
	Projects             []string       `json:"projects,omitempty"`
}

// DeviceControlUpdate mutates only safe operational peer preferences (never pairing, auth, or scopes).
type DeviceControlUpdate struct {
	AcceptingDelegations   *bool   `json:"acceptingDelegations,omitempty"`
	PreferredOffloadDevice *string `json:"preferredOffloadDevice,omitempty"`
	KeepAwakeForPeers      *bool   `json:"keepAwakeForPeers,omitempty"`
}

// DeviceControlResult reports the updated safe operational peer preferences.
type DeviceControlResult struct {
	AcceptingDelegations   bool   `json:"acceptingDelegations"`
	PreferredOffloadDevice string `json:"preferredOffloadDevice,omitempty"`
	KeepAwakeForPeers      bool   `json:"keepAwakeForPeers"`
}

// PeerBackend is an optional extension of Backend for multi-device awareness and offloading.
type PeerBackend interface {
	HostDeviceInfo(ctx context.Context) (DeviceInfo, error)
	ListDevices(ctx context.Context) ([]DeviceInfo, error)
	DeviceControl(ctx context.Context, update DeviceControlUpdate) (DeviceControlResult, error)
	DelegateTaskRemote(ctx context.Context, scope CallerScope, device string, syncWorkingTree bool, req DelegateRequest) (DelegateResult, error)
	ListThreadsOnDevice(ctx context.Context, device string, limit int) ([]ThreadSummary, error)
	SearchThreadsOnDevice(ctx context.Context, device string, query, cwd string, limit int) ([]ThreadSearchMatch, error)
	ReadThreadOnDevice(ctx context.Context, device, threadID, view string, limit, maxChars int) (ThreadReadResult, error)
	SendToThreadOnDevice(ctx context.Context, scope CallerScope, device, targetThreadID, message string) error
	StopThreadOnDevice(ctx context.Context, scope CallerScope, device, targetThreadID string, interruptOnly bool) error
}

var allTools = []Tool{
	{
		Name:        "orchestrator_capabilities",
		Description: "Caller thread info and ready providers.",
		InputSchema: ToolInputSchema{
			Type: "object",
		},
	},
	{
		Name:        "delegate_task",
		Description: "Spawn child agent (returns threadId immediately). Skip orchestrator_capabilities if driver known. Do not read_thread immediately unless asked to wait/summarize.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"title":           {Type: "string"},
				"task":            {Type: "string"},
				"driver":          {Type: "string", Enum: []string{"claude", "antigravity", "opencode", "codex"}},
				"model":           {Type: "string"},
				"cwd":             {Type: "string"},
				"useWorktree":     {Type: "boolean"},
				"permissionMode":  {Type: "string", Enum: []string{"inherit", "plan", "default", "acceptEdits", "bypassPermissions"}},
				"device":          {Type: "string", Description: "Linked device name or ID (online, accepting delegations)"},
				"syncWorkingTree": {Type: "boolean", Description: "Snapshot unpushed/uncommitted changes into remote worktree"},
			},
			Required: []string{"title", "task"},
		},
	},
	{
		Name:        "list_threads",
		Description: "List active and recent threads.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"limit":  {Type: "integer"},
				"query":  {Type: "string", Description: "Filter by title, path, or message"},
				"device": {Type: "string", Description: "Linked device name or ID"},
			},
		},
	},
	{
		Name:        "search_threads",
		Description: "Search all threads by title, path, or message.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"query":  {Type: "string", Description: "Search terms"},
				"limit":  {Type: "integer", Description: "Max results (default 15, max 50)"},
				"cwd":    {Type: "string", Description: "Workspace path filter"},
				"device": {Type: "string", Description: "Linked device name or ID"},
			},
			Required: []string{"query"},
		},
	},
	{
		Name:        "read_thread",
		Description: "Read recent messages or activity from a thread.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"threadId": {Type: "string"},
				"view":     {Type: "string", Enum: []string{"messages", "activity"}},
				"limit":    {Type: "integer"},
				"maxChars": {Type: "integer"},
				"device":   {Type: "string", Description: "Linked device name or ID"},
			},
			Required: []string{"threadId"},
		},
	},
	{
		Name:        "send_to_thread",
		Description: "Send a follow-up message to another thread.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"threadId": {Type: "string"},
				"message":  {Type: "string"},
				"device":   {Type: "string", Description: "Linked device name or ID"},
			},
			Required: []string{"threadId", "message"},
		},
	},
	{
		Name:        "stop_thread",
		Description: "Interrupt or stop another thread.",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"threadId":      {Type: "string"},
				"interruptOnly": {Type: "boolean"},
				"device":        {Type: "string", Description: "Linked device name or ID"},
			},
			Required: []string{"threadId"},
		},
	},
	{
		Name:        "request_secret",
		Description: "Prompt user for a secret via masked card (blocks until answered).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"name":        {Type: "string"},
				"description": {Type: "string"},
				"placeholder": {Type: "string"},
				"envVar":      {Type: "string"},
			},
			Required: []string{"name"},
		},
	},
	showMediaTool,
}

var peerTools = []Tool{
	{
		Name:        "list_devices",
		Description: "List this computer and linked devices (status, agents, providers, projects).",
		InputSchema: ToolInputSchema{
			Type: "object",
		},
	},
	{
		Name:        "device_control",
		Description: "Get/set safe local delegation preferences (never pairing, auth, or scopes).",
		InputSchema: ToolInputSchema{
			Type: "object",
			Properties: map[string]PropertySchema{
				"acceptingDelegations":   {Type: "boolean", Description: "Allow/pause incoming peer tasks"},
				"preferredOffloadDevice": {Type: "string", Description: "Preferred peer ID/name ('' clears)"},
				"keepAwakeForPeers":      {Type: "boolean", Description: "Stay awake for peer offload"},
			},
		},
	},
}

func cloneToolWithoutPeerFields(t Tool) Tool {
	if len(t.InputSchema.Properties) == 0 {
		return t
	}
	_, hasDevice := t.InputSchema.Properties["device"]
	_, hasSync := t.InputSchema.Properties["syncWorkingTree"]
	if !hasDevice && !hasSync {
		return t
	}
	props := make(map[string]PropertySchema, len(t.InputSchema.Properties))
	for k, v := range t.InputSchema.Properties {
		if k == "device" || k == "syncWorkingTree" {
			continue
		}
		props[k] = v
	}
	t.InputSchema.Properties = props
	return t
}

// AllTools returns a slice of registered normal-agent tools (without conditional peer tools).
func AllTools() []Tool {
	out := make([]Tool, 0, len(allTools)+len(browserTools))
	for _, t := range allTools {
		out = append(out, cloneToolWithoutPeerFields(t))
	}
	out = append(out, browserTools...)
	return listedTools(out)
}

// ToolsForScope narrows the advertised MCP catalog to what this caller is allowed to invoke:
//   - Normal top-level agents see standard + browser tools plus bot inspection/config tools (no secret/runtime bot tools).
//   - Subagents see standard + browser tools only.
//   - Bots see standard tools (workers cannot delegate further), browser tools ONLY if AllowBrowser is enabled,
//     and bot orchestration tools scoped to their role and secret permissions.
//   - Peer tools (list_devices, device_control) and device/syncWorkingTree fields appear ONLY when
//     HasLinkedDevices is true and OriginHostID is empty (preventing zero-peer bloat and A->B->C chaining).
func ToolsForScope(scope CallerScope) []Tool {
	allowPeers := scope.HasLinkedDevices && scope.OriginHostID == ""
	if !scope.IsBot {
		out := make([]Tool, 0, len(allTools)+len(peerTools)+len(browserTools)+len(botTools))
		for _, t := range allTools {
			if !allowPeers {
				t = cloneToolWithoutPeerFields(t)
			}
			out = append(out, t)
		}
		if allowPeers {
			out = append(out, peerTools...)
		}
		out = append(out, browserTools...)
		base := listedTools(out)
		if !scope.IsSubagent {
			return append(base, listedTools(botToolsForScope(scope))...)
		}
		return base
	}
	out := make([]Tool, 0, len(allTools)+len(peerTools)+len(browserTools)+len(botTools))
	for _, t := range allTools {
		if scope.BotMode == "worker" && t.Name == "delegate_task" {
			continue
		}
		if !allowPeers {
			t = cloneToolWithoutPeerFields(t)
		}
		out = append(out, t)
	}
	if allowPeers {
		out = append(out, peerTools...)
	}
	if scope.AllowBrowser {
		out = append(out, browserTools...)
	}
	out = append(out, botToolsForScope(scope)...)
	return listedTools(out)
}

var (
	knownToolSet     map[string]struct{}
	acceptedKeySets  map[string]map[string]struct{}
	acceptedKeyLists map[string][]string
)

func init() {
	knownToolSet = make(map[string]struct{}, len(allTools)+len(peerTools)+len(browserTools)+len(botTools))
	for _, list := range [][]Tool{allTools, peerTools, browserTools, botTools} {
		for _, t := range list {
			knownToolSet[t.Name] = struct{}{}
		}
	}
	total := len(toolAcceptedKeys) + len(browserToolAcceptedKeys) + len(botToolAcceptedKeys)
	acceptedKeySets = make(map[string]map[string]struct{}, total)
	acceptedKeyLists = make(map[string][]string, total)
	for _, group := range []map[string][]string{toolAcceptedKeys, browserToolAcceptedKeys, botToolAcceptedKeys} {
		for name, keys := range group {
			set := make(map[string]struct{}, len(keys))
			sorted := make([]string, len(keys))
			copy(sorted, keys)
			sort.Strings(sorted)
			for _, k := range sorted {
				set[k] = struct{}{}
			}
			acceptedKeySets[name] = set
			acceptedKeyLists[name] = sorted
		}
	}
}

// IsKnownTool reports whether name is a recognized tool.
func IsKnownTool(name string) bool {
	_, ok := knownToolSet[name]
	return ok
}

// ToolAcceptedKeys maps each tool to its allowed top-level argument keys.
var toolAcceptedKeys = map[string][]string{
	"orchestrator_capabilities": {},
	"list_devices":              {},
	"device_control":            {"acceptingDelegations", "keepAwakeForPeers", "preferredOffloadDevice"},
	"delegate_task":             {"cwd", "device", "driver", "model", "permissionMode", "syncWorkingTree", "task", "title", "useWorktree"},
	"list_threads":              {"device", "limit", "query"},
	"search_threads":            {"cwd", "device", "limit", "query"},
	"read_thread":               {"device", "limit", "maxChars", "threadId", "view"},
	"send_to_thread":            {"device", "message", "threadId"},
	"stop_thread":               {"device", "interruptOnly", "threadId"},
	"request_secret":            {"description", "envVar", "name", "placeholder"},
	"show_media":                {"caption", "path", "paths"},
}

// ValidateToolArguments checks for any unrecognized top-level arguments.
func ValidateToolArguments(name string, rawArgs json.RawMessage) error {
	if len(rawArgs) == 0 || string(rawArgs) == "null" || string(rawArgs) == "{}" {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(rawArgs, &m); err != nil {
		return fmt.Errorf("invalid arguments JSON: %w", err)
	}

	acceptedSet, ok := acceptedKeySets[name]
	if !ok {
		return fmt.Errorf("unknown tool %q", name)
	}

	var unknown []string
	for k := range m {
		if _, allowed := acceptedSet[k]; !allowed {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("unknown argument %q; accepted arguments: %s", strings.Join(unknown, ", "), strings.Join(acceptedKeyLists[name], ", "))
	}
	return nil
}

func toolError(msg string) CallToolResult {
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: msg}},
		IsError: true,
	}
}

func toolSuccess(data any) CallToolResult {
	b, err := json.Marshal(data)
	if err != nil {
		return toolError(fmt.Sprintf("failed to serialize response: %v", err))
	}
	return CallToolResult{
		Content: []ContentItem{{Type: "text", Text: string(b)}},
	}
}

// TrimThreadReadResult applies the server-side safety net, ensuring total item text does not exceed maxChars.
func TrimThreadReadResult(res *ThreadReadResult, maxChars int) {
	if res == nil {
		return
	}
	if res.Items == nil {
		res.Items = []ThreadReadItem{}
	}
	remaining := maxChars
	for i := range res.Items {
		runes := []rune(res.Items[i].Text)
		if len(runes) > remaining {
			res.Items[i].Text = string(runes[:remaining])
			res.Truncated = true
			res.Items = res.Items[:i+1]
			return
		}
		remaining -= len(runes)
		if remaining == 0 && i < len(res.Items)-1 {
			res.Truncated = true
			res.Items = res.Items[:i+1]
			return
		}
	}
}

func executeTool(ctx context.Context, backend Backend, scope CallerScope, name string, rawArgs json.RawMessage) CallToolResult {
	rawArgs, err := mergeBotSettings(name, rawArgs)
	if err != nil {
		return toolError(err.Error())
	}
	if err := ValidateToolArguments(name, rawArgs); err != nil {
		return toolError(err.Error())
	}

	switch name {
	case "orchestrator_capabilities":
		var providers []ProviderInfo
		var err error
		if scoped, ok := backend.(ScopedProviderBackend); ok {
			providers, err = scoped.ListProvidersForScope(ctx, scope)
		} else {
			providers, err = backend.ListProviders(ctx)
		}
		if err != nil {
			return toolError(err.Error())
		}
		if providers == nil {
			providers = []ProviderInfo{}
		}
		res := CapabilitiesResult{
			Caller: CallerInfo{
				ThreadID:       scope.ThreadID,
				Driver:         string(scope.Driver),
				Cwd:            scope.Cwd,
				PermissionMode: scope.Permission,
				IsSubagent:     scope.IsSubagent,
			},
			Providers: providers,
		}
		if pb, ok := backend.(PeerBackend); ok {
			if host, hErr := pb.HostDeviceInfo(ctx); hErr == nil && (host.ID != "" || host.Name != "") {
				res.Host = &host
			}
			if scope.OriginHostID == "" {
				if devs, dErr := pb.ListDevices(ctx); dErr == nil {
					linked := 0
					for _, d := range devs {
						if !d.IsSelf {
							linked++
						}
					}
					res.LinkedDevices = linked
				}
			}
		}
		return toolSuccess(res)

	case "list_devices":
		if scope.OriginHostID != "" {
			return toolError("list_devices is not available inside a remotely delegated session")
		}
		pb, ok := backend.(PeerBackend)
		if !ok {
			return toolError("linked devices are not supported")
		}
		devs, err := pb.ListDevices(ctx)
		if err != nil {
			return toolError(err.Error())
		}
		if devs == nil {
			devs = []DeviceInfo{}
		}
		return toolSuccess(devs)

	case "device_control":
		if scope.OriginHostID != "" {
			return toolError("device_control is not available inside a remotely delegated session")
		}
		pb, ok := backend.(PeerBackend)
		if !ok {
			return toolError("device preferences are not supported")
		}
		var update DeviceControlUpdate
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &update); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		updated, err := pb.DeviceControl(ctx, update)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(updated)

	case "delegate_task":
		var args struct {
			Title           string `json:"title"`
			Task            string `json:"task"`
			Driver          string `json:"driver"`
			Model           string `json:"model"`
			Cwd             string `json:"cwd"`
			UseWorktree     bool   `json:"useWorktree"`
			PermissionMode  string `json:"permissionMode"`
			Device          string `json:"device"`
			SyncWorkingTree bool   `json:"syncWorkingTree"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		if strings.TrimSpace(args.Title) == "" {
			return toolError("title is required")
		}
		if strings.TrimSpace(args.Task) == "" {
			return toolError("task is required")
		}

		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer delegation cannot be chained across multiple hops")
		}
		if args.SyncWorkingTree && device == "" {
			return toolError("syncWorkingTree requires an online target device")
		}

		driver := args.Driver
		if driver == "" {
			driver = string(scope.Driver)
		}
		switch domain.DriverKind(driver) {
		case domain.DriverClaude, domain.DriverAntigravity, domain.DriverOpenCode, domain.DriverCodex:
		default:
			return toolError(fmt.Sprintf("invalid driver %q", driver))
		}

		cwd := args.Cwd
		if cwd == "" {
			cwd = scope.Cwd
		}

		if scope.IsBot && scope.BotMode == "worker" {
			return toolError("worker tasks cannot spawn further subagents")
		}

		childPerm, err := ResolveChildPermissionForScope(scope, domain.PermissionMode(args.PermissionMode), args.UseWorktree)
		if err != nil {
			return toolError(err.Error())
		}

		req := DelegateRequest{
			CallerThreadID: scope.ThreadID,
			Title:          args.Title,
			Prompt:         args.Task,
			Driver:         domain.DriverKind(driver),
			Model:          args.Model,
			Cwd:            cwd,
			UseWorktree:    args.UseWorktree,
			Permission:     childPerm,
		}
		if device != "" {
			pb, ok := backend.(PeerBackend)
			if !ok {
				return toolError("linked devices are not supported")
			}
			res, err := pb.DelegateTaskRemote(ctx, scope, device, args.SyncWorkingTree, req)
			if err != nil {
				return toolError(err.Error())
			}
			return toolSuccess(res)
		}

		res, err := backend.DelegateTask(ctx, req)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "list_threads":
		var args struct {
			Limit  int    `json:"limit"`
			Query  string `json:"query"`
			Device string `json:"device"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer calls cannot be chained across multiple hops")
		}
		limit := clampThreadLimit(args.Limit)
		query := strings.TrimSpace(args.Query)
		if device != "" {
			pb, ok := backend.(PeerBackend)
			if !ok {
				return toolError("linked devices are not supported")
			}
			if query != "" {
				matches, err := pb.SearchThreadsOnDevice(ctx, device, query, "", limit)
				if err != nil {
					return toolError(err.Error())
				}
				threads := make([]ThreadSummary, 0, len(matches))
				for _, m := range matches {
					threads = append(threads, ThreadSummary{
						ThreadID:   m.ThreadID,
						Title:      m.Title,
						Driver:     m.Driver,
						Model:      m.Model,
						Cwd:        m.Cwd,
						Status:     m.Status,
						Permission: domain.PermissionDefault,
					})
				}
				return toolSuccess(threads)
			}
			threads, err := pb.ListThreadsOnDevice(ctx, device, limit)
			if err != nil {
				return toolError(err.Error())
			}
			if threads == nil {
				threads = []ThreadSummary{}
			}
			return toolSuccess(threads)
		}
		if query != "" {
			if sb, ok := backend.(SearchBackend); ok {
				matches, err := sb.SearchThreads(ctx, query, "", limit)
				if err != nil {
					return toolError(err.Error())
				}
				threads := make([]ThreadSummary, 0, len(matches))
				for _, m := range matches {
					perm := domain.PermissionDefault
					if existing, found, gErr := backend.GetThread(ctx, m.ThreadID); gErr == nil && found && existing.Permission != "" {
						perm = existing.Permission
					}
					threads = append(threads, ThreadSummary{
						ThreadID:   m.ThreadID,
						Title:      m.Title,
						Driver:     m.Driver,
						Model:      m.Model,
						Cwd:        m.Cwd,
						Status:     m.Status,
						Permission: perm,
					})
				}
				return toolSuccess(threads)
			}
			all, err := backend.ListThreads(ctx, 50)
			if err != nil {
				return toolError(err.Error())
			}
			filtered := filterThreadSummaries(all, query, "", limit)
			return toolSuccess(filtered)
		}
		threads, err := backend.ListThreads(ctx, limit)
		if err != nil {
			return toolError(err.Error())
		}
		if threads == nil {
			threads = []ThreadSummary{}
		}
		return toolSuccess(threads)

	case "search_threads":
		var args struct {
			Query  string `json:"query"`
			Limit  int    `json:"limit"`
			Cwd    string `json:"cwd"`
			Device string `json:"device"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer calls cannot be chained across multiple hops")
		}
		query := strings.TrimSpace(args.Query)
		if query == "" {
			return toolError("query is required")
		}
		limit := clampThreadLimit(args.Limit)
		if device != "" {
			pb, ok := backend.(PeerBackend)
			if !ok {
				return toolError("linked devices are not supported")
			}
			matches, err := pb.SearchThreadsOnDevice(ctx, device, query, strings.TrimSpace(args.Cwd), limit)
			if err != nil {
				return toolError(err.Error())
			}
			if matches == nil {
				matches = []ThreadSearchMatch{}
			}
			return toolSuccess(matches)
		}
		if sb, ok := backend.(SearchBackend); ok {
			matches, err := sb.SearchThreads(ctx, query, strings.TrimSpace(args.Cwd), limit)
			if err != nil {
				return toolError(err.Error())
			}
			if matches == nil {
				matches = []ThreadSearchMatch{}
			}
			return toolSuccess(matches)
		}
		all, err := backend.ListThreads(ctx, 50)
		if err != nil {
			return toolError(err.Error())
		}
		filtered := filterThreadSummaries(all, query, strings.TrimSpace(args.Cwd), limit)
		matches := make([]ThreadSearchMatch, 0, len(filtered))
		for _, t := range filtered {
			var snippets []string
			if strings.TrimSpace(t.Title) != "" {
				snippets = append(snippets, "[title] "+t.Title)
			}
			matches = append(matches, ThreadSearchMatch{
				ThreadID: t.ThreadID,
				Title:    t.Title,
				Driver:   t.Driver,
				Model:    t.Model,
				Cwd:      t.Cwd,
				Status:   t.Status,
				Snippets: snippets,
			})
		}
		return toolSuccess(matches)

	case "read_thread":
		var args struct {
			ThreadID string `json:"threadId"`
			View     string `json:"view"`
			Limit    int    `json:"limit"`
			MaxChars int    `json:"maxChars"`
			Device   string `json:"device"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer calls cannot be chained across multiple hops")
		}
		if strings.TrimSpace(args.ThreadID) == "" {
			return toolError("threadId is required")
		}
		view := args.View
		if view == "" {
			view = "messages"
		} else if view != "messages" && view != "activity" {
			return toolError(fmt.Sprintf("invalid view %q: must be 'messages' or 'activity'", view))
		}

		limit := args.Limit
		if limit <= 0 {
			limit = 8
		} else if limit > 40 {
			limit = 40
		}

		maxChars := args.MaxChars
		if maxChars <= 0 {
			maxChars = 6000
		} else if maxChars < 500 {
			maxChars = 500
		} else if maxChars > 16000 {
			maxChars = 16000
		}

		if pb, ok := backend.(PeerBackend); ok && scope.OriginHostID == "" {
			res, err := pb.ReadThreadOnDevice(ctx, device, args.ThreadID, view, limit, maxChars)
			if err != nil {
				return toolError(err.Error())
			}
			TrimThreadReadResult(&res, maxChars)
			return toolSuccess(res)
		}
		if device != "" {
			return toolError("linked devices are not supported")
		}
		res, err := backend.ReadThread(ctx, args.ThreadID, view, limit, maxChars)
		if err != nil {
			return toolError(err.Error())
		}
		TrimThreadReadResult(&res, maxChars)
		return toolSuccess(res)

	case "send_to_thread":
		var args struct {
			ThreadID string `json:"threadId"`
			Message  string `json:"message"`
			Device   string `json:"device"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer calls cannot be chained across multiple hops")
		}
		if strings.TrimSpace(args.ThreadID) == "" {
			return toolError("threadId is required")
		}
		if strings.TrimSpace(args.Message) == "" {
			return toolError("message is required")
		}
		if args.ThreadID == scope.ThreadID {
			return toolError("cannot send message to caller's own thread")
		}

		if device != "" {
			pb, ok := backend.(PeerBackend)
			if !ok {
				return toolError("linked devices are not supported")
			}
			if err := pb.SendToThreadOnDevice(ctx, scope, device, args.ThreadID, args.Message); err != nil {
				return toolError(err.Error())
			}
			return toolSuccess(map[string]bool{"ok": true})
		}

		target, found, err := backend.GetThread(ctx, args.ThreadID)
		if err != nil {
			return toolError(err.Error())
		}
		if !found {
			if pb, ok := backend.(PeerBackend); ok && scope.OriginHostID == "" {
				if err := pb.SendToThreadOnDevice(ctx, scope, "", args.ThreadID, args.Message); err == nil {
					return toolSuccess(map[string]bool{"ok": true})
				} else if !strings.Contains(strings.ToLower(err.Error()), "not found") {
					return toolError(err.Error())
				}
			}
			return toolError(fmt.Sprintf("thread %q not found", args.ThreadID))
		}

		if err := CheckTargetPermissionForScope(scope, target.Permission); err != nil {
			return toolError(err.Error())
		}

		if err := backend.SendToThread(ctx, scope.ThreadID, args.ThreadID, args.Message); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]bool{"ok": true})

	case "stop_thread":
		var args struct {
			ThreadID      string `json:"threadId"`
			InterruptOnly bool   `json:"interruptOnly"`
			Device        string `json:"device"`
		}
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		device := strings.TrimSpace(args.Device)
		if device != "" && scope.OriginHostID != "" {
			return toolError("remote peer calls cannot be chained across multiple hops")
		}
		if strings.TrimSpace(args.ThreadID) == "" {
			return toolError("threadId is required")
		}
		if args.ThreadID == scope.ThreadID {
			return toolError("cannot stop caller's own thread")
		}

		if device != "" {
			pb, ok := backend.(PeerBackend)
			if !ok {
				return toolError("linked devices are not supported")
			}
			if err := pb.StopThreadOnDevice(ctx, scope, device, args.ThreadID, args.InterruptOnly); err != nil {
				return toolError(err.Error())
			}
			return toolSuccess(map[string]bool{"ok": true})
		}

		target, found, err := backend.GetThread(ctx, args.ThreadID)
		if err != nil {
			return toolError(err.Error())
		}
		if !found {
			if pb, ok := backend.(PeerBackend); ok && scope.OriginHostID == "" {
				if err := pb.StopThreadOnDevice(ctx, scope, "", args.ThreadID, args.InterruptOnly); err == nil {
					return toolSuccess(map[string]bool{"ok": true})
				} else if !strings.Contains(strings.ToLower(err.Error()), "not found") {
					return toolError(err.Error())
				}
			}
			return toolError(fmt.Sprintf("thread %q not found", args.ThreadID))
		}

		if err := CheckTargetPermissionForScope(scope, target.Permission); err != nil {
			return toolError(err.Error())
		}

		if err := backend.StopThread(ctx, scope.ThreadID, args.ThreadID, args.InterruptOnly); err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(map[string]bool{"ok": true})

	case "request_secret":
		var args SecretRequestInput
		if len(rawArgs) > 0 && string(rawArgs) != "null" {
			if err := json.Unmarshal(rawArgs, &args); err != nil {
				return toolError(fmt.Sprintf("invalid arguments: %v", err))
			}
		}
		args.Name = strings.TrimSpace(args.Name)
		if args.Name == "" {
			return toolError("name is required")
		}
		sb, ok := backend.(SecretBackend)
		if !ok {
			return toolError("secret prompts are not supported")
		}
		res, err := sb.RequestSecret(ctx, scope.ThreadID, args)
		if err != nil {
			return toolError(err.Error())
		}
		return toolSuccess(res)

	case "show_media":
		return executeShowMedia(ctx, backend, scope, rawArgs)

	default:
		if isBrowserTool(name) {
			if scope.IsBot && !scope.AllowBrowser {
				return toolError("browser access is disabled for this bot — enable Allow Browser in Bot Inspector")
			}
			return executeBrowserTool(ctx, backend, scope, name, rawArgs)
		}
		if isBotTool(name) {
			return executeBotTool(ctx, backend, scope, name, rawArgs)
		}
		return toolError(fmt.Sprintf("unknown tool %q", name))
	}
}

func clampThreadLimit(limit int) int {
	if limit <= 0 {
		return 15
	}
	if limit > 50 {
		return 50
	}
	return limit
}

func filterThreadSummaries(threads []ThreadSummary, query string, cwd string, limit int) []ThreadSummary {
	terms := strings.Fields(strings.ToLower(query))
	cwdLower := strings.ToLower(strings.TrimSpace(cwd))
	out := make([]ThreadSummary, 0, len(threads))
	for _, t := range threads {
		if cwdLower != "" && !strings.Contains(strings.ToLower(t.Cwd), cwdLower) {
			continue
		}
		if len(terms) > 0 {
			haystack := strings.ToLower(t.Title + "\n" + t.Cwd + "\n" + t.Driver + "\n" + t.Model + "\n" + t.ThreadID)
			matched := true
			for _, term := range terms {
				if !strings.Contains(haystack, term) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, t)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}
