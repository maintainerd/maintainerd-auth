package event

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Outbox represents a durable integration event record in the transactional outbox.
type Outbox struct {
	OutboxID      int64          `gorm:"column:outbox_id;primaryKey;autoIncrement"`
	OutboxUUID    uuid.UUID      `gorm:"column:outbox_uuid;type:uuid;uniqueIndex;not null"`
	EventID       uuid.UUID      `gorm:"column:event_id;type:uuid;not null"`
	EventType     string         `gorm:"column:event_type;type:varchar(100);not null"`
	EventVersion  int            `gorm:"column:event_version;not null;default:1"`
	TenantID      int64          `gorm:"column:tenant_id;not null"`
	ActorUserID   *int64         `gorm:"column:actor_user_id"`
	SubjectUUID   *uuid.UUID     `gorm:"column:subject_uuid;type:uuid"`
	SubjectType   string         `gorm:"column:subject_type;type:varchar(50)"`
	ChangedFields datatypes.JSON `gorm:"column:changed_fields;type:jsonb;default:'[]'"`
	Payload       datatypes.JSON `gorm:"column:payload;type:jsonb;not null;default:'{}'"`
	OccurredAt    time.Time      `gorm:"column:occurred_at;not null;autoCreateTime"`
	TraceID       string         `gorm:"column:trace_id;type:varchar(255)"`
	RequestID     string         `gorm:"column:request_id;type:varchar(255)"`
	IsPublished   bool           `gorm:"column:is_published;not null;default:false"`
	PublishedAt   *time.Time     `gorm:"column:published_at"`
	// Per-arm delivery state (nil until that arm completes). Decouples the webhook
	// and broker arms so a failure in one never re-drives the other on re-claim.
	WebhookDeliveredAt *time.Time `gorm:"column:webhook_delivered_at"`
	BrokerPublishedAt  *time.Time `gorm:"column:broker_published_at"`
	ClaimedAt          *time.Time `gorm:"column:claimed_at"`
	CreatedAt          time.Time  `gorm:"column:created_at;autoCreateTime"`
}

func (Outbox) TableName() string { return "integration_event_outbox" }

func (o *Outbox) BeforeCreate(tx *gorm.DB) error {
	if o.OutboxUUID == uuid.Nil {
		o.OutboxUUID = uuid.Must(uuid.NewV7())
	}
	if o.EventID == uuid.Nil {
		o.EventID = uuid.Must(uuid.NewV7())
	}
	return nil
}
