package secpolicy

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// IPRestrictionRule represents a tenant-scoped IP allow/deny rule that
// controls access to authentication endpoints.
type IPRestrictionRule struct {
	IPRestrictionRuleID   int64          `gorm:"column:ip_restriction_rule_id;primaryKey;autoIncrement"`
	IPRestrictionRuleUUID uuid.UUID      `gorm:"column:ip_restriction_rule_uuid;type:uuid;uniqueIndex;not null"`
	TenantID              int64          `gorm:"column:tenant_id;not null"`
	Description           string         `gorm:"column:description;type:text"`
	Type                  string         `gorm:"column:type;type:varchar(20);not null"`
	IPAddress             string         `gorm:"column:ip_address;type:inet;not null"`
	Status                string         `gorm:"column:status;type:varchar(20);not null;default:'active'"`
	CreatedBy             *int64         `gorm:"column:created_by"`
	UpdatedBy             *int64         `gorm:"column:updated_by"`
	CreatedAt             time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt             time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	DeletedAt             gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// TableName returns the database table name for IPRestrictionRule.
func (IPRestrictionRule) TableName() string {
	return "ip_restriction_rules"
}

// BeforeCreate sets a new UUID on the IPRestrictionRule before it is inserted
// into the database if one has not already been assigned.
func (irr *IPRestrictionRule) BeforeCreate(tx *gorm.DB) error {
	if irr.IPRestrictionRuleUUID == uuid.Nil {
		irr.IPRestrictionRuleUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
