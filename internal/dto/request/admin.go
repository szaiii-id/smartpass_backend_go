package request

// AdminEventRequest is shared by create (all fields required) and update
// (only the fields present are changed).
type AdminEventRequest struct {
	Title     *string `json:"title"`
	EventDate *string `json:"event_date"`
	Location  *string `json:"location"`
	Price     *int64  `json:"price"`
	Quota     *int    `json:"quota"`
}

type AdminVerifyOrderRequest struct {
	Decision string  `json:"decision"`
	Note     *string `json:"note"`
}

type AdminUserUpdateRequest struct {
	Role     *string `json:"role"`
	IsActive *bool   `json:"is_active"`
}
