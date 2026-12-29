package middleware

import (
	"github.com/gin-gonic/gin"

	"smartpass_api/internal/models"
)

const (
	contextUserKey      = "auth.user"
	contextTokenHashKey = "auth.token_hash"
	contextRequestIDKey = "request.id"
)

func CurrentUser(c *gin.Context) *models.User {
	v, ok := c.Get(contextUserKey)
	if !ok {
		return nil
	}
	user, _ := v.(*models.User)
	return user
}

func CurrentTokenHash(c *gin.Context) string {
	v, _ := c.Get(contextTokenHashKey)
	hash, _ := v.(string)
	return hash
}

func RequestIDFromContext(c *gin.Context) string {
	v, _ := c.Get(contextRequestIDKey)
	id, _ := v.(string)
	return id
}
