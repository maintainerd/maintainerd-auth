package authn

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type ResetPasswordService interface {
	ResetPassword(ctx context.Context, token, newPassword string, clientID, tenantID *string) (*ResetPasswordResponseDTO, error)
	// ResetPasswordContext names the account a live reset link belongs to
	// without spending it (UIX-113).
	ResetPasswordContext(ctx context.Context, token string, clientID *string) (*ResetPasswordContextResponseDTO, error)
}

type resetPasswordService struct {
	mailer              *email.Mailer
	clock               clock.Clock
	db                  *gorm.DB
	userRepo            UserRepository
	userTokenRepo       UserTokenRepository
	clientRepo          ClientRepository
	tenants             TenantResolver
	securitySettingRepo secpolicy.SecuritySettingRepository // nil → use defaults
	passwordHistoryRepo UserPasswordHistoryRepository       // nil → skip history
	// sessionRepo is the CANONICAL session store (user_sessions), the one
	// UserContextMiddleware validates every request against. Revoking anywhere
	// else does not end a login.
	sessionRepo UserSessionRepository
	// refreshRevoker kills OAuth refresh tokens alongside the sessions; nil
	// disables it. Sessions alone are not enough — see ResetPassword.
	refreshRevoker RefreshTokenRevoker
	// trustedDevices withdraws "trusted device" MFA skips granted under the
	// old credentials; nil disables it (ResetPasswordServiceDeps.TrustedDevices).
	trustedDevices TrustedDeviceRevoker
	// lockoutRepo is cleared on a successful reset (recovery unlocks the
	// account); nil disables it (ResetPasswordServiceDeps.LockoutRepo).
	lockoutRepo UserLockoutRepository
}

// TrustedDeviceRevoker withdraws every trusted-device MFA skip for a user.
type TrustedDeviceRevoker interface {
	RevokeAllTrustedDevices(ctx context.Context, userID int64) error
}

// ResetPasswordServiceDeps are the reset service's collaborators.
// RefreshRevoker, TrustedDevices and LockoutRepo may be nil: a reset then
// leaves refresh tokens, trusted-device MFA skips and the login lockout as
// they are.
type ResetPasswordServiceDeps struct {
	DB *gorm.DB
	// Clock reads the time for token expiry; nil is the wall clock.
	Clock               clock.Clock
	UserRepo            UserRepository
	UserTokenRepo       UserTokenRepository
	ClientRepo          ClientRepository
	Tenants             TenantResolver
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	PasswordHistoryRepo UserPasswordHistoryRepository
	SessionRepo         UserSessionRepository
	RefreshRevoker      RefreshTokenRevoker
	// TrustedDevices withdraws trusted-device MFA skips (AUN-018).
	TrustedDevices TrustedDeviceRevoker
	// LockoutRepo is cleared on a successful reset: recovery unlocks (AUN-013).
	LockoutRepo UserLockoutRepository
	// Mailer caches the password-changed notice template; nil reads the database.
	Mailer *email.Mailer
}

func NewResetPasswordService(d ResetPasswordServiceDeps) ResetPasswordService {
	return &resetPasswordService{
		mailer:              d.Mailer,
		clock:               d.Clock,
		db:                  d.DB,
		userRepo:            d.UserRepo,
		userTokenRepo:       d.UserTokenRepo,
		clientRepo:          d.ClientRepo,
		tenants:             d.Tenants,
		securitySettingRepo: d.SecuritySettingRepo,
		passwordHistoryRepo: d.PasswordHistoryRepo,
		sessionRepo:         d.SessionRepo,
		refreshRevoker:      d.RefreshRevoker,
		trustedDevices:      d.TrustedDevices,
		lockoutRepo:         d.LockoutRepo,
	}
}

var resetHashPasswordWithPolicy = security.HashPasswordWithPolicy

func (s *resetPasswordService) ResetPassword(ctx context.Context, token, newPassword string, clientID, tenantID *string) (*ResetPasswordResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "password.reset")
	defer span.End()

	var user *User
	var userToken *UserToken

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		var Client *Client
		var txErr error
		Client, user, userToken, txErr = s.findResetAccount(txCtx, token, clientID, tenantID)
		if txErr != nil {
			return txErr
		}

		// Validate password against tenant policy
		tenantID := clientTenantID(Client)
		policy, txErr := secpolicy.LoadPasswordPolicy(txCtx, s.securitySettingRepo, tenantID)
		if txErr != nil {
			return txErr
		}
		if err := security.ValidatePasswordPolicyWithContext(txCtx, newPassword, policy); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Check password history
		if err := checkPasswordHistory(txCtx, s.passwordHistoryRepo, user.UserID, policy.HistoryCount, newPassword); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Hash the new password
		hashedPassword, txErr := resetHashPasswordWithPolicy(txCtx, []byte(newPassword), policy)
		if txErr != nil {
			return apperror.NewInternal("failed to hash password", txErr)
		}

		now := clock.Now(s.clock)
		// Update user password using the base repository method
		txErr = s.userRepo.UpdateByID(txCtx, user.UserID, map[string]any{
			"password":                      string(hashedPassword),
			"force_password_change":         false,
			"password_changed_at":           now,
			"temporary_password_expires_at": nil,
		})
		if txErr != nil {
			return apperror.NewInternal("failed to update password", txErr)
		}

		// Record new hash in history, transaction-scoped and fail-closed. A
		// dropped entry is invisible and permanent: the row that was supposed
		// to stop the user cycling straight back to this password would simply
		// not exist, and nothing would ever report it.
		if txErr = secpolicy.RecordPasswordHistory(txCtx, s.passwordHistoryRepo, user.UserID, policy.HistoryCount, string(hashedPassword)); txErr != nil {
			return apperror.NewInternal("failed to record password history", txErr)
		}

		// Revoke every session so a password reset actually ends the attacker's
		// access, unless the tenant has opted out via
		// revoke_sessions_on_password_change=false.
		//
		// This used to call txUserTokenRepo.RevokeAllSessionsByUserID, which
		// updates user_tokens rows of token_type 'user:session'. The login flow
		// stopped writing those rows when sessions moved to the user_sessions
		// table, so nothing matched the UPDATE and a reset logged NOBODY out —
		// the exact opposite of what the control exists for, and silent because
		// updating zero rows is not an error. It now targets the canonical
		// session store that UserContextMiddleware actually validates against.
		if secpolicy.ShouldRevokeSessionsOnPasswordChange(txCtx, s.securitySettingRepo, tenantID) {
			if s.sessionRepo == nil {
				return apperror.NewInternal("cannot revoke sessions on password reset: no session repository configured", nil)
			}
			if txErr = s.sessionRepo.RevokeAllByUserID(txCtx, user.UserID, shared.SessionRevokePasswordReset); txErr != nil {
				return apperror.NewInternal("failed to revoke sessions on password reset", txErr)
			}
		}
		// A password reset is the recovery path for a compromised account, so
		// it must also kill every OAuth refresh token — even when the tenant
		// keeps sessions (password change does the same). A refresh token is a
		// long-lived credential minted under the OLD password; left alive it
		// mints new access tokens straight through the reset.
		//
		// Unlike a plain logout, going global here is correct and intended:
		// the credential itself changed.
		if s.refreshRevoker != nil {
			if _, txErr = s.refreshRevoker.RevokeByUserID(txCtx, user.UserID); txErr != nil {
				return apperror.NewInternal("failed to revoke refresh tokens on password reset", txErr)
			}
		}
		// Likewise a browser trusted to skip MFA under the old credentials must
		// be challenged again.
		if s.trustedDevices != nil {
			if txErr = s.trustedDevices.RevokeAllTrustedDevices(txCtx, user.UserID); txErr != nil {
				return apperror.NewInternal("failed to revoke trusted devices on password reset", txErr)
			}
		}

		// Spend the reset token with a compare-and-set, so a concurrent reset with
		// the same link loses (AUN-010).
		if spent, txErr := s.userTokenRepo.ConsumeByUUID(txCtx, userToken.UserTokenUUID); txErr != nil {
			return apperror.NewInternal("failed to revoke reset token", txErr)
		} else if !spent {
			return apperror.NewUnauthorized("this link or code has already been used")
		}

		// Revoke every other reset and sign-in link mailed to this user.
		for _, tokenType := range []string{shared.TokenTypePasswordReset, shared.TokenTypeMagicLink} {
			existingTokens, txErr := s.userTokenRepo.FindByUserIDAndTokenType(txCtx, user.UserID, tokenType)
			if txErr != nil {
				return apperror.NewInternal("failed to find existing tokens", txErr)
			}
			for _, existingToken := range existingTokens {
				if existingToken.UserTokenUUID != userToken.UserTokenUUID {
					if txErr := s.userTokenRepo.RevokeByUUID(txCtx, existingToken.UserTokenUUID); txErr != nil {
						return apperror.NewInternal("failed to revoke existing token", txErr)
					}
				}
			}
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "reset password failed")
		// authevent.Log security event for failed password reset
		// NEVER log the raw token. It is a bearer credential, and several failure
		// paths here leave it VALID and unused — a policy rejection, a history
		// rejection, or an inactive account. Writing it to the application log handed
		// anyone with log or SIEM access a working account-takeover token for the
		// remainder of its TTL. The PII redactor cannot help: it matches on key
		// names, and this was logged under "user_id".
		failureSubject := "unknown"
		if user != nil {
			failureSubject = user.UserUUID.String()
		}
		security.LogSecurityEvent(ctx, security.SecurityEvent{
			EventType: "password_reset_failure",
			UserID:    failureSubject,
			Details:   fmt.Sprintf("Password reset failed: %v", err),
			Severity:  "HIGH",
			Timestamp: clock.Now(s.clock),
		})
		return nil, err
	}

	// authevent.Log successful password reset
	security.LogSecurityEvent(ctx, security.SecurityEvent{
		EventType: "password_reset_success",
		UserID:    user.UserUUID.String(),
		Details:   "Password reset completed successfully",
		Severity:  "INFO",
		Timestamp: clock.Now(s.clock),
	})

	// A completed reset is account recovery, so it unlocks the account —
	// including a permanent (auto_unlock=false) lock — under every key login
	// meters: the account key and the username/email as typed. Best-effort: the
	// password is already changed. (This used to clear an un-prefixed Redis key
	// no writer uses, so it never unlocked anything.)
	lockoutPolicy := secpolicy.LoadLockoutPolicy(ctx, s.securitySettingRepo, user.TenantID)
	for _, key := range []string{lockoutUserKey(user.UserID), user.Username, user.Email} {
		if key == "" {
			continue
		}
		security.ResetFailedAttemptsWithConfig(ctx, fmt.Sprintf("%d:%s", user.TenantID, key), lockoutPolicy)
		if s.lockoutRepo != nil {
			if err := s.lockoutRepo.ClearLockout(ctx, user.TenantID, key); err != nil {
				slog.WarnContext(ctx, "failed to clear lockout after password reset", "user_id", user.UserID, "error", err)
			}
		}
	}

	email.SendSecurityNotice(ctx, s.mailer, user.TenantID, user.Email, email.NoticePasswordChanged)

	span.SetStatus(codes.Ok, "")
	return &ResetPasswordResponseDTO{
		Message:  "Password has been reset successfully. You can now log in with your new password.",
		Success:  true,
		UserUUID: user.UserUUID,
	}, nil
}

// findResetAccount resolves the client and the account a reset token belongs
// to, and checks that the token is live (not expired, revoked or spent) and
// the account active and in the client's tenant. It only reads; its user and
// token reads run in the transaction txCtx carries, if any.
func (s *resetPasswordService) findResetAccount(txCtx context.Context, token string, clientID, tenantID *string) (*Client, *User, *UserToken, error) {
	tx := database.Conn(txCtx, s.db)

	var client *Client
	var err error
	switch {
	case clientID != nil && tenantID != nil:
		// Compatibility for already-issued legacy links whose second value was
		// the provider identifier.
		client, err = s.clientRepo.FindByClientIDAndIdentityProvider(txCtx, *clientID, *tenantID)
	case publicAuthSurfaceFromContext(txCtx):
		client, err = resolvePublicClient(txCtx, s.tenants, s.clientRepo, clientID, tenantID)
	case clientID != nil:
		client, err = s.clientRepo.FindByIdentifier(txCtx, *clientID)
	case tenantID != nil:
		client, err = resolveClient(txCtx, s.clientRepo, nil, tenantID)
	default:
		client, err = s.clientRepo.FindSystem(txCtx)
	}
	if err != nil {
		return nil, nil, nil, apperror.NewInternal("failed to find auth client", err)
	}
	if client == nil {
		return nil, nil, nil, apperror.NewUnauthorized("invalid client credentials")
	}

	// Look the token up by its hash only; the raw value is never stored.
	var tokens []UserToken
	if err = tx.Where("token_type = ? AND token = ? AND is_revoked = false", shared.TokenTypePasswordReset, hashUserBearerToken(token)).Find(&tokens).Error; err != nil {
		return nil, nil, nil, apperror.NewInternal("failed to find reset token", err)
	}
	if len(tokens) == 0 {
		return nil, nil, nil, apperror.NewUnauthorized("invalid or expired reset token")
	}
	userToken := &tokens[0]
	if userToken.ExpiresAt != nil && clock.Now(s.clock).After(*userToken.ExpiresAt) {
		return nil, nil, nil, apperror.NewUnauthorized("reset token has expired")
	}
	if userToken.IsRevoked {
		return nil, nil, nil, apperror.NewUnauthorized("reset token has been revoked")
	}

	user, err := s.userRepo.FindByID(txCtx, userToken.UserID)
	if err != nil {
		return nil, nil, nil, apperror.NewInternal("failed to find user", err)
	}
	if user == nil {
		return nil, nil, nil, apperror.NewNotFound("user")
	}
	if user.TenantID != clientTenantID(client) {
		return nil, nil, nil, apperror.NewUnauthorized("invalid or expired reset token")
	}
	if user.Status != shared.StatusActive {
		return nil, user, nil, apperror.NewUnauthorized("user account is not active")
	}
	return client, user, userToken, nil
}

// ResetPasswordContext names the account a live reset link belongs to, so the
// reset form can fill its username field and check the new password against
// it (UIX-113). It never spends the token, and every reason the link is not
// usable answers with the same error, so it is no oracle for token state.
func (s *resetPasswordService) ResetPasswordContext(ctx context.Context, token string, clientID *string) (*ResetPasswordContextResponseDTO, error) {
	_, user, _, err := s.findResetAccount(ctx, token, clientID, nil)
	if err != nil {
		var internal *apperror.InternalError
		if errors.As(err, &internal) {
			return nil, err
		}
		return nil, apperror.NewUnauthorized(resetLinkInvalidMessage)
	}
	return &ResetPasswordContextResponseDTO{Username: user.Username, Email: user.Email}, nil
}

// resetLinkInvalidMessage is the one answer for any reset link that cannot be used.
const resetLinkInvalidMessage = "Invalid or expired reset link"
