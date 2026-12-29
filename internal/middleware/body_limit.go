package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// BodyLimit prevents a client from streaming an unbounded request body. The
// value is set above the payment-proof limit so multipart parsing still works.
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}
