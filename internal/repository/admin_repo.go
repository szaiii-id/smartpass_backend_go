package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/models"
)

type adminRepository struct {
	db *gorm.DB
}

func NewAdminRepository(db *gorm.DB) AdminRepository {
	return &adminRepository{db: db}
}

// ── Events ────────────────────────────────────────────────────────────────

func (r *adminRepository) ListEvents(ctx context.Context, search string, limit, offset int) ([]models.Event, int64, error) {
	base := r.db.WithContext(ctx).Model(&models.Event{})
	if search != "" {
		like := "%" + search + "%"
		base = base.Where("title LIKE ? OR location LIKE ?", like, like)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var events []models.Event
	if err := base.Order("event_date ASC, id ASC").
		Limit(limit).
		Offset(offset).
		Find(&events).Error; err != nil {
		return nil, 0, err
	}
	return events, total, nil
}

func (r *adminRepository) FindEvent(ctx context.Context, id uint64) (*models.Event, error) {
	var event models.Event
	err := r.db.WithContext(ctx).First(&event, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func (r *adminRepository) CreateEvent(ctx context.Context, event *models.Event) error {
	return r.db.WithContext(ctx).Create(event).Error
}

func (r *adminRepository) UpdateEvent(ctx context.Context, event *models.Event) error {
	return r.db.WithContext(ctx).Save(event).Error
}

func (r *adminRepository) DeleteEvent(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&models.Event{}, id).Error
}

func (r *adminRepository) CountOrdersByEvent(ctx context.Context, eventID uint64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.Order{}).
		Where("event_id = ?", eventID).
		Count(&count).Error
	return count, err
}

func (r *adminRepository) CreateAuditLog(ctx context.Context, entry *models.AdminAuditLog) error {
	return r.db.WithContext(ctx).Create(entry).Error
}

// ── Orders ────────────────────────────────────────────────────────────────

func (r *adminRepository) ListOrders(ctx context.Context, filter AdminOrderFilter, limit, offset int) ([]models.Order, int64, error) {
	base := r.db.WithContext(ctx).Model(&models.Order{})
	if filter.Status != "" {
		base = base.Where("status = ?", filter.Status)
	}
	if filter.PaymentStatus != "" {
		base = base.Where("payment_status = ?", filter.PaymentStatus)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []models.Order
	if err := base.Preload("User").Preload("Event").
		Order("id DESC").
		Limit(limit).
		Offset(offset).
		Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

func (r *adminRepository) FindOrder(ctx context.Context, id uint64) (*models.Order, error) {
	var order models.Order
	err := r.db.WithContext(ctx).Preload("User").Preload("Event").First(&order, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrOrderNotFound
	}
	if err != nil {
		return nil, err
	}
	return &order, nil
}

// VerifyOrderPayment approves the uploaded proof, or rejects it and rolls the
// order back: paid tickets are cancelled and the event quota is restored.
func (r *adminRepository) VerifyOrderPayment(ctx context.Context, orderID, adminID uint64, approve bool, note *string, now time.Time) (*models.Order, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order models.Order
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.ErrOrderNotFound
		}
		if err != nil {
			return err
		}
		if order.Status != "paid" {
			return apperr.ErrOrderNotPaid
		}

		updates := map[string]any{
			"verified_at": now,
			"verified_by": adminID,
			"updated_at":  now,
		}
		if note != nil {
			updates["verification_note"] = *note
		}

		if approve {
			if order.PaymentStatus == "verified" {
				return apperr.ErrOrderAlreadyVerified
			}
			updates["payment_status"] = "verified"
			return tx.Model(&models.Order{}).Where("id = ?", order.ID).Updates(updates).Error
		}

		var used int64
		if err := tx.Model(&models.Ticket{}).
			Where("order_id = ? AND status = ?", order.ID, "used").
			Count(&used).Error; err != nil {
			return err
		}
		if used > 0 {
			return apperr.ErrOrderHasUsedTickets
		}

		var event models.Event
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&event, order.EventID).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Ticket{}).
			Where("order_id = ? AND status = ?", order.ID, "paid").
			Update("status", "cancelled").Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Event{}).
			Where("id = ?", event.ID).
			Update("quota_remaining", gorm.Expr("quota_remaining + ?", order.Quantity)).Error; err != nil {
			return err
		}

		updates["status"] = "cancelled"
		updates["payment_status"] = "rejected"
		return tx.Model(&models.Order{}).Where("id = ?", order.ID).Updates(updates).Error
	})
	if err != nil {
		return nil, err
	}
	return r.FindOrder(ctx, orderID)
}

// ── Users ─────────────────────────────────────────────────────────────────

func (r *adminRepository) ListUsers(ctx context.Context, search string, limit, offset int) ([]models.User, int64, error) {
	base := r.db.WithContext(ctx).Model(&models.User{})
	if search != "" {
		like := "%" + search + "%"
		base = base.Where("name LIKE ? OR email LIKE ?", like, like)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []models.User
	if err := base.Order("id ASC").Limit(limit).Offset(offset).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func (r *adminRepository) FindUser(ctx context.Context, id uint64) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// UpdateUser saves the user and, when asked, revokes every session in the same
// transaction so a role change or deactivation takes effect immediately.
func (r *adminRepository) UpdateUser(ctx context.Context, user *models.User, revokeTokens bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(user).Error; err != nil {
			return err
		}
		if !revokeTokens {
			return nil
		}
		return tx.Where("user_id = ?", user.ID).Delete(&models.ApiToken{}).Error
	})
}

func (r *adminRepository) CountActiveAdmins(ctx context.Context, excludeUserID uint64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.User{}).
		Where("role = ? AND is_active = ? AND id <> ?", "admin", true, excludeUserID).
		Count(&count).Error
	return count, err
}

// ── Reports ───────────────────────────────────────────────────────────────

func (r *adminRepository) SalesReport(ctx context.Context, from, to time.Time) (SalesTotals, []SalesByEvent, error) {
	var rows []struct {
		EventID uint64
		Title   string
		Orders  int64
		Revenue int64
		Tickets int64
	}
	err := r.db.WithContext(ctx).
		Table("orders AS o").
		Select("e.id AS event_id, e.title, COUNT(o.id) AS orders, COALESCE(SUM(o.total_amount), 0) AS revenue, COALESCE(SUM(o.quantity), 0) AS tickets").
		Joins("JOIN events AS e ON e.id = o.event_id").
		Where("o.status = ? AND o.updated_at >= ? AND o.updated_at < ?", "paid", from, to).
		Group("e.id, e.title").
		Order("revenue DESC, e.title ASC").
		Scan(&rows).Error
	if err != nil {
		return SalesTotals{}, nil, err
	}

	var totals SalesTotals
	events := make([]SalesByEvent, 0, len(rows))
	for _, row := range rows {
		totals.Orders += row.Orders
		totals.Revenue += row.Revenue
		totals.Tickets += row.Tickets
		events = append(events, SalesByEvent{
			EventID: row.EventID,
			Title:   row.Title,
			Orders:  row.Orders,
			Revenue: row.Revenue,
			Tickets: row.Tickets,
		})
	}
	return totals, events, nil
}
