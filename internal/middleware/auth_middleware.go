package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smartpass_api/internal/httpx"
	"smartpass_api/internal/repository"
	"smartpass_api/internal/security"
)

// Auth validates Authorization: Bearer <token>, loads the matching user and
// stores both the user and the token hash in the request context.
func Auth(repo repository.AuthRepository, loc *time.Location) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			httpx.Error(c, http.StatusUnauthorized, "Token tidak valid")
			return
		}

		raw := strings.TrimSpace(parts[1])
		hash := security.HashToken(raw)
		token, err := repo.FindToken(c.Request.Context(), hash)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httpx.Error(c, http.StatusUnauthorized, "Token tidak valid")
			return
		}
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "gagal memuat token", "error", err)
			httpx.Internal(c)
			return
		}

		now := time.Now().In(loc)
		if !token.ExpiresAt.After(now) {
			// Expired tokens are deleted on first use so they cannot be
			// replayed if the row is somehow read again.
			if err := repo.DeleteToken(c.Request.Context(), hash); err != nil {
				slog.WarnContext(c.Request.Context(), "gagal menghapus token kedaluwarsa", "error", err)
			}
			httpx.Error(c, http.StatusUnauthorized, "Sesi telah berakhir, silakan login ulang")
			return
		}
		if !token.User.IsActive {
			// Deactivating an account revokes its sessions immediately.
			if err := repo.DeleteToken(c.Request.Context(), hash); err != nil {
				slog.WarnContext(c.Request.Context(), "gagal menghapus token user nonaktif", "error", err)
			}
			httpx.Error(c, http.StatusUnauthorized, "Sesi telah berakhir, silakan login ulang")
			return
		}

		if err := repo.TouchToken(c.Request.Context(), token.ID, now); err != nil {
			// Non-fatal: authentication is still valid even if the audit
			// timestamp could not be updated.
			slog.WarnContext(c.Request.Context(), "gagal memperbarui last_used_at", "error", err)
		}

		c.Set(contextUserKey, &token.User)
		c.Set(contextTokenHashKey, hash)
		c.Next()
	}
}
