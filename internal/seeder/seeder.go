package seeder

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"smartpass_api/internal/config"
	"smartpass_api/internal/models"
)

type seedUser struct {
	Name     string
	Email    string
	Password string
	Role     string
}

type seedEvent struct {
	Title    string
	Date     time.Time
	Location string
	Price    int64
	Quota    int
}

type seedOrder struct {
	CustomerEmail string
	EventTitle    string
	Quantity      int
	Status        string
	UsedTickets   int
}

// Seed creates the demo data required by the practicum. It is idempotent:
// users and events are matched by their unique fields, while demo orders are
// only created when the orders table is still empty.
func Seed(db *gorm.DB, cfg *config.Config) error {
	loc := cfg.Location
	now := time.Now().In(loc)

	users := []seedUser{
		{Name: "Customer Demo", Email: "customer@smartpass.id", Password: "password123", Role: "customer"},
		{Name: "Officer Demo", Email: "officer@smartpass.id", Password: "password123", Role: "officer"},
		{Name: "Admin SmartPass", Email: "admin@smartpass.id", Password: "admin123", Role: "admin"},
		{Name: "Budi Santoso", Email: "budi@smartpass.id", Password: "password123", Role: "customer"},
		{Name: "Siti Aminah", Email: "siti@smartpass.id", Password: "password123", Role: "customer"},
		{Name: "Rizky Pratama", Email: "rizky@smartpass.id", Password: "password123", Role: "customer"},
		{Name: "Dewi Lestari", Email: "dewi@smartpass.id", Password: "password123", Role: "customer"},
	}

	for _, item := range users {
		var existing models.User
		err := db.Where("email = ?", item.Email).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("memeriksa user %s: %w", item.Email, err)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(item.Password), 12)
		if err != nil {
			return fmt.Errorf("hash password %s: %w", item.Email, err)
		}
		user := models.User{
			Name:         item.Name,
			Email:        item.Email,
			PasswordHash: string(hash),
			Role:         item.Role,
			IsActive:     true,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := db.Create(&user).Error; err != nil {
			return fmt.Errorf("membuat user %s: %w", item.Email, err)
		}
	}

	events := []seedEvent{
		{Title: "Konser Musik Nusantara", Date: time.Date(2026, 12, 20, 19, 0, 0, 0, loc), Location: "Gedung Serba Guna Banjarmasin", Price: 150000, Quota: 100},
		{Title: "Pameran Seni Rupa Nusantara", Date: time.Date(2026, 12, 27, 10, 0, 0, 0, loc), Location: "Museum Wasaka", Price: 50000, Quota: 80},
		{Title: "Festival Kuliner Banjar", Date: time.Date(2027, 1, 10, 16, 0, 0, 0, loc), Location: "Taman Kamboja", Price: 25000, Quota: 150},
		{Title: "Workshop Fotografi Dasar", Date: time.Date(2027, 1, 17, 9, 0, 0, 0, loc), Location: "Kampus FTI UNISKA", Price: 75000, Quota: 50},
		{Title: "Seminar Teknologi 2027", Date: time.Date(2027, 1, 24, 8, 30, 0, 0, loc), Location: "Aula Rektorat UNISKA", Price: 100000, Quota: 120},
		{Title: "Pertunjukan Teater Tradisional", Date: time.Date(2027, 2, 7, 19, 30, 0, 0, loc), Location: "Balai Budaya Banjarmasin", Price: 80000, Quota: 90},
		{Title: "Trip Wisata Alam Bromo", Date: time.Date(2027, 2, 14, 5, 0, 0, 0, loc), Location: "Titik Kumpul FTI", Price: 350000, Quota: 40},
		{Title: "Kompetisi E-Sport Mobile", Date: time.Date(2027, 2, 21, 13, 0, 0, 0, loc), Location: "Gedung Cyber Banjarmasin", Price: 60000, Quota: 64},
	}

	for _, item := range events {
		var existing models.Event
		err := db.Where("title = ?", item.Title).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("memeriksa event %s: %w", item.Title, err)
		}
		event := models.Event{
			Title:          item.Title,
			EventDate:      item.Date,
			Location:       item.Location,
			Price:          item.Price,
			Quota:          item.Quota,
			QuotaRemaining: item.Quota,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := db.Create(&event).Error; err != nil {
			return fmt.Errorf("membuat event %s: %w", item.Title, err)
		}
	}

	var orderCount int64
	if err := db.Model(&models.Order{}).Count(&orderCount).Error; err != nil {
		return fmt.Errorf("menghitung order: %w", err)
	}
	if orderCount > 0 {
		slog.Info("seeder selesai: data order sudah ada", "orders", orderCount)
		return nil
	}

	orders := []seedOrder{
		{CustomerEmail: "customer@smartpass.id", EventTitle: "Konser Musik Nusantara", Quantity: 2, Status: "paid", UsedTickets: 1},
		{CustomerEmail: "customer@smartpass.id", EventTitle: "Festival Kuliner Banjar", Quantity: 2, Status: "paid"},
		{CustomerEmail: "budi@smartpass.id", EventTitle: "Pameran Seni Rupa Nusantara", Quantity: 2, Status: "paid", UsedTickets: 1},
		{CustomerEmail: "budi@smartpass.id", EventTitle: "Seminar Teknologi 2027", Quantity: 2, Status: "paid"},
		{CustomerEmail: "siti@smartpass.id", EventTitle: "Workshop Fotografi Dasar", Quantity: 2, Status: "paid"},
		{CustomerEmail: "siti@smartpass.id", EventTitle: "Pertunjukan Teater Tradisional", Quantity: 2, Status: "paid"},
		{CustomerEmail: "rizky@smartpass.id", EventTitle: "Trip Wisata Alam Bromo", Quantity: 2, Status: "paid"},
		{CustomerEmail: "dewi@smartpass.id", EventTitle: "Kompetisi E-Sport Mobile", Quantity: 2, Status: "paid"},
		{CustomerEmail: "customer@smartpass.id", EventTitle: "Pameran Seni Rupa Nusantara", Quantity: 1, Status: "pending"},
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for index, item := range orders {
			var user models.User
			if err := tx.Where("email = ?", item.CustomerEmail).First(&user).Error; err != nil {
				return fmt.Errorf("mencari user %s: %w", item.CustomerEmail, err)
			}
			var event models.Event
			if err := tx.Where("title = ?", item.EventTitle).First(&event).Error; err != nil {
				return fmt.Errorf("mencari event %s: %w", item.EventTitle, err)
			}

			createdAt := now.Add(-time.Duration(index+1) * 26 * time.Hour)
			var expiresAt *time.Time
			if item.Status == "pending" {
				// The demo pending order is a live hold, not an abandoned one.
				createdAt = now
				expires := now.Add(cfg.OrderHold)
				expiresAt = &expires
			}
			order := models.Order{
				UserID:      user.ID,
				EventID:     event.ID,
				Quantity:    item.Quantity,
				TotalAmount: event.Price * int64(item.Quantity),
				Status:      item.Status,
				ExpiresAt:   expiresAt,
				CreatedAt:   createdAt,
				UpdatedAt:   createdAt,
			}
			if err := tx.Create(&order).Error; err != nil {
				return fmt.Errorf("membuat order demo %d: %w", index+1, err)
			}

			// Paid and pending orders both hold quota; only a paid order has
			// tickets issued.
			result := tx.Model(&models.Event{}).
				Where("id = ? AND quota_remaining >= ?", event.ID, item.Quantity).
				UpdateColumn("quota_remaining", gorm.Expr("quota_remaining - ?", item.Quantity))
			if result.Error != nil {
				return fmt.Errorf("mengurangi kuota event %s: %w", item.EventTitle, result.Error)
			}
			if result.RowsAffected == 0 {
				return fmt.Errorf("kuota event %s tidak mencukupi untuk data demo", item.EventTitle)
			}
			if item.Status != "paid" {
				continue
			}

			tickets := make([]models.Ticket, 0, item.Quantity)
			for i := 0; i < item.Quantity; i++ {
				status := "paid"
				var usedAt *time.Time
				if i < item.UsedTickets {
					status = "used"
					used := now.Add(-2 * time.Hour)
					usedAt = &used
				}
				tickets = append(tickets, models.Ticket{
					OrderID:    order.ID,
					EventID:    event.ID,
					UserID:     user.ID,
					TicketCode: uuid.NewString(),
					Status:     status,
					UsedAt:     usedAt,
					CreatedAt:  createdAt,
					UpdatedAt:  createdAt,
				})
			}
			if err := tx.Create(&tickets).Error; err != nil {
				return fmt.Errorf("membuat tiket demo order %d: %w", index+1, err)
			}
		}
		return nil
	})
}
