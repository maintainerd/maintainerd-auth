package mfa

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"go.opentelemetry.io/otel/codes"
)

func (s *mfaService) EnrollEmailOTP(ctx context.Context, userID int64, emailAddr string) error {
	ctx, span := tracer.Start(ctx, "mfa.enroll_email_otp")
	defer span.End()

	if emailAddr == "" {
		return apperror.NewValidation("email is required")
	}

	if err := s.requireMethod(ctx, userID, "email_otp", "Email OTP MFA is not permitted by tenant policy"); err != nil {
		return err
	}

	existing, err := s.emailOTPRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to check existing MFA email", err)
	}
	if existing != nil && existing.IsVerified {
		return apperror.NewConflict("Email OTP MFA is already enrolled — disable it first")
	}

	otpCode, err := crypto.GenerateOTP(smsStepUpOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate email OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otpCode)

	s.db.Where("user_id = ? AND channel = ?", userID, "email").Delete(&notifier.UserOTP{})
	otpRecord := &notifier.UserOTP{
		UserID:    userID,
		Channel:   "email",
		Recipient: emailAddr,
		OTPHash:   otpHash,
		ExpiresAt: clock.Now(s.clock).Add(smsStepUpTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, otpRecord); err != nil {
		return apperror.NewInternal("failed to store email OTP", err)
	}

	tenantID := mfaUserTenantID(ctx, s.users, userID)
	data := struct {
		OTP     string
		LogoURL string
	}{
		OTP:     otpCode,
		LogoURL: email.GetLogoURL(ctx, s.mailer, tenantID),
	}
	rendered, renderErr := email.RenderTemplate(ctx, s.mailer, "user:mfa:enroll", tenantID, data)
	if renderErr != nil {
		slog.WarnContext(ctx, "email OTP enroll template render failed", "error", renderErr)
		return apperror.NewInternal("failed to render email OTP template", renderErr)
	}
	if sendErr := email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		// Without this the provider lookup runs with tenant 0, misses, and silently
		// falls back to the SYSTEM tenant's SMTP config — so a tenant's mail would go
		// out through another tenant's server and From address.
		TenantID:  tenantID,
		To:        emailAddr,
		Subject:   rendered.Subject,
		BodyHTML:  rendered.BodyHTML,
		BodyPlain: rendered.BodyPlain,
	}); sendErr != nil {
		slog.ErrorContext(ctx, "email OTP enrollment send failed", "error", sendErr, "email", logging.Sanitize(emailAddr))
		if err := security.OTPUndelivered(); err != nil {
			return err
		}
	}

	if existing != nil {
		existing.Email = emailAddr
		existing.IsVerified = false
		existing.VerifiedAt = nil
		if err := s.emailOTPRepo.Save(ctx, existing); err != nil {
			return apperror.NewInternal("failed to save MFA email", err)
		}
	} else {
		if _, err := s.emailOTPRepo.Create(ctx, &UserMFAEmail{UserID: userID, Email: emailAddr}); err != nil {
			return apperror.NewInternal("failed to save MFA email", err)
		}
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *mfaService) VerifyEmailOTP(ctx context.Context, userID int64, emailAddr, code string) error {
	ctx, span := tracer.Start(ctx, "mfa.verify_email_otp")
	defer span.End()

	record, err := s.emailOTPRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to look up MFA email", err)
	}
	if record == nil || record.Email != emailAddr {
		return apperror.NewValidation("no pending email OTP enrollment for this email")
	}

	otpRecord, lerr := s.smsOtpRepo.FindValid(ctx, userID, "email", emailAddr)
	if lerr != nil || otpRecord == nil {
		return apperror.OnMiss(lerr, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired email code"))
	}

	if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(crypto.HashAuthorizationCode(code))) != 1 {
		_ = s.smsOtpRepo.RecordFailure(ctx, otpRecord.UserOTPID, smsStepUpMaxFailed)
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid email code")
	}
	if err := s.smsOtpRepo.MarkUsed(ctx, otpRecord.UserOTPID); err != nil {
		if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
			return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired email code")
		}
		return apperror.NewInternal("failed to mark email OTP used", err)
	}

	now := clock.Now(s.clock)
	record.IsVerified = true
	record.VerifiedAt = &now
	if err := s.emailOTPRepo.Save(ctx, record); err != nil {
		return apperror.NewInternal("failed to verify MFA email", err)
	}

	s.ensureMFAFlag(ctx, userID)
	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFAEnrolled, authevent.AuthEventSeverityInfo, "Email OTP enrollment completed")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFAEnabled)

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *mfaService) DisableEmailOTP(ctx context.Context, userID int64) error {
	if err := s.emailOTPRepo.DeleteByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to disable email OTP MFA", err)
	}
	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFARemoved, authevent.AuthEventSeverityWarn, "Email OTP MFA disabled by user")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFARemoved)
	return s.SyncMFAState(ctx, userID)
}

func (s *mfaService) isEmailOTPEnabled(ctx context.Context, userID int64) bool {
	rec, err := s.emailOTPRepo.FindByUserID(ctx, userID)
	if err != nil || rec == nil {
		return false
	}
	return rec.IsVerified
}
