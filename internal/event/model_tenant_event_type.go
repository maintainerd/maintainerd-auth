package event

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TenantEventType represents the per-tenant master switch for an event type.
// Absence of a row means enabled (default-on); only deliberate "off" overrides are stored.
type TenantEventType struct {
	TenantEventTypeID   int64     `gorm:"column:tenant_event_type_id;primaryKey;autoIncrement"`
	TenantEventTypeUUID uuid.UUID `gorm:"column:tenant_event_type_uuid;type:uuid;uniqueIndex;not null"`
	TenantID            int64     `gorm:"column:tenant_id;not null"`
	EventTypeID         int64     `gorm:"column:event_type_id;not null"`
	// No GORM `default:` here: GORM drops a false from the INSERT when the column
	// has a default, so the first switch-off was stored as enabled (PLT-042). The
	// service always sets the value; the migration keeps the column default.
	Enabled   bool      `gorm:"column:enabled;not null"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

func (TenantEventType) TableName() string { return "tenant_event_types" }

func (t *TenantEventType) BeforeCreate(tx *gorm.DB) error {
	if t.TenantEventTypeUUID == uuid.Nil {
		t.TenantEventTypeUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
