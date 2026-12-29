package response

type OrderCreated struct {
	OrderID     uint64 `json:"order_id"`
	Quantity    int    `json:"quantity"`
	TotalAmount int64  `json:"total_amount"`
	Status      string `json:"status"`
}

type CreateOrder struct {
	Data OrderCreated `json:"data"`
}

type TicketBrief struct {
	ID         uint64 `json:"id"`
	TicketCode string `json:"ticket_code"`
	Status     string `json:"status"`
}

type OrderPaid struct {
	OrderID uint64        `json:"order_id"`
	Status  string        `json:"status"`
	Tickets []TicketBrief `json:"tickets"`
}

type PayOrder struct {
	Data OrderPaid `json:"data"`
}
