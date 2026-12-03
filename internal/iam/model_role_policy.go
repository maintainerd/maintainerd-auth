package iam

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RolePolicy attaches a policy to a role; every user holding the role is then a
// policy principal for it (IAM-008). tenant_id is filled from the role by the
// database.
type RolePolicy struct {
	RolePolicyID   int64     `gorm:"column:role_policy_id;primaryKey"`
	RolePolicyUUID uuid.UUID `gorm:"column:role_policy_uuid;unique"`
	RoleID         int64     `gorm:"column:role_id"`
	PolicyID       int64     `gorm:"column:policy_id"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime"`
}

func (RolePolicy) TableName() string {
	return "role_policies"
}

func (rp *RolePolicy) BeforeCreate(_ *gorm.DB) error {
	if rp.RolePolicyUUID == uuid.Nil {
		rp.RolePolicyUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
