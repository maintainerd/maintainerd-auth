package branding

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EmailTemplate struct {
	EmailTemplateID   int64          `gorm:"column:email_template_id;primaryKey"`
	EmailTemplateUUID uuid.UUID      `gorm:"column:email_template_uuid;unique"`
	TenantID          int64          `gorm:"column:tenant_id;not null"`
	Name              string         `gorm:"column:name"`
	Subject           string         `gorm:"column:subject"`
	BodyHTML          string         `gorm:"column:body_html"`
	BodyPlain         *string        `gorm:"column:body_plain"`
	ParametersDoc     *string        `gorm:"column:parameters_doc"`
	Status            string         `gorm:"column:status;not null;default:'active'"`
	IsDefault         bool           `gorm:"column:is_default;not null;default:false"`
	IsSystem          bool           `gorm:"column:is_system;not null;default:false"`
	CreatedBy         *int64         `gorm:"column:created_by"`
	UpdatedBy         *int64         `gorm:"column:updated_by"`
	CreatedAt         time.Time      `gorm:"column:created_at;not null;autoCreateTime"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;not null;autoUpdateTime"`
	DeletedAt         gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (EmailTemplate) TableName() string {
	return "email_templates"
}

func (e *EmailTemplate) BeforeCreate(tx *gorm.DB) (err error) {
	if e.EmailTemplateUUID == uuid.Nil {
		e.EmailTemplateUUID = uuid.Must(uuid.NewV7())
	}
	return
}
