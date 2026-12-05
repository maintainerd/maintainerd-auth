package idp

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RegistrationFlowRole struct {
	RegistrationFlowRoleID   int64             `gorm:"column:registration_flow_role_id;primaryKey;autoIncrement"`
	RegistrationFlowRoleUUID uuid.UUID         `gorm:"column:registration_flow_role_uuid;type:uuid;uniqueIndex;not null"`
	RegistrationFlowID       int64             `gorm:"column:registration_flow_id;not null"`
	RoleID                   int64             `gorm:"column:role_id;not null"`
	RegistrationFlow         *RegistrationFlow `gorm:"foreignKey:RegistrationFlowID;references:RegistrationFlowID"`
	Role                     *Role             `gorm:"foreignKey:RoleID;references:RoleID"`
	CreatedAt                time.Time         `gorm:"column:created_at;autoCreateTime"`
}

func (RegistrationFlowRole) TableName() string {
	return "registration_flow_roles"
}

func (sfr *RegistrationFlowRole) BeforeCreate(tx *gorm.DB) error {
	if sfr.RegistrationFlowRoleUUID == uuid.Nil {
		sfr.RegistrationFlowRoleUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
