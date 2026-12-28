package notifier

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SMSConfig holds tenant-level SMS delivery configuration (Twilio, SNS,
// Vonage, MessageBird, etc.).
type SMSConfig struct {
	SMSConfigID        int64     `gorm:"column:sms_config_id;primaryKey;autoIncrement"`
	SMSConfigUUID      uuid.UUID `gorm:"column:sms_config_uuid;type:uuid;uniqueIndex;not null"`
	TenantID           int64     `gorm:"column:tenant_id;not null"`
	Provider           string    `gorm:"column:provider;type:varchar(50);not null"`
	AccountSID         string    `gorm:"column:account_sid;type:varchar(255)"`
	AuthTokenEncrypted string    `gorm:"column:auth_token_encrypted;type:text"`
	FromNumber         string    `gorm:"column:from_number;type:varchar(50)"`
	SenderID           string    `gorm:"column:sender_id;type:varchar(50)"`
	Region             string    `gorm:"column:region;type:varchar(50);not null"`
	TestMode           bool      `gorm:"column:test_mode;not null;default:false"`
	// No `default:` tag: GORM would drop an explicit 0 (no limit) on insert and
	// the column default would win (PLT-059).
	DailySendLimit int            `gorm:"column:daily_send_limit;not null"`
	Status         string         `gorm:"column:status;type:varchar(20);not null;default:'active'"`
	Metadata       datatypes.JSON `gorm:"column:metadata;type:jsonb;default:'{}'"`
	CreatedBy      *int64         `gorm:"column:created_by"`
	UpdatedBy      *int64         `gorm:"column:updated_by"`
	CreatedAt      time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// TableName returns the database table name for SMSConfig.
func (SMSConfig) TableName() string {
	return "sms_config"
}

// BeforeCreate sets a new UUID on the SMSConfig before it is inserted into the
// database if one has not already been assigned.
func (sc *SMSConfig) BeforeCreate(tx *gorm.DB) error {
	if sc.SMSConfigUUID == uuid.Nil {
		sc.SMSConfigUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
