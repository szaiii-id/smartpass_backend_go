package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/dto/request"
	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/service"
)

type AuthHandler struct {
	svc service.AuthService
}

func NewAuthHandler(svc service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req request.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}

	email := strings.TrimSpace(req.Email)
	if email == "" || req.Password == "" {
		httpx.Validation(c, "Email dan password wajib diisi")
		return
	}

	result, err := h.svc.Login(c.Request.Context(), email, req.Password)
	if errors.Is(err, apperr.ErrInvalidCredentials) {
		httpx.Error(c, http.StatusUnauthorized, "Email atau password salah")
		return
	}
	if err != nil {
		writeServiceError(c, err)
		return
	}

	httpx.JSON(c, http.StatusOK, response.Login{
		Token: result.Token,
		User: response.User{
			ID:    result.User.ID,
			Name:  result.User.Name,
			Email: result.User.Email,
			Role:  result.User.Role,
		},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	hash := middleware.CurrentTokenHash(c)
	if hash == "" {
		httpx.Error(c, http.StatusUnauthorized, "Token tidak valid")
		return
	}
	if err := h.svc.Logout(c.Request.Context(), hash); err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.Message(c, http.StatusOK, "Berhasil logout")
}
