package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/models"
)

const expiryReleaseBatch = 100

type orderRepository struct {
	db  *gorm.DB
	loc *time.Location
}

func NewOrderRepository(db *gorm.DB, loc *time.Location) OrderRepository {
	return &orderRepository{db: db, loc: loc}
}

// Create reserves event quota and inserts the pending order in one
// transaction. The guarded UPDATE is what prevents overselling when several
// customers check out for the last seats at the same time.
func (r *orderRepository) Create(ctx context.Context, order *models.Order) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := order.CreatedAt
		if now.IsZero() {
			now = time.Now().In(r.loc)
		}
		result := tx.Model(&models.Event{}).
			Where("id = ? AND quota_remaining >= ?", order.EventID, order.Quantity).
			Updates(map[string]any{
				"quota_remaining": gorm.Expr("quota_remaining - ?", order.Quantity),
				"updated_at":      now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return apperr.ErrQuotaExceeded
		}
		return tx.Create(order).Error
	})
}

// Pay turns a held pending order into a paid order and issues one UUID v4
// ticket per seat. Quota was already reserved at creation, so payment never
// touches quota_remaining. If the hold has lapsed, the order is expired and
// its quota is released in the same transaction before ErrOrderExpired is
// returned to the caller.
func (r *orderRepository) Pay(
	ctx context.Context,
	orderID, userID uint64,
	proofPath string,
) (*models.Order, []models.Ticket, error) {
	var (
		order   models.Order
		tickets []models.Ticket
		expired bool
	)

	now := time.Now().In(r.loc)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", orderID, userID).
			First(&order).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.ErrOrderNotFound
		}
		if err != nil {
			return err
		}
		if order.Status != "pending" {
			return apperr.ErrOrderAlreadyPaid
		}
		if order.ExpiresAt != nil && !now.Before(*order.ExpiresAt) {
			if _, err := expireOrder(tx, &order, now); err != nil {
				return err
			}
			expired = true
			return nil
		}

		proof := proofPath
		if err := tx.Model(&models.Order{}).
			Where("id = ?", order.ID).
			Updates(map[string]any{
				"status":        "paid",
				"payment_proof": proof,
				"updated_at":    now,
			}).Error; err != nil {
			return err
		}

		tickets = make([]models.Ticket, 0, order.Quantity)
		for i := 0; i < order.Quantity; i++ {
			tickets = append(tickets, models.Ticket{
				OrderID:    order.ID,
				EventID:    order.EventID,
				UserID:     order.UserID,
				TicketCode: uuid.NewString(),
				Status:     "paid",
				CreatedAt:  now,
				UpdatedAt:  now,
			})
		}
		if err := tx.Create(&tickets).Error; err != nil {
			return err
		}

		order.Status = "paid"
		order.PaymentProof = &proof
		order.UpdatedAt = now
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if expired {
		return nil, nil, apperr.ErrOrderExpired
	}
	return &order, tickets, nil
}

// ReleaseExpired expires pending orders whose hold has lapsed and returns
// their quota to the event. It runs in short locked batches, uses SKIP LOCKED
// so multiple sweepers do not contend, and is idempotent because expireOrder
// only acts on rows still in pending status.
func (r *orderRepository) ReleaseExpired(ctx context.Context, now time.Time) (int64, error) {
	now = now.In(r.loc)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		var released int64
		err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var orders []models.Order
			err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
				Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", "pending", now).
				Order("id ASC").
				Limit(expiryReleaseBatch).
				Find(&orders).Error
			if err != nil {
				return err
			}
			for i := range orders {
				expired, err := expireOrder(tx, &orders[i], now)
				if err != nil {
					return err
				}
				if expired {
					released++
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += released
		if released < expiryReleaseBatch {
			return total, nil
		}
	}
}

// expireOrder transitions a pending order to expired and returns its held
// quota to the event. Callers must hold the order row lock. The conditional
// status in the UPDATE guarantees quota is never returned twice; the boolean
// reports whether this call actually performed the transition.
func expireOrder(tx *gorm.DB, order *models.Order, now time.Time) (bool, error) {
	result := tx.Model(&models.Order{}).
		Where("id = ? AND status = ?", order.ID, "pending").
		Updates(map[string]any{
			"status":     "expired",
			"updated_at": now,
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	if err := tx.Model(&models.Event{}).
		Where("id = ?", order.EventID).
		Updates(map[string]any{
			"quota_remaining": gorm.Expr("quota_remaining + ?", order.Quantity),
			"updated_at":      now,
		}).Error; err != nil {
		return false, err
	}
	order.Status = "expired"
	order.UpdatedAt = now
	return true, nil
}
