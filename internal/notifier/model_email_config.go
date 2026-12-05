package notifier

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmailConfig holds tenant-level SMTP delivery configuration.
type EmailConfig struct {
	EmailConfigID     int64          `gorm:"column:email_config_id;primaryKey;autoIncrement"`
	EmailConfigUUID   uuid.UUID      `gorm:"column:email_config_uuid;type:uuid;uniqueIndex;not null"`
	TenantID          int64          `gorm:"column:tenant_id;not null"`
	Provider          string         `gorm:"column:provider;type:varchar(50);not null"`
	Host              string         `gorm:"column:host;type:varchar(255)"`
	Port              int            `gorm:"column:port"`
	Username          string         `gorm:"column:username;type:varchar(255)"`
	PasswordEncrypted string         `gorm:"column:password_encrypted;type:text"`
	FromAddress       string         `gorm:"column:from_address;type:varchar(255);not null"`
	FromName          string         `gorm:"column:from_name;type:varchar(255)"`
	ReplyTo           string         `gorm:"column:reply_to;type:varchar(255)"`
	Encryption        *string        `gorm:"column:encryption;type:varchar(20)"`
	LogoURL           string         `gorm:"column:logo_url;type:text"`
	TestMode          bool           `gorm:"column:test_mode;not null;default:false"`
	Status            string         `gorm:"column:status;type:varchar(20);not null;default:'active'"`
	Metadata          datatypes.JSON `gorm:"column:metadata;type:jsonb;default:'{}'"`
	CreatedBy         *int64         `gorm:"column:created_by"`
	UpdatedBy         *int64         `gorm:"column:updated_by"`
	CreatedAt         time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt         gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// TableName returns the database table name for EmailConfig.
func (EmailConfig) TableName() string {
	return "email_config"
}

// BeforeCreate sets a new UUID on the EmailConfig before it is inserted into
// the database if one has not already been assigned.
func (ec *EmailConfig) BeforeCreate(tx *gorm.DB) error {
	if ec.EmailConfigUUID == uuid.Nil {
		ec.EmailConfigUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
