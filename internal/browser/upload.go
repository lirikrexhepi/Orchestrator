package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxUploadFiles = 32

// UploadOptions configures Manager.UploadFiles.
type UploadOptions struct {
	Ref      string          `json:"ref,omitempty"`
	Selector string          `json:"selector,omitempty"`
	Locator  *LocatorOptions `json:"locator,omitempty"`
	Paths    []string        `json:"paths"`
}

// UploadResult reports the uploaded file names and resolved count.
type UploadResult struct {
	TabID string   `json:"tabId"`
	Files []string `json:"files"`
	Count int      `json:"count"`
}

// ResolveWorkspaceUploadPaths verifies that every upload path resolves to a regular file
// contained inside workspaceRoot (rejecting parent traversal and escaping symlinks).
func ResolveWorkspaceUploadPaths(workspaceRoot string, rawPaths []string) ([]string, error) {
	if len(rawPaths) == 0 {
		return nil, fmt.Errorf("at least one file path is required")
	}
	if len(rawPaths) > maxUploadFiles {
		return nil, fmt.Errorf("maximum %d files per upload", maxUploadFiles)
	}

	rootTrim := strings.TrimSpace(workspaceRoot)
	var canonicalRoot string
	if rootTrim != "" {
		absRoot, err := filepath.Abs(rootTrim)
		if err != nil {
			return nil, fmt.Errorf("invalid workspace root: %w", err)
		}
		realRoot, err := filepath.EvalSymlinks(absRoot)
		if err != nil {
			return nil, fmt.Errorf("workspace root unavailable: %w", err)
		}
		info, err := os.Stat(realRoot)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("workspace root is not a directory")
		}
		canonicalRoot = realRoot
	}

	resolved := make([]string, 0, len(rawPaths))
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		p := strings.TrimSpace(raw)
		if p == "" || strings.ContainsRune(p, 0) {
			return nil, fmt.Errorf("invalid empty file path")
		}

		var candidate string
		if canonicalRoot != "" {
			if filepath.IsAbs(p) {
				candidate = p
			} else {
				candidate = filepath.Join(canonicalRoot, p)
			}
		} else {
			if !filepath.IsAbs(p) {
				return nil, fmt.Errorf("workspace root unavailable for relative upload path %q", p)
			}
			candidate = p
		}

		realFile, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return nil, fmt.Errorf("upload file not found %q: %w", raw, err)
		}
		if canonicalRoot != "" {
			rel, err := filepath.Rel(canonicalRoot, realFile)
			if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				return nil, fmt.Errorf("upload path %q escapes workspace root", raw)
			}
		}
		info, err := os.Stat(realFile)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("upload path %q is not a regular file", raw)
		}
		if _, dup := seen[realFile]; dup {
			return nil, fmt.Errorf("duplicate upload file %q", raw)
		}
		seen[realFile] = struct{}{}
		resolved = append(resolved, realFile)
	}
	return resolved, nil
}

// UploadFiles sets workspace-validated files onto a target <input type="file"> element via CDP.
func (m *Manager) UploadFiles(ctx context.Context, id, workspaceRoot string, opts UploadOptions) (UploadResult, error) {
	t, cdp, err := m.tabCaller(id)
	if err != nil {
		return UploadResult{}, err
	}
	if opts.Ref == "" && opts.Selector == "" && opts.Locator == nil {
		return UploadResult{}, fmt.Errorf("upload requires ref, selector, or locator")
	}

	absFiles, err := ResolveWorkspaceUploadPaths(workspaceRoot, opts.Paths)
	if err != nil {
		return UploadResult{}, err
	}

	spec := resolvedTargetSpec{Ref: opts.Ref, Selector: opts.Selector, Locator: opts.Locator}
	specJSON, _ := json.Marshal(spec)
	expr := fmt.Sprintf(`(() => {
		%s
		const el = pickBestMatch(findAllMatches(%s));
		if (!el) return null;
		if (el.tagName.toLowerCase() !== 'input' || (el.getAttribute('type') || '').toLowerCase() !== 'file') {
			throw new Error('target element is not an <input type="file">');
		}
		if (el.disabled) {
			throw new Error('file input is disabled');
		}
		return el;
	})()`, locatorHelpersJS, string(specJSON))

	var evalRes struct {
		Result struct {
			Type        string `json:"type"`
			Subtype     string `json:"subtype"`
			ObjectID    string `json:"objectId"`
			Description string `json:"description"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}

	if err := cdp.Call(ctx, t.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": false,
	}, &evalRes); err != nil {
		return UploadResult{}, err
	}
	if evalRes.ExceptionDetails != nil {
		msg := strings.TrimSpace(evalRes.ExceptionDetails.Exception.Description)
		if msg == "" {
			msg = strings.TrimSpace(evalRes.ExceptionDetails.Text)
		}
		if msg == "" {
			msg = "failed to resolve file input"
		}
		return UploadResult{}, fmt.Errorf("%s", msg)
	}
	if evalRes.Result.ObjectID == "" {
		return UploadResult{}, fmt.Errorf("file input element not found")
	}
	defer func() {
		_ = cdp.Call(context.Background(), t.sessionID, "Runtime.releaseObject", map[string]any{
			"objectId": evalRes.Result.ObjectID,
		}, nil)
	}()

	_ = cdp.Call(ctx, t.sessionID, "DOM.enable", nil, nil)
	_ = cdp.Call(ctx, t.sessionID, "DOM.getDocument", map[string]any{"depth": 0}, nil)

	var reqNode struct {
		NodeID int `json:"nodeId"`
	}
	if err := cdp.Call(ctx, t.sessionID, "DOM.requestNode", map[string]any{
		"objectId": evalRes.Result.ObjectID,
	}, &reqNode); err != nil {
		return UploadResult{}, fmt.Errorf("DOM.requestNode failed: %w", err)
	}
	if reqNode.NodeID == 0 {
		return UploadResult{}, fmt.Errorf("could not resolve DOM node for file input")
	}

	if err := cdp.Call(ctx, t.sessionID, "DOM.setFileInputFiles", map[string]any{
		"nodeId": reqNode.NodeID,
		"files":  absFiles,
	}, nil); err != nil {
		return UploadResult{}, fmt.Errorf("DOM.setFileInputFiles failed: %w", err)
	}

	names := make([]string, len(absFiles))
	for i, f := range absFiles {
		names[i] = filepath.Base(f)
	}
	m.broadcastAgentAction(t, AgentAction{
		Kind:  "type",
		Label: fmt.Sprintf("Upload %d file(s)", len(names)),
	})

	return UploadResult{
		TabID: id,
		Files: names,
		Count: len(names),
	}, nil
}
