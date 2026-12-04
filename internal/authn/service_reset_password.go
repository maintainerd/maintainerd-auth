package authn

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type ResetPasswordService interface {
	ResetPassword(ctx context.Context, token, newPassword string, clientID, tenantID *string) (*ResetPasswordResponseDTO, error)
}

type resetPasswordService struct {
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
	// old credentials; nil disables it (wired by SetResetTrustedDeviceRevoker).
	trustedDevices TrustedDeviceRevoker
	// lockoutRepo is cleared on a successful reset (recovery unlocks the
	// account); nil disables it (wired by SetResetLockoutRepository).
	lockoutRepo UserLockoutRepository
}

// SetResetLockoutRepository injects the login lockout store into a
// ResetPasswordService so a successful reset unlocks the account.
func SetResetLockoutRepository(svc ResetPasswordService, r UserLockoutRepository) {
	if s, ok := svc.(*resetPasswordService); ok {
		s.lockoutRepo = r
	}
}

// TrustedDeviceRevoker withdraws every trusted-device MFA skip for a user.
type TrustedDeviceRevoker interface {
	RevokeAllTrustedDevices(ctx context.Context, userID int64) error
}

// SetResetTrustedDeviceRevoker injects the trusted-device revoker (the MFA
// service) into a ResetPasswordService. A separate setter keeps the
// constructor and its many call sites unchanged.
func SetResetTrustedDeviceRevoker(svc ResetPasswordService, r TrustedDeviceRevoker) {
	if s, ok := svc.(*resetPasswordService); ok {
		s.trustedDevices = r
	}
}

func NewResetPasswordService(
	db *gorm.DB,
	userRepo UserRepository,
	userTokenRepo UserTokenRepository,
	clientRepo ClientRepository,
	tenants TenantResolver,
	securitySettingRepo secpolicy.SecuritySettingRepository,
	passwordHistoryRepo UserPasswordHistoryRepository,
	sessionRepo UserSessionRepository,
	refreshRevoker ...RefreshTokenRevoker,
) ResetPasswordService {
	s := &resetPasswordService{
		db:                  db,
		userRepo:            userRepo,
		userTokenRepo:       userTokenRepo,
		clientRepo:          clientRepo,
		tenants:             tenants,
		securitySettingRepo: securitySettingRepo,
		passwordHistoryRepo: passwordHistoryRepo,
		sessionRepo:         sessionRepo,
	}
	if len(refreshRevoker) > 0 {
		s.refreshRevoker = refreshRevoker[0]
	}
	return s
}

var resetHashPasswordWithPolicy = security.HashPasswordWithPolicy

func (s *resetPasswordService) ResetPassword(ctx context.Context, token, newPassword string, clientID, tenantID *string) (*ResetPasswordResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "password.reset")
	defer span.End()

	var user *User
	var userToken *UserToken

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserRepo := s.userRepo.WithTx(tx)
		txUserTokenRepo := s.userTokenRepo.WithTx(tx)
		txClientRepo := s.clientRepo.WithTx(tx)

		// Validate auth client first
		var Client *Client
		var txErr error
		switch {
		case clientID != nil && tenantID != nil:
			// Compatibility for already-issued legacy links whose second value was
			// the provider identifier.
			Client, txErr = txClientRepo.FindByClientIDAndIdentityProvider(ctx, *clientID, *tenantID)
		case publicAuthSurfaceFromContext(ctx):
			Client, txErr = resolvePublicClient(ctx, s.tenants, txClientRepo, clientID, tenantID)
		case clientID != nil:
			Client, txErr = txClientRepo.FindByIdentifier(ctx, *clientID)
		case tenantID != nil:
			Client, txErr = resolveClient(ctx, txClientRepo, nil, tenantID)
		default:
			Client, txErr = txClientRepo.FindSystem(ctx)
		}
		if txErr != nil {
			return apperror.NewInternal("failed to find auth client", txErr)
		}
		if Client == nil {
			return apperror.NewUnauthorized("invalid client credentials")
		}

		// Find the reset token by searching all password reset tokens
		// Note: This is not the most efficient approach, but works with current repository methods
		var foundToken *UserToken

		// We need to find all password reset tokens and check which one matches our token
		// This is a security consideration - we don't want to reveal if a token exists
		allTokens := []UserToken{}
		txErr = tx.Where("token_type = ? AND token = ? AND is_revoked = false", shared.TokenTypePasswordReset, hashUserBearerToken(token)).Find(&allTokens).Error
		if txErr != nil {
			return apperror.NewInternal("failed to find reset token", txErr)
		}

		if len(allTokens) == 0 {
			return apperror.NewUnauthorized("invalid or expired reset token")
		}

		foundToken = &allTokens[0]
		userToken = foundToken

		// Check if token is expired
		if userToken.ExpiresAt != nil && time.Now().After(*userToken.ExpiresAt) {
			return apperror.NewUnauthorized("reset token has expired")
		}

		// Check if token is revoked
		if userToken.IsRevoked {
			return apperror.NewUnauthorized("reset token has been revoked")
		}

		// Find the user
		user, txErr = txUserRepo.FindByID(ctx, userToken.UserID)
		if txErr != nil {
			return apperror.NewInternal("failed to find user", txErr)
		}
		if user == nil {
			return apperror.NewNotFound("user not found")
		}

		if user.TenantID != clientTenantID(Client) {
			return apperror.NewUnauthorized("invalid or expired reset token")
		}

		// Check if user is active
		if user.Status != shared.StatusActive {
			return apperror.NewUnauthorized("user account is not active")
		}

		// Validate password against tenant policy
		tenantID := clientTenantID(Client)
		policy := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, tenantID)
		if err := security.ValidatePasswordPolicyWithContext(ctx, newPassword, policy); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Check password history
		if err := checkPasswordHistory(ctx, s.passwordHistoryRepo, user.UserID, policy.HistoryCount, newPassword); err != nil {
			return apperror.NewValidation(err.Error())
		}

		// Hash the new password
		hashedPassword, txErr := resetHashPasswordWithPolicy(ctx, []byte(newPassword), policy)
		if txErr != nil {
			return apperror.NewInternal("failed to hash password", txErr)
		}

		now := time.Now()
		// Update user password using the base repository method
		_, txErr = txUserRepo.UpdateByID(ctx, user.UserID, map[string]any{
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
		historyRepo := s.passwordHistoryRepo
		if historyRepo != nil {
			historyRepo = historyRepo.WithTx(tx)
		}
		if txErr = secpolicy.RecordPasswordHistory(ctx, historyRepo, user.UserID, policy.HistoryCount, string(hashedPassword)); txErr != nil {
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
		if secpolicy.ShouldRevokeSessionsOnPasswordChange(ctx, s.securitySettingRepo, tenantID) {
			if s.sessionRepo == nil {
				return apperror.NewInternal("cannot revoke sessions on password reset: no session repository configured", nil)
			}
			if txErr = s.sessionRepo.WithTx(tx).RevokeAllByUserID(ctx, user.UserID, shared.SessionRevokePasswordReset); txErr != nil {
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
			if _, txErr = s.refreshRevoker.RevokeByUserID(ctx, user.UserID); txErr != nil {
				return apperror.NewInternal("failed to revoke refresh tokens on password reset", txErr)
			}
		}
		// Likewise a browser trusted to skip MFA under the old credentials must
		// be challenged again.
		if s.trustedDevices != nil {
			if txErr = s.trustedDevices.RevokeAllTrustedDevices(ctx, user.UserID); txErr != nil {
				return apperror.NewInternal("failed to revoke trusted devices on password reset", txErr)
			}
		}

		// Spend the reset token with a compare-and-set, so a concurrent reset with
		// the same link loses (AUN-010).
		if spent, txErr := txUserTokenRepo.ConsumeByUUID(ctx, userToken.UserTokenUUID); txErr != nil {
			return apperror.NewInternal("failed to revoke reset token", txErr)
		} else if !spent {
			return apperror.NewUnauthorized("this link or code has already been used")
		}

		// Revoke all other password reset tokens for this user
		existingTokens, txErr := txUserTokenRepo.FindByUserIDAndTokenType(ctx, user.UserID, shared.TokenTypePasswordReset)
		if txErr != nil {
			return apperror.NewInternal("failed to find existing tokens", txErr)
		}
		for _, existingToken := range existingTokens {
			if existingToken.UserTokenUUID != userToken.UserTokenUUID {
				if txErr := txUserTokenRepo.RevokeByUUID(ctx, existingToken.UserTokenUUID); txErr != nil {
					return apperror.NewInternal("failed to revoke existing token", txErr)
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
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "password_reset_failure",
			UserID:    failureSubject,
			Details:   fmt.Sprintf("Password reset failed: %v", err),
			Severity:  "HIGH",
			Timestamp: time.Now(),
		})
		return nil, err
	}

	// authevent.Log successful password reset
	security.LogSecurityEvent(security.SecurityEvent{
		EventType: "password_reset_success",
		UserID:    user.UserUUID.String(),
		Details:   "Password reset completed successfully",
		Severity:  "INFO",
		Timestamp: time.Now(),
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
		security.ResetFailedAttemptsWithConfig(fmt.Sprintf("%d:%s", user.TenantID, key), lockoutPolicy)
		if s.lockoutRepo != nil {
			if err := s.lockoutRepo.ClearLockout(ctx, user.TenantID, key); err != nil {
				slog.Warn("failed to clear lockout after password reset", "user_id", user.UserID, "err", err)
			}
		}
	}

	email.SendSecurityNotice(ctx, s.db, user.TenantID, user.Email, email.NoticePasswordChanged)

	span.SetStatus(codes.Ok, "")
	return &ResetPasswordResponseDTO{
		Message:  "Password has been reset successfully. You can now log in with your new password.",
		Success:  true,
		UserUUID: user.UserUUID,
	}, nil
}
