package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const maxArtifactTextBytes = 512 * 1024

type ArtifactEndpointInfo struct {
	BaseURL string `json:"baseUrl"`
	Token   string `json:"token"`
}

type ArtifactInfo struct {
	Kind     string `json:"kind"` // "markdown", "image", "video", "audio", "code", "pdf", "text"
	AbsPath  string `json:"absPath"`
	FileName string `json:"fileName"`
	Ext      string `json:"ext"`
	Size     int64  `json:"size"`
	MimeType string `json:"mimeType"`
	Language string `json:"language,omitempty"`
	MediaURL string `json:"mediaUrl"`
	Content  string `json:"content,omitempty"`
}

type artifactMediaServer struct {
	app      *App
	token    string
	baseURL  string
	listener net.Listener
	httpSrv  *http.Server
	mu       sync.RWMutex
}

func newArtifactMediaServer(app *App) *artifactMediaServer {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return &artifactMediaServer{
		app:   app,
		token: base64.RawURLEncoding.EncodeToString(b),
	}
}

func (s *artifactMediaServer) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.listener = ln
	port := ln.Addr().(*net.TCPAddr).Port
	s.baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)

	mux := http.NewServeMux()
	mux.HandleFunc("/media", s.handleMedia)
	s.httpSrv = &http.Server{Handler: mux}

	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return nil
}

func (s *artifactMediaServer) Close(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *artifactMediaServer) Endpoint() ArtifactEndpointInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return ArtifactEndpointInfo{BaseURL: s.baseURL, Token: s.token}
}

func (s *artifactMediaServer) MediaURL(absPath string) string {
	ep := s.Endpoint()
	if ep.BaseURL == "" {
		return ""
	}
	return fmt.Sprintf("%s/media?path=%s&token=%s", ep.BaseURL, url.QueryEscape(absPath), url.QueryEscape(ep.Token))
}

func (s *artifactMediaServer) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok := r.URL.Query().Get("token")
	if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	rawPath := r.URL.Query().Get("path")
	absPath, info, err := s.app.resolveSafeArtifactPath(rawPath, "")
	if err != nil || info.IsDir() {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	f, err := os.Open(absPath)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	defer f.Close()

	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(absPath))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(absPath), info.ModTime(), f)
}

func execCommandHidden(name string, args ...string) *exec.Cmd {
	return updateExec(context.Background(), name, args...)
}

func (a *App) ArtifactServerEndpoint() ArtifactEndpointInfo {
	if a.artifactSrv == nil {
		return ArtifactEndpointInfo{}
	}
	return a.artifactSrv.Endpoint()
}

var lineAnchorSuffix = regexp.MustCompile(`(?:#L\d+(?:-L?\d+)?|:\d+(?::\d+)?)$`)

func stripFileURIAndAnchor(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		if u, err := url.Parse(s); err == nil && strings.EqualFold(u.Scheme, "file") {
			p := u.Path
			if u.Host != "" && u.Host != "localhost" {
				p = `\\` + u.Host + p
			} else if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) && p[2] == ':' {
				p = p[1:]
			}
			s = filepath.FromSlash(p)
		}
	}
	s = lineAnchorSuffix.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func (a *App) allowedArtifactRoots(projectCwd string) []string {
	var roots []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			roots = append(roots, filepath.Clean(abs))
		}
	}

	add(projectCwd)
	if a != nil {
		add(a.resolveCwd(""))
		if a.projects != nil {
			for _, p := range a.projects.List() {
				add(p.Path)
			}
		}
		if a.workspaces != nil {
			for _, w := range a.workspaces.List() {
				add(w.Cwd)
			}
		}
	}
	add(os.TempDir())
	add(configRoot())

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, ".claude"))
		add(filepath.Join(home, ".gemini"))
		add(filepath.Join(home, ".codex"))
		add(filepath.Join(home, ".agents"))
		add(filepath.Join(home, ".config", "opencode"))
		add(filepath.Join(home, ".t3", "userdata"))
		for _, sub := range []string{"Projects", "Downloads", "Desktop", "Documents", "Pictures", "Videos"} {
			add(filepath.Join(home, sub))
		}
	}
	return roots
}

func pathWithinRoot(candidate, root string) bool {
	if candidate == "" || root == "" {
		return false
	}
	cClean := filepath.Clean(candidate)
	rClean := filepath.Clean(root)
	if runtime.GOOS == "windows" {
		cLow := strings.ToLower(cClean)
		rLow := strings.ToLower(rClean)
		if cLow == rLow {
			return true
		}
		if !strings.HasSuffix(rLow, string(filepath.Separator)) {
			rLow += string(filepath.Separator)
		}
		return strings.HasPrefix(cLow, rLow)
	}
	if cClean == rClean {
		return true
	}
	if !strings.HasSuffix(rClean, string(filepath.Separator)) {
		rClean += string(filepath.Separator)
	}
	return strings.HasPrefix(cClean, rClean)
}

func (a *App) resolveSafeArtifactPath(rawPath, projectCwd string) (string, os.FileInfo, error) {
	cleaned := stripFileURIAndAnchor(rawPath)
	if cleaned == "" {
		return "", nil, errors.New("artifact path is required")
	}
	if !filepath.IsAbs(cleaned) {
		base := strings.TrimSpace(projectCwd)
		if base == "" && a != nil {
			base = a.resolveCwd("")
		}
		if base == "" {
			return "", nil, errors.New("relative path requires an active project")
		}
		cleaned = filepath.Join(base, cleaned)
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", nil, err
	}
	abs = filepath.Clean(abs)

	allowed := false
	for _, root := range a.allowedArtifactRoots(projectCwd) {
		if pathWithinRoot(abs, root) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", nil, errors.New("path is outside allowed artifact directories")
	}

	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return "", nil, errors.New("path points to a directory, not a file")
	}
	return abs, info, nil
}

func classifyArtifact(ext string) (kind, language, mimeType string) {
	ext = strings.ToLower(ext)
	mimeType = mime.TypeByExtension(ext)
	switch ext {
	case ".md", ".markdown", ".mdx":
		return "markdown", "markdown", "text/markdown"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".avif":
		return "image", "", mimeType
	case ".mp4", ".webm", ".mov", ".mkv", ".avi":
		return "video", "", mimeType
	case ".mp3", ".wav", ".ogg", ".m4a", ".flac":
		return "audio", "", mimeType
	case ".pdf":
		return "pdf", "", "application/pdf"
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".go", ".py", ".rs", ".java", ".c", ".cpp", ".h", ".hpp",
		".cs", ".rb", ".php", ".sh", ".ps1", ".bat", ".sql", ".css", ".scss", ".html", ".json", ".yaml", ".yml", ".toml", ".xml":
		return "code", strings.TrimPrefix(ext, "."), mimeType
	default:
		return "text", "", mimeType
	}
}

func (a *App) ResolveArtifact(rawPath, projectCwd string) (ArtifactInfo, error) {
	abs, info, err := a.resolveSafeArtifactPath(rawPath, projectCwd)
	if err != nil {
		return ArtifactInfo{}, err
	}
	ext := strings.ToLower(filepath.Ext(abs))
	kind, lang, mimeType := classifyArtifact(ext)

	mediaURL := ""
	if a.artifactSrv != nil {
		mediaURL = a.artifactSrv.MediaURL(abs)
	}

	out := ArtifactInfo{
		Kind:     kind,
		AbsPath:  abs,
		FileName: filepath.Base(abs),
		Ext:      ext,
		Size:     info.Size(),
		MimeType: mimeType,
		Language: lang,
		MediaURL: mediaURL,
	}

	if kind == "markdown" || kind == "code" || kind == "text" {
		if f, err := os.Open(abs); err == nil {
			data, _ := io.ReadAll(io.LimitReader(f, maxArtifactTextBytes))
			_ = f.Close()
			out.Content = string(data)
		}
	}
	return out, nil
}

func (a *App) CopyImageToClipboard(source string) error {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" {
		return errors.New("image source is empty")
	}

	var rawBytes []byte
	if strings.HasPrefix(trimmed, "data:image/") {
		_, b64, ok := strings.Cut(trimmed, ",")
		if !ok {
			return errors.New("invalid data URL")
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return err
		}
		rawBytes = decoded
	} else {
		abs, _, err := a.resolveSafeArtifactPath(trimmed, "")
		if err != nil {
			return err
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		rawBytes = data
	}

	return copyImageBytesToClipboard(rawBytes)
}

func (a *App) RevealInExplorer(rawPath string) error {
	abs, _, err := a.resolveSafeArtifactPath(rawPath, "")
	if err != nil {
		return err
	}
	return openInFileExplorer(abs)
}

var _ = time.Second
