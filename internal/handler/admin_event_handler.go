package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/dto/request"
	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/service"
)

// AdminEventHandler exposes the admin-only event management endpoints. The
// public mobile contract (/api/v1/events) is served by EventHandler and stays
// unchanged.
type AdminEventHandler struct {
	svc service.AdminService
	loc *time.Location
}

func NewAdminEventHandler(svc service.AdminService, loc *time.Location) *AdminEventHandler {
	return &AdminEventHandler{svc: svc, loc: loc}
}

func (h *AdminEventHandler) List(c *gin.Context) {
	page := intQuery(c, "page", 1)
	perPage := intQuery(c, "per_page", 20)
	events, total, err := h.svc.ListEvents(
		c.Request.Context(),
		strings.TrimSpace(c.Query("search")),
		page,
		perPage,
	)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	page, perPage = clampPage(page, perPage)

	data := make([]response.Event, 0, len(events))
	for _, event := range events {
		data = append(data, toEventResponse(event, h.loc))
	}
	httpx.JSON(c, http.StatusOK, response.AdminEventList{
		Data: data,
		Meta: response.Pagination{Page: page, PerPage: perPage, Total: total},
	})
}

func (h *AdminEventHandler) Create(c *gin.Context) {
	var req request.AdminEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	input, ok := h.parseInput(c, req, true)
	if !ok {
		return
	}

	user := middleware.CurrentUser(c)
	event, err := h.svc.CreateEvent(c.Request.Context(), user.ID, input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.JSON(c, http.StatusCreated, response.AdminEvent{
		Data: toEventResponse(*event, h.loc),
	})
}

func (h *AdminEventHandler) Update(c *gin.Context) {
	eventID, ok := eventIDParam(c)
	if !ok {
		return
	}

	var req request.AdminEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	input, ok := h.parseInput(c, req, false)
	if !ok {
		return
	}

	user := middleware.CurrentUser(c)
	event, err := h.svc.UpdateEvent(c.Request.Context(), user.ID, eventID, input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, response.AdminEvent{
		Data: toEventResponse(*event, h.loc),
	})
}

func (h *AdminEventHandler) Delete(c *gin.Context) {
	eventID, ok := eventIDParam(c)
	if !ok {
		return
	}
	user := middleware.CurrentUser(c)
	if err := h.svc.DeleteEvent(c.Request.Context(), user.ID, eventID); err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.Message(c, http.StatusOK, "Event berhasil dihapus")
}

// parseInput validates the shared create/update payload. requireAll is true
// for create, where every field must be present.
func (h *AdminEventHandler) parseInput(c *gin.Context, req request.AdminEventRequest, requireAll bool) (service.EventInput, bool) {
	var input service.EventInput

	if req.Title == nil {
		if requireAll {
			httpx.Validation(c, "Judul event wajib diisi")
			return input, false
		}
	} else {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			httpx.Validation(c, "Judul event wajib diisi")
			return input, false
		}
		if len([]rune(title)) > 191 {
			httpx.Validation(c, "Judul event maksimal 191 karakter")
			return input, false
		}
		input.Title = &title
	}

	if req.EventDate == nil {
		if requireAll {
			httpx.Validation(c, "Tanggal event wajib diisi")
			return input, false
		}
	} else {
		parsed, err := time.ParseInLocation(
			"2006-01-02 15:04:05",
			strings.TrimSpace(*req.EventDate),
			h.loc,
		)
		if err != nil {
			httpx.Validation(c, "Tanggal event tidak valid (format: YYYY-MM-DD HH:mm:ss)")
			return input, false
		}
		input.EventDate = &parsed
	}

	if req.Location == nil {
		if requireAll {
			httpx.Validation(c, "Lokasi event wajib diisi")
			return input, false
		}
	} else {
		location := strings.TrimSpace(*req.Location)
		if location == "" {
			httpx.Validation(c, "Lokasi event wajib diisi")
			return input, false
		}
		if len([]rune(location)) > 191 {
			httpx.Validation(c, "Lokasi event maksimal 191 karakter")
			return input, false
		}
		input.Location = &location
	}

	if req.Price == nil {
		if requireAll {
			httpx.Validation(c, "Harga tiket wajib diisi")
			return input, false
		}
	} else {
		if *req.Price < 0 {
			httpx.Validation(c, "Harga tiket tidak boleh negatif")
			return input, false
		}
		input.Price = req.Price
	}

	if req.Quota == nil {
		if requireAll {
			httpx.Validation(c, "Kuota event wajib diisi")
			return input, false
		}
	} else {
		if *req.Quota < 1 {
			httpx.Validation(c, "Kuota event minimal 1")
			return input, false
		}
		input.Quota = req.Quota
	}

	if !requireAll &&
		input.Title == nil && input.EventDate == nil && input.Location == nil &&
		input.Price == nil && input.Quota == nil {
		httpx.Validation(c, "Tidak ada perubahan yang dikirim")
		return input, false
	}
	return input, true
}

func eventIDParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, http.StatusNotFound, "Event tidak ditemukan")
		return 0, false
	}
	return id, true
}

func intQuery(c *gin.Context, key string, fallback int) int {
	value, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return fallback
	}
	return value
}

func clampPage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	return page, perPage
}
