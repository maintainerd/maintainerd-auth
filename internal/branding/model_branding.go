package branding

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Branding struct {
	BrandingID        int64     `gorm:"column:branding_id;primaryKey;autoIncrement"`
	BrandingUUID      uuid.UUID `gorm:"column:branding_uuid;type:uuid;uniqueIndex;not null"`
	TenantID          int64     `gorm:"column:tenant_id;not null"`
	Name              string    `gorm:"column:name;type:varchar(100)"`
	CompanyName       string    `gorm:"column:company_name;type:varchar(255)"`
	LogoURL           string    `gorm:"column:logo_url;type:varchar(2048)"`
	LogoData          []byte    `gorm:"column:logo_data;type:bytes"`
	LogoContentType   string    `gorm:"column:logo_content_type;type:varchar(255)"`
	FaviconURL        string    `gorm:"column:favicon_url;type:varchar(2048)"`
	SupportURL        string    `gorm:"column:support_url;type:varchar(2048)"`
	PrivacyPolicyURL  string    `gorm:"column:privacy_policy_url;type:varchar(2048)"`
	TermsOfServiceURL string    `gorm:"column:terms_of_service_url;type:varchar(2048)"`
	// Metadata holds all theme tokens (colors, fonts, panel backgrounds, …), the
	// hosted-login layout, and logo label preferences as a flexible JSON object
	// so the palette can extend without schema changes.
	Metadata  datatypes.JSON `gorm:"column:metadata;type:jsonb;not null;default:'{}'"`
	IsSystem  bool           `gorm:"column:is_system;not null;default:false"`
	IsActive  bool           `gorm:"column:is_active;not null;default:false"`
	CreatedBy *int64         `gorm:"column:created_by"`
	UpdatedBy *int64         `gorm:"column:updated_by"`
	CreatedAt time.Time      `gorm:"column:created_at;not null;autoCreateTime"`
	UpdatedAt time.Time      `gorm:"column:updated_at;not null;autoUpdateTime"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`

	// Relationships
}

// TableName returns the database table name for Branding.
func (Branding) TableName() string {
	return "branding"
}

// BeforeCreate sets a new UUID on the Branding before it is inserted into the
// database if one has not already been assigned.
func (b *Branding) BeforeCreate(tx *gorm.DB) error {
	if b.BrandingUUID == uuid.Nil {
		b.BrandingUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
