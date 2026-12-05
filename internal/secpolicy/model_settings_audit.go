package secpolicy

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SecuritySettingsAudit records a change to pool-level security configuration
// for audit purposes.
type SecuritySettingsAudit struct {
	SecuritySettingsAuditID   int64          `gorm:"column:security_settings_audit_id;primaryKey;autoIncrement"`
	SecuritySettingsAuditUUID uuid.UUID      `gorm:"column:security_settings_audit_uuid;type:uuid;uniqueIndex;not null"`
	TenantID                  int64          `gorm:"column:tenant_id;not null"`
	SecuritySettingID         int64          `gorm:"column:security_setting_id;not null"`
	ChangeType                string         `gorm:"column:change_type;type:varchar(50);not null"`
	OldConfig                 datatypes.JSON `gorm:"column:old_config;type:jsonb"`
	NewConfig                 datatypes.JSON `gorm:"column:new_config;type:jsonb"`
	// Pointers: nullable columns, and '' is not a valid inet, so an update with no
	// client IP failed its audit insert and rolled back the settings change (DAT-017).
	IPAddress *string   `gorm:"column:ip_address;type:inet"`
	UserAgent *string   `gorm:"column:user_agent;type:text"`
	CreatedBy *int64    `gorm:"column:created_by"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`

	// Relationships
	SecuritySetting *SecuritySetting `gorm:"foreignKey:SecuritySettingID;references:SecuritySettingID"`
}

func (SecuritySettingsAudit) TableName() string {
	return "security_settings_audit"
}

func (ssa *SecuritySettingsAudit) BeforeCreate(tx *gorm.DB) error {
	if ssa.SecuritySettingsAuditUUID == uuid.Nil {
		ssa.SecuritySettingsAuditUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
