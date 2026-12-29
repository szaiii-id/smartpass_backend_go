package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/dto/request"
	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/models"
	"smartpass_api/internal/service"
)

type AdminUserHandler struct {
	svc service.AdminService
	loc *time.Location
}

func NewAdminUserHandler(svc service.AdminService, loc *time.Location) *AdminUserHandler {
	return &AdminUserHandler{svc: svc, loc: loc}
}

func (h *AdminUserHandler) List(c *gin.Context) {
	page := intQuery(c, "page", 1)
	perPage := intQuery(c, "per_page", 20)
	users, total, err := h.svc.ListUsers(
		c.Request.Context(),
		c.Query("search"),
		page,
		perPage,
	)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	page, perPage = clampPage(page, perPage)

	data := make([]response.AdminUser, 0, len(users))
	for _, user := range users {
		data = append(data, toAdminUser(user, h.loc))
	}
	httpx.JSON(c, http.StatusOK, response.AdminUserList{
		Data: data,
		Meta: response.Pagination{Page: page, PerPage: perPage, Total: total},
	})
}

func (h *AdminUserHandler) Update(c *gin.Context) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || userID == 0 {
		httpx.Error(c, http.StatusNotFound, "User tidak ditemukan")
		return
	}

	var req request.AdminUserUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	if req.Role == nil && req.IsActive == nil {
		httpx.Validation(c, "Tidak ada perubahan yang dikirim")
		return
	}

	admin := middleware.CurrentUser(c)
	user, err := h.svc.UpdateUser(c.Request.Context(), admin.ID, userID, service.UserInput{
		Role:     req.Role,
		IsActive: req.IsActive,
	})
	if err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, response.AdminUserDetail{
		Data: toAdminUser(*user, h.loc),
	})
}

func toAdminUser(user models.User, loc *time.Location) response.AdminUser {
	return response.AdminUser{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Role:      user.Role,
		IsActive:  user.IsActive,
		CreatedAt: response.FormatDateTime(user.CreatedAt, loc),
	}
}
