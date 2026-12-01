package server

import (
	"compress/gzip"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type gzipWriter struct {
	gin.ResponseWriter
	gz          *gzip.Writer
	initialized bool
}

func (g *gzipWriter) init(statusCode int) {
	if g.initialized {
		return
	}
	g.initialized = true

	if statusCode == http.StatusNoContent || statusCode == http.StatusNotModified || (statusCode >= 100 && statusCode < 200) {
		return
	}
	h := g.ResponseWriter.Header()
	if strings.TrimSpace(h.Get("Content-Encoding")) != "" {
		return
	}

	gz, err := gzip.NewWriterLevel(g.ResponseWriter, gzip.BestSpeed)
	if err != nil {
		return
	}
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	h.Del("Content-Length")
	g.gz = gz
}

func (g *gzipWriter) WriteHeader(code int) {
	g.init(code)
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(data []byte) (int, error) {
	if !g.initialized {
		g.init(g.ResponseWriter.Status())
	}
	if g.gz != nil {
		return g.gz.Write(data)
	}
	return g.ResponseWriter.Write(data)
}

func (g *gzipWriter) WriteString(s string) (int, error) {
	if !g.initialized {
		g.init(g.ResponseWriter.Status())
	}
	if g.gz != nil {
		return g.gz.Write([]byte(s))
	}
	return g.ResponseWriter.WriteString(s)
}

// Flush 实现 http.Flusher：先把 gzip 缓冲区里的数据刷到底层 writer，
// 再把 Flush 透传到底层 writer。没有它，流式 handler 的 Flush 只会刷
// 底层 writer，而 gzip 缓冲区的数据要等 handler 结束（gz.Close）才吐出，
// SSE/流式响应会被迫退化成“结束时一次性返回”，客户端还可能超时。
func (g *gzipWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipWriter) Close() error {
	if g.gz != nil {
		return g.gz.Close()
	}
	return nil
}

// GzipMiddleware compresses responses with gzip to optimize transfer speed and performance.
func GzipMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodHead {
			c.Next()
			return
		}
		// SSE streams and streaming proxy routes must not be gzip-compressed (breaks real-time delivery
		// or double-compresses already-encoded upstream responses).
		if strings.Contains(c.GetHeader("Accept"), "text/event-stream") {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		if path == "/v1/responses" || path == "/v1/chat/completions" ||
			path == "/api/v1/relay/logs/stream" ||
			strings.HasPrefix(path, "/backend-api/codex") {
			c.Next()
			return
		}
		// Only compress if client accepts gzip and it's not a WebSocket upgrade request
		if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") {
			c.Next()
			return
		}
		if strings.Contains(strings.ToLower(c.GetHeader("Connection")), "upgrade") || c.GetHeader("Sec-WebSocket-Key") != "" {
			c.Next()
			return
		}

		gw := &gzipWriter{ResponseWriter: c.Writer}
		defer gw.Close()

		c.Writer = gw
		c.Next()
	}
}
