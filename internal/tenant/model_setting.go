package tenant

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TenantSetting holds tenant-level operational configuration such as rate
// limits, audit settings, and maintenance windows.
type TenantSetting struct {
	TenantSettingID   int64          `gorm:"column:tenant_setting_id;primaryKey;autoIncrement"`
	TenantSettingUUID uuid.UUID      `gorm:"column:tenant_setting_uuid;type:uuid;uniqueIndex;not null"`
	TenantID          int64          `gorm:"column:tenant_id;not null"`
	RateLimitConfig   datatypes.JSON `gorm:"column:rate_limit_config;type:jsonb;default:'{}'"`
	AuditConfig       datatypes.JSON `gorm:"column:audit_config;type:jsonb;default:'{}'"`
	MaintenanceConfig datatypes.JSON `gorm:"column:maintenance_config;type:jsonb;default:'{}'"`
	CreatedAt         time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;autoUpdateTime"`
}

func (TenantSetting) TableName() string {
	return "tenant_settings"
}

func (ts *TenantSetting) BeforeCreate(_ *gorm.DB) error {
	if ts.TenantSettingUUID == uuid.Nil {
		ts.TenantSettingUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
