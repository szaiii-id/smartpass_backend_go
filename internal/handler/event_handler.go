package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"smartpass_api/internal/dto/response"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/models"
	"smartpass_api/internal/service"
)

type EventHandler struct {
	svc service.EventService
	loc *time.Location
}

func NewEventHandler(svc service.EventService, loc *time.Location) *EventHandler {
	return &EventHandler{svc: svc, loc: loc}
}

func (h *EventHandler) List(c *gin.Context) {
	events, err := h.svc.List(c.Request.Context(), strings.TrimSpace(c.Query("search")))
	if err != nil {
		writeServiceError(c, err)
		return
	}

	data := make([]response.Event, 0, len(events))
	for _, event := range events {
		data = append(data, toEventResponse(event, h.loc))
	}
	httpx.JSON(c, http.StatusOK, response.EventList{Data: data})
}

// toEventResponse is the single mapping used by both the mobile contract and
// the admin endpoints.
func toEventResponse(event models.Event, loc *time.Location) response.Event {
	return response.Event{
		ID:             event.ID,
		Title:          event.Title,
		EventDate:      response.FormatDateTime(event.EventDate, loc),
		Location:       event.Location,
		Price:          event.Price,
		Quota:          event.Quota,
		QuotaRemaining: event.QuotaRemaining,
	}
}
