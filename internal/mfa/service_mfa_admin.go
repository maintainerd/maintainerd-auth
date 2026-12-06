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
	err := s.adminResetMFA(ctx, targetUserUUID, actorUserID, tenantID)
	s.recordAdminReset(ctx, tenantID, "mfa.admin_reset", targetUserUUID, "all", err)
	return err
}

// recordAdminReset writes the audit row of an admin MFA reset of another user.
func (s *mfaService) recordAdminReset(ctx context.Context, tenantID int64, action, targetUUID, method string, err error) {
	var resourceUUID *uuid.UUID
	if id, perr := uuid.Parse(targetUUID); perr == nil {
		resourceUUID = &id
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "user_mfa",
		ResourceID: targetUUID, ResourceUUID: resourceUUID,
		Change: auditlog.Change{After: map[string]string{"method": method}}, Err: err,
	})
}

func (s *mfaService) adminResetMFA(ctx context.Context, targetUserUUID string, actorUserID int64, tenantID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.admin_reset")
	defer span.End()
	span.SetAttributes(
		attribute.String("target_user.uuid", targetUserUUID),
		attribute.Int64("actor_user.id", actorUserID),
	)

	target, err := s.userRepo.FindByUUID(ctx, targetUserUUID)
	if err != nil || target == nil {
		return apperror.NewNotFound("target user")
	}
	targetUserID := target.UserID

	targetTenantID := mfaUserTenantID(ctx, s.db, targetUserID)
	if targetTenantID == 0 || targetTenantID != tenantID {
		// Same answer as a missing user: a 403 told the caller the UUID exists in
		// another tenant (MTN-020).
		return apperror.NewNotFound("target user")
	}

	if err := s.mfaTotpRepo.Disable(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to disable target TOTP", err)
	}
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete target backup codes", err)
	}
	if err := s.mfaWebAuthnCredRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete target WebAuthn credentials", err)
	}
	if err := s.mfaPhoneRepo.DeleteByUserID(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete target SMS phone", err)
	}
	if err := s.emailOTPRepo.DeleteByUserID(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete target email OTP", err)
	}

	// first_mfa_enrolled_at is intentionally NOT cleared: it records the
	// first-ever enrollment and is set once for the life of the account.
	if err := s.db.Model(&User{}).Where("user_id = ?", targetUserID).
		Updates(map[string]any{
			"is_totp_enabled":     false,
			"is_webauthn_enabled": false,
		}).Error; err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to reset user MFA status", err)
	}
	if err := s.RevokeAllTrustedDevices(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return err
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeMFAReset,
		Severity:    authevent.AuthEventSeverityCritical,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Admin reset MFA for user %s", targetUserUUID)),
	})
	notifyMFAChange(ctx, s.db, s.emailTemplates, s.userRepo, targetUserID, email.NoticeMFAResetByAdmin)

	span.SetStatus(codes.Ok, "")
	return nil
}

// AdminResetMFAMethod removes a single MFA factor for a target user (admin only).
// method is one of "totp", "webauthn", "sms", or "backup_code". Unlike
// AdminResetMFA (which clears every factor), this lets an admin reset just the
// factor a user lost access to — e.g. wiping TOTP/SMS for a lost phone while
// leaving a registered passkey intact. After removing the factor it reconciles
// recovery state so the account is left clean when no primary factor remains.
// The audit row is written on success and on failure (PLT-013).
func (s *mfaService) AdminResetMFAMethod(ctx context.Context, targetUserUUID, method string, actorUserID int64, tenantID int64) error {
	err := s.adminResetMFAMethod(ctx, targetUserUUID, method, actorUserID, tenantID)
	s.recordAdminReset(ctx, tenantID, "mfa.admin_reset_method", targetUserUUID, method, err)
	return err
}

func (s *mfaService) adminResetMFAMethod(ctx context.Context, targetUserUUID, method string, actorUserID int64, tenantID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.admin_reset_method")
	defer span.End()
	span.SetAttributes(
		attribute.String("target_user.uuid", targetUserUUID),
		attribute.String("mfa.method", method),
		attribute.Int64("actor_user.id", actorUserID),
	)

	target, err := s.userRepo.FindByUUID(ctx, targetUserUUID)
	if err != nil || target == nil {
		return apperror.NewNotFound("target user")
	}
	targetUserID := target.UserID

	targetTenantID := mfaUserTenantID(ctx, s.db, targetUserID)
	if targetTenantID == 0 || targetTenantID != tenantID {
		// Same answer as a missing user: a 403 told the caller the UUID exists in
		// another tenant (MTN-020).
		return apperror.NewNotFound("target user")
	}

	switch method {
	case mfaMethodTOTP:
		if err := s.mfaTotpRepo.Disable(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to disable target TOTP", err)
		}
		if err := s.db.Model(&User{}).Where("user_id = ?", targetUserID).
			Update("is_totp_enabled", false).Error; err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to update target TOTP state", err)
		}
	case mfaMethodWebAuthn:
		if err := s.mfaWebAuthnCredRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to delete target WebAuthn credentials", err)
		}
		if err := s.db.Model(&User{}).Where("user_id = ?", targetUserID).
			Update("is_webauthn_enabled", false).Error; err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to update target WebAuthn state", err)
		}
	case mfaMethodSMS:
		if err := s.mfaPhoneRepo.DeleteByUserID(ctx, targetUserID); err != nil {
			return apperror.NewInternal("failed to delete target SMS phone", err)
		}
	case mfaMethodEmailOTP:
		if err := s.emailOTPRepo.DeleteByUserID(ctx, targetUserID); err != nil {
			return apperror.NewInternal("failed to reset email OTP MFA", err)
		}
	case mfaMethodBackupCode:
		if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, targetUserID); err != nil {
			span.RecordError(err)
			return apperror.NewInternal("failed to delete target backup codes", err)
		}
	default:
		return apperror.NewValidation("unsupported MFA method")
	}

	// Reconcile recovery state — purges leftover backup codes if this removal
	// left the user with no primary factor. first_mfa_enrolled_at is set-once.
	if err := s.SyncMFAState(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return err
	}
	if err := s.RevokeAllTrustedDevices(ctx, targetUserID); err != nil {
		span.RecordError(err)
		return err
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeMFAReset,
		Severity:    authevent.AuthEventSeverityCritical,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Admin reset %s MFA for user %s", method, targetUserUUID)),
	})
	notifyMFAChange(ctx, s.db, s.emailTemplates, s.userRepo, targetUserID, email.NoticeMFAResetByAdmin)

	span.SetStatus(codes.Ok, "")
	return nil
}

// SelfResetMFA clears every MFA factor for the authenticated user. It is the
// self-service counterpart to AdminResetMFA: the caller's own user ID is the only
// account it touches (the handler derives userID from the session), so a user can
// never reset another account's MFA.
func (s *mfaService) SelfResetMFA(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.self_reset")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	if err := s.mfaTotpRepo.Disable(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to disable TOTP", err)
	}
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete backup codes", err)
	}
	if err := s.mfaWebAuthnCredRepo.DeleteAllByUserID(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete WebAuthn credentials", err)
	}
	if err := s.mfaPhoneRepo.DeleteByUserID(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete SMS phone", err)
	}
	if err := s.emailOTPRepo.DeleteByUserID(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete email OTP", err)
	}

	// first_mfa_enrolled_at is intentionally NOT cleared: it records the
	// first-ever enrollment and is set once for the life of the account.
	if err := s.db.Model(&User{}).Where("user_id = ?", userID).
		Updates(map[string]any{
			"is_totp_enabled":     false,
			"is_webauthn_enabled": false,
		}).Error; err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to reset MFA status", err)
	}
	if err := s.RevokeAllTrustedDevices(ctx, userID); err != nil {
		span.RecordError(err)
		return err
	}

	logMFAChange(ctx, s.authEventService, s.db, userID, authevent.AuthEventTypeMFAReset, authevent.AuthEventSeverityWarn, "User reset their own MFA")
	notifyMFAChange(ctx, s.db, s.emailTemplates, s.userRepo, userID, email.NoticeMFARemoved)

	span.SetStatus(codes.Ok, "")
	return nil
}
