package mfa

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"go.opentelemetry.io/otel/codes"
)

func (s *mfaService) EnrollSMS(ctx context.Context, userID int64, phone string) error {
	ctx, span := tracer.Start(ctx, "mfa.enroll_sms")
	defer span.End()

	if phone == "" {
		return apperror.NewValidation("phone is required")
	}

	if err := s.requireMethod(ctx, userID, "sms", "SMS MFA is not permitted by tenant policy"); err != nil {
		return err
	}

	record, err := s.mfaPhoneRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to check existing MFA phone", err)
	}
	if record != nil && record.IsVerified {
		return apperror.NewConflict("SMS MFA is already enrolled — disable it first")
	}

	// Enrollment had no throttle at all while sending to a number taken verbatim
	// from the request body — an authenticated caller could pump the operator's
	// SMS provider and bomb arbitrary numbers at whatever the global per-IP limit
	// allowed. Every other SMS path here is metered; this one is the cheapest to
	// abuse because the destination is attacker-chosen.
	if err := checkAndRecordOTPSend(ctx, "mfa_sms_enroll", userID, phone); err != nil {
		return err
	}

	otpCode, err := crypto.GenerateOTP(smsStepUpOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate SMS OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otpCode)

	s.db.Where("user_id = ?", userID).Delete(&notifier.UserOTP{})
	otpRecord := &notifier.UserOTP{
		UserID:    userID,
		Channel:   "sms",
		Recipient: phone,
		OTPHash:   otpHash,
		ExpiresAt: clock.Now(s.clock).Add(smsStepUpTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, otpRecord); err != nil {
		return apperror.NewInternal("failed to store SMS OTP", err)
	}

	// Associate the pending phone BEFORE dispatching to it. The send used to run
	// first, so a number the account was never linked to could be messaged and
	// leave no row behind tying the traffic to the requester.
	if record != nil {
		record.Phone = phone
		record.IsVerified = false
		record.VerifiedAt = nil
		if _, err := s.mfaPhoneRepo.CreateOrUpdate(ctx, record); err != nil {
			return apperror.NewInternal("failed to save MFA phone", err)
		}
	} else {
		if _, err := s.mfaPhoneRepo.CreateOrUpdate(ctx, &UserMFAPhone{UserID: userID, Phone: phone}); err != nil {
			return apperror.NewInternal("failed to save MFA phone", err)
		}
	}

	tenantID := mfaUserTenantID(ctx, s.users, userID)
	provider, smsErr := sms.NewProviderFromConfig(ctx, s.messenger, tenantID)
	if smsErr != nil {
		slog.WarnContext(ctx, "SMS provider init failed; MFA enrollment OTP not delivered", "error", smsErr, "phone", logging.Sanitize(phone), "otp", security.RedactedOTP(otpCode))
		if err := security.OTPUndelivered(); err != nil {
			return err
		}
	} else if provider != nil {
		data := struct{ OTP string }{OTP: otpCode}
		msg, tplErr := sms.RenderTemplate(ctx, s.messenger, "sms:mfa:enroll", tenantID, data)
		if tplErr != nil {
			slog.WarnContext(ctx, "SMS template render failed, using fallback", "error", tplErr)
			msg = fmt.Sprintf("Your MFA verification code is: %s", otpCode)
		}
		if sendErr := provider.Send(ctx, phone, msg); sendErr != nil {
			slog.ErrorContext(ctx, "SMS enrollment send failed", "error", sendErr, "phone", logging.Sanitize(phone), "otp", security.RedactedOTP(otpCode))
			if err := security.OTPUndelivered(); err != nil {
				return err
			}
		}
	} else {
		slog.WarnContext(ctx, "no SMS provider configured; MFA enrollment OTP not delivered", "phone", logging.Sanitize(phone), "otp", security.RedactedOTP(otpCode))
		if err := security.OTPUndelivered(); err != nil {
			return err
		}
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *mfaService) VerifySMS(ctx context.Context, userID int64, phone, code string) error {
	ctx, span := tracer.Start(ctx, "mfa.verify_sms")
	defer span.End()

	record, err := s.mfaPhoneRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to look up MFA phone", err)
	}
	if record == nil || record.Phone != phone {
		return apperror.NewValidation("no pending SMS enrollment for this phone")
	}

	otpRecord, lerr := s.smsOtpRepo.FindValid(ctx, userID, "sms", phone)
	if lerr != nil || otpRecord == nil {
		return apperror.OnMiss(lerr, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired SMS code"))
	}

	if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(crypto.HashAuthorizationCode(code))) != 1 {
		_ = s.smsOtpRepo.RecordFailure(ctx, otpRecord.UserOTPID, smsStepUpMaxFailed)
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid SMS code")
	}
	if err := s.smsOtpRepo.MarkUsed(ctx, otpRecord.UserOTPID); err != nil {
		if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
			return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired SMS code")
		}
		return apperror.NewInternal("failed to mark SMS OTP used", err)
	}

	now := clock.Now(s.clock)
	record.IsVerified = true
	record.VerifiedAt = &now
	if _, err := s.mfaPhoneRepo.CreateOrUpdate(ctx, record); err != nil {
		return apperror.NewInternal("failed to verify MFA phone", err)
	}

	s.ensureMFAFlag(ctx, userID)
	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFAEnrolled, authevent.AuthEventSeverityInfo, "SMS enrollment completed")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFAEnabled)

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *mfaService) DisableSMS(ctx context.Context, userID int64) error {
	if err := s.mfaPhoneRepo.DeleteByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to disable SMS MFA", err)
	}
	logMFAChange(ctx, s.authEventService, s.users, userID, authevent.AuthEventTypeMFARemoved, authevent.AuthEventSeverityWarn, "SMS MFA disabled by user")
	notifyMFAChange(ctx, s.db, s.mailer, s.users, userID, email.NoticeMFARemoved)
	return s.SyncMFAState(ctx, userID)
}

func (s *mfaService) isSMSEnabled(ctx context.Context, userID int64) bool {
	phone, err := s.mfaPhoneRepo.FindByUserID(ctx, userID)
	if err != nil || phone == nil {
		return false
	}
	return phone.IsVerified
}
