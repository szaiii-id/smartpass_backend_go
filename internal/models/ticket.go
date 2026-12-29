package models

import "time"

type Ticket struct {
	ID         uint64     `gorm:"primaryKey" json:"id"`
	OrderID    uint64     `gorm:"column:order_id;not null;index" json:"order_id"`
	EventID    uint64     `gorm:"column:event_id;not null;index" json:"event_id"`
	UserID     uint64     `gorm:"column:user_id;not null;index" json:"user_id"`
	TicketCode string     `gorm:"column:ticket_code;size:36;not null;uniqueIndex" json:"ticket_code"`
	Status     string     `gorm:"size:20;not null;index" json:"status"`
	UsedAt     *time.Time `gorm:"column:used_at" json:"used_at"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"-"`

	Event Event `gorm:"foreignKey:EventID" json:"event"`
	Order Order `gorm:"foreignKey:OrderID" json:"-"`
	User  User  `gorm:"foreignKey:UserID" json:"-"`
}

func (Ticket) TableName() string { return "tickets" }
