package models

import "time"

type Event struct {
	ID             uint64    `gorm:"primaryKey" json:"id"`
	Title          string    `gorm:"size:191;not null;index" json:"title"`
	EventDate      time.Time `gorm:"column:event_date;not null;index" json:"event_date"`
	Location       string    `gorm:"size:191;not null" json:"location"`
	Price          int64     `gorm:"not null" json:"price"`
	Quota          int       `gorm:"not null" json:"quota"`
	QuotaRemaining int       `gorm:"column:quota_remaining;not null" json:"quota_remaining"`
	CreatedAt      time.Time `json:"-"`
	UpdatedAt      time.Time `json:"-"`
}

func (Event) TableName() string { return "events" }
