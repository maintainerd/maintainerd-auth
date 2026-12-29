package branding

import (
	"time"

	"github.com/google/uuid"
)

// BrandImage is a picture uploaded for a theme or an application. It never
// changes: another picture is another row, with another address.
type BrandImage struct {
	BrandImageID   int64     `gorm:"column:brand_image_id;primaryKey;autoIncrement"`
	BrandImageUUID uuid.UUID `gorm:"column:brand_image_uuid;type:uuid;not null"`
	TenantID       int64     `gorm:"column:tenant_id;not null"`
	Data           []byte    `gorm:"column:data;type:bytes;not null"`
	ContentType    string    `gorm:"column:content_type;not null"`
	ETag           string    `gorm:"column:etag;not null"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the database table name for BrandImage.
func (BrandImage) TableName() string { return "brand_images" }
