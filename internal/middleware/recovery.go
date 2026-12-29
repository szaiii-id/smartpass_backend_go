package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/httpx"
)

// Recovery converts panics into the same JSON error envelope used elsewhere,
// instead of Gin's default empty 500 response.
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.ErrorContext(c.Request.Context(), "panic recovered",
					"error", rec,
					"request_id", RequestIDFromContext(c),
					"stack", string(debug.Stack()),
				)
				if !c.Writer.Written() {
					httpx.Error(c, http.StatusInternalServerError, "Terjadi kesalahan pada server")
				} else {
					c.Abort()
				}
			}
		}()
		c.Next()
	}
}
