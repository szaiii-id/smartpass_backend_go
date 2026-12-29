package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/httpx"
)

// writeServiceError maps domain errors to the exact HTTP contract. Unexpected
// errors are logged with the request ID and never exposed to the client.
func writeServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperr.ErrInvalidCredentials):
		httpx.Error(c, http.StatusUnauthorized, "Email atau password salah")
	case errors.Is(err, apperr.ErrTokenInvalid):
		httpx.Error(c, http.StatusUnauthorized, "Token tidak valid")
	case errors.Is(err, apperr.ErrForbidden):
		httpx.Error(c, http.StatusForbidden, "Anda tidak memiliki akses")
	case errors.Is(err, apperr.ErrEventNotFound):
		httpx.Error(c, http.StatusNotFound, "Event tidak ditemukan")
	case errors.Is(err, apperr.ErrEventHasOrders):
		httpx.Error(c, http.StatusConflict, "Event tidak bisa dihapus karena sudah memiliki order")
	case errors.Is(err, apperr.ErrQuotaBelowSold):
		httpx.Validation(c, "Kuota tidak boleh lebih kecil dari tiket yang sudah terjual")
	case errors.Is(err, apperr.ErrUserInactive):
		httpx.Error(c, http.StatusForbidden, "Akun Anda dinonaktifkan")
	case errors.Is(err, apperr.ErrInvalidQuantity):
		httpx.Validation(c, "Jumlah tiket tidak valid")
	case errors.Is(err, apperr.ErrQuotaExceeded):
		httpx.Validation(c, "Kuota tiket tidak mencukupi")
	case errors.Is(err, apperr.ErrOrderNotFound):
		httpx.Error(c, http.StatusNotFound, "Order tidak ditemukan")
	case errors.Is(err, apperr.ErrOrderExpired):
		httpx.ErrorCode(c, http.StatusUnprocessableEntity, "ORDER_EXPIRED", "Order sudah kedaluwarsa, silakan buat pesanan baru")
	case errors.Is(err, apperr.ErrOrderAlreadyPaid):
		httpx.Validation(c, "Order sudah dibayar")
	case errors.Is(err, apperr.ErrOrderNotPaid):
		httpx.Validation(c, "Order belum dibayar")
	case errors.Is(err, apperr.ErrOrderAlreadyVerified):
		httpx.Validation(c, "Pembayaran sudah diverifikasi")
	case errors.Is(err, apperr.ErrOrderHasUsedTickets):
		httpx.Error(c, http.StatusConflict, "Order tidak bisa ditolak karena tiket sudah digunakan")
	case errors.Is(err, apperr.ErrUserNotFound):
		httpx.Error(c, http.StatusNotFound, "User tidak ditemukan")
	case errors.Is(err, apperr.ErrInvalidRole):
		httpx.Validation(c, "Role tidak valid")
	case errors.Is(err, apperr.ErrCannotModifySelf):
		httpx.Error(c, http.StatusConflict, "Tidak dapat mengubah akun Anda sendiri")
	case errors.Is(err, apperr.ErrLastAdmin):
		httpx.Error(c, http.StatusConflict, "Minimal satu admin aktif harus tersisa")
	case errors.Is(err, apperr.ErrPaymentProofRequired):
		httpx.Validation(c, "Bukti pembayaran wajib diunggah")
	case errors.Is(err, apperr.ErrPaymentProofInvalid):
		httpx.Validation(c, "File bukti pembayaran harus berupa gambar (jpg, jpeg, png, webp, gif)")
	case errors.Is(err, apperr.ErrPaymentProofTooLarge):
		httpx.Validation(c, "Ukuran bukti pembayaran terlalu besar")
	default:
		slog.ErrorContext(c.Request.Context(), "unexpected error",
			"error", err,
			"path", c.Request.URL.Path,
		)
		httpx.Internal(c)
	}
}
