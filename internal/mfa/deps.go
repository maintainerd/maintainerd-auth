package mfa

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/gorm"
)

type User struct {
	UserID             int64
	UserUUID           uuid.UUID
	TenantID           int64
	Email              string `gorm:"column:email;serializer:nullempty"`
	Username           string
	Phone              string `gorm:"column:phone;serializer:nullempty"`
	IsPhoneVerified    bool   `gorm:"column:is_phone_verified"`
	IsTOTPEnabled      bool
	IsWebAuthnEnabled  bool       `gorm:"column:is_webauthn_enabled"`
	FirstMFAEnrolledAt *time.Time `gorm:"column:first_mfa_enrolled_at"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (User) TableName() string { return "users" }

// AccessTokenMinter issues the elevated step-up access token. It owns `iss`
// and `aud`; wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

type UserRepository interface {
	BaseRepositoryMethods[User]
	FindByID(ctx context.Context, id any, preloads ...string) (*User, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*User, error)
	WithTx(tx *gorm.DB) UserRepository
}

type WebAuthnChallengeRepository interface {
	Store(ctx context.Context, challenge *WebAuthnChallenge) error
	Consume(ctx context.Context, challenge string, operation string) error
	DeleteExpired(ctx context.Context) (int64, error)
}
