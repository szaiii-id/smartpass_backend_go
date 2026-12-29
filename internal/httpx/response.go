package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// JSON writes a JSON response with the given status code.
func JSON(c *gin.Context, status int, payload any) {
	c.JSON(status, payload)
}

// Error writes the canonical {"message": "..."} error envelope.
func Error(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}

// ErrorCode writes the {"message": "...", "code": "..."} envelope for
// conditions clients must branch on, such as an expired order hold.
func ErrorCode(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message, "code": code})
}

// Message writes the canonical {"message": "..."} success envelope.
func Message(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"message": message})
}

// Internal logs nothing itself; callers log the underlying error and use this
// helper to avoid leaking implementation details to clients.
func Internal(c *gin.Context) {
	Error(c, http.StatusInternalServerError, "Terjadi kesalahan pada server")
}

// Validation is the standard 422 response for malformed input.
func Validation(c *gin.Context, message string) {
	Error(c, http.StatusUnprocessableEntity, message)
}
