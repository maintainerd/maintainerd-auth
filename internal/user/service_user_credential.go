package user

import (
	"context"
	"fmt"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

func (s *userService) ForcePasswordChange(ctx context.Context, userUUID uuid.UUID, tenantID int64, force bool, actorUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "user.forcePasswordChange")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant") // the tenant check below reads them
	if err != nil || user == nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user not found")
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	if !userHasTenantAccess(user, tenantID) {
		// Answer like a missing user so another tenant's id is not confirmed (TST-013).
		span.SetStatus(codes.Error, "tenant access denied")
		return apperror.NewNotFound("user")
	}
	actor, err := s.userRepo.FindByUUID(ctx, actorUUID, "UserIdentities.Tenant")
	if err != nil || actor == nil {
		return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
	}
	if err := assertCanManageUser(ctx, s.userRepo, actor, user, tenantID); err != nil {
		return err
	}

	if err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if e := s.userRepo.SetForcePasswordChange(txCtx, userUUID, force); e != nil {
			return e
		}
		s.recordUser(txCtx, tenantID, "user.force_password_change", userUUID, auditlog.Change{After: map[string]any{"force_password_change": force}})
		return nil
	}); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "force password change update failed")
		return apperror.NewInternal("failed to update force_password_change", err)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// SetPassword sets a user's password on behalf of an administrator.
//
// force-password-change was the only lever an operator had, and it does nothing
// until the user manages to sign in on their own — useless for the case it
// exists for, a user locked out of both their password and their inbox. Every
// comparable product (Auth0, Keycloak, Okta) ships an administrative set.
//
// It is held to the SAME rules as self-service rotation (tenant password policy,
// identity-aware validation, reuse history, temp-password clearing) so the two
// paths cannot drift into enforcing different things, and it always evicts the
// target's live credentials: a password reset performed because an account is
// suspected compromised must not leave the attacker's session and refresh token
// spendable.
//
// temporary=true marks the credential as one-time — the user is forced to
// choose their own on next login and the temp-password expiry clock starts.
func (s *userService) SetPassword(ctx context.Context, userUUID uuid.UUID, tenantID int64, newPassword string, temporary bool, actorUserUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "user.setPassword")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID), attribute.Bool("password.temporary", temporary))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || user == nil {
		span.SetStatus(codes.Error, "user not found")
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}
	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "tenant access denied")
		return apperror.NewNotFound("user")
	}

	actor, err := s.userRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
	if err != nil || actor == nil {
		return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
	}
	if err := validateActorTenant(ctx, actor, user.UserIdentities[0].Tenant); err != nil {
		return err
	}
	if err := assertCanManageUser(ctx, s.userRepo, actor, user, tenantID); err != nil {
		return err
	}

	policy, err := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, user.TenantID)
	if err != nil {
		return err
	}

	// Identity-aware: the one thing an admin set knows for certain is whose
	// account it is, so a "password" that merely restates the username or email
	// is rejected here as it is on self-service change.
	if err := security.ValidatePasswordPolicyForUser(ctx, newPassword, policy, security.PasswordUserContext{
		Username: user.Username,
		Email:    user.Email,
	}); err != nil {
		return apperror.NewValidation(err.Error())
	}

	// Fail CLOSED. A nil history repo must not read as "no history to violate":
	// that would let a wiring mistake quietly disable reuse protection for every
	// tenant that configured it.
	if policy.HistoryCount > 0 {
		if s.passwordHistoryRepo == nil {
			return apperror.NewInternal("password history is required by policy but is not configured", nil)
		}
		hashes, hErr := s.passwordHistoryRepo.FindRecentHashes(ctx, user.UserID, policy.HistoryCount)
		if hErr != nil {
			// An unreadable history is not an empty history.
			return apperror.NewInternal("failed to read password history", hErr)
		}
		for _, h := range hashes {
			if security.ComparePassword([]byte(h), []byte(newPassword)) {
				return apperror.NewValidation("password was used recently and cannot be reused")
			}
		}
	}

	// Hashing stays OUTSIDE the transaction: argon2id is tuned to take real time
	// and holding the row lock across it serializes concurrent writes on users.
	hashed, err := userHashPasswordWithPolicy(ctx, []byte(newPassword), policy)
	if err != nil {
		return apperror.NewInternal("failed to hash password", err)
	}

	now := time.Now()
	updates := map[string]any{
		"password":              string(hashed),
		"password_changed_at":   now,
		"force_password_change": temporary,
	}
	if temporary {
		updates["temporary_password_expires_at"] = now.Add(time.Duration(policy.TempPasswordValidityHours) * time.Hour)
	} else {
		// A permanent password that has replaced a temporary one must stop being
		// subject to temp-password expiry.
		updates["temporary_password_expires_at"] = nil
	}

	txErr := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if _, e := s.userRepo.UpdateByID(txCtx, user.UserID, updates); e != nil {
			return apperror.NewInternal("failed to update password", e)
		}
		if s.passwordHistoryRepo != nil {
			if e := secpolicy.RecordPasswordHistory(txCtx,
				s.passwordHistoryRepo, user.UserID, policy.HistoryCount, string(hashed),
			); e != nil {
				return apperror.NewInternal("failed to record password history", e)
			}
		}
		// Unlike self-service rotation, NOTHING is spared here. The caller is not
		// the account owner, so there is no session of theirs worth preserving,
		// and an admin reset is the remedy for a suspected compromise.
		if e := s.userTokenRepo.RevokeEmailedByUserID(txCtx, user.UserID); e != nil {
			return apperror.NewInternal("failed to revoke emailed links on password reset", e)
		}
		s.notifyLogout(txCtx, user.UserID)
		if e := s.revokeLiveCredentials(txCtx, user.UserID, shared.SessionRevokePasswordReset); e != nil {
			return e
		}
		// No password material of any kind reaches the row.
		s.recordUser(txCtx, tenantID, "user.set_password", userUUID, auditlog.Change{After: map[string]any{"password_set": true, "temporary": temporary}})
		return nil
	})
	if txErr != nil {
		span.RecordError(txErr)
		span.SetStatus(codes.Error, "set password failed")
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:     tenantID,
			ActorUserID:  &actor.UserID,
			TargetUserID: &user.UserID,
			IPAddress:    middleware.ClientIPFromContext(ctx),
			UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:     authevent.AuthEventCategoryAuthn,
			EventType:    authevent.AuthEventTypePasswordChangeFail,
			Severity:     authevent.AuthEventSeverityWarn,
			Result:       authevent.AuthEventResultFailure,
			Description:  ptr.Ptr(fmt.Sprintf("Administrative password set failed: %s", user.Username)),
		})
		return txErr
	}

	s.invalidateUserCache(ctx, user.UserIdentities)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		ActorUserID:  &actor.UserID,
		TargetUserID: &user.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryAuthn,
		EventType:    authevent.AuthEventTypePasswordChange,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("Password set by an administrator: %s", user.Username)),
	})
	email.SendSecurityNotice(ctx, s.mailer, tenantID, user.Email, email.NoticePasswordSetByAdmin)
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *userService) GetUserMFA(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*UserMFAResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "user.getMFA")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.NewNotFound("user")
	}

	var backupCount int64
	if err := s.db.WithContext(ctx).
		Table("user_mfa_backup_codes").
		Where("user_id = ? AND used = false", user.UserID).
		Count(&backupCount).Error; err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to count backup codes", err)
	}

	type webAuthnRow struct {
		CredentialUUID string
		Name           string
		Transport      pq.StringArray
		LastUsedAt     *time.Time
		CreatedAt      time.Time
	}
	var rows []webAuthnRow
	if err := s.db.WithContext(ctx).
		Table("user_mfa_webauthn_credentials").
		Select("credential_uuid, name, transport, last_used_at, created_at").
		Where("user_id = ?", user.UserID).
		Scan(&rows).Error; err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to query webauthn credentials", err)
	}

	keys := make([]UserMFAWebAuthnKeyDTO, 0, len(rows))
	for _, r := range rows {
		key := UserMFAWebAuthnKeyDTO{
			CredentialUUID: r.CredentialUUID,
			Name:           r.Name,
			Transport:      strings.Join([]string(r.Transport), ","),
			CreatedAt:      r.CreatedAt.Format(time.RFC3339),
		}
		if r.LastUsedAt != nil {
			s := r.LastUsedAt.Format(time.RFC3339)
			key.LastUsedAt = &s
		}
		keys = append(keys, key)
	}

	resp := &UserMFAResponseDTO{
		IsTOTPEnabled:     user.IsTOTPEnabled,
		IsWebAuthnEnabled: user.IsWebAuthnEnabled,
		IsSMSEnabled:      s.isSMSVerified(ctx, user.UserID),
		IsEmailOTPEnabled: s.isEmailOTPVerified(ctx, user.UserID),
		BackupCodesCount:  int(backupCount),
		WebAuthnKeys:      keys,
	}
	if user.FirstMFAEnrolledAt != nil {
		s := user.FirstMFAEnrolledAt.Format(time.RFC3339)
		resp.FirstMFAEnrolledAt = &s
	}

	span.SetStatus(codes.Ok, "")
	return resp, nil
}

// isEmailOTPVerified mirrors isSMSVerified for the email factor. Queried
// directly rather than through the mfa service, which this package does not
// depend on — same approach already taken for SMS.
func (s *userService) isEmailOTPVerified(ctx context.Context, userID int64) bool {
	var verified bool
	if err := s.db.WithContext(ctx).
		Table("user_mfa_emails").
		Select("is_verified").
		Where("user_id = ?", userID).
		Scan(&verified).Error; err != nil {
		return false
	}
	return verified
}

func (s *userService) isSMSVerified(ctx context.Context, userID int64) bool {
	var verified bool
	if err := s.db.WithContext(ctx).
		Table("user_mfa_phones").
		Select("is_verified").
		Where("user_id = ?", userID).
		Scan(&verified).Error; err != nil {
		return false
	}
	return verified
}
