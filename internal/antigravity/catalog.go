package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"composer/internal/domain"
	"composer/internal/jsonrpc"
	"composer/internal/process"
	"composer/internal/provider"
	"composer/internal/shell"
)

// agy bakes the effort tier into the model id (`gemini-3.7-flash-high`) rather
// than exposing a separate flag. Listed ids are therefore folded back into one
// model per family with an `effort` select, so the UI matches the other
// providers instead of showing a long flat list.
var effortSuffixes = []struct {
	suffix string
	id     string
	label  string
}{
	{"-xhigh", "xhigh", "Extra High"},
	{"-high", "high", "High"},
	{"-medium", "medium", "Medium"},
	{"-low", "low", "Low"},
	{"-max", "max", "Max"},
	{"-ultra", "ultra", "Ultra"},
}

type family struct {
	base     string
	name     string
	efforts  []domain.OptionChoice
	planners []domain.OptionChoice
	thinking bool
}

type rawModelEntry struct {
	id      string
	display string
}

// ParseModels turns `agy models` output into grouped models. Each line is
// "<id>\t<display name>".
func ParseModels(stdout string) []domain.Model {
	entries := make([]rawModelEntry, 0, 16)
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Fetching") {
			continue
		}
		id, display, _ := strings.Cut(line, "\t")
		id = strings.TrimSpace(id)
		display = strings.TrimSpace(display)
		if id == "" {
			continue
		}
		entries = append(entries, rawModelEntry{id: id, display: display})
	}
	return consolidateModelEntries(entries)
}

// ParseACPModels turns ACP session/new `models` and `configOptions` payloads into grouped models.
func ParseACPModels(rawModels json.RawMessage, cfgOpts []acpConfigOption) []domain.Model {
	var entries []rawModelEntry
	seen := make(map[string]bool)
	add := func(id, display string) {
		id = strings.TrimSpace(id)
		display = strings.TrimSpace(display)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		entries = append(entries, rawModelEntry{id: id, display: display})
	}

	type acpModelItem struct {
		ModelID     string `json:"modelId"`
		ID          string `json:"id"`
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
	}
	addItems := func(items []acpModelItem) {
		for _, item := range items {
			id := item.ModelID
			if id == "" {
				id = item.ID
			}
			name := item.DisplayName
			if name == "" {
				name = item.Name
			}
			add(id, name)
		}
	}

	if len(rawModels) > 0 && string(rawModels) != "null" {
		var envelope struct {
			AvailableModels []acpModelItem `json:"availableModels"`
			Models          []acpModelItem `json:"models"`
		}
		if json.Unmarshal(rawModels, &envelope) == nil {
			addItems(envelope.AvailableModels)
			addItems(envelope.Models)
		}
		var list []acpModelItem
		if json.Unmarshal(rawModels, &list) == nil {
			addItems(list)
		}
	}

	for _, opt := range cfgOpts {
		if opt.ID == "model" || strings.EqualFold(opt.Category, "model") {
			for _, choice := range opt.Options {
				add(choice.Value, choice.Name)
			}
		}
	}

	return consolidateModelEntries(entries)
}

func consolidateModelEntries(entries []rawModelEntry) []domain.Model {
	order := make([]string, 0, len(entries))
	families := make(map[string]*family)

	for _, raw := range entries {
		id := strings.TrimSpace(raw.id)
		display := strings.TrimSpace(raw.display)
		if id == "" {
			continue
		}
		if display == "" {
			display = id
		}

		if variantID, variantLabel, isOrch := orchestratorPlannerVariant(id); isOrch {
			const orchBase = "gemini-pro-orchestrator"
			entry, seen := families[orchBase]
			if !seen {
				entry = &family{base: orchBase, name: "Orchestrator"}
				families[orchBase] = entry
				order = append(order, orchBase)
			}
			dup := false
			for _, existing := range entry.planners {
				if existing.ID == variantID {
					dup = true
					break
				}
			}
			if !dup {
				entry.planners = append(entry.planners, domain.OptionChoice{
					ID: variantID, Label: variantLabel, Default: variantID == "neon",
				})
			}
			continue
		}

		base, effort, label := splitEffort(id)
		name := baseDisplayName(display)

		entry, seen := families[base]
		if !seen {
			entry = &family{base: base, name: name}
			families[base] = entry
			order = append(order, base)
		}
		if strings.Contains(strings.ToLower(display), "thinking") {
			entry.thinking = true
		}
		if effort != "" {
			entry.efforts = append(entry.efforts, domain.OptionChoice{
				ID: effort, Label: label, Default: effort == "medium",
			})
		}
	}

	out := make([]domain.Model, 0, len(order))
	for _, base := range order {
		entry := families[base]
		model := domain.Model{ID: entry.base, DisplayName: entry.name}

		if len(entry.planners) > 0 {
			sortPlanners(entry.planners)
			ensureDefault(entry.planners)
			model.Options = append(model.Options, domain.OptionDescriptor{
				ID: domain.OptionPlannerModel, Label: "Planner", Type: domain.OptionSelect,
				Choices: entry.planners, Default: defaultChoice(entry.planners),
			})
			execChoices := buildOrchestratorExecutorChoices(families)
			if len(execChoices) > 0 {
				ensureDefault(execChoices)
				model.Options = append(model.Options, domain.OptionDescriptor{
					ID: domain.OptionExecutorModel, Label: "Executor", Type: domain.OptionSelect,
					Choices: execChoices, Default: defaultChoice(execChoices),
				})
			}
		} else if len(entry.efforts) > 0 {
			sortEfforts(entry.efforts)
			ensureDefault(entry.efforts)
			model.Options = append(model.Options, domain.OptionDescriptor{
				ID: domain.OptionEffort, Label: "Reasoning", Type: domain.OptionSelect,
				Choices: entry.efforts, Default: defaultChoice(entry.efforts),
			})
		}
		out = append(out, model)
	}
	return out
}

var effortRank = map[string]int{
	"low": 0, "medium": 1, "high": 2, "xhigh": 3, "max": 4, "ultra": 5,
}

var plannerRank = map[string]int{
	"neon": 0, "carbon": 1, "argon": 2,
}

func orchestratorPlannerVariant(id string) (variantID, label string, ok bool) {
	if id == "gemini-pro-orchestrator" {
		return "carbon", "Carbon", true
	}
	suffix, hasPrefix := strings.CutPrefix(id, "gemini-pro-orchestrator-")
	if !hasPrefix || suffix == "" {
		return "", "", false
	}
	switch strings.ToLower(suffix) {
	case "neon":
		return "neon", "Neon", true
	case "carbon":
		return "carbon", "Carbon", true
	case "argon":
		return "argon", "Argon", true
	default:
		low := strings.ToLower(suffix)
		return low, strings.ToUpper(low[:1]) + low[1:], true
	}
}

func sortPlanners(choices []domain.OptionChoice) {
	rank := func(id string) int {
		if r, ok := plannerRank[id]; ok {
			return r
		}
		return 100
	}
	sort.SliceStable(choices, func(i, j int) bool {
		return rank(choices[i].ID) < rank(choices[j].ID)
	})
}

// sortEfforts orders tiers low→high; `agy models` lists them high-first.
func sortEfforts(choices []domain.OptionChoice) {
	sort.SliceStable(choices, func(i, j int) bool {
		return effortRank[choices[i].ID] < effortRank[choices[j].ID]
	})
}

func buildOrchestratorExecutorChoices(families map[string]*family) []domain.OptionChoice {
	candidates := []struct {
		familyID string
		id       string
		label    string
		isDef    bool
	}{
		{"gemini-4-hydrogen", "hydrogen", "Hydrogen", true},
		{"gemini-helium", "helium", "Helium", false},
		{"gemini-4-neon", "neon", "Neon", false},
		{"claude-sonnet-5-5", "sonnet", "Sonnet 5.5", false},
	}
	var out []domain.OptionChoice
	for _, c := range candidates {
		if _, ok := families[c.familyID]; ok {
			out = append(out, domain.OptionChoice{ID: c.id, Label: c.label, Default: c.isDef})
		}
	}
	if len(out) == 0 {
		out = []domain.OptionChoice{
			{ID: "hydrogen", Label: "Hydrogen", Default: true},
			{ID: "helium", Label: "Helium"},
		}
	}
	return out
}

// ResolveOrchestratorExecutorSlug maps a short executor choice (hydrogen/helium/neon/sonnet)
// or concrete slug to the Antigravity model slug written to settings/config.
func ResolveOrchestratorExecutorSlug(options domain.ModelOptions) string {
	execChoice := strings.ToLower(strings.TrimSpace(options.String(domain.OptionExecutorModel)))
	switch execChoice {
	case "":
		return ""
	case "hydrogen":
		return "gemini-4-hydrogen-medium"
	case "helium":
		return "gemini-helium-medium"
	case "neon":
		return "gemini-4-neon-medium"
	case "sonnet":
		return "claude-sonnet-5-5-medium"
	default:
		return execChoice
	}
}

// ResolveOrchestratorPlannerSlug maps an Orchestrator selection + planner option to the
// underlying planner model slug.
func ResolveOrchestratorPlannerSlug(model string, options domain.ModelOptions) string {
	resolved, ok := ResolveOrchestratorModel(model, options)
	if !ok {
		return ""
	}
	effort := strings.ToLower(strings.TrimSpace(options.String(domain.OptionEffort)))
	tier := "high"
	switch effort {
	case "low", "medium", "high", "xhigh":
		tier = effort
	}
	switch resolved {
	case "gemini-pro-orchestrator-neon":
		return "gemini-4-neon-" + tier
	case "gemini-pro-orchestrator-argon":
		return "gemini-4-argon-" + tier
	case "gemini-pro-orchestrator-opus":
		if tier == "xhigh" {
			tier = "high"
		}
		return "claude-opus-5-5-" + tier
	default:
		if tier == "xhigh" {
			tier = "high"
		}
		return "gemini-4-carbon-" + tier
	}
}

// ResolveOrchestratorModel translates a consolidated `gemini-pro-orchestrator` selection
// and plannerModel option back to the concrete ACP model slug (`-neon`, bare Carbon, `-argon`).
func ResolveOrchestratorModel(model string, options domain.ModelOptions) (string, bool) {
	trimmed := strings.TrimSpace(model)
	if trimmed != "gemini-pro-orchestrator" && !strings.HasPrefix(trimmed, "gemini-pro-orchestrator-") {
		return "", false
	}
	planner := strings.ToLower(strings.TrimSpace(options.String(domain.OptionPlannerModel)))
	switch planner {
	case "":
		return trimmed, true
	case "carbon":
		return "gemini-pro-orchestrator", true
	case "neon":
		return "gemini-pro-orchestrator-neon", true
	case "argon":
		return "gemini-pro-orchestrator-argon", true
	default:
		return "gemini-pro-orchestrator-" + planner, true
	}
}

// SplitModelSelection separates the base model id from its effort tier.
//
// agy carries the tier in two places — fused into listed ids
// (`gemini-3.7-flash-high`) and as a `--effort` flag — so a selection may hold
// it in either, and tiered families reject a bare `--model`. Every tiered model
// in the catalog advertises a default choice, so a UI-driven selection always
// supplies one; nothing is inferred from the id here.
func SplitModelSelection(model string, options domain.ModelOptions) (string, string) {
	if resolved, ok := ResolveOrchestratorModel(model, options); ok {
		return resolved, ""
	}
	base, suffixEffort, _ := splitEffort(model)

	if effort := options.String(domain.OptionEffort); effort != "" {
		return base, effort
	}
	return base, suffixEffort
}

func splitEffort(id string) (base, effort, label string) {
	for _, candidate := range effortSuffixes {
		if strings.HasSuffix(id, candidate.suffix) {
			return strings.TrimSuffix(id, candidate.suffix), candidate.id, candidate.label
		}
	}
	return id, "", ""
}

var effortParenTerms = []string{
	"(low)", "(medium)", "(high)", "(xhigh)", "(extra high)", "(max)", "(ultra)", "(thinking)",
}

func baseDisplayName(display string) string {
	idx := strings.Index(display, " (")
	if idx > 0 {
		paren := strings.ToLower(strings.TrimSpace(display[idx:]))
		for _, term := range effortParenTerms {
			if strings.HasPrefix(paren, term) {
				return strings.TrimSpace(display[:idx])
			}
		}
	}
	return display
}

func ensureDefault(choices []domain.OptionChoice) {
	for _, choice := range choices {
		if choice.Default {
			return
		}
	}
	choices[0].Default = true
}

func defaultChoice(choices []domain.OptionChoice) string {
	for _, choice := range choices {
		if choice.Default {
			return choice.ID
		}
	}
	return ""
}

const accountModelsTTL = 10 * time.Minute

type cachedAccountModels struct {
	Models    []domain.Model `json:"models"`
	FetchedAt int64          `json:"fetchedAt,omitempty"`
	Email     string         `json:"email,omitempty"`
	Version   int            `json:"version,omitempty"`
}

const accountModelsCacheVersion = 2

func cacheEntryUsable(key string, entry cachedAccountModels) bool {
	if len(entry.Models) == 0 {
		return false
	}
	return strings.HasPrefix(key, "api:") || entry.Version >= accountModelsCacheVersion
}

func cacheEntryMatchesIdentity(entry cachedAccountModels, identity string) bool {
	return strings.EqualFold(strings.TrimSpace(entry.Email), strings.TrimSpace(identity))
}

var (
	accountModelsMu       sync.Mutex
	accountModelsCache    = make(map[string]cachedAccountModels)
	accountModelsFilePath string
)

func InitAccountModelsCache(path string) {
	accountModelsMu.Lock()
	defer accountModelsMu.Unlock()
	accountModelsFilePath = path
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || raw == nil {
		return
	}
	loaded := make(map[string]cachedAccountModels, len(raw))
	for k, v := range raw {
		var entry cachedAccountModels
		if json.Unmarshal(v, &entry) == nil && cacheEntryUsable(k, entry) {
			loaded[k] = entry
		}
	}
	if len(loaded) > 0 {
		accountModelsCache = loaded
	}
}

func accountCacheKey(accountID, authMode string) string {
	normID := domain.NormalizeAccount(accountID)
	if authMode == "api_key" {
		return "api:" + normID
	}
	return normID
}

// CachedAccountModels returns cached models for the given account without triggering a CLI query.
func CachedAccountModels(accountID, authMode string) []domain.Model {
	cacheKey := accountCacheKey(accountID, authMode)
	accountModelsMu.Lock()
	defer accountModelsMu.Unlock()
	if cached, ok := accountModelsCache[cacheKey]; ok && len(cached.Models) > 0 {
		out := make([]domain.Model, len(cached.Models))
		copy(out, cached.Models)
		return out
	}
	return nil
}

// IsAccountModelsFresh reports whether cached models for the account are still within TTL.
func IsAccountModelsFresh(accountID, authMode string) bool {
	cacheKey := accountCacheKey(accountID, authMode)
	accountModelsMu.Lock()
	defer accountModelsMu.Unlock()
	cached, ok := accountModelsCache[cacheKey]
	return ok && len(cached.Models) > 0 && cached.FetchedAt > 0 && time.Since(time.UnixMilli(cached.FetchedAt)) < accountModelsTTL
}

func saveAccountModelsLocked() {
	if accountModelsFilePath == "" {
		return
	}
	data, err := json.Marshal(accountModelsCache)
	if err != nil {
		return
	}
	dir := filepath.Dir(accountModelsFilePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".account-models-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return
	}
	if err := tmp.Close(); err != nil {
		return
	}
	for attempt := 0; attempt < 3; attempt++ {
		if err := os.Rename(tmpName, accountModelsFilePath); err == nil {
			cleanup = false
			return
		}
		time.Sleep(time.Duration(attempt+1) * 15 * time.Millisecond)
	}
}

// FetchAccountModels retrieves available models for a specific Antigravity account,
// refreshing from the CLI/API when the cached entry is missing or older than accountModelsTTL.
func FetchAccountModels(ctx context.Context, binary string, accountID, authMode, apiKey string, geminiDir ...string) ([]domain.Model, error) {
	return FetchAccountModelsFresh(ctx, binary, accountID, authMode, apiKey, false, geminiDir...)
}

func FetchAccountModelsFresh(ctx context.Context, binary string, accountID, authMode, apiKey string, force bool, geminiDir ...string) ([]domain.Model, error) {
	normID := domain.NormalizeAccount(accountID)
	cacheKey := accountCacheKey(normID, authMode)
	isAPIKey := authMode == "api_key" && strings.TrimSpace(apiKey) != ""
	if strings.TrimSpace(binary) == "" {
		binary = "agy"
	}

	dir := ""
	if len(geminiDir) > 0 {
		dir = geminiDir[0]
	}
	dir = ResolveAccountGeminiDir(normID, dir)

	identity := ""
	if !isAPIKey {
		if dir == "" {
			return nil, ErrNoCredentials
		}
		email, err := EnsureAccountCredentials(normID, dir)
		if err != nil {
			return nil, err
		}
		identity = email
	}

	var stale []domain.Model
	accountModelsMu.Lock()
	if cached, ok := accountModelsCache[cacheKey]; ok && cacheEntryUsable(cacheKey, cached) && (isAPIKey || cacheEntryMatchesIdentity(cached, identity)) {
		stale = cached.Models
		if !force && cached.FetchedAt > 0 && time.Since(time.UnixMilli(cached.FetchedAt)) < accountModelsTTL {
			accountModelsMu.Unlock()
			return cached.Models, nil
		}
	}
	accountModelsMu.Unlock()

	var models []domain.Model
	var runErr error

	if isAPIKey {
		models, runErr = discoverModelsViaACP(ctx, binary, normID, authMode, apiKey, dir)
		if len(models) == 0 {
			res := provider.RunCommand(ctx, binary, []string{"models"}, cleanAntigravityCatalogEnv(apiKey, true), "")
			if res.Err == nil {
				if parsed := ParseModels(res.Stdout); len(parsed) > 0 {
					models, runErr = parsed, nil
				}
			} else if runErr == nil {
				runErr = res.Err
			}
		}
	} else {
		hasAuth, _ := AccountHasAuth(dir)
		if hasAuth {
			models, runErr = discoverModelsViaACP(ctx, binary, normID, authMode, apiKey, dir)
		} else {
			runErr = ErrNoCredentials
		}
		if len(models) == 0 && (hasAuth || identity != "") {
			if apiModels, apiErr := fetchModelsFromAPIWithBinary(ctx, binary, normID, dir); apiErr == nil && len(apiModels) > 0 {
				models, runErr = apiModels, nil
			} else if runErr == nil && apiErr != nil {
				runErr = apiErr
			}
		}
	}

	if len(models) > 0 {
		accountModelsMu.Lock()
		accountModelsCache[cacheKey] = cachedAccountModels{
			Models:    models,
			FetchedAt: time.Now().UnixMilli(),
			Email:     identity,
			Version:   accountModelsCacheVersion,
		}
		saveAccountModelsLocked()
		accountModelsMu.Unlock()
		return models, nil
	}

	if len(stale) > 0 {
		return stale, nil
	}
	if runErr != nil {
		return nil, runErr
	}
	return models, nil
}

func cleanAntigravityCatalogEnv(apiKey string, includeAPIKey bool) map[string]string {
	env := stripAmbientGeminiEnv(shell.BaseEnvironment(), nil)
	env = provider.Without(
		env,
		"GEMINI_API_KEY",
		"GOOGLE_API_KEY",
		"GOOGLE_GENERATIVE_AI_API_KEY",
		"ANTIGRAVITY_API_KEY",
		"GEMINI_HOME",
		"GEMINI_DIR",
		"GEMINI_CONFIG_DIR",
		"AGY_GEMINI_DIR",
		"ANTIGRAVITY_GEMINI_DIR",
		"JETSKI_APP_DATA_DIR",
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE",
		"AGY_ACCOUNT",
	)
	if includeAPIKey && apiKey != "" {
		env["GEMINI_API_KEY"] = apiKey
	}
	return env
}

func isolatedACPLaunchSpec(normID, authMode, apiKey, geminiDir string) ([]string, map[string]string) {
	isAPIKey := authMode == "api_key" && strings.TrimSpace(apiKey) != ""
	env := cleanAntigravityCatalogEnv(apiKey, isAPIKey)
	args := applyAccountIsolation([]string{"acp", "--stdio"}, env, ResolveAccountGeminiDir(normID, geminiDir))
	return args, env
}

func discoverModelsViaACP(ctx context.Context, binary, normID, authMode, apiKey, geminiDir string) ([]domain.Model, error) {
	isAPIKey := authMode == "api_key" && strings.TrimSpace(apiKey) != ""
	args, env := isolatedACPLaunchSpec(normID, authMode, apiKey, geminiDir)
	if _, ok := shell.LookPath(binary, env); !ok {
		return nil, fmt.Errorf("%w: %s", process.ErrNotFound, binary)
	}

	cwd := os.TempDir()
	acpCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	proc, err := process.Start(acpCtx, process.Spec{
		Command:       binary,
		Args:          args,
		Cwd:           cwd,
		Env:           env,
		KillTree:      true,
		DieWithParent: true,
	})
	if err != nil {
		return nil, err
	}
	conn := jsonrpc.NewConn(proc.Stdout(), proc.Stdin(), nil)
	defer func() {
		conn.Close(nil)
		_ = proc.Shutdown(1 * time.Second)
	}()

	var initRes initializeResult
	if err := conn.Call(acpCtx, "initialize", initializeParams{
		ProtocolVersion: 1,
		ClientCapabilities: acpClientCapabilities{
			Fs: acpClientFsCaps{ReadTextFile: false, WriteTextFile: false},
		},
		ClientInfo: acpClientInfo{Name: "orchestrator-catalog", Version: "0.1.0"},
	}, &initRes); err != nil {
		return nil, err
	}

	// Never call authenticate(oauth-personal) in background probes: it launches an
	// interactive browser flow if a refresh token was revoked, whereas session/new
	// silently refreshes valid stored OAuth tokens and fails fast if unauthenticated.
	if isAPIKey && len(initRes.AuthMethods) > 0 && !initRes.Authenticated {
		methodID := pickAuthMethod(initRes.AuthMethods, "gemini-api-key")
		if err := conn.Call(acpCtx, "authenticate", authenticateParams{MethodID: methodID}, nil); err != nil {
			return nil, err
		}
	}

	var sessRes sessionNewResult
	if err := conn.Call(acpCtx, "session/new", sessionNewParams{
		Cwd:        cwd,
		MCPServers: []any{},
	}, &sessRes); err != nil {
		return nil, err
	}
	return ParseACPModels(sessRes.Models, sessRes.ConfigOptions), nil
}

// InvalidateAccountModels clears the model cache for an account (or all if accountID is empty).
func InvalidateAccountModels(accountID string) {
	accountModelsMu.Lock()
	defer accountModelsMu.Unlock()
	if accountID == "" {
		accountModelsCache = make(map[string]cachedAccountModels)
	} else {
		delete(accountModelsCache, domain.NormalizeAccount(accountID))
		delete(accountModelsCache, "api:"+domain.NormalizeAccount(accountID))
	}
	saveAccountModelsLocked()
}
