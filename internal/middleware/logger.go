package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

type statusWriter struct {
	gin.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = w.ResponseWriter.Status()
	}
	return w.ResponseWriter.Write(b)
}

// Logger emits one structured log line per request without ever logging
// headers, bodies or tokens.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		writer := &statusWriter{ResponseWriter: c.Writer}
		c.Writer = writer

		c.Next()

		status := writer.status
		if status == 0 {
			status = c.Writer.Status()
		}
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
			"request_id", RequestIDFromContext(c),
		}
		if user := CurrentUser(c); user != nil {
			attrs = append(attrs, "user_id", user.ID, "role", user.Role)
		}
		slog.Info("http request", attrs...)
	}
}
