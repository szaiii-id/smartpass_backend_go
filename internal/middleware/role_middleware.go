package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/httpx"
)

// RequireRoles allows the request only when the authenticated user has one of
// the given roles. A missing user is treated as unauthenticated (401), while a
// known user with the wrong role gets 403 as required by the contract.
func RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}

	return func(c *gin.Context) {
		user := CurrentUser(c)
		if user == nil {
			httpx.Error(c, http.StatusUnauthorized, "Token tidak valid")
			return
		}
		if _, ok := allowed[user.Role]; !ok {
			httpx.Error(c, http.StatusForbidden, "Anda tidak memiliki akses")
			return
		}
		c.Next()
	}
}
