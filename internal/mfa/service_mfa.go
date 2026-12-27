package mfa

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/geoip"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	totpIssuer          = "maintainerd-auth"
	totpDigits          = otp.DigitsSix
	totpPeriod          = 30
	mfaBackupCodeCount  = 10
	mfaBackupCodeLength = 10
	stepUpChallengeTTL  = 5 * time.Minute
	smsStepUpOTPLength  = 6
	smsStepUpTTL        = 10 * time.Minute
	smsStepUpMaxFailed  = 3
)

var (
	generateBackupCodeString     = crypto.GenerateRandomString
	generateTOTPKey              = totp.Generate
	hashBackupCodePassword       = bcrypt.GenerateFromPassword
	generateStepUpChallengeToken = jwt.GenerateStepUpChallengeTokenWithContext
	validateStepUpChallengeToken = jwt.ValidateStepUpChallengeToken
	checkMFARateLimit            = security.CheckRateLimit
	recordMFARateLimitAttempt    = security.RecordFailedAttempt
)

// MFAService handles TOTP enrollment/verification, backup code management,
// per-tenant MFA policy, admin resets, and step-up authentication.
type MFAService interface {
	// TOTP enrollment
	BeginTOTPEnrollment(ctx context.Context, userID int64) (*TOTPEnrollResponseDTO, error)
	FinishTOTPEnrollment(ctx context.Context, userID int64, code string) ([]string, error)
	VerifyTOTP(ctx context.Context, userID int64, code string) (bool, error)
	DisableTOTP(ctx context.Context, userID int64) error

	// Backup codes
	GetBackupCodesCount(ctx context.Context, userID int64) (int, error)
	RegenerateBackupCodes(ctx context.Context, userID int64) ([]string, error)
	// RedeemBackupCode spends the user's unused backup code that matches code,
	// in the transaction ctx carries; false when none matches.
	RedeemBackupCode(ctx context.Context, userID int64, code string) (bool, error)

	// EraseFactors deletes every enrolled factor of the user (TOTP secret,
	// WebAuthn credentials, phone, email and backup codes) for the GDPR
	// erasure cascade, in the transaction ctx carries. Trusted devices are
	// not mfa's table; they stay with the user domain.
	EraseFactors(ctx context.Context, userID int64) error

	// Status
	GetMFAStatus(ctx context.Context, userID int64) (*MFAStatusResponseDTO, error)

	// Policy
	GetMFAPolicy(ctx context.Context, tenantID int64) (*MFAPolicyDTO, error)
	IsMFARequired(ctx context.Context, tenantID int64) (bool, error)
	IsMethodAllowed(ctx context.Context, userID int64, method string) (bool, error)
	UserHasMFA(ctx context.Context, userID int64) (bool, error)

	// SensitiveActionStepUpRequired reports whether sensitive self-service
	// actions (e.g. email change) must present a fresh step-up for this user.
	// It is true only when the user's tenant policy
	// require_mfa_for_sensitive_actions is enabled AND the user has an enrolled
	// MFA factor; password-only users (no MFA) are never gated.
	SensitiveActionStepUpRequired(ctx context.Context, userID int64) (bool, error)

	// StepUpTTLSeconds returns the configured step-up freshness window in seconds.
	StepUpTTLSeconds(ctx context.Context, userID int64) int64

	// SyncMFAState purges leftover recovery state (backup codes) when no
	// primary MFA factor remains. Call after removing a factor that the service
	// does not own (e.g. a WebAuthn credential deleted via WebAuthnService).
	SyncMFAState(ctx context.Context, userID int64) error

	// EnrolledMFAMethods returns the user's usable MFA methods in canonical order
	// (totp, webauthn, sms, backup_code). It is the single source of truth for
	// "which factors does this user have", used by the authn login MFA step.
	EnrolledMFAMethods(ctx context.Context, userID int64) ([]string, error)

	// Admin
	AdminResetMFA(ctx context.Context, targetUserUUID string, actorUserID int64, tenantID int64) error
	AdminResetMFAMethod(ctx context.Context, targetUserUUID, method string, actorUserID int64, tenantID int64) error

	// Self-service — reset all of the caller's own MFA factors. Scoped to the
	// authenticated user (no target param), so a user can only reset their own.
	SelfResetMFA(ctx context.Context, userID int64) error

	// RevokeAllTrustedDevices withdraws every trusted-device MFA skip for a
	// user; credential resets (MFA or password) call it.
	RevokeAllTrustedDevices(ctx context.Context, userID int64) error

	// Step-up
	IssueStepUpChallenge(ctx context.Context, userUUID string, allowedMethods []string) (*StepUpChallengeResponseDTO, error)
	VerifyStepUp(ctx context.Context, req StepUpVerifyRequestDTO, userID int64) (*StepUpVerifyResponseDTO, error)
	SendStepUpSMS(ctx context.Context, userID int64) error
	SendStepUpEmailOTP(ctx context.Context, userID int64) error

	// Login MFA (second step after password) — shared factor verification used
	// by the authn package to elevate a freshly issued session to acr=2.
	VerifyFactor(ctx context.Context, userID int64, method, code string, assertion []byte) ([]string, error)
	SendSMSChallenge(ctx context.Context, userID int64) error
	SendEmailOTPChallenge(ctx context.Context, userID int64) error
	BeginWebAuthnLogin(ctx context.Context, userID int64) (json.RawMessage, error)

	// SMS MFA enrollment
	EnrollSMS(ctx context.Context, userID int64, phone string) error
	VerifySMS(ctx context.Context, userID int64, phone, code string) error
	DisableSMS(ctx context.Context, userID int64) error

	// Email OTP MFA enrollment
	EnrollEmailOTP(ctx context.Context, userID int64, emailAddr string) error
	VerifyEmailOTP(ctx context.Context, userID int64, emailAddr, code string) error
	DisableEmailOTP(ctx context.Context, userID int64) error
}

type mfaService struct {
	mailer              *email.Mailer
	messenger           *sms.Messenger
	clock               clock.Clock
	db                  *gorm.DB
	sessions            SessionElevator
	users               UserAccounts
	mfaTotpRepo         UserMFATOTPSecretRepository
	mfaWebAuthnCredRepo UserMFAWebAuthnCredentialRepository
	webAuthnSvc         WebAuthnService
	mfaBackupCodeRepo   UserMFABackupCodeRepository
	mfaPhoneRepo        UserMFAPhoneRepository
	emailOTPRepo        UserMFAEmailRepository
	smsOtpRepo          notifier.UserOTPRepository
	secSettingRepo      secpolicy.SecuritySettingRepository
	authEventService    authevent.AuthEventService
	minter              AccessTokenMinter
	geo                 geoip.Resolver
	audit               *auditlog.Recorder
}

// MFAServiceDeps are the collaborators of NewMFAService. Audit is required.
type MFAServiceDeps struct {
	DB                  *gorm.DB
	Sessions            SessionElevator // raises the browser session after a step-up; nil raises none
	Clock               clock.Clock
	Users               UserAccounts
	TOTPRepo            UserMFATOTPSecretRepository
	WebAuthnCredRepo    UserMFAWebAuthnCredentialRepository
	WebAuthn            WebAuthnService
	BackupCodeRepo      UserMFABackupCodeRepository
	PhoneRepo           UserMFAPhoneRepository
	EmailOTPRepo        UserMFAEmailRepository
	SMSOTPRepo          notifier.UserOTPRepository
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	AuthEvents          authevent.AuthEventService
	Minter              AccessTokenMinter
	// Geo labels trusted devices with a location. Nil stores none.
	Geo geoip.Resolver
	// Audit records the admin MFA resets (ARC-002).
	Audit *auditlog.Recorder
	// Mailer and Messenger cache the template sources the service
	// renders; nil reads the database.
	Mailer    *email.Mailer
	Messenger *sms.Messenger
}

// NewMFAService constructs a MFAService. It refuses a nil audit recorder, so a
// forgotten wiring fails at boot instead of leaving admin resets unaudited.
func NewMFAService(d MFAServiceDeps) (MFAService, error) {
	if d.Audit == nil {
		return nil, errors.New("mfa: the MFA service needs an audit recorder")
	}
	return &mfaService{
		mailer:              d.Mailer,
		messenger:           d.Messenger,
		clock:               d.Clock,
		db:                  d.DB,
		sessions:            d.Sessions,
		users:               d.Users,
		mfaTotpRepo:         d.TOTPRepo,
		mfaWebAuthnCredRepo: d.WebAuthnCredRepo,
		webAuthnSvc:         d.WebAuthn,
		mfaBackupCodeRepo:   d.BackupCodeRepo,
		mfaPhoneRepo:        d.PhoneRepo,
		emailOTPRepo:        d.EmailOTPRepo,
		smsOtpRepo:          d.SMSOTPRepo,
		secSettingRepo:      d.SecuritySettingRepo,
		authEventService:    d.AuthEvents,
		minter:              d.Minter,
		geo:                 d.Geo,
		audit:               d.Audit,
	}, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// TOTP
// ──────────────────────────────────────────────────────────────────────────────

// ──────────────────────────────────────────────────────────────────────────────
// Backup Codes
// ──────────────────────────────────────────────────────────────────────────────

// ──────────────────────────────────────────────────────────────────────────────
// MFA Status
// ──────────────────────────────────────────────────────────────────────────────

// GetMFAStatus returns a summary of all MFA factors enabled for a user.
func (s *mfaService) GetMFAStatus(ctx context.Context, userID int64) (*MFAStatusResponseDTO, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	backupCount, _ := s.GetBackupCodesCount(ctx, userID)

	webAuthnCreds, err := s.mfaWebAuthnCredRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal("credential lookup failed", err)
	}
	credSummaries := make([]WebAuthnCredentialSummaryDTO, 0, len(webAuthnCreds))
	for _, c := range webAuthnCreds {
		summary := WebAuthnCredentialSummaryDTO{
			CredentialUUID: c.CredentialUUID.String(),
			Name:           c.Name,
			Transport:      strings.Join([]string(c.Transport), ","),
			CreatedAt:      c.CreatedAt.Format(time.RFC3339),
		}
		if c.LastUsedAt != nil {
			s := c.LastUsedAt.Format(time.RFC3339)
			summary.LastUsedAt = &s
		}
		credSummaries = append(credSummaries, summary)
	}

	// The tenant's policy, so a client can offer only the factors this tenant
	// permits rather than every factor the product implements.
	//
	policy, err := s.GetMFAPolicy(ctx, user.TenantID)
	if err != nil {
		return nil, err
	}
	allowedMethods, mfaRequired := policy.AllowedMethods, policy.Required
	// The code length an already-enrolled user's authenticator produces. The
	// login second step has to size its input from this; it never sees the
	// enrolment response.
	totpDigits := totpDigitsDefault
	p, err := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, user.TenantID)
	if err != nil {
		return nil, err
	}
	if p != nil && p.TOTPDigits > 0 {
		totpDigits = p.TOTPDigits
	}
	if allowedMethods == nil {
		allowedMethods = []string{}
	}

	resp := &MFAStatusResponseDTO{
		IsTOTPEnabled:     user.IsTOTPEnabled,
		IsWebAuthnEnabled: user.IsWebAuthnEnabled,
		IsSMSEnabled:      s.isSMSEnabled(ctx, userID),
		IsEmailOTPEnabled: s.isEmailOTPEnabled(ctx, userID),
		AllowedMethods:    allowedMethods,
		MFARequired:       mfaRequired,
		TOTPDigits:        totpDigits,
		BackupCodesCount:  backupCount,
		WebAuthnKeys:      credSummaries,
	}
	if user.FirstMFAEnrolledAt != nil {
		s := user.FirstMFAEnrolledAt.Format(time.RFC3339)
		resp.FirstMFAEnrolledAt = &s
	}
	return resp, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Policy
// ──────────────────────────────────────────────────────────────────────────────

// GetMFAPolicy reads the per-pool MFA policy from secpolicy.SecuritySetting.MFAConfig.
func (s *mfaService) GetMFAPolicy(ctx context.Context, tenantID int64) (*MFAPolicyDTO, error) {
	if s.secSettingRepo == nil {
		return defaultMFAPolicy(), nil
	}
	setting, err := s.secSettingRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load the MFA policy", err)
	}
	if setting == nil {
		return defaultMFAPolicy(), nil
	}
	policy := defaultMFAPolicy()
	var raw struct {
		Required       *bool    `json:"required"`
		EnforceMFA     *bool    `json:"enforce_mfa"`
		Mode           *string  `json:"mode"`
		AllowedMethods []string `json:"allowed_methods"`
	}
	if err := json.Unmarshal(setting.MFAConfig, &raw); err != nil {
		return defaultMFAPolicy(), nil //nolint:nilerr // a malformed mfa_config falls back to the default policy
	}
	if raw.Required != nil {
		policy.Required = *raw.Required
	}
	if raw.EnforceMFA != nil {
		policy.Required = policy.Required || *raw.EnforceMFA
	}
	if raw.Mode != nil {
		policy.Required = *raw.Mode == "enforced"
	}
	if raw.AllowedMethods != nil {
		policy.AllowedMethods = normalizeMFAPolicyMethods(raw.AllowedMethods)
	}
	effective, err := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, tenantID)
	if err != nil {
		return nil, err
	}
	if effective != nil {
		switch effective.Mode {
		case "disabled":
			policy.Required = false
			policy.AllowedMethods = []string{}
		case "enforced":
			policy.Required = true
			policy.AllowedMethods = effective.AllowedMethods
		default:
			policy.AllowedMethods = effective.AllowedMethods
		}
	}
	return policy, nil
}

// IsMFARequired returns true when the pool policy requires MFA.
func (s *mfaService) IsMFARequired(ctx context.Context, tenantID int64) (bool, error) {
	policy, err := s.GetMFAPolicy(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return policy.Required, nil
}

func (s *mfaService) IsMethodAllowed(ctx context.Context, userID int64, method string) (bool, error) {
	policy, err := s.userPolicy(ctx, userID)
	if err != nil {
		return false, err
	}
	return methodAllowed(policy, method), nil
}

func defaultMFAPolicy() *MFAPolicyDTO {
	return &MFAPolicyDTO{Required: false, AllowedMethods: []string{"totp", "webauthn", mfaMethodBackupCode}}
}

func normalizeMFAPolicyMethods(methods []string) []string {
	normalized := make([]string, 0, len(methods))
	for _, method := range methods {
		if method == "recovery_code" {
			method = mfaMethodBackupCode
		}
		normalized = append(normalized, method)
	}
	return normalized
}

// UserHasMFA returns true when the user has at least one active MFA factor.
//
// It counts every factor the step-up ceremony accepts — TOTP, WebAuthn, a
// verified SMS phone and a verified email OTP — not just the two boolean columns
// on users. The enrollment gate (MFAHandler.RequireStepUpForNewFactor) reads a
// "no" here as "this account has nothing to protect yet, let it bootstrap its
// first factor", so an SMS-only or email-OTP-only account reported as MFA-less
// would have let a hijacked acr=1 session add the attacker's own authenticator.
//
// Lookup failures return an error instead of false for the same reason: a
// caller that treats false as "unprotected" must not be handed a false that only
// means "the database did not answer".
func (s *mfaService) UserHasMFA(ctx context.Context, userID int64) (bool, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return false, apperror.NewInternal("user lookup failed", err)
	}
	if user == nil {
		return false, apperror.NewNotFound("user")
	}
	if user.IsTOTPEnabled || user.IsWebAuthnEnabled {
		return true, nil
	}

	phone, err := s.mfaPhoneRepo.FindByUserID(ctx, userID)
	if err != nil {
		return false, apperror.NewInternal("MFA phone lookup failed", err)
	}
	if phone != nil && phone.IsVerified {
		return true, nil
	}

	emailRecord, err := s.emailOTPRepo.FindByUserID(ctx, userID)
	if err != nil {
		return false, apperror.NewInternal("MFA email lookup failed", err)
	}
	return emailRecord != nil && emailRecord.IsVerified, nil
}

// SensitiveActionStepUpRequired reports whether the tenant policy
// require_mfa_for_sensitive_actions applies to this user. It returns true only
// when the flag is enabled for the user's tenant AND the user already has an
// enrolled MFA factor (TOTP, WebAuthn, or SMS). Password-only users are never
// gated, keeping the change non-breaking for accounts without MFA.
func (s *mfaService) SensitiveActionStepUpRequired(ctx context.Context, userID int64) (bool, error) {
	policy, err := s.userPolicy(ctx, userID)
	if err != nil {
		return false, err
	}
	if policy == nil || !policy.RequireMFAForSensitiveActions {
		return false, nil
	}
	status, err := s.GetMFAStatus(ctx, userID)
	if err != nil {
		// Fail CLOSED. This used to return (false, nil), which the caller
		// (MFAHandler.RequirePolicyStepUp) cannot distinguish from a genuine
		// "policy does not apply" — so its own fail-closed 503 branch could never
		// fire and an unreadable enrollment state dropped the gate on email /
		// username / password change entirely.
		return false, err
	}
	if status == nil {
		return false, apperror.NewInternal("MFA status unavailable", nil)
	}
	return status.IsTOTPEnabled || status.IsWebAuthnEnabled || status.IsSMSEnabled || status.IsEmailOTPEnabled, nil
}

func (s *mfaService) StepUpTTLSeconds(ctx context.Context, userID int64) int64 {
	policy, err := s.userPolicy(ctx, userID)
	if err != nil {
		// The shipped window (5 minutes): the step-up itself is still required.
		slog.WarnContext(ctx, "step-up window falls back to the default", "user_id", userID, "error", err)
	}
	return policy.StepUpTTLSeconds()
}

// ──────────────────────────────────────────────────────────────────────────────
// Admin Reset
// ──────────────────────────────────────────────────────────────────────────────

// Canonical MFA method identifiers accepted by AdminResetMFAMethod. These mirror
// the values returned by EnrolledMFAMethods.
const (
	mfaMethodTOTP       = "totp"
	mfaMethodWebAuthn   = "webauthn"
	mfaMethodSMS        = "sms"
	mfaMethodEmailOTP   = "email_otp"
	mfaMethodBackupCode = "backup_code"
)

// ──────────────────────────────────────────────────────────────────────────────
// Step-up Authentication
// ──────────────────────────────────────────────────────────────────────────────

// notifyMFAChange emails the account holder that a sign-in verification method
// changed (Keycloak's UPDATE_TOTP/REMOVE_TOTP notices, IDP-005/IDP-022): the
// owner learns of a factor an attacker added or removed. Best effort.
func notifyMFAChange(ctx context.Context, db *gorm.DB, templates *email.Mailer, users UserAccounts, userID int64, change string) {
	if users == nil {
		return
	}
	user, err := users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return
	}
	email.SendSecurityNotice(ctx, templates, user.TenantID, user.Email, change)
}

// logMFAChange records a self-service MFA change in the user's auth-event
// trail (D9). The tenant is resolved here because auth_events.tenant_id is a
// required foreign key: an event logged with tenant 0 is never stored.
func logMFAChange(ctx context.Context, events authevent.AuthEventService, users UserAccounts, userID int64, eventType, severity, description string) {
	if events == nil {
		return
	}
	events.Log(ctx, authevent.AuthEventInput{
		TenantID:    mfaUserTenantID(ctx, users, userID),
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   eventType,
		Severity:    severity,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(description),
	})
}

// ensureMFAFlag stamps first_mfa_enrolled_at the first time any factor is
// enabled. Covers SMS/email OTP factors, which have no DB trigger of their own
// (the TOTP/WebAuthn triggers handle those two). Set-once: only writes when the
// column is still NULL. Best effort, as before.
func (s *mfaService) ensureMFAFlag(ctx context.Context, userID int64) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil || u == nil || u.FirstMFAEnrolledAt != nil {
		return
	}
	_ = s.users.UpdateByID(ctx, userID, map[string]any{"first_mfa_enrolled_at": clock.Now(s.clock)})
}

// verifyFactor verifies a single MFA factor (TOTP, backup code, SMS OTP, or a
// WebAuthn assertion) for userID and returns the amr values (per RFC 8176) to
// embed in the resulting token. It is shared by step-up elevation and the
// login MFA second step. `code` carries the typed proof; `assertion` carries
// the raw WebAuthn assertion JSON.
func (s *mfaService) verifyFactor(ctx context.Context, userID int64, method, code string, assertion []byte) ([]string, error) {
	if err := s.requireMethod(ctx, userID, method, fmt.Sprintf("%s MFA is not permitted by tenant policy", method)); err != nil {
		return nil, err
	}

	switch method {
	case "totp":
		ok, verr := s.VerifyTOTP(ctx, userID, code)
		if verr != nil || !ok {
			return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid TOTP code")
		}
		return []string{"pwd", "otp"}, nil

	case mfaMethodBackupCode:
		backupRateLimitKey := security.RateLimitKey(fmt.Sprintf("backup_code:%d", userID), "verify")
		if err := checkMFARateLimit(ctx, backupRateLimitKey); err != nil {
			return nil, apperror.NewUnauthorized("too many attempts; try again later")
		}
		bCodes, lerr := s.mfaBackupCodeRepo.FindUnusedByUserID(ctx, userID)
		if lerr != nil {
			return nil, apperror.NewInternal("backup code lookup failed", lerr)
		}
		for _, bc := range bCodes {
			if bcrypt.CompareHashAndPassword([]byte(bc.CodeHash), []byte(code)) == nil {
				if err := s.mfaBackupCodeRepo.MarkUsed(ctx, bc.BackupCodeID); err != nil {
					return nil, apperror.NewInternal("failed to mark backup code used", err)
				}
				return []string{"pwd", "mfa"}, nil
			}
		}
		security.RecordFailedAttempt(ctx, backupRateLimitKey)
		return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid backup code")

	case "sms":
		smsRateLimitKey := security.RateLimitKey(fmt.Sprintf("sms_step_up:%d", userID), "verify")
		if err := checkMFARateLimit(ctx, smsRateLimitKey); err != nil {
			return nil, apperror.NewUnauthorized("too many attempts; try again later")
		}
		// SMS MFA uses the dedicated user_mfa_phones record, NOT users.phone
		// (which is profile-only). The OTP was sent to and stored against this
		// MFA phone, so verification must look it up the same way.
		phone, perr := s.mfaPhoneRepo.FindByUserID(ctx, userID)
		if perr != nil || phone == nil || !phone.IsVerified || phone.Phone == "" {
			return nil, apperror.OnMiss(perr, apperror.NewUnauthorized("no verified phone on file"))
		}
		record, lerr := s.smsOtpRepo.FindValid(ctx, userID, "sms", phone.Phone)
		if lerr != nil || record == nil {
			if lerr == nil {
				security.RecordFailedAttempt(ctx, smsRateLimitKey)
			}
			return nil, apperror.OnMiss(lerr, apperror.NewUnauthorized("no valid SMS code found — request a new one"))
		}
		if subtle.ConstantTimeCompare([]byte(record.OTPHash), []byte(crypto.HashAuthorizationCode(code))) != 1 {
			_ = s.smsOtpRepo.RecordFailure(ctx, record.UserOTPID, smsStepUpMaxFailed)
			security.RecordFailedAttempt(ctx, smsRateLimitKey)
			return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid SMS code")
		}
		if err := s.smsOtpRepo.MarkUsed(ctx, record.UserOTPID); err != nil {
			if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
				return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired SMS code")
			}
			return nil, apperror.NewInternal("failed to mark SMS OTP used", err)
		}
		return []string{"pwd", "sms"}, nil

	case "email_otp":
		emailRateLimitKey := security.RateLimitKey(fmt.Sprintf("email_otp_step_up:%d", userID), "verify")
		if err := checkMFARateLimit(ctx, emailRateLimitKey); err != nil {
			return nil, apperror.NewUnauthorized("too many attempts; try again later")
		}
		emailRecord, perr := s.emailOTPRepo.FindByUserID(ctx, userID)
		if perr != nil || emailRecord == nil || !emailRecord.IsVerified || emailRecord.Email == "" {
			return nil, apperror.OnMiss(perr, apperror.NewUnauthorized("no verified email OTP on file"))
		}
		record, lerr := s.smsOtpRepo.FindValid(ctx, userID, "email", emailRecord.Email)
		if lerr != nil || record == nil {
			if lerr == nil {
				security.RecordFailedAttempt(ctx, emailRateLimitKey)
			}
			return nil, apperror.OnMiss(lerr, apperror.NewUnauthorized("no valid email code found — request a new one"))
		}
		if subtle.ConstantTimeCompare([]byte(record.OTPHash), []byte(crypto.HashAuthorizationCode(code))) != 1 {
			_ = s.smsOtpRepo.RecordFailure(ctx, record.UserOTPID, smsStepUpMaxFailed)
			security.RecordFailedAttempt(ctx, emailRateLimitKey)
			return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid email code")
		}
		if err := s.smsOtpRepo.MarkUsed(ctx, record.UserOTPID); err != nil {
			if errors.Is(err, notifier.ErrOTPAlreadyUsed) {
				return nil, apperror.NewUnauthorizedWithCode(apperror.CodeInvalidCode, "invalid or expired email code")
			}
			return nil, apperror.NewInternal("failed to mark email OTP used", err)
		}
		return []string{"pwd", "otp"}, nil

	case "webauthn":
		if s.webAuthnSvc == nil {
			return nil, apperror.NewValidation("WebAuthn is not available")
		}
		if len(assertion) == 0 {
			return nil, apperror.NewValidation("WebAuthn assertion is required")
		}
		parsed, perr := parseWebAuthnRequestResponse(bytes.NewReader(assertion))
		if perr != nil {
			return nil, apperror.NewValidation("invalid WebAuthn assertion")
		}
		// FinishAuthentication validates the assertion against the session
		// created by the matching begin call, enforces sign-count regression
		// detection, and clears the ceremony session.
		cred, verr := s.webAuthnSvc.FinishAuthentication(ctx, userID, parsed)
		if verr != nil {
			return nil, apperror.NewUnauthorized("WebAuthn authentication failed")
		}
		// AMR per RFC 8176: password + user presence, plus a possession claim
		// reflecting the authenticator — a backup-eligible (synced) passkey is a
		// software key (swk); a device-bound credential is a hardware key (hwk).
		amr := []string{"pwd", "user"}
		if cred != nil && cred.IsBackupEligible {
			return append(amr, "swk"), nil
		}
		return append(amr, "hwk"), nil

	default:
		return nil, apperror.NewValidation(fmt.Sprintf("unsupported MFA method: %s", method))
	}
}

// VerifyFactor verifies a login second factor for userID and returns its amr
// values. Used by the authn login MFA step (after password) to elevate the
// freshly issued session to acr=2. The caller is responsible for having
// established that userID owns the in-flight login challenge.
func (s *mfaService) VerifyFactor(ctx context.Context, userID int64, method, code string, assertion []byte) ([]string, error) {
	return s.verifyFactor(ctx, userID, method, code, assertion)
}

// SendSMSChallenge sends an SMS OTP to userID's verified phone for the login
// MFA step. It reuses the same OTP store/rate limiting as step-up SMS.
// Returns forbidden when the tenant policy disallows SMS as an MFA method.
func (s *mfaService) SendSMSChallenge(ctx context.Context, userID int64) error {
	if err := s.requireMethod(ctx, userID, "sms", "SMS MFA is not permitted by tenant policy"); err != nil {
		return err
	}
	return s.SendStepUpSMS(ctx, userID)
}

func (s *mfaService) SendEmailOTPChallenge(ctx context.Context, userID int64) error {
	if err := s.requireMethod(ctx, userID, "email_otp", "Email OTP MFA is not permitted by tenant policy"); err != nil {
		return err
	}
	return s.SendStepUpEmailOTP(ctx, userID)
}

// BeginWebAuthnLogin starts a passkey assertion ceremony for userID and returns
// the assertion options as JSON for the browser. Used by the login MFA step.
func (s *mfaService) BeginWebAuthnLogin(ctx context.Context, userID int64) (json.RawMessage, error) {
	if err := s.requireMethod(ctx, userID, "webauthn", "WebAuthn MFA is not permitted by tenant policy"); err != nil {
		return nil, err
	}
	if s.webAuthnSvc == nil {
		return nil, apperror.NewValidation("WebAuthn is not available")
	}
	assertion, err := s.webAuthnSvc.BeginAuthentication(ctx, userID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(assertion)
}

// mfaUserTenantID is the tenant whose MFA policy applies to userID, or 0 when
// it cannot be read (the policy loader then falls back to its defaults).
func mfaUserTenantID(ctx context.Context, users UserAccounts, userID int64) int64 {
	if users == nil {
		return 0
	}
	tenantID, err := users.FirstIdentityTenantID(ctx, userID)
	if err != nil {
		return 0
	}
	return tenantID
}

// EnrolledMFAMethods returns the user's usable MFA methods, read from their
// authoritative sources: the user TOTP/WebAuthn flags, the verified SMS phone
// record, and the backup-code count. backup_code is included only as a fallback
// alongside a primary factor (a primary factor is always present when codes
// exist, since codes are generated on enrollment and purged on full removal).
// Tenant policy can suppress methods (e.g. when allow_sms=false, sms is omitted).
func (s *mfaService) EnrolledMFAMethods(ctx context.Context, userID int64) ([]string, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}
	tenantID, err := s.users.FirstIdentityTenantID(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load the user's tenant", err)
	}
	policy, err := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, tenantID)
	if err != nil {
		return nil, err
	}
	methods := make([]string, 0, 4)
	if user.IsTOTPEnabled && methodAllowed(policy, "totp") {
		methods = append(methods, "totp")
	}
	if user.IsWebAuthnEnabled && methodAllowed(policy, "webauthn") {
		methods = append(methods, "webauthn")
	}
	if s.isSMSEnabled(ctx, userID) && methodAllowed(policy, "sms") {
		methods = append(methods, "sms")
	}
	if s.isEmailOTPEnabled(ctx, userID) && methodAllowed(policy, "email_otp") {
		methods = append(methods, "email_otp")
	}
	if count, _ := s.GetBackupCodesCount(ctx, userID); count > 0 && methodAllowed(policy, mfaMethodBackupCode) {
		methods = append(methods, mfaMethodBackupCode)
	}
	return methods, nil
}

// userPolicy is the MFA policy of the user's tenant. A tenant or a policy that
// cannot be read is an error, never the default policy (PLT-055).
func (s *mfaService) userPolicy(ctx context.Context, userID int64) (*secpolicy.MFAPolicy, error) {
	var tenantID int64
	if s.users != nil {
		var err error
		if tenantID, err = s.users.FirstIdentityTenantID(ctx, userID); err != nil {
			return nil, apperror.NewInternal("failed to load the user's tenant", err)
		}
	}
	return secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, tenantID)
}

// requireMethod answers 403 with refusal when the tenant does not allow method.
func (s *mfaService) requireMethod(ctx context.Context, userID int64, method, refusal string) error {
	policy, err := s.userPolicy(ctx, userID)
	if err != nil {
		return err
	}
	if !methodAllowed(policy, method) {
		return apperror.NewForbidden(refusal)
	}
	return nil
}

func methodAllowed(policy *secpolicy.MFAPolicy, method string) bool {
	if method == "" {
		return false
	}
	if policy == nil {
		return true
	}
	if policy.Mode == "disabled" {
		return false
	}
	if method == "sms" && !policy.AllowSMS {
		return false
	}
	if method == "email_otp" && !policy.AllowEmailOTP {
		return false
	}
	if len(policy.AllowedMethods) == 0 {
		return true
	}
	for _, m := range policy.AllowedMethods {
		if m == method {
			return true
		}
	}
	return false
}

func filterMethodsByPolicy(methods []string, policy *secpolicy.MFAPolicy) []string {
	out := make([]string, 0, len(methods))
	for _, method := range methods {
		if methodAllowed(policy, method) {
			out = append(out, method)
		}
	}
	return out
}

func preferMethodFirst(methods []string, preferred string) []string {
	if preferred == "recovery_code" {
		preferred = mfaMethodBackupCode
	}
	if preferred == "" || len(methods) < 2 {
		return methods
	}
	out := make([]string, 0, len(methods))
	for _, method := range methods {
		if method == preferred {
			out = append(out, method)
			break
		}
	}
	if len(out) == 0 {
		return methods
	}
	for _, method := range methods {
		if method != preferred {
			out = append(out, method)
		}
	}
	return out
}

// SyncMFAState reconciles a user's recovery state with their remaining primary
// factors. If no primary factor (TOTP, WebAuthn, verified SMS phone, or email
// OTP) is active, it purges any leftover backup codes so the account is left in
// a clean "no MFA" state. Idempotent and a no-op while at least one primary
// factor remains.
//
// first_mfa_enrolled_at is intentionally NOT cleared here: it records the
// first-ever enrollment and is set once for the life of the account.
func (s *mfaService) SyncMFAState(ctx context.Context, userID int64) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.NewInternal("user lookup failed", err)
	}
	if user.IsTOTPEnabled || user.IsWebAuthnEnabled || s.isSMSEnabled(ctx, userID) || s.isEmailOTPEnabled(ctx, userID) {
		return nil
	}
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, userID); err != nil {
		return apperror.NewInternal("failed to delete backup codes", err)
	}
	return nil
}
