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

type ticketRepository struct {
	db  *gorm.DB
	loc *time.Location
}

func NewTicketRepository(db *gorm.DB, loc *time.Location) TicketRepository {
	return &ticketRepository{db: db, loc: loc}
}

func (r *ticketRepository) ListByUser(ctx context.Context, userID uint64) ([]models.Ticket, error) {
	var tickets []models.Ticket
	err := r.db.WithContext(ctx).
		Preload("Event").
		Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Find(&tickets).Error
	if err != nil {
		return nil, err
	}
	return tickets, nil
}

// Validate atomically marks a paid ticket as used. The row lock plus the
// conditional UPDATE guarantee that two simultaneous scans can never both
// succeed.
func (r *ticketRepository) Validate(ctx context.Context, ticketCode string) (*models.Ticket, error) {
	var ticket models.Ticket

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("User").
			Preload("Event").
			Where("ticket_code = ?", ticketCode).
			First(&ticket).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.ErrTicketNotFound
		}
		if err != nil {
			return err
		}

		switch ticket.Status {
		case "used":
			return apperr.ErrTicketUsed
		case "paid":
			// continue
		default:
			return apperr.ErrTicketInvalid
		}

		now := time.Now().In(r.loc)
		result := tx.Model(&models.Ticket{}).
			Where("id = ? AND status = ?", ticket.ID, "paid").
			Updates(map[string]any{
				"status":     "used",
				"used_at":    now,
				"updated_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// Another request won the race after our lock was released. Reload
			// so the response can still show the real used_at value.
			if err := tx.Where("id = ?", ticket.ID).First(&ticket).Error; err != nil {
				return err
			}
			return apperr.ErrTicketUsed
		}

		ticket.Status = "used"
		ticket.UsedAt = &now
		return nil
	})

	return &ticket, err
}
