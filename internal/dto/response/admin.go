package response

type Pagination struct {
	Page    int   `json:"page"`
	PerPage int   `json:"per_page"`
	Total   int64 `json:"total"`
}

type AdminEventList struct {
	Data []Event    `json:"data"`
	Meta Pagination `json:"meta"`
}

type AdminEvent struct {
	Data Event `json:"data"`
}

type AdminOrder struct {
	ID               uint64  `json:"id"`
	UserID           uint64  `json:"user_id"`
	UserName         string  `json:"user_name"`
	UserEmail        string  `json:"user_email"`
	EventID          uint64  `json:"event_id"`
	EventTitle       string  `json:"event_title"`
	Quantity         int     `json:"quantity"`
	TotalAmount      int64   `json:"total_amount"`
	Status           string  `json:"status"`
	PaymentStatus    string  `json:"payment_status"`
	PaymentProof     *string `json:"payment_proof"`
	VerifiedAt       *string `json:"verified_at"`
	VerificationNote *string `json:"verification_note"`
	ExpiresAt        *string `json:"expires_at"`
	CreatedAt        string  `json:"created_at"`
}

type AdminOrderList struct {
	Data []AdminOrder `json:"data"`
	Meta Pagination   `json:"meta"`
}

type AdminOrderDetail struct {
	Data AdminOrder `json:"data"`
}

type AdminUser struct {
	ID        uint64 `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
}

type AdminUserList struct {
	Data []AdminUser `json:"data"`
	Meta Pagination  `json:"meta"`
}

type AdminUserDetail struct {
	Data AdminUser `json:"data"`
}

type SalesTotals struct {
	Orders  int64 `json:"orders"`
	Revenue int64 `json:"revenue"`
	Tickets int64 `json:"tickets"`
}

type SalesEvent struct {
	EventID uint64 `json:"event_id"`
	Title   string `json:"title"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
	Tickets int64  `json:"tickets"`
}

type SalesReport struct {
	From   string       `json:"from"`
	To     string       `json:"to"`
	Totals SalesTotals  `json:"totals"`
	Events []SalesEvent `json:"events"`
}
