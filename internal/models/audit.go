package models

import "time"

// AdminAuditLog records a mutating admin action so every change can be traced
// back to the account that made it.
type AdminAuditLog struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	UserID    uint64    `gorm:"column:user_id;not null;index" json:"user_id"`
	Action    string    `gorm:"size:64;not null" json:"action"`
	Entity    string    `gorm:"size:32;not null" json:"entity"`
	EntityID  uint64    `gorm:"column:entity_id;not null" json:"entity_id"`
	Detail    *string   `gorm:"type:text" json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (AdminAuditLog) TableName() string { return "admin_audit_logs" }
