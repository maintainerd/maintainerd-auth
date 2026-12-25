package authevent

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AuthEvent represents a security event stored in the auth_events table.
// Events are immutable (append-only) following OWASP tamper-protection guidance.
type AuthEvent struct {
	// autoIncrement is explicit: GORM does not assume it for one column of a
	// composite key and wrote 0 instead of leaving the sequence to fill it (DAT-030).
	AuthEventID   int64          `gorm:"column:auth_event_id;primaryKey;autoIncrement;not null"`
	AuthEventUUID uuid.UUID      `gorm:"column:auth_event_uuid;type:uuid;not null"`
	TenantID      int64          `gorm:"column:tenant_id;not null"`
	ActorUserID   *int64         `gorm:"column:actor_user_id"`
	TargetUserID  *int64         `gorm:"column:target_user_id;index:idx_auth_events_target,composite:created_at"`
	IPAddress     string         `gorm:"column:ip_address;type:inet;serializer:nullempty"`
	UserAgent     *string        `gorm:"column:user_agent;type:text"`
	Category      string         `gorm:"column:category;type:varchar(20);not null"`
	EventType     string         `gorm:"column:event_type;type:varchar(60);not null"`
	Severity      string         `gorm:"column:severity;type:varchar(10);not null;default:INFO"`
	Result        string         `gorm:"column:result;type:varchar(10);not null"`
	Description   *string        `gorm:"column:description;type:text"`
	ErrorReason   *string        `gorm:"column:error_reason;type:varchar(255)"`
	TraceID       *string        `gorm:"column:trace_id;type:varchar(32)"`
	Metadata      datatypes.JSON `gorm:"column:metadata;type:jsonb;default:'{}'"`
	CreatedAt     time.Time      `gorm:"column:created_at;primaryKey;autoCreateTime;not null"`

	// Relationships
}

// TableName returns the database table name for GORM.
func (AuthEvent) TableName() string {
	return "auth_events"
}

// BeforeCreate generates a UUID if one is not already set.
func (ae *AuthEvent) BeforeCreate(_ *gorm.DB) error {
	if ae.AuthEventUUID == uuid.Nil {
		ae.AuthEventUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
