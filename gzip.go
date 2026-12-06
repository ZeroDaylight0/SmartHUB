package main

import (
	"compress/gzip"
	"net/http"
	"strings"
)

type gzWriter struct {
	http.ResponseWriter
	gz      *gzip.Writer
	started bool
	plain   bool
}

func (g *gzWriter) WriteHeader(code int) {
	if g.started {
		return
	}
	g.started = true
	h := g.ResponseWriter.Header()
	if code == 204 || code == 304 || h.Get("Content-Encoding") != "" {
		g.plain = true
	} else {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		g.gz = gzip.NewWriter(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzWriter) Write(b []byte) (int, error) {
	if !g.started {
		g.WriteHeader(200)
	}
	if g.plain {
		return g.ResponseWriter.Write(b)
	}
	return g.gz.Write(b)
}

func (g *gzWriter) close() {
	if g.gz != nil {
		g.gz.Close()
	}
}

// gzipMiddleware compresses API and asset responses, never the event stream.
func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/api/events" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			!(strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/assets/") || p == "/") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}
