package user

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/platform/valid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const emailChangeOTPLength = 6
const emailChangeOTPTTL = 1 * time.Hour

// Email-change OTPs are routed through user_otps (not stored on the users row)
// so they get the same single-use flag, failure accounting, and at-rest hashing
// as every other OTP. The pending new address is carried in the OTP row's
// metadata JSONB under "pending_email".
const emailChangeChannel = "email_change"
const emailChangeMaxFailed = 5
const emailChangePendingEmailKey = "pending_email"

// Backup-code recovery is a two-factor exchange (password + code), so wrong
// attempts are metered per account. The endpoint is registered outside the
// strict auth rate-limit group, and it hands out a full token set, so without
// this the only ceiling is the global 100/min/IP — enough to walk a code space
// and enough to brute a password with the code held constant. The key is
// deliberately NOT the login lockout key: an attacker must not be able to lock
// the victim out of normal sign-in by hammering recovery.
const recoveryBackupCodeThrottlePrefix = "recovery-backup-code:"

// Phone-verification SMS OTP settings. A distinct channel keeps these OTPs from
// colliding with MFA's "sms" OTPs stored in the same user_otps table.
const phoneVerifyOTPLength = 6
const phoneVerifyOTPTTL = 10 * time.Minute
const phoneVerifyMaxFailed = 3
const phoneVerifyResendInterval = time.Minute
const phoneVerifyChannel = "phone_verify"

var (
	// accountNewSMSProvider is the SMS provider factory. It is a package-level
	// indirection over sms.NewProviderFromConfig so tests can swap it out.
	accountNewSMSProvider = sms.NewProviderFromConfig
)

// AccountService handles self-service account management operations.
type AccountService interface {
	// SetRecoveryLoginIssuer wires the login service that issues the session and
	// tokens for a completed backup-code recovery.
	SetRecoveryLoginIssuer(RecoveryLoginIssuer)
	// SetCacheInvalidator wires the user-context cache invalidator.
	SetCacheInvalidator(cache.Invalidator)
	// Profiles lists the user's profiles for the account summary; it is empty
	// when they cannot be read, so the summary still answers.
	Profiles(ctx context.Context, userID int64) []Profile
	InitiateEmailChange(ctx context.Context, userID int64, newEmail, currentPassword string) error
	VerifyEmailChange(ctx context.Context, userID int64, otp string) error
	ChangeUsername(ctx context.Context, userID int64, newUsername, currentPassword string) error
	ChangePassword(ctx context.Context, userID int64, currentPassword, newPassword string, callerSessionUUID *uuid.UUID) (*ChangePasswordResponseDTO, error)
	// RevokeOtherSessions is "sign out my other devices" — see the method.
	RevokeOtherSessions(ctx context.Context, userID int64, keepSessionUUID uuid.UUID) error
	// RevokeSession ends one of the caller's own sessions.
	RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error
	// RevokeAllSessions ends every session the caller holds.
	RevokeAllSessions(ctx context.Context, userID int64) error
	// DeleteAccount schedules the caller's account for erasure (D1).
	DeleteAccount(ctx context.Context, userID int64, currentPassword string) (*AccountDeletionResult, error)
	// CancelAccountDeletion spends an emailed cancel token and restores the account.
	CancelAccountDeletion(ctx context.Context, token string) error
	// CancelAccountDeletionByAdmin cancels a user's pending deletion for an admin.
	CancelAccountDeletionByAdmin(ctx context.Context, userUUID uuid.UUID, tenantID, actorUserID int64) error
	// DeletionGraceDays is the tenant's account_deletion_grace_days.
	DeletionGraceDays(ctx context.Context, tenantID int64) (int, error)
	ExportAccountData(ctx context.Context, userID int64) (*AccountExportDTO, error)
	VerifyBackupCode(ctx context.Context, req VerifyBackupCodeDTO) (*LoginResponseDTO, error)
	SendPhoneVerification(ctx context.Context, userID int64, phone string) error
	VerifyPhone(ctx context.Context, userID int64, phone, code string) error
}

type accountService struct {
	mailer              *email.Mailer
	messenger           *sms.Messenger
	db                  *gorm.DB
	userRepo            UserRepository
	userTokenRepo       UserTokenRepository
	profileRepo         ProfileRepository
	userSettingRepo     UserSettingRepository
	clientRepo          ClientRepository
	backupCodes         BackupCodeRedeemer
	userIdentityRepo    UserIdentityRepository
	providers           IdentityProviderReader
	authEventService    authevent.AuthEventService
	securitySettingRepo secpolicy.SecuritySettingRepository
	smsOtpRepo          notifier.UserOTPRepository
	// passwordHistoryRepo enforces PasswordPolicy.HistoryCount on self-service
	// password change. Nil is only tolerated when the tenant's HistoryCount is
	// 0 — see ChangePassword, which fails closed rather than skipping the check.
	passwordHistoryRepo UserPasswordHistoryRepository
	// sessionRepo is the canonical session store (user_sessions). Revoking
	// anywhere else does not end a login.
	sessionRepo SessionRevoker
	// refreshRevoker kills OAuth refresh tokens. Revoking sessions alone leaves
	// a long-lived credential minted under the OLD password fully spendable.
	// Nil disables it.
	refreshRevoker RefreshTokenRevoker
	// recoveryLogin issues the session and tokens for a recovery login. Nil
	// makes those logins fail closed.
	recoveryLogin RecoveryLoginIssuer
	// anonymizer is the canonical multi-table PII/credential erasure cascade
	// (the same one the GDPR erasure worker uses). Self-service DeleteAccount
	// routes through it so a self-deletion erases exactly what an admin erasure
	// does — identities, all MFA factors, trusted devices, tokens, sessions and
	// refresh tokens — rather than a partial subset.
	anonymizer UserAnonymizer
	// erasureRepo is the erasure pipeline's work list: a self-service deletion
	// files its request there and the erasure worker runs it (D1).
	erasureRepo DataErasureRequestRepository
	// cacheInvalidator drops the cached user context after a change it serves
	// (email, phone, username: /oauth/userinfo reads them). Nil skips it.
	cacheInvalidator cache.Invalidator
	// sessions ends the caller's own sessions on request.
	sessions SessionService
	audit    *auditlog.Recorder
}

// SetRecoveryLoginIssuer wires the issuer used to complete recovery logins.
func (s *accountService) SetRecoveryLoginIssuer(c RecoveryLoginIssuer) { s.recoveryLogin = c }

// SetCacheInvalidator wires the user-context cache invalidator (DAT-009).
func (s *accountService) SetCacheInvalidator(c cache.Invalidator) { s.cacheInvalidator = c }

// invalidateUserContext drops every cached user context of userID. Best-effort:
// the write already committed, and the entry expires with its TTL anyway.
func (s *accountService) invalidateUserContext(ctx context.Context, userID int64) {
	if s.cacheInvalidator == nil || s.userIdentityRepo == nil {
		return
	}
	identities, err := s.userIdentityRepo.FindByUserID(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "user context invalidation: identity lookup failed", "error", err)
		return
	}
	seen := make(map[string]struct{}, len(identities))
	for _, id := range identities {
		if _, ok := seen[id.Sub]; ok {
			continue
		}
		seen[id.Sub] = struct{}{}
		s.cacheInvalidator.InvalidateUserAll(ctx, id.Sub)
	}
}

// RefreshTokenRevoker is the slice of the OAuth refresh-token store this
// service needs. Declared here rather than importing internal/oauth, which
// already imports this package — internal/app supplies the repository.
//
// RevokeByUserID joins the transaction ctx carries (database.RunInTx), so the
// password update and the revocation commit or roll back together.
type RefreshTokenRevoker interface {
	RevokeByUserID(ctx context.Context, userID int64) (int64, error)
}

// RecoveryLoginIssuer issues the session and tokens for a password + backup-code
// recovery login, through the same path as every other login: the tenant's
// session policy and concurrent-session limit, acr 2 / amr pwd+mfa on the
// session and tokens, and the login token realm. internal/app supplies the
// adapter over authn — importing authn here would invert the dependency.
type RecoveryLoginIssuer interface {
	IssueRecoveryCodeSession(ctx context.Context, sub string, userID int64, clientID string) (*LoginResponseDTO, error)
}

// SessionRevoker is the slice of the canonical session store this service needs.
// Declared here rather than importing authn's repository interface so the user
// package keeps its existing dependency direction.
//
// Both revokes join the transaction ctx carries (database.RunInTx), so a
// password change and its session revocation commit or roll back together.
type SessionRevoker interface {
	RevokeAllByUserID(ctx context.Context, userID int64, reason string) error
	RevokeAllExceptUUID(ctx context.Context, userID int64, keepSessionUUID uuid.UUID, reason string) error
}

// AccountServiceDeps are the account service's collaborators. Audit and
// Sessions are required (ARC-002); RefreshRevoker is optional (nil disables it).
type AccountServiceDeps struct {
	DB                  *gorm.DB
	UserRepo            UserRepository
	UserTokenRepo       UserTokenRepository
	ProfileRepo         ProfileRepository
	UserSettingRepo     UserSettingRepository
	ClientRepo          ClientRepository
	BackupCodes         BackupCodeRedeemer
	UserIdentityRepo    UserIdentityRepository
	Providers           IdentityProviderReader
	AuthEvents          authevent.AuthEventService
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	SMSOTPRepo          notifier.UserOTPRepository
	PasswordHistoryRepo UserPasswordHistoryRepository
	Anonymizer          UserAnonymizer
	ErasureRepo         DataErasureRequestRepository
	SessionRepo         SessionRevoker
	RefreshRevoker      RefreshTokenRevoker
	Sessions            SessionService
	Audit               *auditlog.Recorder
	// Mailer and Messenger cache the template sources the service
	// renders; nil reads the database.
	Mailer    *email.Mailer
	Messenger *sms.Messenger
}

// NewAccountService builds the account service.
func NewAccountService(d AccountServiceDeps) (AccountService, error) {
	if d.Audit == nil {
		return nil, errors.New("user: account service needs an audit recorder")
	}
	if d.Sessions == nil {
		return nil, errors.New("user: account service needs a session service")
	}
	return &accountService{
		mailer:              d.Mailer,
		messenger:           d.Messenger,
		passwordHistoryRepo: d.PasswordHistoryRepo,
		anonymizer:          d.Anonymizer,
		erasureRepo:         d.ErasureRepo,
		sessionRepo:         d.SessionRepo,
		db:                  d.DB,
		userRepo:            d.UserRepo,
		userTokenRepo:       d.UserTokenRepo,
		profileRepo:         d.ProfileRepo,
		userSettingRepo:     d.UserSettingRepo,
		clientRepo:          d.ClientRepo,
		backupCodes:         d.BackupCodes,
		userIdentityRepo:    d.UserIdentityRepo,
		providers:           d.Providers,
		authEventService:    d.AuthEvents,
		securitySettingRepo: d.SecuritySettingRepo,
		smsOtpRepo:          d.SMSOTPRepo,
		refreshRevoker:      d.RefreshRevoker,
		sessions:            d.Sessions,
		audit:               d.Audit,
	}, nil
}

// InitiateEmailChange verifies the current password and sends an OTP to the new email address.
func (s *accountService) InitiateEmailChange(ctx context.Context, userID int64, newEmail, currentPassword string) error {
	ctx, span := tracer.Start(ctx, "account.initiateEmailChange")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Verify current password
	if user.Password == nil {
		return apperror.NewValidation("account has no password set")
	}
	if !security.ComparePassword([]byte(*user.Password), []byte(currentPassword)) {
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidPassword, "invalid current password")
	}

	// Check new email is not already taken within the user's tenant
	existing, err := s.userRepo.FindByEmailAndTenantID(ctx, newEmail, user.TenantID)
	if err != nil {
		return apperror.NewInternal("failed to check email availability", err)
	}
	if existing != nil {
		return apperror.NewValidation("email address is already in use")
	}

	// Generate OTP and hash it for at-rest storage.
	otp, err := crypto.GenerateOTP(emailChangeOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otp)

	// Clear any prior pending email-change OTPs for this user, then store a fresh
	// hashed OTP with the pending address in metadata. Routed through user_otps
	// (channel='email_change') rather than columns on the users row.
	s.db.Where("user_id = ? AND channel = ?", userID, emailChangeChannel).Delete(&notifier.UserOTP{})

	metadata, err := json.Marshal(map[string]string{emailChangePendingEmailKey: newEmail})
	if err != nil {
		return apperror.NewInternal("failed to encode email change metadata", err)
	}
	record := &notifier.UserOTP{
		UserID:    user.UserID,
		Channel:   emailChangeChannel,
		Recipient: newEmail,
		OTPHash:   otpHash,
		Metadata:  datatypes.JSON(metadata),
		ExpiresAt: time.Now().Add(emailChangeOTPTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, record); err != nil {
		return apperror.NewInternal("failed to store pending email", err)
	}

	// Sent synchronously so a delivery failure reaches the caller.
	//
	// This used to run in a detached goroutine, so the endpoint returned 200 and
	// the UI said "check your inbox" while the send failed and the only trace was
	// a log line. For an OTP the user cannot proceed without, that is the worst
	// possible outcome: no mail, no error, nothing to retry against. Every other
	// email flow here (password reset, magic link, verification) already returns
	// the send error; this one was the outlier.
	if sendErr := s.sendEmailChangeOTP(ctx, email.SendEmail, user.TenantID, newEmail, otp); sendErr != nil {
		slog.ErrorContext(ctx, "account: failed to send email change OTP", "error", sendErr, "user_id", userID)
		span.SetStatus(codes.Error, "email change OTP send failed")
		// The stored OTP is left to expire; a retry simply issues a new one.
		return apperror.NewInternal("could not send the verification email, please try again", sendErr)
	}

	span.SetStatus(codes.Ok, "")
	s.recordSelf(ctx, "account.initiate_email_change", map[string]any{"new_email": newEmail})
	return nil
}

func (s *accountService) sendEmailChangeOTP(ctx context.Context, sendEmail func(context.Context, *email.Mailer, email.SendEmailParams) error, tenantID int64, toEmail, otp string) error {
	data := struct {
		OTP     string
		LogoURL string
	}{
		OTP:     otp,
		LogoURL: email.GetLogoURL(ctx, s.mailer, tenantID),
	}

	rendered, err := email.RenderTemplate(ctx, s.mailer, "user:email:change", tenantID, data)
	if err != nil {
		return fmt.Errorf("failed to render email change template: %w", err)
	}
	return sendEmail(ctx, s.mailer, email.SendEmailParams{
		// Without this the provider lookup runs with tenant 0, misses, and silently
		// falls back to the SYSTEM tenant's SMTP config — so a tenant's mail would go
		// out through another tenant's server and From address.
		TenantID:  tenantID,
		To:        toEmail,
		Subject:   rendered.Subject,
		BodyHTML:  rendered.BodyHTML,
		BodyPlain: rendered.BodyPlain,
	})
}

// VerifyEmailChange confirms the OTP and applies the pending email address.
func (s *accountService) VerifyEmailChange(ctx context.Context, userID int64, otp string) error {
	ctx, span := tracer.Start(ctx, "account.verifyEmailChange")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	release, err := security.BeginAttempt(ctx, fmt.Sprintf("email-change:%d", userID), 1)
	if err != nil {
		return apperror.NewTooManyRequestsAfter(err.Error(), time.Second)
	}
	defer release()

	// Find the most recent unused, unexpired email-change OTP for this user.
	// (Expired/used rows are excluded by the query, so they read as "not found".)
	otpRecord, lerr := s.smsOtpRepo.FindValidByUserAndChannel(ctx, user.UserID, emailChangeChannel)
	if lerr != nil {
		return apperror.NewInternal("failed to look up email change", lerr)
	}
	if otpRecord == nil {
		return apperror.NewValidation("no pending email change found")
	}

	expectedHash := crypto.HashAuthorizationCode(otp)
	if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(expectedHash)) != 1 {
		_ = s.smsOtpRepo.RecordFailure(ctx, otpRecord.UserOTPID, emailChangeMaxFailed)
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid OTP")
	}

	var meta map[string]string
	if err := json.Unmarshal(otpRecord.Metadata, &meta); err != nil {
		return apperror.NewInternal("failed to decode email change metadata", err)
	}
	newEmail := meta[emailChangePendingEmailKey]
	if newEmail == "" {
		return apperror.NewValidation("pending email address is missing")
	}

	// Apply the change BEFORE consuming the OTP.
	//
	// The order used to be the other way round, so a lost uniqueness race (two
	// accounts confirming the same new address) burned the loser's single-use OTP
	// on a write that never landed — they had to restart the whole flow through
	// their inbox for someone else's collision. The OTP is only spent once the
	// address is actually theirs; a duplicate MarkUsed on a retry is harmless
	// because the row is already the one we just consumed.
	previousEmail := user.Email
	if err := s.audited(ctx, "account.verify_email_change", map[string]any{"email_changed": true}, func(ctx context.Context) error {
		if err := s.userRepo.UpdateEmail(ctx, user.UserUUID, newEmail); err != nil {
			return err
		}
		// A reset or sign-in link still lying in the old mailbox would let whoever
		// reads it back into the account.
		return s.userTokenRepo.RevokeEmailedByUserID(ctx, user.UserID)
	}); err != nil {
		// A unique index rejected the write: someone else took the address between
		// the availability pre-check and here. That is a 409, not a 500 — and
		// wrapping it in NewInternal made it one, because HandleServiceError tests
		// errors.As(&internal) BEFORE errors.Is(gorm.ErrDuplicatedKey), so the
		// duplicate-key backstop was unreachable behind an Internal wrapper.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return apperror.NewConflict("email address is already in use")
		}
		return apperror.NewInternal("failed to update email", err)
	}

	// Single-use.
	if err := s.smsOtpRepo.MarkUsed(ctx, otpRecord.UserOTPID); err != nil {
		if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
			return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired code")
		}
		return apperror.NewInternal("failed to mark OTP used", err)
	}

	// Tell the address that just LOST the account. An attacker who reaches a live
	// session can move the sign-in identity to a mailbox they control; the
	// out-of-band notice to the previous address is the standard — and here the
	// only — signal that lets the real owner notice and react. Best-effort: the
	// change has already committed, so a delivery failure must not fail the call
	// or roll anything back.
	s.invalidateUserContext(ctx, userID)
	s.notifyPreviousEmailOfChange(ctx, user, previousEmail, newEmail)
	s.revokeOtherSessionsAfterIdentifierChange(ctx, userID, user.TenantID)

	span.SetStatus(codes.Ok, "")
	return nil
}

// notifyPreviousEmailOfChange warns the old address that the account's sign-in
// email moved, and records an auth event the user can see in their security log.
//
// The email body is composed inline rather than rendered from a template: there
// is no seeded "email changed" security notice, and falling back to an unrelated
// template would send the wrong message. The auth event fires regardless of
// whether the mail goes out, so the signal survives a broken SMTP config.
func (s *accountService) notifyPreviousEmailOfChange(ctx context.Context, user *User, previousEmail, newEmail string) {
	if s.authEventService != nil {
		userID := user.UserID
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    user.TenantID,
			ActorUserID: &userID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeUserUpdated,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultSuccess,
			// The new address is NOT recorded here: the event is readable by
			// whoever holds the account, which in the takeover case is the attacker.
			Description: ptr.Ptr("Account email address was changed"),
		})
	}

	if previousEmail == "" || previousEmail == newEmail {
		return
	}
	subject := "Your account email address was changed"
	bodyPlain := fmt.Sprintf(
		"The email address on your account was just changed from %s to %s.\n\n"+
			"If you did not make this change, contact your administrator immediately — "+
			"whoever made it can now receive your sign-in and password-reset mail.",
		previousEmail, newEmail)
	if err := email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		TenantID:  user.TenantID,
		To:        previousEmail,
		Subject:   subject,
		BodyHTML:  fmt.Sprintf("<p>%s</p>", bodyPlain),
		BodyPlain: bodyPlain,
	}); err != nil {
		slog.ErrorContext(ctx, "account: failed to notify previous email of address change", "error", err, "user_id", user.UserID)
	}
}

// ChangeUsername verifies the current password and updates the username.
func (s *accountService) ChangeUsername(ctx context.Context, userID int64, newUsername, currentPassword string) error {
	ctx, span := tracer.Start(ctx, "account.changeUsername")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	if user.Password == nil {
		return apperror.NewValidation("account has no password set")
	}
	if !security.ComparePassword([]byte(*user.Password), []byte(currentPassword)) {
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidPassword, "invalid current password")
	}

	if err := valid.UsernameOwnsEmail(newUsername, user.Email); err != nil {
		return apperror.NewValidation(err.Error())
	}

	// Check username not taken within the user's tenant
	existing, err := s.userRepo.FindByUsernameAndTenantID(ctx, newUsername, user.TenantID)
	if err != nil {
		return apperror.NewInternal("failed to check username availability", err)
	}
	if existing != nil && existing.UserID != userID {
		return apperror.NewValidation("username is already taken")
	}

	if err := s.audited(ctx, "account.change_username", map[string]any{"new_username": newUsername}, func(ctx context.Context) error {
		return s.userRepo.UpdateUsername(ctx, user.UserUUID, newUsername)
	}); err != nil {
		// The pre-check above cannot close the race with a concurrent writer. A
		// lost race is a 409; wrapping it in NewInternal made it a 500, because
		// HandleServiceError tests errors.As(&internal) BEFORE
		// errors.Is(gorm.ErrDuplicatedKey) and never reaches the backstop.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return apperror.NewConflict("username is already taken")
		}
		return apperror.NewInternal("failed to update username", err)
	}
	s.invalidateUserContext(ctx, userID)
	s.revokeOtherSessionsAfterIdentifierChange(ctx, userID, user.TenantID)
	email.SendSecurityNotice(ctx, s.mailer, user.TenantID, user.Email, email.NoticeUsernameChanged)

	span.SetStatus(codes.Ok, "")
	return nil
}

// ChangePassword rotates the authenticated user's own password.
//
// Until this existed the ONLY way to change a password was the unauthenticated
// emailed reset link, which meant checkPasswordHistory ran on exactly one code
// path and a signed-in user had no way to rotate a credential they believed was
// exposed without going through their inbox. The seeded permission
// "account:change-password:self" had been sitting there with nothing behind it.
//
// It deliberately mirrors the reset path's rules (tenant policy, history, hash,
// force_password_change clearing, temp-password clearing, session revocation)
// so the two cannot drift into enforcing different things. The one intentional
// difference is session handling — see below.
func (s *accountService) ChangePassword(
	ctx context.Context,
	userID int64,
	currentPassword, newPassword string,
	callerSessionUUID *uuid.UUID,
) (*ChangePasswordResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "account.changePassword")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// A federated or passwordless account has nothing to rotate. 400, not 500.
	if user.Password == nil {
		return nil, apperror.NewValidation("account has no password set")
	}
	if !security.ComparePassword([]byte(*user.Password), []byte(currentPassword)) {
		s.logPasswordChangeEvent(ctx, user, false, "current password did not match")
		return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidPassword, "invalid current password")
	}

	// Reject a no-op rotation explicitly. A tenant with HistoryCount = 0 would
	// otherwise happily "change" the password to itself and report success.
	if currentPassword == newPassword {
		return nil, apperror.NewValidation("new password must be different from the current password")
	}

	tenantID := user.TenantID
	policy, err := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return nil, err
	}

	// Identity-aware validation: this is the one password flow that always knows
	// exactly whose password it is, so it can reject a password that merely
	// restates the account's own username or email.
	if err := security.ValidatePasswordPolicyForUser(ctx, newPassword, policy, security.PasswordUserContext{
		Username: user.Username,
		Email:    user.Email,
	}); err != nil {
		s.logPasswordChangeEvent(ctx, user, false, "new password rejected by policy")
		return nil, apperror.NewValidation(err.Error())
	}

	// Fail CLOSED. A nil history repo used to mean "skip the check", so a wiring
	// mistake would silently disable reuse protection for every tenant that
	// configured it.
	if policy.HistoryCount > 0 && s.passwordHistoryRepo == nil {
		return nil, apperror.NewInternal("password history is required by policy but is not configured", nil)
	}
	if s.passwordHistoryRepo != nil {
		if err := s.checkPasswordReuse(ctx, userID, policy.HistoryCount, newPassword); err != nil {
			s.logPasswordChangeEvent(ctx, user, false, "new password was recently used")
			return nil, err
		}
	}

	// Hashing is deliberately OUTSIDE the transaction below: argon2id is tuned to
	// take real time, and holding a row lock across it serializes every
	// concurrent password change on the same table.
	hashed, err := security.HashPasswordWithPolicy(ctx, []byte(newPassword), policy)
	if err != nil {
		return nil, apperror.NewInternal("failed to hash password", err)
	}

	// Session handling — the one place this intentionally differs from reset.
	//
	// ASVS V3 and NIST 800-63B require OTHER sessions to be invalidated on a
	// password change; neither requires logging out the session doing the
	// changing. Revoking the caller's own session punishes the user for
	// rotating, which is exactly the behaviour that stops people rotating. The
	// tenant knob (session config: revoke_sessions_on_password_change) still
	// decides WHETHER to revoke; it just applies to the others.
	revokeSessions := secpolicy.ShouldRevokeSessionsOnPasswordChange(ctx, s.securitySettingRepo, tenantID)
	if revokeSessions && s.sessionRepo == nil {
		return nil, apperror.NewInternal("cannot revoke sessions on password change: no session store configured", nil)
	}
	// No identifiable caller session means we cannot preserve one, so revoke
	// everything and tell the client to re-authenticate. Never silently skip.
	reauthRequired := revokeSessions && callerSessionUUID == nil

	now := time.Now()
	// The audit row carries no password material of any kind — not the value,
	// not its length, not a prefix.
	txErr := s.audited(ctx, "account.change_password", map[string]any{"password_changed": true}, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		if _, err := s.userRepo.UpdateByID(txCtx, user.UserID, map[string]any{
			"password":              string(hashed),
			"force_password_change": false,
			"password_changed_at":   now,
			// Mirrors the reset path: a temp password that has been replaced
			// must stop being subject to temp-password expiry.
			"temporary_password_expires_at": nil,
		}); err != nil {
			return apperror.NewInternal("failed to update password", err)
		}

		if s.passwordHistoryRepo != nil {
			if err := secpolicy.RecordPasswordHistory(txCtx,
				s.passwordHistoryRepo, user.UserID, policy.HistoryCount, string(hashed),
			); err != nil {
				return apperror.NewInternal("failed to record password history", err)
			}
		}

		// A password change invalidates every OAuth refresh token, including the
		// caller's own — even when callerSessionUUID keeps their current session
		// alive. Refresh tokens are long-lived bearer credentials minted under the
		// OLD password; leaving them usable means changing your password after a
		// compromise does not actually lock the attacker out. The caller stays
		// signed in on this device via their session, so the UX cost is nil.
		//
		// Reset and sign-in links mailed before the change would undo it.
		if err := s.userTokenRepo.RevokeEmailedByUserID(txCtx, user.UserID); err != nil {
			return apperror.NewInternal("failed to revoke emailed links on password change", err)
		}

		// Trusted-device MFA skips were granted under the old password too, so
		// every browser is challenged for MFA again.
		revokeRefreshTokens := func(tx *gorm.DB) error {
			if s.refreshRevoker != nil {
				if _, err := s.refreshRevoker.RevokeByUserID(txCtx, user.UserID); err != nil {
					return apperror.NewInternal("failed to revoke refresh tokens on password change", err)
				}
			}
			if err := tx.Where("user_id = ? AND deleted_at IS NULL", user.UserID).Delete(&UserTrustedDevice{}).Error; err != nil {
				return apperror.NewInternal("failed to revoke trusted devices on password change", err)
			}
			return nil
		}

		if !revokeSessions {
			// Even when the tenant opts out of session revocation, a changed
			// credential must not leave old refresh tokens spendable.
			return revokeRefreshTokens(tx)
		}
		// txCtx: the revoke commits or rolls back WITH the password update, so a
		// rolled-back change cannot sign the user out everywhere.
		if callerSessionUUID == nil {
			if err := s.sessionRepo.RevokeAllByUserID(txCtx, user.UserID, shared.SessionRevokePasswordChange); err != nil {
				return apperror.NewInternal("failed to revoke sessions on password change", err)
			}
			return revokeRefreshTokens(tx)
		}
		if err := s.sessionRepo.RevokeAllExceptUUID(txCtx, user.UserID, *callerSessionUUID, shared.SessionRevokePasswordChange); err != nil {
			return apperror.NewInternal("failed to revoke other sessions on password change", err)
		}
		return revokeRefreshTokens(tx)
	})
	if txErr != nil {
		s.logPasswordChangeEvent(ctx, user, false, "password update failed")
		return nil, txErr
	}

	s.logPasswordChangeEvent(ctx, user, true, "password changed by the account owner")
	email.SendSecurityNotice(ctx, s.mailer, user.TenantID, user.Email, email.NoticePasswordChanged)

	span.SetStatus(codes.Ok, "")
	return &ChangePasswordResponseDTO{
		OtherSessionsRevoked:     revokeSessions,
		ReauthenticationRequired: reauthRequired,
	}, nil
}

// RevokeOtherSessions ends every session the user holds EXCEPT the one the
// request arrived on.
//
// It exists because the only bulk control was RevokeAllSessions, which also
// kills the caller's own session: a user who suspects one device is
// compromised had to sign themselves out of the device they were sitting at to
// deal with it, and any UI offering "sign out my other devices" was lying.
// RevokeAllExceptUUID already existed on the session store for exactly this
// shape and had no caller on the account path.
//
// OAuth refresh tokens are deliberately NOT revoked here, and this is the one
// place that is correct. The only revoker this service holds is user-wide
// (RevokeByUserID), so using it would take the caller's own refresh token with
// it — the browser that asked to sign out its *other* devices would be forced
// to re-login at its next refresh, which is the exact bug this method exists to
// avoid. Nothing is left spendable by skipping it: a refresh is rejected unless
// it carries a `sid` naming a still-live session (see the authn refresh
// service), and every other session's row is revoked below. Credential changes,
// which DO need the user-wide token revoke, keep going through ChangePassword /
// RevokeAllSessions.
func (s *accountService) RevokeOtherSessions(ctx context.Context, userID int64, keepSessionUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "account.revokeOtherSessions")
	defer span.End()

	// Fail closed on a missing caller session. uuid.Nil matches no row, so
	// RevokeAllExceptUUID would quietly degrade into a full sign-out-everywhere
	// and log the caller out of the browser they clicked in — the opposite of
	// what this endpoint promises. The caller must use RevokeAllSessions if that
	// is what they actually want.
	if keepSessionUUID == uuid.Nil {
		span.SetStatus(codes.Error, "no caller session")
		return apperror.NewValidation("this request is not bound to a session; use sign out everywhere instead")
	}

	if err := s.audited(ctx, "account.revoke_other_sessions", map[string]any{"other_sessions_revoked": true}, func(ctx context.Context) error {
		return s.sessionRepo.RevokeAllExceptUUID(ctx, userID, keepSessionUUID, shared.SessionRevokeUserRevoke)
	}); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "revoke other sessions failed")
		return apperror.NewInternal("failed to revoke other sessions", err)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// RevokeSession ends one of the caller's own sessions.
func (s *accountService) RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error {
	// No transaction around the revoke and its row: the revoke ends the session
	// first and then its refresh tokens as best effort, and a failure there must
	// not bring the session back.
	if err := s.sessions.RevokeSession(ctx, userID, sessionUUID); err != nil {
		return err
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: requestTenantID(ctx), Action: "account.revoke_session", ResourceType: "session",
		ResourceID: sessionUUID.String(), ResourceUUID: &sessionUUID,
		Change: auditlog.Change{After: map[string]any{"session_id": sessionUUID.String()}},
	})
	return nil
}

// RevokeAllSessions ends every session the caller holds ("sign out everywhere").
// Its audit row follows it, for the reason RevokeSession gives.
func (s *accountService) RevokeAllSessions(ctx context.Context, userID int64) error {
	if err := s.sessions.RevokeAllSessions(ctx, userID, shared.SessionRevokeUserRevoke); err != nil {
		return err
	}
	s.recordSelf(ctx, "account.revoke_all_sessions", map[string]any{"all_sessions_revoked": true})
	return nil
}

// audited runs change and records it on the caller's own account in one
// transaction.
func (s *accountService) audited(ctx context.Context, action string, after map[string]any, change func(ctx context.Context) error) error {
	return s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := change(ctx); err != nil {
			return err
		}
		s.recordSelf(ctx, action, after)
		return nil
	})
}

// recordSelf writes the audit row of a successful change to the caller's own
// account. The row names the caller's account, as the handlers did.
func (s *accountService) recordSelf(ctx context.Context, action string, after map[string]any) {
	e := auditlog.Event{TenantID: requestTenantID(ctx), Action: action, ResourceType: "account", Change: auditlog.Change{After: after}}
	if u := middleware.AuthFromContext(ctx).User; u != nil {
		id := u.UserUUID
		e.ResourceID, e.ResourceUUID = id.String(), &id
	}
	s.audit.Record(ctx, e)
}

// revokeOtherSessionsAfterIdentifierChange ends the account's other sessions
// once its sign-in email, phone or username moved (IDP-022), under the same
// tenant switch as a password change (revoke_sessions_on_password_change,
// default on). The caller's session stays; without one nothing is revoked, so
// the user is never signed out of the browser they changed it from. Best
// effort: the change has already committed.
func (s *accountService) revokeOtherSessionsAfterIdentifierChange(ctx context.Context, userID, tenantID int64) {
	if s.sessionRepo == nil || !secpolicy.ShouldRevokeSessionsOnPasswordChange(ctx, s.securitySettingRepo, tenantID) {
		return
	}
	claims := middleware.JWTClaimsFromContext(ctx)
	if claims == nil {
		return
	}
	keep, err := uuid.Parse(claims.SessionID)
	if err != nil || keep == uuid.Nil {
		return
	}
	if err := s.sessionRepo.RevokeAllExceptUUID(ctx, userID, keep, shared.SessionRevokeIdentifierChange); err != nil {
		slog.WarnContext(ctx, "could not revoke other sessions after an identifier change", "user_id", userID, "error", err)
	}
}

// checkPasswordReuse compares the candidate against the user's recent hashes.
func (s *accountService) checkPasswordReuse(ctx context.Context, userID int64, historyCount int, newPassword string) error {
	if historyCount <= 0 {
		return nil
	}
	hashes, err := s.passwordHistoryRepo.FindRecentHashes(ctx, userID, historyCount)
	if err != nil {
		// Fail closed: an unreadable history is not an empty history.
		return apperror.NewInternal("failed to read password history", err)
	}
	for _, h := range hashes {
		if security.ComparePassword([]byte(h), []byte(newPassword)) {
			return apperror.NewValidation("password was used recently and cannot be reused")
		}
	}
	return nil
}

// logPasswordChangeEvent emits the auth event for a password change attempt.
//
// It routes through authevent rather than sending an email: the two existing
// user-facing security notifications in this service (notify_user_on_lockout and
// new_device_notification_enabled) both emit auth events too, and the event
// system is what fans out to webhooks. Adding a bespoke email here would be a
// second, parallel notification mechanism.
//
// The description NEVER contains the password, its length, or any fragment.
func (s *accountService) logPasswordChangeEvent(ctx context.Context, user *User, success bool, description string) {
	if s.authEventService == nil || user == nil {
		return
	}
	eventType := authevent.AuthEventTypePasswordChange
	severity := authevent.AuthEventSeverityInfo
	result := authevent.AuthEventResultSuccess
	if !success {
		eventType = authevent.AuthEventTypePasswordChangeFail
		severity = authevent.AuthEventSeverityWarn
		result = authevent.AuthEventResultFailure
	}
	userID := user.UserID
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    user.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   eventType,
		Severity:    severity,
		Result:      result,
		Description: ptr.Ptr(description),
	})
}

// ExportAccountData collects and returns all personal data for a user.
// 3: profile and settings are their response DTOs (snake_case keys), not the models (D11).
const accountExportSchemaVersion = "3"

// accountExportRowLimit bounds each category (auth events in particular grow
// without limit); the newest rows come first.
const accountExportRowLimit = 1000

// accountExportSources is the inventory of personal-data tables the self-service
// export reads beyond the users row, with the columns it returns. Only
// non-secret columns are listed: no password, TOTP secret, WebAuthn public key,
// token or code hash, backup code or refresh credential ever leaves (IDP-021).
// ip_address is cast to text so INET values serialize plainly.
var accountExportSources = []struct{ key, table, columns, userColumn string }{
	{"identities", "user_identities", "user_identity_uuid, provider, sub, metadata, provisioning_source, jit_provisioned_at, created_at", "user_id"},
	{"profiles", "profiles", "profile_uuid, first_name, middle_name, last_name, display_name, birthdate, gender, profile_url, is_default, metadata, created_at, deleted_at", "user_id"},
	{"sessions", "user_sessions", "user_session_uuid, auth_time, ip_address::text AS ip_address, user_agent, amr, acr, last_active_at, expires_at, revoked_at, revoked_reason, created_at", "user_id"},
	{"consents", "user_consents", "user_consent_uuid, consent_type, policy_version, accepted, ip_address::text AS ip_address, user_agent, created_at", "user_id"},
	{"trusted_devices", "user_trusted_devices", "user_trusted_device_uuid, device_name, location, ip_address::text AS ip_address, user_agent, trusted_until, last_seen_at, created_at, deleted_at", "user_id"},
	{"mfa_totp", "user_mfa_totp_secrets", "totp_secret_uuid, is_enabled, enrolled_at, last_used_at, created_at", "user_id"},
	{"mfa_webauthn", "user_mfa_webauthn_credentials", "credential_uuid, name, array_to_string(transport, ',') AS transport, last_used_at, created_at", "user_id"},
	{"mfa_phones", "user_mfa_phones", "mfa_phone_uuid, phone, is_verified, verified_at, last_used_at, created_at", "user_id"},
	{"mfa_emails", "user_mfa_emails", "mfa_email_uuid, email, is_verified, verified_at, last_used_at, created_at", "user_id"},
	{"account_link_requests", "account_link_requests", "account_link_request_uuid, provider_name, provider_subject, provider_email, status, ip_address::text AS ip_address, expires_at, confirmed_at, rejected_at, created_at", "existing_user_id"},
	{"oauth_consents", "oauth_consent_grants", "oauth_consent_grant_uuid, client_id, scopes, created_at, updated_at", "user_id"},
	{"auth_events", "auth_events", "auth_event_uuid, category, event_type, result, ip_address::text AS ip_address, user_agent, description, created_at", "actor_user_id"},
}

func (s *accountService) ExportAccountData(ctx context.Context, userID int64) (*AccountExportDTO, error) {
	ctx, span := tracer.Start(ctx, "account.exportData")
	defer span.End()

	user, err := s.userRepo.FindByID(ctx, userID, "Roles", "Profile", "UserSetting")
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	roleNames := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roleNames[i] = role.Name
	}

	export := &AccountExportDTO{
		SchemaVersion:   accountExportSchemaVersion,
		UserUUID:        user.UserUUID.String(),
		Username:        user.Username,
		Email:           user.Email,
		Phone:           user.Phone,
		IsEmailVerified: user.IsEmailVerified,
		EmailVerifiedAt: user.EmailVerifiedAt,
		IsPhoneVerified: user.IsPhoneVerified,
		PhoneVerifiedAt: user.PhoneVerifiedAt,
		ExternalID:      user.ExternalID,
		Metadata:        user.Metadata,
		LastLoginAt:     user.LastLoginAt,
		CreatedAt:       user.CreatedAt,
		Roles:           roleNames,
		Records:         map[string][]map[string]any{},
	}

	// DTOs, not the models: a model's back-reference to User would carry the
	// password hash into the export (D11).
	if user.Profile != nil {
		export.Profile = NewProfileResponseDTO(user.Profile)
	}
	if user.UserSetting != nil {
		export.Settings = toUserSettingResponseDTO(*toUserSettingServiceDataResult(user.UserSetting))
	}

	for _, src := range accountExportSources {
		var rows []map[string]any
		if err := s.db.WithContext(ctx).Table(src.table).Select(src.columns).
			Where(src.userColumn+" = ?", userID).Order("created_at DESC").Limit(accountExportRowLimit).
			Find(&rows).Error; err != nil {
			return nil, apperror.NewInternal("failed to export "+src.key, err)
		}
		export.Records[src.key] = rows
	}

	span.SetStatus(codes.Ok, "")
	return export, nil
}

// Backup-code GENERATION is owned exclusively by mfaService.RegenerateBackupCodes.
//
// This service used to carry its own copy behind POST /account/backup-codes,
// which no SPA ever called. It was not a harmless duplicate: it minted a
// hardcoded 10 codes and never consulted the tenant's MFA policy, so a tenant
// that forbids the backup_code method or sets a different recovery_codes_count
// had that decision bypassed by anyone calling the endpoint directly. Only
// verification — the recovery half below, which needs this service's login
// machinery — remains here.

// VerifyBackupCode recovers account access from a password plus one unused
// backup code, and issues tokens.
//
// The password is not optional. Without it this endpoint minted a full access +
// refresh token set from an email address and a single short code — a backup
// code is a recovery SECOND factor, not a standalone primary credential, so
// accepting it alone let anyone holding one walk past the tenant's enforced-MFA
// policy entirely. Attempts are metered per account (see
// recoveryBackupCodeThrottlePrefix) because the route sits outside the strict
// auth rate-limit group and records no login lockout.
func (s *accountService) VerifyBackupCode(ctx context.Context, req VerifyBackupCodeDTO) (*LoginResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "account.verifyBackupCode")
	defer span.End()

	var user *User
	var client *Client
	var userIdentitySub string

	// Keyed on the client + email the caller supplied, so the counter exists even
	// when no such account does — an unthrottled "no such user" path is itself an
	// enumeration and brute-force channel.
	throttleKey := recoveryBackupCodeThrottlePrefix + req.ClientID + ":" + req.Email
	release, err := security.BeginAttempt(ctx, throttleKey, security.MaxLoginAttempts)
	if err != nil {
		return nil, apperror.NewTooManyRequests("too many recovery attempts; try again later")
	}
	defer release()
	if err := security.CheckRateLimit(ctx, throttleKey); err != nil {
		return nil, apperror.NewTooManyRequests("too many recovery attempts; try again later")
	}

	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Resolve the client. provider_id is optional (UIX-102): the hosted
		// login's lockout page knows only its client_id, which is unique on its
		// own; legacy links that carry the provider are still checked against it.
		var txErr error
		if req.ProviderID != "" {
			found, idpErr := s.providers.IdentifierExists(txCtx, req.ProviderID)
			if idpErr != nil || !found {
				return apperror.OnMiss(idpErr, apperror.NewUnauthorized("authentication failed"))
			}
			client, txErr = s.clientRepo.FindByClientIDAndIdentityProvider(txCtx, req.ClientID, req.ProviderID)
		} else {
			client, txErr = s.clientRepo.FindByIdentifier(txCtx, req.ClientID)
		}
		if txErr != nil || client == nil ||
			client.Status != shared.StatusActive {
			return apperror.OnMiss(txErr, apperror.NewUnauthorized("authentication failed"))
		}

		// Check tenant MFA policy: backup-code recovery is an MFA factor;
		// when MFA is disabled for the tenant, recovery via backup codes is
		// also disabled.
		policy, txErr := secpolicy.LoadMFAPolicy(txCtx, s.securitySettingRepo, accountClientTenantID(client))
		if txErr != nil {
			return txErr
		}
		if policy != nil && policy.Mode == "disabled" {
			return apperror.NewUnauthorized("backup code recovery is unavailable")
		}

		// Find user by email, scoped to the client's tenant.
		user, txErr = s.userRepo.FindByEmailAndTenantID(txCtx, req.Email, accountClientTenantID(client))
		if txErr != nil {
			return apperror.NewInternal("failed to look up user", txErr)
		}
		if user == nil {
			// Burn a bcrypt comparison against a dummy hash so a missing account
			// is not distinguishable from a wrong password by response time.
			_ = security.ComparePassword(security.GetDummyBcryptHash(), []byte(req.Password))
			return apperror.NewUnauthorized("invalid email, password, or backup code")
		}
		if user.Status != shared.StatusActive {
			return apperror.NewUnauthorized("account is not active")
		}

		// First factor: the account password. A federated/passwordless account has
		// nothing to check, so it cannot recover this way — it has no password to
		// pair with the code, and letting the code stand alone is the whole defect.
		if user.Password == nil {
			return apperror.NewUnauthorized("invalid email, password, or backup code")
		}
		if !security.ComparePassword([]byte(*user.Password), []byte(req.Password)) {
			return apperror.NewUnauthorized("invalid email, password, or backup code")
		}

		// Second factor: an unused backup code, spent by mfa, which owns them.
		redeemed, txErr := s.backupCodes.RedeemBackupCode(txCtx, user.UserID, req.Code)
		if txErr != nil {
			return txErr
		}
		if !redeemed {
			return apperror.NewUnauthorized("invalid email, password, or backup code")
		}

		// Resolve user identity sub
		userIdentity, txErr := s.userIdentityRepo.FindByUserIDAndClientReachable(txCtx, user.UserID, client.ClientID)
		if txErr != nil || userIdentity == nil {
			return apperror.OnMiss(txErr, apperror.NewUnauthorized("authentication failed"))
		}
		userIdentitySub = userIdentity.Sub

		return nil
	})

	if err != nil {
		security.RecordFailedAttempt(ctx, throttleKey)
		span.RecordError(err)
		span.SetStatus(codes.Error, "backup code verification failed")
		s.logRecoveryLogin(ctx, user, client, authevent.AuthEventResultFailure)
		return nil, err
	}
	security.ResetFailedAttempts(ctx, throttleKey)

	// Recovery completes a login, so it gets a real, policy-bound session like
	// every other login: a token with no sid survives logout and is rejected
	// by the session middleware.
	if s.recoveryLogin == nil {
		return nil, apperror.NewInternal("session store unavailable for recovery login", nil)
	}
	res, err := s.recoveryLogin.IssueRecoveryCodeSession(ctx, userIdentitySub, user.UserID, req.ClientID)
	if err != nil {
		s.logRecoveryLogin(ctx, user, client, authevent.AuthEventResultFailure)
		return nil, err
	}
	s.logRecoveryLogin(ctx, user, client, authevent.AuthEventResultSuccess)
	span.SetStatus(codes.Ok, "")
	// An unauthenticated recovery: the row names no tenant, actor or resource.
	s.audit.Record(ctx, auditlog.Event{Action: "account.verify_backup_code", ResourceType: "account",
		Change: auditlog.Change{After: map[string]any{"backup_code_used": true}}})
	return res, nil
}

// logRecoveryLogin records a backup-code recovery login in the authentication
// event stream, as a login with a recovery description.
func (s *accountService) logRecoveryLogin(ctx context.Context, user *User, client *Client, result string) {
	if s.authEventService == nil {
		return
	}
	in := authevent.AuthEventInput{
		TenantID:    accountClientTenantID(client),
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeLoginSuccess,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      result,
		Description: ptr.Ptr("Recovery login with a backup code"),
	}
	if result != authevent.AuthEventResultSuccess {
		in.EventType = authevent.AuthEventTypeLoginFail
	}
	if user != nil {
		userID := user.UserID
		in.ActorUserID = &userID
		if in.TenantID == 0 {
			in.TenantID = user.TenantID
		}
	}
	s.authEventService.Log(ctx, in)
}

// SendPhoneVerification generates an SMS OTP and sends it to the given phone so
// the authenticated user can prove ownership of the number. It mirrors the MFA
// SMS enrollment flow: prior pending OTPs for this user+channel are cleared, a
// fresh hashed OTP is stored, and delivery is best-effort — a missing/failing
// SMS provider is logged (with the OTP, for dev) and never hard-fails the call.
func (s *accountService) SendPhoneVerification(ctx context.Context, userID int64, phone string) error {
	ctx, span := tracer.Start(ctx, "account.sendPhoneVerification")
	defer span.End()

	if phone == "" {
		return apperror.NewValidation("phone is required")
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Per-user throttle (IDP-022): one code per minute. The IP limiter alone let
	// a signed-in session pump SMS to any number (toll fraud, harassment).
	var lastSent notifier.UserOTP
	if err := s.db.WithContext(ctx).Where("user_id = ? AND channel = ?", userID, phoneVerifyChannel).
		Order("created_at DESC").Limit(1).Find(&lastSent).Error; err != nil {
		return apperror.NewInternal("failed to check the verification code throttle", err)
	}
	if wait := phoneVerifyResendInterval - time.Since(lastSent.CreatedAt); lastSent.UserOTPID != 0 && wait > 0 {
		return &apperror.TooManyRequestsError{Reason: "a verification code was sent recently; wait before requesting another", RetryAfter: wait}
	}

	otpCode, err := crypto.GenerateOTP(phoneVerifyOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate SMS OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otpCode)

	// Clear any prior pending phone-verification OTPs for this user.
	s.db.Where("user_id = ? AND channel = ?", userID, phoneVerifyChannel).Delete(&notifier.UserOTP{})

	record := &notifier.UserOTP{
		UserID:    userID,
		Channel:   phoneVerifyChannel,
		Recipient: phone,
		OTPHash:   otpHash,
		ExpiresAt: time.Now().Add(phoneVerifyOTPTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, record); err != nil {
		return apperror.NewInternal("failed to store SMS OTP", err)
	}

	tenantID := user.TenantID
	provider, providerErr := accountNewSMSProvider(ctx, s.messenger, tenantID)
	if err := sms.SendOTP(ctx, s.messenger, provider, providerErr, sms.OTPMessage{
		TenantID: tenantID, Phone: phone, Code: otpCode,
		Template: "sms:phone:verify", Fallback: "Your phone verification code is: ", Purpose: "phone verification",
	}); err != nil {
		return err
	}

	span.SetStatus(codes.Ok, "")
	s.recordSelf(ctx, "account.send_phone_verification", map[string]any{"phone": phone})
	return nil
}

// VerifyPhone confirms an SMS OTP sent by SendPhoneVerification and, on success,
// sets the authenticated user's phone and marks it verified. It mirrors the MFA
// VerifySMS flow: single-use OTP lookup by channel+recipient, constant-time hash
// comparison, failure accounting, and mark-used before applying the change.
func (s *accountService) VerifyPhone(ctx context.Context, userID int64, phone, code string) error {
	ctx, span := tracer.Start(ctx, "account.verifyPhone")
	defer span.End()

	release, err := security.BeginAttempt(ctx, fmt.Sprintf("phone-verify:%d", userID), 1)
	if err != nil {
		return apperror.NewTooManyRequestsAfter(err.Error(), time.Second)
	}
	defer release()

	otpRecord, lerr := s.smsOtpRepo.FindValid(ctx, userID, phoneVerifyChannel, phone)
	if lerr != nil || otpRecord == nil {
		return apperror.OnMiss(lerr, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired verification code"))
	}

	if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(crypto.HashAuthorizationCode(code))) != 1 {
		_ = s.smsOtpRepo.RecordFailure(ctx, otpRecord.UserOTPID, phoneVerifyMaxFailed)
		return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid verification code")
	}
	if err := s.smsOtpRepo.MarkUsed(ctx, otpRecord.UserOTPID); err != nil {
		if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
			return apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired verification code")
		}
		return apperror.NewInternal("failed to mark verification code used", err)
	}

	if err := s.audited(ctx, "account.verify_phone", map[string]any{"phone": phone, "is_phone_verified": true}, func(ctx context.Context) error {
		_, err := s.userRepo.UpdateByID(ctx, userID, map[string]any{
			"phone":             phone,
			"is_phone_verified": true,
			"phone_verified_at": time.Now(),
		})
		return err
	}); err != nil {
		// uq_users_tenant_verified_phone: SMS sign-in finds the account by phone,
		// so two accounts must never share a verified one (IDP-022).
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return apperror.NewConflictWithCode("phone_in_use", "another account already uses this phone number")
		}
		return apperror.NewInternal("failed to update phone", err)
	}
	s.invalidateUserContext(ctx, userID)
	if user, ferr := s.userRepo.FindByID(ctx, userID); ferr == nil && user != nil {
		s.revokeOtherSessionsAfterIdentifierChange(ctx, userID, user.TenantID)
		// The email is the out-of-band channel an attacker who moved the phone
		// does not hold.
		email.SendSecurityNotice(ctx, s.mailer, user.TenantID, user.Email, email.NoticePhoneChanged)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func accountClientTenantID(client *Client) int64 {
	if client == nil {
		return 0
	}
	return client.TenantID
}

func (s *accountService) Profiles(ctx context.Context, userID int64) []Profile {
	result, err := s.profileRepo.FindAllByUserID(ctx, ProfileRepositoryGetFilter{UserID: userID})
	if err != nil {
		slog.WarnContext(ctx, "account summary without profiles", "user_id", userID, "error", err)
		return nil
	}
	return result.Data
}
