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
	"smartpass_api/internal/models"
	"smartpass_api/internal/service"
)

type AdminOrderHandler struct {
	svc service.AdminService
	loc *time.Location
}

func NewAdminOrderHandler(svc service.AdminService, loc *time.Location) *AdminOrderHandler {
	return &AdminOrderHandler{svc: svc, loc: loc}
}

func (h *AdminOrderHandler) List(c *gin.Context) {
	page := intQuery(c, "page", 1)
	perPage := intQuery(c, "per_page", 20)
	orders, total, err := h.svc.ListOrders(
		c.Request.Context(),
		c.Query("status"),
		c.Query("payment_status"),
		page,
		perPage,
	)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	page, perPage = clampPage(page, perPage)

	data := make([]response.AdminOrder, 0, len(orders))
	for _, order := range orders {
		data = append(data, toAdminOrder(order, h.loc))
	}
	httpx.JSON(c, http.StatusOK, response.AdminOrderList{
		Data: data,
		Meta: response.Pagination{Page: page, PerPage: perPage, Total: total},
	})
}

func (h *AdminOrderHandler) Detail(c *gin.Context) {
	orderID, ok := orderIDParam(c)
	if !ok {
		return
	}
	order, err := h.svc.GetOrder(c.Request.Context(), orderID)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, response.AdminOrderDetail{
		Data: toAdminOrder(*order, h.loc),
	})
}

func (h *AdminOrderHandler) Verify(c *gin.Context) {
	orderID, ok := orderIDParam(c)
	if !ok {
		return
	}

	var req request.AdminVerifyOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Validation(c, "Format request tidak valid")
		return
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != "approve" && decision != "reject" {
		httpx.Validation(c, "Keputusan harus approve atau reject")
		return
	}

	user := middleware.CurrentUser(c)
	order, err := h.svc.VerifyOrder(
		c.Request.Context(),
		user.ID,
		orderID,
		decision == "approve",
		req.Note,
	)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	httpx.JSON(c, http.StatusOK, response.AdminOrderDetail{
		Data: toAdminOrder(*order, h.loc),
	})
}

func toAdminOrder(order models.Order, loc *time.Location) response.AdminOrder {
	item := response.AdminOrder{
		ID:               order.ID,
		UserID:           order.UserID,
		UserName:         order.User.Name,
		UserEmail:        order.User.Email,
		EventID:          order.EventID,
		EventTitle:       order.Event.Title,
		Quantity:         order.Quantity,
		TotalAmount:      order.TotalAmount,
		Status:           order.Status,
		PaymentStatus:    order.PaymentStatus,
		PaymentProof:     order.PaymentProof,
		VerificationNote: order.VerificationNote,
		CreatedAt:        response.FormatDateTime(order.CreatedAt, loc),
	}
	if order.VerifiedAt != nil {
		verified := response.FormatDateTime(*order.VerifiedAt, loc)
		item.VerifiedAt = &verified
	}
	if order.ExpiresAt != nil {
		expires := response.FormatDateTime(*order.ExpiresAt, loc)
		item.ExpiresAt = &expires
	}
	return item
}

func orderIDParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		httpx.Error(c, http.StatusNotFound, "Order tidak ditemukan")
		return 0, false
	}
	return id, true
}
