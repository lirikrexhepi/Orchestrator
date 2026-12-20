package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Default protobuf enum mappings verified live from Antigravity's
// `v1internal:fetchAvailableModels` API for fallback when the live map hasn't
// been refreshed yet in this process.
var defaultModelEnums = map[string]string{
	"gemini-4-hydrogen-high":   "MODEL_PLACEHOLDER_M525",
	"gemini-4-hydrogen-medium": "MODEL_PLACEHOLDER_M526",
	"gemini-4-hydrogen-low":    "MODEL_PLACEHOLDER_M527",
	"gemini-4-hydrogen-xhigh":  "MODEL_PLACEHOLDER_M528",
	"gemini-4-neon-high":       "MODEL_PLACEHOLDER_M532",
	"gemini-4-neon-medium":     "MODEL_PLACEHOLDER_M533",
	"gemini-4-neon-low":        "MODEL_PLACEHOLDER_M534",
	"gemini-4-neon-xhigh":      "MODEL_PLACEHOLDER_M535",
	"gemini-4-carbon-high":     "MODEL_PLACEHOLDER_M427",
	"gemini-4-carbon-medium":   "MODEL_PLACEHOLDER_M437",
	"gemini-4-carbon-low":      "MODEL_PLACEHOLDER_M438",
	"gemini-helium-high":       "MODEL_PLACEHOLDER_M556",
	"gemini-helium-medium":     "MODEL_PLACEHOLDER_M557",
	"gemini-helium-low":        "MODEL_PLACEHOLDER_M558",
	"gemini-helium-xhigh":      "MODEL_PLACEHOLDER_M559",
	"claude-opus-5-5-low":      "MODEL_PLACEHOLDER_M400",
	"claude-opus-5-5-medium":   "MODEL_PLACEHOLDER_M401",
	"claude-opus-5-5-high":     "MODEL_PLACEHOLDER_M402",
	"claude-sonnet-5-5-low":    "MODEL_PLACEHOLDER_M403",
	"claude-sonnet-5-5-medium": "MODEL_PLACEHOLDER_M404",
	"claude-sonnet-5-5-high":   "MODEL_PLACEHOLDER_M405",
}

var (
	modelEnumMu  sync.RWMutex
	modelEnumMap = make(map[string]string)

	orchConfigMu    sync.Mutex
	orchConfigLocks = make(map[string]*sync.Mutex)
)

func lockForGeminiDir(dir string) *sync.Mutex {
	key := strings.ToLower(filepath.Clean(dir))
	orchConfigMu.Lock()
	defer orchConfigMu.Unlock()
	m, ok := orchConfigLocks[key]
	if !ok {
		m = &sync.Mutex{}
		orchConfigLocks[key] = m
	}
	return m
}

// RecordModelEnum stores a slug -> MODEL_PLACEHOLDER_* mapping observed from
// Antigravity's fetchAvailableModels API.
func RecordModelEnum(slug, enumVal string) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	enumVal = strings.TrimSpace(enumVal)
	if slug == "" || enumVal == "" {
		return
	}
	modelEnumMu.Lock()
	modelEnumMap[slug] = enumVal
	modelEnumMu.Unlock()
}

// LookupModelEnum returns the Antigravity protobuf enum string for slug.
func LookupModelEnum(slug string) string {
	key := strings.ToLower(strings.TrimSpace(slug))
	if key == "" {
		return ""
	}
	modelEnumMu.RLock()
	val := modelEnumMap[key]
	modelEnumMu.RUnlock()
	if val != "" {
		return val
	}
	return defaultModelEnums[key]
}

// SyncOrchestratorSettings atomically updates both Antigravity's desktop/shared
// config (`<geminiDir>/config/config.json` -> userSettings.orchestratorModel &
// userSettings.orchestratorExecutorModel) and ACP/CLI settings
// (`<geminiDir>/antigravity-acp/settings.json` -> orchestrator.planner &
// orchestrator.executor) while preserving every existing key untouched.
func SyncOrchestratorSettings(geminiDir, plannerSlug, executorSlug string) error {
	plannerSlug = strings.TrimSpace(plannerSlug)
	executorSlug = strings.TrimSpace(executorSlug)
	if plannerSlug == "" && executorSlug == "" {
		return nil
	}
	dir := strings.TrimSpace(geminiDir)
	if dir == "" {
		dir = DefaultGeminiDir()
	}
	if dir == "" {
		return nil
	}

	mu := lockForGeminiDir(dir)
	mu.Lock()
	defer mu.Unlock()

	if err := updateJSONFile(filepath.Join(dir, "config", "config.json"), func(root map[string]any) bool {
		us, _ := root["userSettings"].(map[string]any)
		if us == nil {
			us = make(map[string]any)
		}
		changed := false
		if pEnum := LookupModelEnum(plannerSlug); pEnum != "" && us["orchestratorModel"] != pEnum {
			us["orchestratorModel"] = pEnum
			changed = true
		}
		if eEnum := LookupModelEnum(executorSlug); eEnum != "" && us["orchestratorExecutorModel"] != eEnum {
			us["orchestratorExecutorModel"] = eEnum
			changed = true
		}
		if changed {
			root["userSettings"] = us
		}
		return changed
	}); err != nil {
		return err
	}

	return updateJSONFile(filepath.Join(AccountACPDir(dir), "settings.json"), func(root map[string]any) bool {
		orch, _ := root["orchestrator"].(map[string]any)
		if orch == nil {
			orch = make(map[string]any)
		}
		changed := false
		if plannerSlug != "" && orch["planner"] != plannerSlug {
			orch["planner"] = plannerSlug
			changed = true
		}
		if executorSlug != "" && orch["executor"] != executorSlug {
			orch["executor"] = executorSlug
			changed = true
		}
		if changed {
			root["orchestrator"] = orch
		}
		return changed
	})
}

func updateJSONFile(path string, mutate func(root map[string]any) bool) error {
	root := make(map[string]any)
	if data, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			// Refuse to clobber a malformed user config file.
			return err
		}
	}
	if root == nil {
		root = make(map[string]any)
	}
	if !mutate(root) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".orch-cfg-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(append(encoded, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Chmod(0o600)
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows fallback when target already exists or is briefly locked.
		if wErr := os.WriteFile(path, append(encoded, '\n'), 0o600); wErr != nil {
			return err
		}
		_ = os.Remove(tmpName)
	}
	cleanup = false
	return nil
}
