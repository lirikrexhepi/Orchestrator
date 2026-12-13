package bots

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// TriggerConfig holds structured JSON config stored in bot_triggers.config_json.
type TriggerConfig struct {
	// cron: e.g. "0 8 * * 1-5" or "@hourly"
	Cron string `json:"cron,omitempty"`
	// interval / poll interval in minutes (used by interval, falacy_board, shell_check, file_watch)
	IntervalMinutes int `json:"intervalMinutes,omitempty"`
	// falacy_board
	BoardName   string `json:"boardName,omitempty"`
	BoardID     string `json:"boardId,omitempty"`
	FalacyURL   string `json:"falacyUrl,omitempty"`
	SecretKey   string `json:"secretKey,omitempty"` // default "FALACY_API_KEY"
	// shell_check
	Command       string `json:"command,omitempty"`
	Cwd           string `json:"cwd,omitempty"`
	FireOnNonZero bool   `json:"fireOnNonZero,omitempty"`
	// file_watch
	WatchDir string `json:"watchDir,omitempty"`
	// smart_idle
	MinIdleScore    float64 `json:"minIdleScore,omitempty"`
	CooldownMinutes int     `json:"cooldownMinutes,omitempty"`
	// optional prompt appended when this specific routine fires
	Prompt string `json:"prompt,omitempty"`
}

func ParseTriggerConfig(raw string) TriggerConfig {
	var cfg TriggerConfig
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg
}

type TriggerEvalResult struct {
	Fired       bool
	NewHash     string
	DeltaPrompt string
	NextRunAt   *time.Time
}

// EvaluateTrigger runs a zero-token deterministic check for trig.
// When Fired == false, zero LLM tokens are spent.
func EvaluateTrigger(
	ctx context.Context,
	trig BotTrigger,
	bot Bot,
	now time.Time,
	isBoot bool,
	idleScore float64,
	vault *SecretVault,
	httpClient *http.Client,
) (TriggerEvalResult, error) {
	cfg := ParseTriggerConfig(trig.ConfigJSON)

	switch trig.Kind {
	case "on_boot":
		if !isBoot {
			return TriggerEvalResult{}, nil
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
		}, nil

	case "cron":
		expr, err := ParseCron(cfg.Cron)
		if err != nil {
			return TriggerEvalResult{}, err
		}
		if trig.NextRunAt == nil {
			if next, ok := expr.NextAfter(now); ok {
				return TriggerEvalResult{NextRunAt: &next}, nil
			}
			return TriggerEvalResult{}, nil
		}
		if now.Before(*trig.NextRunAt) {
			return TriggerEvalResult{NextRunAt: trig.NextRunAt}, nil
		}
		var nextPtr *time.Time
		if next, ok := expr.NextAfter(now); ok {
			nextPtr = &next
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
			NextRunAt:   nextPtr,
		}, nil

	case "interval":
		mins := cfg.IntervalMinutes
		if mins <= 0 {
			mins = 60
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(mins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(mins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(mins) * time.Minute)
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
			NextRunAt:   &next,
		}, nil

	case "smart_idle":
		minScore := cfg.MinIdleScore
		if minScore <= 0 {
			minScore = 0.65
		}
		cooldown := cfg.CooldownMinutes
		if cooldown <= 0 {
			cooldown = 120
		}
		if idleScore < minScore {
			return TriggerEvalResult{}, nil
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(cooldown)*time.Minute {
			return TriggerEvalResult{}, nil
		}
		return TriggerEvalResult{
			Fired:       true,
			DeltaPrompt: cfg.Prompt,
		}, nil

	case "falacy_board":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 15
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		hash, summary, err := pollFalacyBoard(ctx, cfg, vault, httpClient)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		// Seed initial state without burning a turn if there's nothing new, or fire if items exist and hash changed.
		if hash == "" || hash == trig.LastStateHash {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if summary != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += summary
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil

	case "shell_check":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 15
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		workDir := strings.TrimSpace(cfg.Cwd)
		if workDir == "" {
			workDir = bot.Cwd
		}
		hash, out, exitCode, err := runShellCheck(ctx, cfg.Command, workDir)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		shouldFire := false
		if cfg.FireOnNonZero {
			shouldFire = exitCode != 0 && hash != trig.LastStateHash
		} else {
			shouldFire = exitCode == 0 && strings.TrimSpace(out) != "" && hash != trig.LastStateHash
		}
		if !shouldFire {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if out != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += "Shell trigger output:\n" + out
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil

	case "file_watch":
		pollMins := cfg.IntervalMinutes
		if pollMins <= 0 {
			pollMins = 5
		}
		if trig.LastCheckedAt != nil && now.Sub(*trig.LastCheckedAt) < time.Duration(pollMins)*time.Minute {
			next := trig.LastCheckedAt.Add(time.Duration(pollMins) * time.Minute)
			return TriggerEvalResult{NextRunAt: &next}, nil
		}
		next := now.Add(time.Duration(pollMins) * time.Minute)
		dir := strings.TrimSpace(cfg.WatchDir)
		if dir == "" {
			dir = bot.Cwd
		}
		hash, listing, err := scanWatchDir(dir)
		if err != nil {
			return TriggerEvalResult{NextRunAt: &next}, err
		}
		if trig.LastStateHash == "" {
			// Record baseline snapshot on first scan so existing files don't spam a trigger.
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		if hash == trig.LastStateHash {
			return TriggerEvalResult{NewHash: hash, NextRunAt: &next}, nil
		}
		prompt := strings.TrimSpace(cfg.Prompt)
		if listing != "" {
			if prompt != "" {
				prompt += "\n\n"
			}
			prompt += "Watched folder changed (" + dir + "):\n" + listing
		}
		return TriggerEvalResult{
			Fired:       true,
			NewHash:     hash,
			DeltaPrompt: prompt,
			NextRunAt:   &next,
		}, nil
	}

	return TriggerEvalResult{}, nil
}

func pollFalacyBoard(ctx context.Context, cfg TriggerConfig, vault *SecretVault, client *http.Client) (hash string, summary string, err error) {
	secretName := strings.TrimSpace(cfg.SecretKey)
	if secretName == "" {
		secretName = "FALACY_API_KEY"
	}
	apiKey := ""
	if vault != nil {
		apiKey, _ = vault.Get(secretName)
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv(secretName))
	}
	if apiKey == "" {
		return "", "", fmt.Errorf("missing secret %s for falacy_board trigger", secretName)
	}

	endpoint := strings.TrimSpace(cfg.FalacyURL)
	if endpoint == "" {
		endpoint = "https://falacy.xyz/api/mcp"
	}
	args := map[string]any{}
	if strings.TrimSpace(cfg.BoardID) != "" {
		args["board_id"] = strings.TrimSpace(cfg.BoardID)
	} else if strings.TrimSpace(cfg.BoardName) != "" {
		args["board_name"] = strings.TrimSpace(cfg.BoardName)
	}
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "get_items",
			"arguments": args,
		},
	})

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("falacy MCP HTTP %d", resp.StatusCode)
	}

	var rpc struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &rpc); err != nil {
		return "", "", err
	}
	if rpc.Error != nil {
		return "", "", fmt.Errorf("falacy MCP: %s", rpc.Error.Message)
	}
	if len(rpc.Result.Content) == 0 {
		return "", "", nil
	}

	var parsed struct {
		Items []struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			Content   string `json:"content"`
			Archived  bool   `json:"archived"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &parsed); err != nil {
		return "", "", err
	}

	var active []string
	var lines []string
	for _, it := range parsed.Items {
		if it.Archived {
			continue
		}
		stamp := it.UpdatedAt
		if stamp == "" {
			stamp = it.CreatedAt
		}
		active = append(active, it.ID+"@"+stamp)
		snippet := strings.TrimSpace(it.Title)
		if snippet == "" {
			snippet = strings.TrimSpace(it.Content)
		}
		if len(snippet) > 140 {
			snippet = snippet[:140] + "…"
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s", it.ID, snippet))
	}
	if len(active) == 0 {
		return "", "", nil
	}
	sort.Strings(active)
	sum := sha256.Sum256([]byte(strings.Join(active, "\n")))
	boardLabel := cfg.BoardName
	if boardLabel == "" {
		boardLabel = cfg.BoardID
	}
	return hex.EncodeToString(sum[:16]), fmt.Sprintf("Falacy board %q updated (%d active items):\n%s", boardLabel, len(lines), strings.Join(lines, "\n")), nil
}

func runShellCheck(ctx context.Context, command, cwd string) (hash, output string, exitCode int, err error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", "", 0, fmt.Errorf("shell_check command is empty")
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", command)
	}
	hideWindow(cmd)
	if cwd != "" {
		cmd.Dir = cwd
	}
	outBytes, runErr := cmd.CombinedOutput()
	if len(outBytes) > 64*1024 {
		outBytes = outBytes[:64*1024]
	}
	output = strings.TrimSpace(string(outBytes))
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return "", output, -1, runErr
		}
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s", exitCode, output)))
	return hex.EncodeToString(sum[:16]), output, exitCode, nil
}

func scanWatchDir(dir string) (hash, listing string, err error) {
	if strings.TrimSpace(dir) == "" {
		return "", "", fmt.Errorf("watchDir is empty")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	var records []string
	var names []string
	for i, e := range entries {
		if i >= 500 {
			break
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil {
			continue
		}
		records = append(records, fmt.Sprintf("%s|%d|%d", e.Name(), info.Size(), info.ModTime().Unix()))
		names = append(names, filepath.Join(dir, e.Name()))
	}
	sort.Strings(records)
	sort.Strings(names)
	sum := sha256.Sum256([]byte(strings.Join(records, "\n")))
	if len(names) > 25 {
		names = append(names[:25], fmt.Sprintf("... (%d more)", len(names)-25))
	}
	return hex.EncodeToString(sum[:16]), strings.Join(names, "\n"), nil
}
