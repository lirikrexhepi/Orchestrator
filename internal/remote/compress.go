package remote

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

var gzipWriters = sync.Pool{New: func() any {
	writer, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed+3)
	return writer
}}

type gzipResponse struct {
	http.ResponseWriter
	writer  *gzip.Writer
	decided bool
}

func (g *gzipResponse) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipResponse) WriteHeader(status int) {
	if !g.decided {
		g.decided = true
		header := g.Header()
		if status == http.StatusOK && header.Get("Content-Encoding") == "" && compressible(header.Get("Content-Type")) {
			header.Del("Content-Length")
			header.Set("Content-Encoding", "gzip")
			header.Add("Vary", "Accept-Encoding")
			g.writer = gzipWriters.Get().(*gzip.Writer)
			g.writer.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponse) Write(payload []byte) (int, error) {
	if !g.decided {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(payload))
		}
		g.WriteHeader(http.StatusOK)
	}
	if g.writer != nil {
		return g.writer.Write(payload)
	}
	return g.ResponseWriter.Write(payload)
}

func (g *gzipResponse) close() {
	if g.writer != nil {
		_ = g.writer.Close()
		gzipWriters.Put(g.writer)
		g.writer = nil
	}
}

func compressMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "" || r.Header.Get("Range") != "" || r.Method == http.MethodHead ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		zipped := &gzipResponse{ResponseWriter: w}
		defer zipped.close()
		next.ServeHTTP(zipped, r)
	})
}
