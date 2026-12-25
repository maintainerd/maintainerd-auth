package mfa

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// SessionElevator raises the browser session after a completed step-up;
// authn.SessionElevationService serves it. authn owns user_sessions.
type SessionElevator interface {
	ElevateSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, acr string, authTime time.Time, amr []string) error
}

// UserAccounts is the user domain's account service (user.SignInAccountService):
// the user row mfa reads, the MFA flags it sets on it, and the tenant whose MFA
// policy applies to the user (ADR-0005).
type UserAccounts interface {
	FindByID(ctx context.Context, userID int64) (*shared.UserAccount, error)
	FindByUUID(ctx context.Context, userUUID any) (*shared.UserAccount, error)
	UpdateByID(ctx context.Context, userID int64, fields map[string]any) error
	FirstIdentityTenantID(ctx context.Context, userID int64) (int64, error)
}

// AccessTokenMinter issues the elevated step-up access token. It owns `iss`
// and `aud`; wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

type WebAuthnChallengeRepository interface {
	Store(ctx context.Context, challenge *WebAuthnChallenge) error
	Consume(ctx context.Context, challenge string, operation string) error
	DeleteExpired(ctx context.Context) (int64, error)
}
