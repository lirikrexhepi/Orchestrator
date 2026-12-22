package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	MaxImageBytes int64 = 25 << 20
	MaxVideoBytes int64 = 100 << 20
	MaxMediaItems       = 12
)

type MediaFile struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

type ShowMediaRequest struct {
	Files   []MediaFile `json:"files"`
	Caption string      `json:"caption,omitempty"`
}

type ShowMediaItem struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

type ShowMediaResult struct {
	Items   []ShowMediaItem `json:"items"`
	Caption string          `json:"caption,omitempty"`
}

type MediaBackend interface {
	ShowMedia(ctx context.Context, callerThreadID string, req ShowMediaRequest) (ShowMediaResult, error)
}

var showMediaTool = Tool{
	Name:        "show_media",
	Description: "Attach local image/video inline in chat.",
	InputSchema: ToolInputSchema{
		Type: "object",
		Properties: map[string]PropertySchema{
			"path":    {Type: "string"},
			"paths":   {Type: "array", Items: &PropertySchema{Type: "string"}},
			"caption": {Type: "string"},
		},
	},
}

func classifyMediaExtension(ext string) (kind string, mimeType string, ok bool) {
	switch strings.ToLower(ext) {
	case ".png":
		return "image", "image/png", true
	case ".jpg", ".jpeg":
		return "image", "image/jpeg", true
	case ".gif":
		return "image", "image/gif", true
	case ".webp":
		return "image", "image/webp", true
	case ".mp4":
		return "video", "video/mp4", true
	case ".webm":
		return "video", "video/webm", true
	case ".mov":
		return "video", "video/quicktime", true
	default:
		return "", "", false
	}
}

func ValidateMediaFile(rawPath, cwd string) (MediaFile, error) {
	return ValidateMediaFileWithLimits(rawPath, cwd, MaxImageBytes, MaxVideoBytes)
}

func ValidateMediaFileWithLimits(rawPath, cwd string, maxImageBytes, maxVideoBytes int64) (MediaFile, error) {
	cleaned := strings.TrimSpace(rawPath)
	if cleaned == "" {
		return MediaFile{}, fmt.Errorf("media path is required")
	}
	if !filepath.IsAbs(cleaned) {
		base := strings.TrimSpace(cwd)
		if base == "" {
			return MediaFile{}, fmt.Errorf("relative media path %q requires a workspace cwd", rawPath)
		}
		cleaned = filepath.Join(base, cleaned)
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return MediaFile{}, fmt.Errorf("invalid media path %q: %w", rawPath, err)
	}
	abs = filepath.Clean(abs)
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return MediaFile{}, fmt.Errorf("media file %q not found: %w", rawPath, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return MediaFile{}, fmt.Errorf("media file %q unavailable: %w", rawPath, err)
	}
	if info.IsDir() {
		return MediaFile{}, fmt.Errorf("media path %q is a directory", rawPath)
	}
	if !info.Mode().IsRegular() {
		return MediaFile{}, fmt.Errorf("media path %q is not a regular file", rawPath)
	}
	kind, mimeType, ok := classifyMediaExtension(filepath.Ext(resolved))
	if !ok {
		return MediaFile{}, fmt.Errorf("unsupported media extension %q", filepath.Ext(resolved))
	}
	limit := maxImageBytes
	if kind == "video" {
		limit = maxVideoBytes
	}
	if limit > 0 && info.Size() > limit {
		return MediaFile{}, fmt.Errorf("media file %q exceeds %d-byte limit", filepath.Base(resolved), limit)
	}
	return MediaFile{
		Path:     resolved,
		Name:     filepath.Base(resolved),
		Kind:     kind,
		MimeType: mimeType,
		Size:     info.Size(),
	}, nil
}

func executeShowMedia(ctx context.Context, backend Backend, scope CallerScope, rawArgs json.RawMessage) CallToolResult {
	var args struct {
		Path    string   `json:"path"`
		Paths   []string `json:"paths"`
		Caption string   `json:"caption"`
	}
	if len(rawArgs) > 0 && string(rawArgs) != "null" {
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return toolError(fmt.Sprintf("invalid arguments: %v", err))
		}
	}
	rawPaths := make([]string, 0, 1+len(args.Paths))
	if p := strings.TrimSpace(args.Path); p != "" {
		rawPaths = append(rawPaths, p)
	}
	for _, p := range args.Paths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			rawPaths = append(rawPaths, trimmed)
		}
	}
	if len(rawPaths) == 0 {
		return toolError("path or paths is required")
	}
	if len(rawPaths) > MaxMediaItems {
		return toolError(fmt.Sprintf("at most %d media files may be attached per call", MaxMediaItems))
	}
	files := make([]MediaFile, 0, len(rawPaths))
	for _, p := range rawPaths {
		f, err := ValidateMediaFile(p, scope.Cwd)
		if err != nil {
			return toolError(err.Error())
		}
		files = append(files, f)
	}
	mb, ok := backend.(MediaBackend)
	if !ok {
		return toolError("media attachments are not supported")
	}
	res, err := mb.ShowMedia(ctx, scope.ThreadID, ShowMediaRequest{
		Files:   files,
		Caption: strings.TrimSpace(args.Caption),
	})
	if err != nil {
		return toolError(err.Error())
	}
	return toolSuccess(res)
}
