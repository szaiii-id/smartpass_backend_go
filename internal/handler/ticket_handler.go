package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/dto/request"
	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/service"
)

type TicketHandler struct {
	svc service.TicketService
	loc *time.Location
}

func NewTicketHandler(svc service.TicketService, loc *time.Location) *TicketHandler {
	return &TicketHandler{svc: svc, loc: loc}
}

func (h *TicketHandler) MyTickets(c *gin.Context) {
	user := middleware.CurrentUser(c)
	tickets, err := h.svc.List(c.Request.Context(), user.ID)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	data := make([]response.Ticket, 0, len(tickets))
	for _, ticket := range tickets {
		data = append(data, response.Ticket{
			ID:         ticket.ID,
			TicketCode: ticket.TicketCode,
			Status:     ticket.Status,
			UsedAt:     response.FormatDateTimePtr(ticket.UsedAt, h.loc),
			Event: response.TicketEvent{
				ID:        ticket.Event.ID,
				Title:     ticket.Event.Title,
				EventDate: response.FormatDateTime(ticket.Event.EventDate, h.loc),
				Location:  ticket.Event.Location,
			},
		})
	}
	httpx.JSON(c, http.StatusOK, response.MyTickets{Data: data})
}

func (h *TicketHandler) Validate(c *gin.Context) {
	var req request.ValidateTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	code := strings.TrimSpace(req.TicketCode)
	if code == "" {
		httpx.JSON(c, http.StatusUnprocessableEntity, response.ValidateFailure{
			Valid:   false,
			Message: "Kode tiket wajib diisi",
		})
		return
	}

	ticket, err := h.svc.Validate(c.Request.Context(), code)
	switch {
	case err == nil:
		checkedIn := time.Now().In(h.loc)
		if ticket.UsedAt != nil {
			checkedIn = *ticket.UsedAt
		}
		httpx.JSON(c, http.StatusOK, response.ValidateSuccess{
			Valid:       true,
			Message:     "Tiket valid, silakan masuk",
			BuyerName:   ticket.User.Name,
			EventTitle:  ticket.Event.Title,
			CheckedInAt: response.FormatDateTime(checkedIn, h.loc),
		})
	case errors.Is(err, apperr.ErrTicketUsed):
		httpx.JSON(c, http.StatusUnprocessableEntity, response.ValidateFailure{
			Valid:      false,
			Message:    "Tiket sudah digunakan",
			BuyerName:  ticket.User.Name,
			EventTitle: ticket.Event.Title,
			UsedAt:     response.FormatDateTimePtr(ticket.UsedAt, h.loc),
		})
	case errors.Is(err, apperr.ErrTicketNotFound):
		httpx.JSON(c, http.StatusUnprocessableEntity, response.ValidateFailure{
			Valid:   false,
			Message: "Tiket tidak ditemukan",
		})
	case errors.Is(err, apperr.ErrTicketInvalid):
		httpx.JSON(c, http.StatusUnprocessableEntity, response.ValidateFailure{
			Valid:      false,
			Message:    "Tiket tidak valid",
			BuyerName:  ticket.User.Name,
			EventTitle: ticket.Event.Title,
		})
	default:
		writeServiceError(c, err)
	}
}
