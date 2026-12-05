package secpolicy

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SecuritySetting holds pool-level security configuration as a set of JSONB
// columns. Each tenant has exactly one SecuritySetting row.
type SecuritySetting struct {
	SecuritySettingID   int64          `gorm:"column:security_setting_id;primaryKey;autoIncrement"`
	SecuritySettingUUID uuid.UUID      `gorm:"column:security_setting_uuid;type:uuid;uniqueIndex;not null"`
	TenantID            int64          `gorm:"column:tenant_id;not null"`
	MFAConfig           datatypes.JSON `gorm:"column:mfa_config;type:jsonb;not null;default:'{}'"`
	PasswordConfig      datatypes.JSON `gorm:"column:password_config;type:jsonb;not null;default:'{}'"`
	SessionConfig       datatypes.JSON `gorm:"column:session_config;type:jsonb;not null;default:'{}'"`
	ThreatConfig        datatypes.JSON `gorm:"column:threat_config;type:jsonb;not null;default:'{}'"`
	LockoutConfig       datatypes.JSON `gorm:"column:lockout_config;type:jsonb;not null;default:'{}'"`
	RegistrationConfig  datatypes.JSON `gorm:"column:registration_config;type:jsonb;not null;default:'{}'"`
	TokenConfig         datatypes.JSON `gorm:"column:token_config;type:jsonb;not null;default:'{}'"`
	Version             int            `gorm:"column:version;not null;default:1"`
	CreatedBy           *int64         `gorm:"column:created_by"`
	UpdatedBy           *int64         `gorm:"column:updated_by"`
	CreatedAt           time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt           time.Time      `gorm:"column:updated_at;autoUpdateTime"`
}

func (SecuritySetting) TableName() string {
	return "security_settings"
}

func (ss *SecuritySetting) BeforeCreate(tx *gorm.DB) error {
	if ss.SecuritySettingUUID == uuid.Nil {
		ss.SecuritySettingUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
