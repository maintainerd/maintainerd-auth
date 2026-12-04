package mfa

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// BeginTOTPEnrollment generates a new TOTP secret and stores it as pending
// (not yet enabled). The user must call FinishTOTPEnrollment with a valid code.
func (s *mfaService) BeginTOTPEnrollment(ctx context.Context, userID int64) (*TOTPEnrollResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "mfa.begin_totp_enrollment")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.NewNotFound("user not found")
	}

	mfaPolicy := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, mfaUserTenantID(ctx, s.db, userID))
	if !methodAllowed(mfaPolicy, "totp") {
		return nil, apperror.NewForbidden("TOTP MFA is not permitted by tenant policy")
	}
	issuer := totpIssuer
	digits := totpDigits
	period := totpPeriod
	var policyDigits, policyPeriod int
	if mfaPolicy != nil {
		if mfaPolicy.TOTPIssuer != "" {
			issuer = mfaPolicy.TOTPIssuer
		}
		policyDigits = mfaPolicy.TOTPDigits
		policyPeriod = mfaPolicy.TOTPPeriodSeconds
	}
	if policyDigits > 0 {
		digits = digitsFromInt(policyDigits)
	}
	if policyPeriod > 0 {
		period = policyPeriod
	}

	key, err := generateTOTPKey(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: user.Email,
		Digits:      digits,
		Period:      uint(period),
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "totp key generation failed")
		return nil, apperror.NewInternal("TOTP key generation failed", err)
	}

	secret := &UserMFATOTPSecret{
		UserID:    userID,
		Secret:    key.Secret(),
		IsEnabled: false,
		Digits:    policyDigits,
		Period:    period,
	}
	if secret.Digits <= 0 {
		secret.Digits = int(totpDigits.Length())
	}
	if secret.Period <= 0 {
		secret.Period = totpPeriod
	}
	enc, encErr := crypto.EncryptAtRest(secret.Secret, totpSecretContext(userID))
	if encErr != nil {
		span.RecordError(encErr)
		span.SetStatus(codes.Error, "totp secret encryption failed")
		return nil, apperror.NewInternal("failed to encrypt TOTP secret", encErr)
	}
	secret.Secret = enc
	if err := s.mfaTotpRepo.Upsert(ctx, secret); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "totp secret store failed")
		return nil, apperror.NewInternal("failed to store TOTP secret", err)
	}

	span.SetStatus(codes.Ok, "")
	return &TOTPEnrollResponseDTO{
		Secret:    key.Secret(),
		QRCodeURL: key.URL(),
		// Report the values the key was actually generated with, so the client
		// sizes its input to the codes the authenticator will show.
		Digits:        digitsToInt(digits),
		PeriodSeconds: period,
	}, nil
}

// FinishTOTPEnrollment verifies the first TOTP code to confirm the user has
// set up their authenticator app, enables TOTP, and returns a fresh set of
// backup codes.
func (s *mfaService) FinishTOTPEnrollment(ctx context.Context, userID int64, code string) ([]string, error) {
	ctx, span := tracer.Start(ctx, "mfa.finish_totp_enrollment")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	record, err := s.mfaTotpRepo.FindByUserID(ctx, userID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("TOTP secret lookup failed", err)
	}
	if record == nil || record.IsEnabled {
		return nil, apperror.NewValidation("no pending TOTP enrollment found")
	}

	mfaPolicy := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, mfaUserTenantID(ctx, s.db, userID))
	if !methodAllowed(mfaPolicy, "totp") {
		return nil, apperror.NewForbidden("TOTP MFA is not permitted by tenant policy")
	}

	dec := crypto.SafeDecryptAtRest(record.Secret, totpSecretContext(record.UserID))
	digits := digitsFromInt(record.Digits)
	period := record.Period
	if period <= 0 {
		period = totpPeriod
	}
	_, valid, validationErr := validateTOTPAndStep(code, dec, time.Now(), digits, period)
	if validationErr != nil {
		span.RecordError(validationErr)
		return nil, apperror.NewValidation("invalid TOTP code")
	}
	if !valid {
		span.SetStatus(codes.Error, "invalid totp code")
		return nil, apperror.NewValidation("invalid TOTP code")
	}

	if err := s.mfaTotpRepo.Enable(ctx, userID); err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to enable TOTP", err)
	}

	// Mark the user as having TOTP enabled.
	now := time.Now()
	// The sync_totp_flag trigger also maintains these on the is_enabled UPDATE
	// above; this explicit write is a belt-and-suspenders on the same values.
	if err := s.db.Model(&User{}).Where("user_id = ?", userID).
		Updates(map[string]any{
			"is_totp_enabled":       true,
			"first_mfa_enrolled_at": now,
		}).Error; err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("failed to update user MFA status", err)
	}

	// Generate a fresh set of backup codes using the tenant's policy.
	codeCount := mfaBackupCodeCount
	if !methodAllowed(mfaPolicy, "backup_code") {
		codeCount = 0
	} else if mfaPolicy != nil && mfaPolicy.RecoveryCodesCount > 0 {
		codeCount = mfaPolicy.RecoveryCodesCount
	}
	plainCodes, err := s.generateAndStoreBackupCodes(ctx, userID, codeCount)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeMFAEnrolled,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("TOTP enrollment completed"),
	})
	notifyMFAChange(ctx, s.db, s.userRepo, userID, email.NoticeMFAEnabled)

	span.SetStatus(codes.Ok, "")
	return plainCodes, nil
}

// VerifyTOTP validates a TOTP code for an already-enrolled user.
func (s *mfaService) VerifyTOTP(ctx context.Context, userID int64, code string) (bool, error) {
	ctx, span := tracer.Start(ctx, "mfa.verify_totp")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	record, err := s.mfaTotpRepo.FindByUserID(ctx, userID)
	if err != nil {
		span.RecordError(err)
		return false, apperror.NewInternal("TOTP lookup failed", err)
	}
	if record == nil || !record.IsEnabled {
		return false, apperror.NewValidation("TOTP is not enabled for this user")
	}

	rateLimitKey := security.RateLimitKey(fmt.Sprintf("totp:%d", userID), "verify")
	if err := checkMFARateLimit(rateLimitKey); err != nil {
		span.SetStatus(codes.Error, "totp rate limited")
		return false, apperror.NewUnauthorized("too many attempts; try again later")
	}

	dec := crypto.SafeDecryptAtRest(record.Secret, totpSecretContext(record.UserID))
	digits := digitsFromInt(record.Digits)
	period := record.Period
	if period <= 0 {
		period = totpPeriod
	}
	step, valid, validationErr := validateTOTPAndStep(code, dec, time.Now(), digits, period)
	if validationErr != nil {
		span.RecordError(validationErr)
		return false, apperror.NewValidation("invalid TOTP code")
	}
	if valid {
		accepted, err := s.mfaTotpRepo.MarkStepUsed(ctx, userID, step)
		if err != nil {
			span.RecordError(err)
			return false, apperror.NewInternal("failed to update TOTP last-used step", err)
		}
		if !accepted {
			security.RecordFailedAttempt(rateLimitKey)
			span.SetStatus(codes.Error, "totp replay detected")
			return false, nil
		}
		security.ResetFailedAttempts(rateLimitKey)
	} else {
		security.RecordFailedAttempt(rateLimitKey)
	}
	span.SetStatus(codes.Ok, "")
	return valid, nil
}

func validateTOTPAndStep(passcode, secret string, at time.Time, digits otp.Digits, period int) (int64, bool, error) {
	if period <= 0 {
		period = totpPeriod
	}
	counter := int64(math.Floor(float64(at.UTC().Unix()) / float64(period)))
	candidates := []int64{counter}
	for i := int64(1); i <= 1; i++ {
		candidates = append(candidates, counter+i, counter-i)
	}
	for _, candidate := range candidates {
		if candidate < 0 {
			continue
		}
		ok, err := hotp.ValidateCustom(passcode, uint64(candidate), secret, hotp.ValidateOpts{
			Digits:    digits,
			Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			return 0, false, err
		}
		if ok {
			return candidate, true, nil
		}
	}
	return 0, false, nil
}

// DisableTOTP removes TOTP enrollment and clears all backup codes.
func (s *mfaService) DisableTOTP(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.disable_totp")
	defer span.End()

	if err := s.mfaTotpRepo.Disable(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to disable TOTP", err)
	}
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, userID); err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to delete backup codes", err)
	}

	if err := s.db.Model(&User{}).Where("user_id = ?", userID).
		Updates(map[string]any{"is_totp_enabled": false}).Error; err != nil {
		span.RecordError(err)
		return apperror.NewInternal("failed to update user TOTP state", err)
	}

	// Purge any residual recovery state (backup codes) if this was the last
	// primary factor. first_mfa_enrolled_at is left intact (set-once).
	if err := s.SyncMFAState(ctx, userID); err != nil {
		span.RecordError(err)
		return err
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("TOTP disabled by user"),
	})
	notifyMFAChange(ctx, s.db, s.userRepo, userID, email.NoticeMFARemoved)

	span.SetStatus(codes.Ok, "")
	return nil
}

func digitsFromInt(d int) otp.Digits {
	switch d {
	case 8:
		return otp.DigitsEight
	default:
		return otp.DigitsSix
	}
}

// totpDigitsDefault matches the seeded totp_digits policy and RFC 6238's common
// case. Used when no tenant policy is readable.
const totpDigitsDefault = 6

// digitsToInt converts the otp library's Digits enum back to a plain count for
// the API, so a client never has to know that type.
func digitsToInt(d otp.Digits) int {
	switch d {
	case otp.DigitsEight:
		return 8
	default:
		return 6
	}
}
