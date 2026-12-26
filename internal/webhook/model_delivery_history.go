package webhook

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DeliveryHistory records the outcome of a webhook delivery attempt.
type DeliveryHistory struct {
	DeliveryHistoryID   int64     `gorm:"column:delivery_history_id;primaryKey;autoIncrement"`
	DeliveryHistoryUUID uuid.UUID `gorm:"column:delivery_history_uuid;type:uuid;uniqueIndex;not null"`
	WebhookEndpointID   int64     `gorm:"column:webhook_endpoint_id;not null"`
	EventID             uuid.UUID `gorm:"column:event_id;type:uuid;not null"`
	EventType           string    `gorm:"column:event_type;type:varchar(100);not null"`
	TenantID            int64     `gorm:"column:tenant_id;not null"`
	// No `default:` tag: GORM would drop the 0 on insert and the column default (1)
	// would cost every delivery one retry (PLT-059).
	AttemptCount    int        `gorm:"column:attempt_count;not null"`
	ResponseStatus  *int       `gorm:"column:response_status"`
	ResponseSummary string     `gorm:"column:response_summary;type:text"`
	ErrorReason     string     `gorm:"column:error_reason;type:text"`
	NextRetryTime   *time.Time `gorm:"column:next_retry_time"`
	FinalStatus     string     `gorm:"column:final_status;type:varchar(20);not null;default:'pending'"`
	IsReplay        bool       `gorm:"column:is_replay;not null;default:false"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

func (DeliveryHistory) TableName() string { return "webhook_delivery_history" }

func (d *DeliveryHistory) BeforeCreate(tx *gorm.DB) error {
	if d.DeliveryHistoryUUID == uuid.Nil {
		d.DeliveryHistoryUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
