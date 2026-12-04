package mfa

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// trustedDeviceRecord is the mfa package's local view of the canonical
// user_trusted_devices table (owned by the user package). One row per device:
// the opaque trust secret is never stored — device_token_hash holds a
// deterministic hash so validation can match exactly.
type trustedDeviceRecord struct {
	UserTrustedDeviceID   int64      `gorm:"column:user_trusted_device_id;primaryKey"`
	UserTrustedDeviceUUID uuid.UUID  `gorm:"column:user_trusted_device_uuid"`
	UserID                int64      `gorm:"column:user_id"`
	TenantID              int64      `gorm:"column:tenant_id"`
	DeviceFingerprint     string     `gorm:"column:device_fingerprint"`
	DeviceTokenHash       string     `gorm:"column:device_token_hash"`
	DeviceName            *string    `gorm:"column:device_name"`
	Location              *string    `gorm:"column:location"`
	IPAddress             *string    `gorm:"column:ip_address"`
	UserAgent             *string    `gorm:"column:user_agent"`
	TrustedUntil          time.Time  `gorm:"column:trusted_until"`
	LastSeenAt            *time.Time `gorm:"column:last_seen_at"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at"`
	// DeletedAt makes revocation a soft delete, consistent with the canonical
	// user.UserTrustedDevice model and the admin/self revoke paths.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (trustedDeviceRecord) TableName() string { return "user_trusted_devices" }
