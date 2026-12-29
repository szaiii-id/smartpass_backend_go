package response

type TicketEvent struct {
	ID        uint64 `json:"id"`
	Title     string `json:"title"`
	EventDate string `json:"event_date"`
	Location  string `json:"location"`
}

type Ticket struct {
	ID         uint64      `json:"id"`
	TicketCode string      `json:"ticket_code"`
	Status     string      `json:"status"`
	UsedAt     *string     `json:"used_at"`
	Event      TicketEvent `json:"event"`
}

type MyTickets struct {
	Data []Ticket `json:"data"`
}

type ValidateSuccess struct {
	Valid       bool   `json:"valid"`
	Message     string `json:"message"`
	BuyerName   string `json:"buyer_name"`
	EventTitle  string `json:"event_title"`
	CheckedInAt string `json:"checked_in_at"`
}

type ValidateFailure struct {
	Valid      bool    `json:"valid"`
	Message    string  `json:"message"`
	BuyerName  string  `json:"buyer_name"`
	EventTitle string  `json:"event_title"`
	UsedAt     *string `json:"used_at,omitempty"`
}
