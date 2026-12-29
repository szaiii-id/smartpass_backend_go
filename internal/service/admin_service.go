package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
)

// EventInput carries only the fields an admin sent; nil means "leave as is".
type EventInput struct {
	Title     *string
	EventDate *time.Time
	Location  *string
	Price     *int64
	Quota     *int
}

// UserInput carries only the fields an admin sent; nil means "leave as is".
type UserInput struct {
	Role     *string
	IsActive *bool
}

type AdminService interface {
	ListEvents(ctx context.Context, search string, page, perPage int) ([]models.Event, int64, error)
	CreateEvent(ctx context.Context, adminID uint64, input EventInput) (*models.Event, error)
	UpdateEvent(ctx context.Context, adminID, eventID uint64, input EventInput) (*models.Event, error)
	DeleteEvent(ctx context.Context, adminID, eventID uint64) error

	ListOrders(ctx context.Context, status, paymentStatus string, page, perPage int) ([]models.Order, int64, error)
	GetOrder(ctx context.Context, orderID uint64) (*models.Order, error)
	VerifyOrder(ctx context.Context, adminID, orderID uint64, approve bool, note *string) (*models.Order, error)

	ListUsers(ctx context.Context, search string, page, perPage int) ([]models.User, int64, error)
	UpdateUser(ctx context.Context, adminID, userID uint64, input UserInput) (*models.User, error)

	SalesReport(ctx context.Context, from, to time.Time) (repository.SalesTotals, []repository.SalesByEvent, error)
}

type adminService struct {
	repo repository.AdminRepository
	loc  *time.Location
}

func NewAdminService(repo repository.AdminRepository, loc *time.Location) AdminService {
	return &adminService{repo: repo, loc: loc}
}

// ── Events ────────────────────────────────────────────────────────────────

func (s *adminService) ListEvents(ctx context.Context, search string, page, perPage int) ([]models.Event, int64, error) {
	page, perPage = clampPagination(page, perPage)
	return s.repo.ListEvents(ctx, strings.TrimSpace(search), perPage, (page-1)*perPage)
}

func (s *adminService) CreateEvent(ctx context.Context, adminID uint64, input EventInput) (*models.Event, error) {
	now := time.Now().In(s.loc)
	event := &models.Event{
		Title:          *input.Title,
		EventDate:      *input.EventDate,
		Location:       *input.Location,
		Price:          *input.Price,
		Quota:          *input.Quota,
		QuotaRemaining: *input.Quota,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateEvent(ctx, event); err != nil {
		return nil, err
	}
	s.audit(ctx, adminID, "event.create", "event", event.ID, map[string]any{
		"title": event.Title,
		"quota": event.Quota,
	})
	return event, nil
}

func (s *adminService) UpdateEvent(ctx context.Context, adminID, eventID uint64, input EventInput) (*models.Event, error) {
	event, err := s.repo.FindEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}

	changed := make([]string, 0, 5)
	if input.Title != nil {
		event.Title = *input.Title
		changed = append(changed, "title")
	}
	if input.EventDate != nil {
		event.EventDate = *input.EventDate
		changed = append(changed, "event_date")
	}
	if input.Location != nil {
		event.Location = *input.Location
		changed = append(changed, "location")
	}
	if input.Price != nil {
		event.Price = *input.Price
		changed = append(changed, "price")
	}
	if input.Quota != nil {
		sold := event.Quota - event.QuotaRemaining
		if *input.Quota < sold {
			return nil, apperr.ErrQuotaBelowSold
		}
		if *input.Quota != event.Quota {
			changed = append(changed, "quota")
		}
		event.Quota = *input.Quota
		event.QuotaRemaining = *input.Quota - sold
	}

	if len(changed) == 0 {
		return event, nil
	}
	event.UpdatedAt = time.Now().In(s.loc)
	if err := s.repo.UpdateEvent(ctx, event); err != nil {
		return nil, err
	}
	s.audit(ctx, adminID, "event.update", "event", event.ID, map[string]any{"fields": changed})
	return event, nil
}

func (s *adminService) DeleteEvent(ctx context.Context, adminID, eventID uint64) error {
	event, err := s.repo.FindEvent(ctx, eventID)
	if err != nil {
		return err
	}
	count, err := s.repo.CountOrdersByEvent(ctx, eventID)
	if err != nil {
		return err
	}
	if count > 0 {
		return apperr.ErrEventHasOrders
	}
	if err := s.repo.DeleteEvent(ctx, eventID); err != nil {
		return err
	}
	s.audit(ctx, adminID, "event.delete", "event", event.ID, map[string]any{"title": event.Title})
	return nil
}

// ── Orders ────────────────────────────────────────────────────────────────

func (s *adminService) ListOrders(ctx context.Context, status, paymentStatus string, page, perPage int) ([]models.Order, int64, error) {
	page, perPage = clampPagination(page, perPage)
	filter := repository.AdminOrderFilter{
		Status:        strings.TrimSpace(status),
		PaymentStatus: strings.TrimSpace(paymentStatus),
	}
	return s.repo.ListOrders(ctx, filter, perPage, (page-1)*perPage)
}

func (s *adminService) GetOrder(ctx context.Context, orderID uint64) (*models.Order, error) {
	return s.repo.FindOrder(ctx, orderID)
}

func (s *adminService) VerifyOrder(ctx context.Context, adminID, orderID uint64, approve bool, note *string) (*models.Order, error) {
	order, err := s.repo.VerifyOrderPayment(ctx, orderID, adminID, approve, note, time.Now().In(s.loc))
	if err != nil {
		return nil, err
	}
	action := "order.reject"
	if approve {
		action = "order.verify"
	}
	s.audit(ctx, adminID, action, "order", order.ID, map[string]any{
		"status":         order.Status,
		"payment_status": order.PaymentStatus,
	})
	return order, nil
}

// ── Users ─────────────────────────────────────────────────────────────────

func (s *adminService) ListUsers(ctx context.Context, search string, page, perPage int) ([]models.User, int64, error) {
	page, perPage = clampPagination(page, perPage)
	return s.repo.ListUsers(ctx, strings.TrimSpace(search), perPage, (page-1)*perPage)
}

func (s *adminService) UpdateUser(ctx context.Context, adminID, userID uint64, input UserInput) (*models.User, error) {
	user, err := s.repo.FindUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	self := adminID == userID
	if self {
		if input.IsActive != nil && !*input.IsActive {
			return nil, apperr.ErrCannotModifySelf
		}
		if input.Role != nil && *input.Role != "admin" {
			return nil, apperr.ErrCannotModifySelf
		}
	}

	changed := false
	revoke := false

	if input.Role != nil && *input.Role != user.Role {
		if !validRole(*input.Role) {
			return nil, apperr.ErrInvalidRole
		}
		if user.Role == "admin" && user.IsActive {
			others, err := s.repo.CountActiveAdmins(ctx, user.ID)
			if err != nil {
				return nil, err
			}
			if others == 0 {
				return nil, apperr.ErrLastAdmin
			}
		}
		user.Role = *input.Role
		changed = true
		revoke = true
	}

	if input.IsActive != nil && *input.IsActive != user.IsActive {
		if !*input.IsActive && user.Role == "admin" && user.IsActive {
			others, err := s.repo.CountActiveAdmins(ctx, user.ID)
			if err != nil {
				return nil, err
			}
			if others == 0 {
				return nil, apperr.ErrLastAdmin
			}
		}
		user.IsActive = *input.IsActive
		changed = true
		if !*input.IsActive {
			revoke = true
		}
	}

	if !changed {
		return user, nil
	}
	user.UpdatedAt = time.Now().In(s.loc)
	if err := s.repo.UpdateUser(ctx, user, revoke); err != nil {
		return nil, err
	}
	s.audit(ctx, adminID, "user.update", "user", user.ID, map[string]any{
		"role":           user.Role,
		"is_active":      user.IsActive,
		"revoked_tokens": revoke,
	})
	return user, nil
}

// ── Reports ───────────────────────────────────────────────────────────────

func (s *adminService) SalesReport(ctx context.Context, from, to time.Time) (repository.SalesTotals, []repository.SalesByEvent, error) {
	return s.repo.SalesReport(ctx, from, to)
}

// ── Helpers ───────────────────────────────────────────────────────────────

func validRole(role string) bool {
	switch role {
	case "customer", "officer", "admin":
		return true
	default:
		return false
	}
}

// audit never fails the admin action: the change already happened, and losing
// an audit row is preferable to reporting a false error.
func (s *adminService) audit(ctx context.Context, adminID uint64, action, entity string, entityID uint64, detail map[string]any) {
	raw, err := json.Marshal(detail)
	if err != nil {
		slog.WarnContext(ctx, "gagal menyusun detail audit", "error", err)
		return
	}
	text := string(raw)
	entry := &models.AdminAuditLog{
		UserID:    adminID,
		Action:    action,
		Entity:    entity,
		EntityID:  entityID,
		Detail:    &text,
		CreatedAt: time.Now().In(s.loc),
	}
	if err := s.repo.CreateAuditLog(ctx, entry); err != nil {
		slog.WarnContext(ctx, "gagal menulis audit log", "error", err, "action", action)
	}
}

func clampPagination(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	return page, perPage
}
