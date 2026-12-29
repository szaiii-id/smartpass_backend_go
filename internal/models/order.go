package models

import "time"

type Order struct {
	ID           uint64  `gorm:"primaryKey" json:"id"`
	UserID       uint64  `gorm:"column:user_id;not null;index" json:"user_id"`
	EventID      uint64  `gorm:"column:event_id;not null;index" json:"event_id"`
	Quantity     int     `gorm:"not null" json:"quantity"`
	TotalAmount  int64   `gorm:"column:total_amount;not null" json:"total_amount"`
	Status       string  `gorm:"size:20;not null;index" json:"status"`
	PaymentProof *string `gorm:"column:payment_proof;size:255" json:"-"`
	// ExpiresAt is when an unpaid pending order releases its held quota.
	// NULL only on legacy rows; every new pending order gets a deadline.
	ExpiresAt *time.Time `gorm:"column:expires_at;index" json:"-"`

	// Set by the admin verification flow, never by the mobile contract.
	PaymentStatus    string     `gorm:"column:payment_status;size:20;not null;default:'unverified'" json:"-"`
	VerifiedAt       *time.Time `gorm:"column:verified_at" json:"-"`
	VerifiedBy       *uint64    `gorm:"column:verified_by" json:"-"`
	VerificationNote *string    `gorm:"column:verification_note;size:255" json:"-"`

	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Event Event `gorm:"foreignKey:EventID" json:"-"`
	User  User  `gorm:"foreignKey:UserID" json:"-"`
}

func (Order) TableName() string { return "orders" }
