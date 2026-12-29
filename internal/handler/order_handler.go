package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/config"
	"smartpass_api/internal/dto/request"
	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/service"
)

type OrderHandler struct {
	svc service.OrderService
	cfg *config.Config
}

func NewOrderHandler(svc service.OrderService, cfg *config.Config) *OrderHandler {
	return &OrderHandler{svc: svc, cfg: cfg}
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req request.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	if req.EventID == 0 {
		httpx.Validation(c, "Event wajib dipilih")
		return
	}
	if req.Quantity < 1 {
		httpx.Validation(c, "Jumlah tiket minimal 1")
		return
	}

	user := middleware.CurrentUser(c)
	order, err := h.svc.Create(c.Request.Context(), user.ID, req.EventID, req.Quantity)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	httpx.JSON(c, http.StatusCreated, response.CreateOrder{
		Data: response.OrderCreated{
			OrderID:     order.ID,
			Quantity:    order.Quantity,
			TotalAmount: order.TotalAmount,
			Status:      order.Status,
		},
	})
}

func (h *OrderHandler) Pay(c *gin.Context) {
	orderID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || orderID == 0 {
		httpx.Error(c, http.StatusNotFound, "Order tidak ditemukan")
		return
	}

	// Guard the multipart body with a hard limit before parsing it.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.cfg.MaxUploadBytes+1024*1024)

	file, err := c.FormFile("payment_proof")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpx.Error(c, http.StatusRequestEntityTooLarge, "Ukuran file terlalu besar")
			return
		}
		httpx.Validation(c, "Bukti pembayaran wajib diunggah")
		return
	}

	user := middleware.CurrentUser(c)
	order, tickets, err := h.svc.Pay(c.Request.Context(), user.ID, orderID, file)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	briefs := make([]response.TicketBrief, 0, len(tickets))
	for _, ticket := range tickets {
		briefs = append(briefs, response.TicketBrief{
			ID:         ticket.ID,
			TicketCode: ticket.TicketCode,
			Status:     ticket.Status,
		})
	}

	httpx.JSON(c, http.StatusOK, response.PayOrder{
		Data: response.OrderPaid{
			OrderID: order.ID,
			Status:  order.Status,
			Tickets: briefs,
		},
	})
}
