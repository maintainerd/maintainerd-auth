package mfa

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// AdminResetMFA clears all MFA factors for the target user identified by UUID.
// The audit row is written on success and on failure (PLT-013).
func (s *mfaService) AdminResetMFA(ctx context.Context, targetUserUUID string, actorUserID int64, tenantID int64) error {
	return s.adminReset(ctx, adminMFAReset{
		tenantID: tenantID, actorUserID: actorUserID, targetUUID: targetUserUUID,
		action: "mfa.admin_reset", method: "all", description: "Admin reset MFA for user " + targetUserUUID,
	}, func(ctx context.Context) (int64, error) { return s.adminResetMFA(ctx, targetUserUUID, tenantID) })
}

// adminMFAReset describes an admin's reset for its audit row and auth event.
type adminMFAReset struct {
	tenantID, actorUserID                   int64
	action, targetUUID, method, description string
}

// adminReset runs reset and its audit row in one transaction, then writes the
// auth event and tells the user. A failed reset leaves a failure row instead.
func (s *mfaService) adminReset(ctx context.Context, r adminMFAReset, reset func(ctx context.Context) (targetUserID int64, err error)) error {
	var targetUserID int64
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if targetUserID, err = reset(ctx); err != nil {
			return err
		}
		s.recordAdminReset(ctx, r, nil)
		return nil
	})
	if err != nil {
		s.recordAdminReset(ctx, r, err)
		return err
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    r.tenantID,
		ActorUserID: &r.actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeMFAReset,
		Severity:    authevent.AuthEventSeverityCritical,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(r.description),
	})
	notifyMFAChange(ctx, s.db, s.mailer, s.users, targetUserID, email.NoticeMFAResetByAdmin)
	return nil
}

// recordAdminReset writes the audit row of an admin MFA reset of another user.
func (s *mfaService) recordAdminReset(ctx context.Context, r adminMFAReset, err error) {
	var resourceUUID *uuid.UUID
	if id, perr := uuid.Parse(r.targetUUID); perr == nil {
		resourceUUID = &id
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: r.tenantID, Action: r.action, ResourceType: "user_mfa",
		ResourceID: r.targetUUID, ResourceUUID: resourceUUID,
		Change: auditlog.Change{After: map[string]string{"method": r.method}}, Err: err,
	})
}

// clearFactors removes every MFA factor of userID. Run it in a transaction: a
// failure halfway would leave an account with some of its factors.
func (s *mfaService) clearFactors(ctx context.Context, userID int64) error {
	if err := s.mfaTotpRepo.Disable(ctx, userID); err != nil {
		return apperror.NewInternal("failed to disable TOTP", err)
	}
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to delete backup codes", err)
	}
	if err := s.mfaWebAuthnCredRepo.DeleteAllByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to delete WebAuthn credentials", err)
	}
	if err := s.mfaPhoneRepo.DeleteByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to delete SMS phone", err)
	}
	if err := s.emailOTPRepo.DeleteByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to delete email OTP", err)
	}

	// first_mfa_enrolled_at is intentionally NOT cleared: it records the
	// first-ever enrollment and is set once for the life of the account.
	if err := s.users.UpdateByID(ctx, userID, map[string]any{
		"is_totp_enabled":     false,
		"is_webauthn_enabled": false,
	}); err != nil {
		return apperror.NewInternal("failed to reset MFA status", err)
	}
	return s.RevokeAllTrustedDevices(ctx, userID)
}

// adminResetMFA makes the change and returns the target user it was made to.
func (s *mfaService) adminResetMFA(ctx context.Context, targetUserUUID string, tenantID int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "mfa.admin_reset")
	defer span.End()
	span.SetAttributes(
		attribute.String("target_user.uuid", targetUserUUID),
	)

	target, err := s.users.FindByUUID(ctx, targetUserUUID)
	if err != nil || target == nil {
		return 0, apperror.OnMiss(err, apperror.NewNotFound("target user"))
	}
	targetUserID := target.UserID

	targetTenantID := mfaUserTenantID(ctx, s.users, targetUserID)
	if targetTenantID == 0 || targetTenantID != tenantID {
		// Same answer as a missing user: a 403 told the caller the UUID exists in
		// another tenant (MTN-020).
		return 0, apperror.NewNotFound("target user")
	}

	if err := s.clearFactors(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return 0, err
	}

	span.SetStatus(codes.Ok, "")
	return targetUserID, nil
}

// AdminResetMFAMethod removes a single MFA factor for a target user (admin only).
// method is one of "totp", "webauthn", "sms", or "backup_code". Unlike
// AdminResetMFA (which clears every factor), this lets an admin reset just the
// factor a user lost access to — e.g. wiping TOTP/SMS for a lost phone while
// leaving a registered passkey intact. After removing the factor it reconciles
// recovery state so the account is left clean when no primary factor remains.
// The audit row is written on success and on failure (PLT-013).
func (s *mfaService) AdminResetMFAMethod(ctx context.Context, targetUserUUID, method string, actorUserID int64, tenantID int64) error {
	return s.adminReset(ctx, adminMFAReset{
		tenantID: tenantID, actorUserID: actorUserID, targetUUID: targetUserUUID,
		action: "mfa.admin_reset_method", method: method, description: fmt.Sprintf("Admin reset %s MFA for user %s", method, targetUserUUID),
	}, func(ctx context.Context) (int64, error) {
		return s.adminResetMFAMethod(ctx, targetUserUUID, method, tenantID)
	})
}

// adminResetMFAMethod makes the change and returns the target user it was made to.
func (s *mfaService) adminResetMFAMethod(ctx context.Context, targetUserUUID, method string, tenantID int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "mfa.admin_reset_method")
	defer span.End()
	span.SetAttributes(
		attribute.String("target_user.uuid", targetUserUUID),
		attribute.String("mfa.method", method),
	)

	target, err := s.users.FindByUUID(ctx, targetUserUUID)
	if err != nil || target == nil {
		return 0, apperror.OnMiss(err, apperror.NewNotFound("target user"))
	}
	targetUserID := target.UserID

	targetTenantID := mfaUserTenantID(ctx, s.users, targetUserID)
	if targetTenantID == 0 || targetTenantID != tenantID {
		// Same answer as a missing user: a 403 told the caller the UUID exists in
		// another tenant (MTN-020).
		return 0, apperror.NewNotFound("target user")
	}

	switch method {
	case mfaMethodTOTP:
		if err := s.mfaTotpRepo.Disable(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return 0, apperror.NewInternal("failed to disable TOTP", err)
		}
		if err := s.users.UpdateByID(ctx, targetUserID, map[string]any{"is_totp_enabled": false}); err != nil {
			span.RecordError(err)
			return 0, apperror.NewInternal("failed to update target TOTP state", err)
		}
	case mfaMethodWebAuthn:
		if err := s.mfaWebAuthnCredRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return 0, apperror.NewInternal("failed to delete WebAuthn credentials", err)
		}
		if err := s.users.UpdateByID(ctx, targetUserID, map[string]any{"is_webauthn_enabled": false}); err != nil {
			span.RecordError(err)
			return 0, apperror.NewInternal("failed to update target WebAuthn state", err)
		}
	case mfaMethodSMS:
		if err := s.mfaPhoneRepo.DeleteByUserID(ctx, targetUserID); err != nil {
			return 0, apperror.NewInternal("failed to delete target SMS phone", err)
		}
	case mfaMethodEmailOTP:
		if err := s.emailOTPRepo.DeleteByUserID(ctx, targetUserID); err != nil {
			return 0, apperror.NewInternal("failed to reset email OTP MFA", err)
		}
	case mfaMethodBackupCode:
		if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return 0, apperror.NewInternal("failed to delete backup codes", err)
		}
	default:
		return 0, apperror.NewValidation("unsupported MFA method")
	}

	// Reconcile recovery state — purges leftover backup codes if this removal
	// left the user with no primary factor. first_mfa_enrolled_at is set-once.
	if err := s.SyncMFAState(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return 0, err
	}
	if err := s.RevokeAllTrustedDevices(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return 0, err
	}

	span.SetStatus(codes.Ok, "")
	return targetUserID, nil
}

// SelfResetMFA clears every MFA factor for the authenticated user. It is the
// self-service counterpart to AdminResetMFA: the caller's own user ID is the only
// account it touches (the handler derives userID from the session), so a user can
// never reset another account's MFA.
func (s *mfaService) SelfResetMFA(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.self_reset")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	if err := s.audit.InTx(ctx, func(ctx context.Context) error { return s.clearFactors(ctx, userID) }); err != nil {
		span.RecordError(err)
		return err
	}

	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFAReset, authevent.AuthEventSeverityWarn, "User reset their own MFA")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFARemoved)

	span.SetStatus(codes.Ok, "")
	return nil
}
