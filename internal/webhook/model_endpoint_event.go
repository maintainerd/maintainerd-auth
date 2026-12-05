package webhook

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WebhookEndpointEvent represents an M:N subscription — one webhook endpoint
// subscribed to one event type.
type WebhookEndpointEvent struct {
	WebhookEndpointEventID   int64     `gorm:"column:webhook_endpoint_event_id;primaryKey;autoIncrement"`
	WebhookEndpointEventUUID uuid.UUID `gorm:"column:webhook_endpoint_event_uuid"`
	WebhookEndpointID        int64     `gorm:"column:webhook_endpoint_id;not null"`
	EventTypeID              int64     `gorm:"column:event_type_id;not null"`
	CreatedAt                time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (WebhookEndpointEvent) TableName() string { return "webhook_endpoint_events" }

func (w *WebhookEndpointEvent) BeforeCreate(tx *gorm.DB) error {
	if w.WebhookEndpointEventUUID == uuid.Nil {
		w.WebhookEndpointEventUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
