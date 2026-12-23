package webhook

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// WebhookEndpoint represents an outbound event notification subscription
// belonging to a tenant. Multiple endpoints may exist per tenant, each
// subscribing to a different set of events via webhook_endpoint_events.
type WebhookEndpoint struct {
	WebhookEndpointID   int64     `gorm:"column:webhook_endpoint_id;primaryKey;autoIncrement"`
	WebhookEndpointUUID uuid.UUID `gorm:"column:webhook_endpoint_uuid;type:uuid;uniqueIndex;not null"`
	TenantID            int64     `gorm:"column:tenant_id;not null"`
	URL                 string    `gorm:"column:url;type:text;not null"`
	SecretEncrypted     string    `gorm:"column:secret_encrypted;type:text"`
	SubscribeAll        bool      `gorm:"column:subscribe_all;not null;default:false"`
	// No GORM `default:` on these two: GORM replaces a zero value with the tag's
	// default on INSERT, so max_retries 0 ("never retry") was stored as 3. The
	// service always sets both; the migration keeps the column defaults.
	MaxRetries          int            `gorm:"column:max_retries;not null"`
	TimeoutSeconds      int            `gorm:"column:timeout_seconds;not null"`
	Description         string         `gorm:"column:description;type:text"`
	Metadata            datatypes.JSON `gorm:"column:metadata;type:jsonb;not null;default:'{}'"`
	Status              string         `gorm:"column:status;type:varchar(20);not null;default:'active'"`
	ConsecutiveFailures int            `gorm:"column:consecutive_failures;not null;default:0"`
	LastTriggeredAt     *time.Time     `gorm:"column:last_triggered_at"`
	CreatedBy           *int64         `gorm:"column:created_by"`
	UpdatedBy           *int64         `gorm:"column:updated_by"`
	CreatedAt           time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt           time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt           gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// TableName returns the database table name for WebhookEndpoint.
func (WebhookEndpoint) TableName() string {
	return "webhook_endpoints"
}

// BeforeCreate sets a new UUID on the WebhookEndpoint before it is inserted
// into the database if one has not already been assigned.
func (we *WebhookEndpoint) BeforeCreate(tx *gorm.DB) error {
	if we.WebhookEndpointUUID == uuid.Nil {
		we.WebhookEndpointUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
