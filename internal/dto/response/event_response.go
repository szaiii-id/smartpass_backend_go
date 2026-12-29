package response

type Event struct {
	ID             uint64 `json:"id"`
	Title          string `json:"title"`
	EventDate      string `json:"event_date"`
	Location       string `json:"location"`
	Price          int64  `json:"price"`
	Quota          int    `json:"quota"`
	QuotaRemaining int    `json:"quota_remaining"`
}

type EventList struct {
	Data []Event `json:"data"`
}
