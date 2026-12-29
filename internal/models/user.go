package models

import "time"

type User struct {
	ID           uint64    `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"size:191;not null" json:"name"`
	Email        string    `gorm:"size:191;not null;uniqueIndex" json:"email"`
	PasswordHash string    `gorm:"column:password_hash;size:255;not null" json:"-"`
	Role         string    `gorm:"size:20;not null;index" json:"role"`
	IsActive     bool      `gorm:"column:is_active;not null;default:true" json:"-"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

func (User) TableName() string { return "users" }

type ApiToken struct {
	ID         uint64     `gorm:"primaryKey" json:"-"`
	UserID     uint64     `gorm:"column:user_id;not null;index" json:"-"`
	TokenHash  string     `gorm:"column:token_hash;size:64;not null;uniqueIndex" json:"-"`
	ExpiresAt  time.Time  `gorm:"column:expires_at;not null" json:"-"`
	LastUsedAt *time.Time `gorm:"column:last_used_at" json:"-"`
	CreatedAt  time.Time  `json:"-"`

	User User `gorm:"foreignKey:UserID" json:"-"`
}

func (ApiToken) TableName() string { return "api_tokens" }
