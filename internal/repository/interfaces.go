package repository

import (
	"context"
	"time"

	"smartpass_api/internal/models"
)

type AuthRepository interface {
	FindUserByEmail(ctx context.Context, email string) (*models.User, error)
	CreateToken(ctx context.Context, token *models.ApiToken) error
	FindToken(ctx context.Context, tokenHash string) (*models.ApiToken, error)
	TouchToken(ctx context.Context, id uint64, at time.Time) error
	DeleteToken(ctx context.Context, tokenHash string) error
}

type EventRepository interface {
	List(ctx context.Context, search string) ([]models.Event, error)
	FindByID(ctx context.Context, id uint64) (*models.Event, error)
}

type AdminRepository interface {
	ListEvents(ctx context.Context, search string, limit, offset int) ([]models.Event, int64, error)
	FindEvent(ctx context.Context, id uint64) (*models.Event, error)
	CreateEvent(ctx context.Context, event *models.Event) error
	UpdateEvent(ctx context.Context, event *models.Event) error
	DeleteEvent(ctx context.Context, id uint64) error
	CountOrdersByEvent(ctx context.Context, eventID uint64) (int64, error)
	CreateAuditLog(ctx context.Context, entry *models.AdminAuditLog) error

	ListOrders(ctx context.Context, filter AdminOrderFilter, limit, offset int) ([]models.Order, int64, error)
	FindOrder(ctx context.Context, id uint64) (*models.Order, error)
	VerifyOrderPayment(ctx context.Context, orderID, adminID uint64, approve bool, note *string, now time.Time) (*models.Order, error)

	ListUsers(ctx context.Context, search string, limit, offset int) ([]models.User, int64, error)
	FindUser(ctx context.Context, id uint64) (*models.User, error)
	UpdateUser(ctx context.Context, user *models.User, revokeTokens bool) error
	CountActiveAdmins(ctx context.Context, excludeUserID uint64) (int64, error)

	SalesReport(ctx context.Context, from, to time.Time) (SalesTotals, []SalesByEvent, error)
}

type AdminOrderFilter struct {
	Status        string
	PaymentStatus string
}

type SalesTotals struct {
	Orders  int64
	Revenue int64
	Tickets int64
}

type SalesByEvent struct {
	EventID uint64
	Title   string
	Orders  int64
	Revenue int64
	Tickets int64
}

type OrderRepository interface {
	Create(ctx context.Context, order *models.Order) error
	Pay(ctx context.Context, orderID, userID uint64, proofPath string) (*models.Order, []models.Ticket, error)
	ReleaseExpired(ctx context.Context, now time.Time) (int64, error)
}

type TicketRepository interface {
	ListByUser(ctx context.Context, userID uint64) ([]models.Ticket, error)
	Validate(ctx context.Context, ticketCode string) (*models.Ticket, error)
}
