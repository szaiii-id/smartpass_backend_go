package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/service"
)

type AdminReportHandler struct {
	svc service.AdminService
	loc *time.Location
}

func NewAdminReportHandler(svc service.AdminService, loc *time.Location) *AdminReportHandler {
	return &AdminReportHandler{svc: svc, loc: loc}
}

// Sales returns paid-order totals for a date range. `from`/`to` are inclusive
// calendar days (YYYY-MM-DD); the default is the last 30 days.
func (h *AdminReportHandler) Sales(c *gin.Context) {
	loc := h.loc
	now := time.Now().In(loc)
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	from := to.AddDate(0, 0, -30)

	if raw := c.Query("from"); raw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			httpx.Validation(c, "Tanggal awal tidak valid (format: YYYY-MM-DD)")
			return
		}
		from = parsed
	}
	if raw := c.Query("to"); raw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", raw, loc)
		if err != nil {
			httpx.Validation(c, "Tanggal akhir tidak valid (format: YYYY-MM-DD)")
			return
		}
		to = parsed
	}
	if !from.Before(to.AddDate(0, 0, 1)) {
		httpx.Validation(c, "Rentang tanggal tidak valid")
		return
	}

	totals, events, err := h.svc.SalesReport(
		c.Request.Context(),
		from,
		to.AddDate(0, 0, 1),
	)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	rows := make([]response.SalesEvent, 0, len(events))
	for _, event := range events {
		rows = append(rows, response.SalesEvent{
			EventID: event.EventID,
			Title:   event.Title,
			Orders:  event.Orders,
			Revenue: event.Revenue,
			Tickets: event.Tickets,
		})
	}
	httpx.JSON(c, http.StatusOK, response.SalesReport{
		From: from.Format("2006-01-02"),
		To:   to.Format("2006-01-02"),
		Totals: response.SalesTotals{
			Orders:  totals.Orders,
			Revenue: totals.Revenue,
			Tickets: totals.Tickets,
		},
		Events: rows,
	})
}
