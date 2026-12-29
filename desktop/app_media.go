package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/domain"
	"composer/internal/mcp"
)

func newMediaID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *artifactMediaServer) RegisterShownMedia(id, absPath string) {
	if s == nil || id == "" || absPath == "" {
		return
	}
	s.mu.Lock()
	if s.shownMedia == nil {
		s.shownMedia = make(map[string]string)
	}
	s.shownMedia[id] = filepath.Clean(absPath)
	s.mu.Unlock()
}

func (s *artifactMediaServer) lookupShownMedia(id string) (string, bool) {
	if s == nil || id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return "", false
	}
	s.mu.RLock()
	p, ok := s.shownMedia[id]
	s.mu.RUnlock()
	return p, ok
}

func (s *artifactMediaServer) ShownMediaURL(id string) string {
	ep := s.Endpoint()
	if ep.BaseURL == "" || id == "" {
		return ""
	}
	return fmt.Sprintf("%s/shown-media?id=%s&token=%s", ep.BaseURL, url.QueryEscape(id), url.QueryEscape(ep.Token))
}

func (s *artifactMediaServer) handleShownMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok := r.URL.Query().Get("token")
	if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	id := r.URL.Query().Get("id")
	registeredPath, ok := s.lookupShownMedia(id)
	if !ok {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	validated, err := mcp.ValidateMediaFile(registeredPath, "")
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	f, err := os.Open(validated.Path)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", validated.MimeType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, validated.Name, info.ModTime(), f)
}

func (b *appMCPBackend) ShowMedia(ctx context.Context, callerThreadID string, req mcp.ShowMediaRequest) (mcp.ShowMediaResult, error) {
	_ = ctx
	if b.app == nil || b.app.artifactSrv == nil {
		return mcp.ShowMediaResult{}, errors.New("media server unavailable")
	}
	if len(req.Files) == 0 {
		return mcp.ShowMediaResult{}, errors.New("at least one media file is required")
	}

	outItems := make([]mcp.ShowMediaItem, 0, len(req.Files))
	eventItems := make([]domain.MediaItem, 0, len(req.Files))
	for _, f := range req.Files {
		validated, err := mcp.ValidateMediaFile(f.Path, "")
		if err != nil {
			return mcp.ShowMediaResult{}, err
		}
		id, err := newMediaID()
		if err != nil {
			return mcp.ShowMediaResult{}, err
		}
		b.app.artifactSrv.RegisterShownMedia(id, validated.Path)
		outItems = append(outItems, mcp.ShowMediaItem{
			ID:       id,
			Path:     validated.Path,
			Name:     validated.Name,
			Kind:     validated.Kind,
			MimeType: validated.MimeType,
			Size:     validated.Size,
		})
		eventItems = append(eventItems, domain.MediaItem{
			ID:       id,
			Path:     validated.Path,
			Name:     validated.Name,
			Kind:     validated.Kind,
			MimeType: validated.MimeType,
			Size:     validated.Size,
		})
	}

	caption := strings.TrimSpace(req.Caption)
	if b.app.manager != nil && callerThreadID != "" {
		b.app.manager.RecordBridgedEvent(domain.RuntimeEvent{
			Kind:     domain.EventMedia,
			ThreadID: callerThreadID,
			At:       time.Now().UnixMilli(),
			Media: &domain.MediaBatch{
				Items:   eventItems,
				Caption: caption,
			},
		})
	}

	return mcp.ShowMediaResult{
		Items:   outItems,
		Caption: caption,
	}, nil
}

func (a *App) ResolveShownMedia(threadID, mediaID string) (string, error) {
	if a == nil || a.artifactSrv == nil {
		return "", errors.New("media server unavailable")
	}
	mediaID = strings.TrimSpace(mediaID)
	if mediaID == "" || strings.ContainsAny(mediaID, `/\`) || strings.Contains(mediaID, "..") {
		return "", errors.New("media not found")
	}
	if registered, ok := a.artifactSrv.lookupShownMedia(mediaID); ok {
		if _, err := mcp.ValidateMediaFile(registered, ""); err != nil {
			return "", err
		}
		return a.artifactSrv.ShownMediaURL(mediaID), nil
	}
	if threadID == "" {
		return "", errors.New("media not found")
	}

	var events []domain.RuntimeEvent
	if a.manager != nil {
		events = a.manager.History(threadID)
	}
	if len(events) == 0 && a.historyStore != nil && a.workspaces != nil {
		if task, ok := a.workspaces.TaskByThread(threadID); ok && task.WorkspaceID != "" {
			if sess, err := a.historyStore.Load(task.WorkspaceID); err == nil {
				events = sess.Transcripts[threadID]
			}
		}
	}

	for _, ev := range events {
		if ev.Kind != domain.EventMedia || ev.Media == nil {
			continue
		}
		for _, item := range ev.Media.Items {
			if item.ID != mediaID {
				continue
			}
			validated, err := mcp.ValidateMediaFile(item.Path, "")
			if err != nil {
				return "", err
			}
			a.artifactSrv.RegisterShownMedia(item.ID, validated.Path)
			return a.artifactSrv.ShownMediaURL(item.ID), nil
		}
	}
	if a.bots != nil {
		runID := strings.TrimPrefix(threadID, "bot-")
		for _, ev := range a.bots.GetRunTranscript(context.Background(), runID) {
			if ev.Kind != "media" || ev.Media == nil {
				continue
			}
			for _, item := range ev.Media.Items {
				if item.ID != mediaID {
					continue
				}
				validated, err := mcp.ValidateMediaFile(item.Path, "")
				if err != nil {
					return "", err
				}
				a.artifactSrv.RegisterShownMedia(item.ID, validated.Path)
				return a.artifactSrv.ShownMediaURL(item.ID), nil
			}
		}
	}
	return "", errors.New("media not found")
}

func (s *artifactMediaServer) RemoteMediaURL(hostID, threadID, mediaID string) string {
	ep := s.Endpoint()
	if ep.BaseURL == "" || hostID == "" || mediaID == "" {
		return ""
	}
	return fmt.Sprintf("%s/remote-media?host=%s&thread=%s&id=%s&token=%s",
		ep.BaseURL, url.QueryEscape(hostID), url.QueryEscape(threadID), url.QueryEscape(mediaID), url.QueryEscape(ep.Token))
}

func (s *artifactMediaServer) handleRemoteMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok := r.URL.Query().Get("token")
	if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	hostID := r.URL.Query().Get("host")
	threadID := r.URL.Query().Get("thread")
	mediaID := r.URL.Query().Get("id")
	if hostID == "" || mediaID == "" || s.app == nil || s.app.peerManager == nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	client, err := s.app.peerManager.Client(r.Context(), hostID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	download := r.URL.Query().Get("download") == "1" || strings.EqualFold(r.URL.Query().Get("download"), "true")
	res, err := client.FetchMediaStream(r.Context(), threadID, mediaID, r.Header.Get("Range"), download)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	defer res.Body.Close()
	if res.ContentType != "" {
		w.Header().Set("Content-Type", res.ContentType)
	}
	if res.ContentDisposition != "" {
		w.Header().Set("Content-Disposition", res.ContentDisposition)
	}
	if res.ContentRange != "" {
		w.Header().Set("Content-Range", res.ContentRange)
	}
	if res.AcceptRanges != "" {
		w.Header().Set("Accept-Ranges", res.AcceptRanges)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if res.StatusCode == http.StatusOK && r.Header.Get("Range") != "" && res.ContentRange == "" {
		if data, readErr := io.ReadAll(io.LimitReader(res.Body, mcp.MaxVideoBytes+1)); readErr == nil && int64(len(data)) <= mcp.MaxVideoBytes {
			w.Header().Set("Accept-Ranges", "bytes")
			http.ServeContent(w, r, mediaID, time.Time{}, bytes.NewReader(data))
			return
		}
		http.Error(w, "Range not supported", http.StatusRequestedRangeNotSatisfiable)
		return
	}
	if res.ContentLength != "" {
		w.Header().Set("Content-Length", res.ContentLength)
	}
	status := res.StatusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, res.Body)
	}
}

func (a *App) ResolveRemoteMedia(hostID, threadID, mediaID string) (string, error) {
	if strings.TrimSpace(hostID) == "" {
		return a.ResolveShownMedia(threadID, mediaID)
	}
	if a == nil || a.artifactSrv == nil {
		return "", errors.New("media server unavailable")
	}
	return a.artifactSrv.RemoteMediaURL(hostID, threadID, mediaID), nil
}
