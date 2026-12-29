package remote

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleMediaByteRangeAndDownload(t *testing.T) {
	dir := t.TempDir()
	mp4Path := filepath.Join(dir, "showcase-demo.mp4")
	payload := append([]byte{0x00, 0x00, 0x00, 0x18}, []byte("ftypisom0123456789abcdefghijklmnopqrstuvwxyz")...)
	if err := os.WriteFile(mp4Path, payload, 0o600); err != nil {
		t.Fatalf("write mp4: %v", err)
	}

	s := NewServer(0, nil, nil, nil, nil, nil, nil, nil)
	s.SetHooks(Hooks{
		Media: func(_ context.Context, threadID, mediaID string) (io.ReadCloser, string, string, error) {
			if threadID != "th-1" || mediaID != "med-1" {
				return nil, "", "", os.ErrNotExist
			}
			f, err := os.Open(mp4Path)
			if err != nil {
				return nil, "", "", err
			}
			return f, "video/mp4", "showcase-demo.mp4", nil
		},
	})

	token := s.Auth().Token()
	handler := corsMiddleware(compressMiddleware(http.HandlerFunc(s.requireAuth(s.handleMedia))))

	// 1. CORS preflight allows Range header and exposes byte-range headers.
	optReq := httptest.NewRequest(http.MethodOptions, "/api/media?threadId=th-1&id=med-1", nil)
	optRec := httptest.NewRecorder()
	handler.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want 204", optRec.Code)
	}
	if got := optRec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Range") {
		t.Fatalf("Allow-Headers = %q, want Range", got)
	}
	if got := optRec.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "Accept-Ranges") || !strings.Contains(got, "Content-Range") || !strings.Contains(got, "Content-Disposition") {
		t.Fatalf("Expose-Headers = %q, missing range/disposition headers", got)
	}

	// 2. Full GET returns 200, video/mp4, Accept-Ranges: bytes, Content-Length, inline disposition.
	fullReq := httptest.NewRequest(http.MethodGet, "/api/media?threadId=th-1&id=med-1&token="+token, nil)
	fullRec := httptest.NewRecorder()
	handler.ServeHTTP(fullRec, fullReq)
	if fullRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", fullRec.Code)
	}
	if got := fullRec.Header().Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("Content-Type = %q, want video/mp4", got)
	}
	if got := fullRec.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Fatalf("Accept-Ranges = %q, want bytes", got)
	}
	if got := fullRec.Header().Get("Content-Disposition"); !strings.Contains(got, "inline") || !strings.Contains(got, "showcase-demo.mp4") {
		t.Fatalf("Content-Disposition = %q, want inline showcase-demo.mp4", got)
	}
	if !bytes.Equal(fullRec.Body.Bytes(), payload) {
		t.Fatalf("body mismatch: got %d bytes, want %d bytes", fullRec.Body.Len(), len(payload))
	}

	// 3. iOS Safari probe: Range: bytes=0-1 returns 206 Partial Content.
	probeReq := httptest.NewRequest(http.MethodGet, "/api/media?threadId=th-1&id=med-1&token="+token, nil)
	probeReq.Header.Set("Range", "bytes=0-1")
	probeRec := httptest.NewRecorder()
	handler.ServeHTTP(probeRec, probeReq)
	if probeRec.Code != http.StatusPartialContent {
		t.Fatalf("Range probe status = %d, want 206", probeRec.Code)
	}
	if got := probeRec.Header().Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-1/") {
		t.Fatalf("Content-Range = %q, want bytes 0-1/...", got)
	}
	if !bytes.Equal(probeRec.Body.Bytes(), payload[:2]) {
		t.Fatalf("Range probe body = %x, want %x", probeRec.Body.Bytes(), payload[:2])
	}

	// 4. Mid-file Range request returns exact slice.
	rangeReq := httptest.NewRequest(http.MethodGet, "/api/media?threadId=th-1&id=med-1&token="+token, nil)
	rangeReq.Header.Set("Range", "bytes=4-11")
	rangeRec := httptest.NewRecorder()
	handler.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("Range status = %d, want 206", rangeRec.Code)
	}
	if !bytes.Equal(rangeRec.Body.Bytes(), payload[4:12]) {
		t.Fatalf("Range body = %q, want %q", rangeRec.Body.Bytes(), payload[4:12])
	}

	// 5. Download query param sets Content-Disposition: attachment.
	dlReq := httptest.NewRequest(http.MethodGet, "/api/media?threadId=th-1&id=med-1&download=1&token="+token, nil)
	dlRec := httptest.NewRecorder()
	handler.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download status = %d, want 200", dlRec.Code)
	}
	if got := dlRec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment;") || !strings.Contains(got, "showcase-demo.mp4") {
		t.Fatalf("download Content-Disposition = %q, want attachment", got)
	}

	// 6. HEAD returns 200 with Content-Length and empty body.
	headReq := httptest.NewRequest(http.MethodHead, "/api/media?threadId=th-1&id=med-1&token="+token, nil)
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d, want 200", headRec.Code)
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("HEAD body len = %d, want 0", headRec.Body.Len())
	}
	if headRec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("HEAD Accept-Ranges = %q, want bytes", headRec.Header().Get("Accept-Ranges"))
	}
}
