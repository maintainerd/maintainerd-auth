package shared

import (
	"time"

	"github.com/google/uuid"
)

// UserAccount is the sign-in view of a user row that other domains read and
// hand back to the user domain, which owns the table and fills this type
// (ADR-0005). It carries no GORM tags: no domain but user queries users.
type UserAccount struct {
	UserID                     int64
	UserUUID                   uuid.UUID
	TenantID                   int64
	Username                   string
	Fullname                   string
	Email                      string
	Phone                      string
	Password                   *string
	IsEmailVerified            bool
	IsPhoneVerified            bool
	Status                     string
	ForcePasswordChange        bool
	PasswordChangedAt          *time.Time
	TemporaryPasswordExpiresAt *time.Time
	IsTOTPEnabled              bool
	IsWebAuthnEnabled          bool
	FirstMFAEnrolledAt         *time.Time
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
}

// RoleRef names a role by id, tenant and name: what a consumer needs to test
// whether a user holds a role.
type RoleRef struct {
	RoleID   int64
	TenantID int64
	Name     string
}

// ActorRef is the acting user as the tenant-isolation rule needs it: the user's
// id and every tenant the user holds an identity in. The user domain fills it.
type ActorRef struct {
	UserID    int64
	TenantIDs []int64
}
