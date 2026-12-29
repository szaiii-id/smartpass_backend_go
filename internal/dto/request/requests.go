package request

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type CreateOrderRequest struct {
	EventID  uint64 `json:"event_id"`
	Quantity int    `json:"quantity"`
}

type ValidateTicketRequest struct {
	TicketCode string `json:"ticket_code"`
}
