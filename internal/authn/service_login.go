package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// LoginService is the login surface actually mounted by the router
// (LoginPublicRoute). The former internal variant — Login, mounted only by a
// LoginRoute nothing ever called — is gone: it was an unreachable, near
// line-for-line duplicate of LoginPublic that still had to be kept in sync, so
// a fix applied to the live path could silently miss the copy.
type LoginService interface {
	LoginPublic(ctx context.Context, usernameOrEmail, password string, clientID, tenantID *string) (*LoginResponseDTO, error)
	CompleteMFALogin(ctx context.Context, challengeToken, method, code string, assertion []byte, clientID, tenantID *string) (*LoginResponseDTO, error)
	SendMFALoginSMS(ctx context.Context, challengeToken string) error
	SendMFALoginEmailOTP(ctx context.Context, challengeToken string) error
	BeginMFALoginWebAuthn(ctx context.Context, challengeToken string) (json.RawMessage, error)
	RefreshToken(ctx context.Context, refreshToken string, sessionID string) (*LoginResponseDTO, error)
	GetUserByEmail(ctx context.Context, email string, tenantID int64) (*User, error)
	Logout(ctx context.Context, accessToken string) error
	ForgetTrustedDevice(ctx context.Context, token string)
	MagicLinkMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error)
	FederatedMFAChallenge(ctx context.Context, userID int64, clientUUID uuid.UUID, tenantID int64, identityProviderID int64, upstreamSID string) (*LoginResponseDTO, error)
	IssueMagicLinkSession(ctx context.Context, sub string, user *User, client *Client) (*LoginResponseDTO, error)
	IssueRecoveryCodeSession(ctx context.Context, sub string, userID int64, clientID string) (*LoginResponseDTO, error)
	IssuePasswordChangeSession(ctx context.Context, userUUID uuid.UUID, clientID string, amr []string) (*LoginResponseDTO, error)
	CheckPassword(ctx context.Context, clientID string, req PasswordCheckRequestDTO) (*PasswordCheckResultDTO, error)
	EnforcePhoneVerification(ctx context.Context, user *User, tenantID int64) error
	SMSMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error)
}

// MFAFactorAuthenticator verifies a login second factor and drives the SMS /
// WebAuthn ceremonies for it. Implemented by the mfa package; injected here so
// the login flow can elevate a freshly issued session to acr=2 without the
// authn package importing mfa.
type MFAFactorAuthenticator interface {
	VerifyFactor(ctx context.Context, userID int64, method, code string, assertion []byte) ([]string, error)
	SendSMSChallenge(ctx context.Context, userID int64) error
	SendEmailOTPChallenge(ctx context.Context, userID int64) error
	BeginWebAuthnLogin(ctx context.Context, userID int64) (json.RawMessage, error)
	// EnrolledMFAMethods returns the user's usable MFA methods (totp, webauthn,
	// sms, backup_code) from their authoritative sources.
	EnrolledMFAMethods(ctx context.Context, userID int64) ([]string, error)
}

type MFATrustedDeviceAuthenticator interface {
	// TrustedDeviceValid takes the tenant the login is happening in: trust is
	// granted per tenant, so a token issued in one must not be honoured in
	// another.
	TrustedDeviceValid(ctx context.Context, userID, tenantID int64, token string) (bool, error)
	IssueTrustedDevice(ctx context.Context, userID, tenantID int64, deviceID string, periodDays int) (string, error)
	RevokeTrustedDeviceByToken(ctx context.Context, token string) error
}

type loginService struct {
	notify              securityNotifier
	clock               clock.Clock
	db                  *gorm.DB
	clientRepo          ClientRepository
	tenants             TenantResolver
	userRepo            UserRepository
	userTokenRepo       UserTokenRepository
	userIdentityRepo    UserIdentityRepository
	authEventService    authevent.AuthEventService
	sessionService      SessionService
	securitySettingRepo secpolicy.SecuritySettingRepository
	mfaAuthenticator    MFAFactorAuthenticator
	jtiDenylist         cache.JTIDenylister
	lockoutRepo         UserLockoutRepository
	tokenRevoker        AccessTokenRevoker
	minter              AccessTokenMinter
}

// LoginServiceDeps is everything the login service needs. Every collaborator
// is required: lockout, login MFA, persistent revocation and the password
// policy are security controls, so a missing one fails at boot instead of
// switching the control off (ARC-012). DB is the one exception: the wiring
// test builds the graph without a database.
type LoginServiceDeps struct {
	DB                  *gorm.DB
	ClientRepo          ClientRepository
	Tenants             TenantResolver
	UserRepo            UserRepository
	UserTokenRepo       UserTokenRepository
	UserIdentityRepo    UserIdentityRepository
	AuthEventService    authevent.AuthEventService
	SessionService      SessionService
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	MFAAuthenticator    MFAFactorAuthenticator
	JTIDenylist         cache.JTIDenylister
	LockoutRepo         UserLockoutRepository
	TokenRevoker        AccessTokenRevoker
	Minter              AccessTokenMinter
	// Clock reads the time for expiry and lockout decisions; nil is the wall clock.
	Clock clock.Clock
	// Notify emails an account holder a security notice; nil sends none.
	Notify func(ctx context.Context, tenantID int64, to, change string)
}

// NewLoginService builds the login service, or reports the first missing
// dependency.
func NewLoginService(d LoginServiceDeps) (LoginService, error) {
	required := []struct {
		name    string
		missing bool
	}{
		{"ClientRepo", d.ClientRepo == nil},
		{"Tenants", d.Tenants == nil},
		{"UserRepo", d.UserRepo == nil},
		{"UserTokenRepo", d.UserTokenRepo == nil},
		{"UserIdentityRepo", d.UserIdentityRepo == nil},
		{"AuthEventService", d.AuthEventService == nil},
		{"SessionService", d.SessionService == nil},
		{"SecuritySettingRepo", d.SecuritySettingRepo == nil},
		{"MFAAuthenticator", d.MFAAuthenticator == nil},
		{"JTIDenylist", d.JTIDenylist == nil},
		{"LockoutRepo", d.LockoutRepo == nil},
		{"TokenRevoker", d.TokenRevoker == nil},
		{"Minter", d.Minter == nil},
	}
	for _, r := range required {
		if r.missing {
			return nil, fmt.Errorf("authn: NewLoginService: %s is required", r.name)
		}
	}
	return &loginService{
		notify:              d.Notify,
		clock:               d.Clock,
		db:                  d.DB,
		clientRepo:          d.ClientRepo,
		tenants:             d.Tenants,
		userRepo:            d.UserRepo,
		userTokenRepo:       d.UserTokenRepo,
		userIdentityRepo:    d.UserIdentityRepo,
		authEventService:    d.AuthEventService,
		sessionService:      d.SessionService,
		securitySettingRepo: d.SecuritySettingRepo,
		mfaAuthenticator:    d.MFAAuthenticator,
		jtiDenylist:         d.JTIDenylist,
		lockoutRepo:         d.LockoutRepo,
		tokenRevoker:        d.TokenRevoker,
		minter:              d.Minter,
	}, nil
}

// findLoginUser resolves the login subject within a single tenant. Lookups are
// tenant-scoped because users are isolated per tenant — the same username/email
// can exist in multiple tenants, so an unscoped lookup could authenticate
// against the wrong tenant's account. A tenantID is therefore required.
func findLoginUser(ctx context.Context, repo UserRepository, usernameOrEmail string, tenantID int64) (*User, error) {
	// The email owner always wins: a username may be an email too (IDP-051), and
	// it must never capture that address's login.
	if strings.Contains(usernameOrEmail, "@") {
		user, err := repo.FindByEmailAndTenantID(ctx, usernameOrEmail, tenantID)
		if err != nil || user != nil {
			return user, err
		}
	}
	return repo.FindByUsernameAndTenantID(ctx, usernameOrEmail, tenantID)
}

func (s *loginService) enforceLoginEmailVerification(ctx context.Context, user *User, tenantID int64) error {
	if user == nil || user.IsEmailVerified || s.securitySettingRepo == nil {
		return nil
	}
	regPolicy, err := secpolicy.LoadRegistrationPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return err
	}
	if regPolicy.RequireEmailVerification {
		return apperror.NewUnauthorizedWithCode("email_not_verified", "email is not verified")
	}
	return nil
}

// enforceLoginPhoneVerification blocks a login when the tenant requires phone
// verification and the user's phone is not yet verified. It mirrors the email
// gate and makes require_phone_verification a real control rather than the
// presence-only check it was before.
//
// It is applied to login methods that do NOT themselves prove the phone
// (password, magic-link). SMS OTP login is exempt and instead SETS
// IsPhoneVerified on success — a successful OTP IS proof of phone possession, so
// SMS login is the canonical way a user satisfies this requirement (no separate
// pre-auth phone-verification flow is introduced; the existing SMS OTP flow is
// reused). SMS login verifies an unverified phone only on an email-verified
// account (AUN-016).
func (s *loginService) enforceLoginPhoneVerification(ctx context.Context, user *User, tenantID int64) error {
	if user == nil || user.IsPhoneVerified || s.securitySettingRepo == nil {
		return nil
	}
	regPolicy, err := secpolicy.LoadRegistrationPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return err
	}
	if regPolicy.RequirePhoneVerification {
		return apperror.NewUnauthorizedWithCode("phone_not_verified", "phone is not verified")
	}
	return nil
}

// EnforcePhoneVerification exposes the phone-verification gate to the magic-link
// coordinator (magic-link proves email but not phone).
func (s *loginService) EnforcePhoneVerification(ctx context.Context, user *User, tenantID int64) error {
	return s.enforceLoginPhoneVerification(ctx, user, tenantID)
}

// LoginPublic authenticates users for public-facing applications.
// clientID and tenantID are optional (pointer params).  Priority: clientID > tenantID > system default.
// Used by external applications on port 8081.
func (s *loginService) LoginPublic(ctx context.Context, usernameOrEmail, password string, clientID, tenantID *string) (result *LoginResponseDTO, err error) {
	ctx, span := tracer.Start(ctx, "login.public")
	// Sign-in loads the lockout, threat, password, registration and session
	// policies from one settings row and never writes it: read it once.
	ctx = secpolicy.WithSettingsReadMemo(ctx)
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "login failed")
		} else {
			span.SetStatus(codes.Ok, "")
		}
		span.End()
	}()
	startTime := clock.Now(s.clock)

	// Resolve client early for rate-limiting scope and threat detection.
	resolvedClient, resolveErr := resolvePublicClient(ctx, s.tenants, s.clientRepo, clientID, tenantID)
	clientIDStr := ""
	if clientID != nil {
		clientIDStr = *clientID
	}

	var lockoutPolicy *security.RateLimitConfig
	var tenantIDForRL int64
	if resolveErr == nil && resolvedClient != nil {
		tenantIDForRL = clientTenantID(resolvedClient)
		lockoutPolicy = secpolicy.LoadLockoutPolicy(ctx, s.securitySettingRepo, tenantIDForRL)
	}
	rateLimitIdentifier := fmt.Sprintf("%d:%s", tenantIDForRL, usernameOrEmail)

	releaseTyped, err := beginLoginAttempt(ctx, rateLimitIdentifier, lockoutPolicy)
	if err != nil {
		return nil, err
	}
	defer releaseTyped()

	// Rate limiting check (SOC2 CC6.1 - Logical Access Controls)
	if err := security.CheckRateLimitWithConfig(ctx, rateLimitIdentifier, lockoutPolicy); err != nil {
		security.LogSecurityEvent(ctx, security.SecurityEvent{
			EventType: "login_rate_limited",
			UserID:    usernameOrEmail,
			ClientID:  clientIDStr,
			Timestamp: startTime,
			Details:   err.Error(),
		})
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantIDForRL,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginFail, // the lock itself was recorded once, when it was set
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr(err.Error()),
		})
		if errors.Is(err, security.ErrAccountLocked) {
			return nil, s.limiterLocked(ctx, tenantIDForRL, usernameOrEmail, lockoutPolicy)
		}
		return nil, loginRateLimitError(err, lockoutPolicy)
	}

	// Threat detection — pre-auth velocity / brute-force / risk assessment.
	clientIP := middleware.ClientIPFromContext(ctx)
	threatPolicy := secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, tenantIDForRL)
	threatDecision := security.AssessLoginThreat(ctx, tenantIDForRL, clientIP, "", threatPolicy)
	if threatDecision.Blocked {
		return nil, apperror.NewUnauthorized("login blocked by threat detection")
	}
	forceStepUp := threatPolicy != nil && threatPolicy.RiskBasedStepUpEnabled && threatDecision.RequiresStepUp

	// Lockout check — before password verification.
	if err := s.checkLockout(ctx, tenantIDForRL, usernameOrEmail, lockoutPolicy); err != nil {
		return nil, err
	}

	var user *User
	var client *Client
	var userLookupErr error
	var userIdentitySub string

	// All database operations in transaction (read-only for consistency)
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		var txErr error
		client, txErr = resolvePublicClient(txCtx, s.tenants, s.clientRepo, clientID, tenantID)
		if txErr != nil {
			security.LogSecurityEvent(txCtx, security.SecurityEvent{
				EventType: "login_client_lookup_failure",
				UserID:    usernameOrEmail,
				ClientID:  clientIDStr,
				Timestamp: startTime,
				Details:   "Client lookup failed",
			})
			return apperror.NewUnauthorized("authentication failed")
		}

		if client == nil ||
			client.Status != shared.StatusActive ||
			clientTenantID(client) == 0 {
			security.LogSecurityEvent(txCtx, security.SecurityEvent{
				EventType: "login_invalid_client",
				UserID:    usernameOrEmail,
				ClientID:  clientIDStr,
				Timestamp: startTime,
				Details:   "Invalid or inactive client configuration",
			})
			return apperror.NewUnauthorized("authentication failed")
		}

		// Get user by username or tenant-scoped email
		user, userLookupErr = findLoginUser(txCtx, s.userRepo, usernameOrEmail, clientTenantID(client))

		// Fetch user identity to get the Sub claim
		if userLookupErr == nil && user != nil {
			userIdentity, txErr := s.userIdentityRepo.FindByUserIDAndClientReachable(txCtx, user.UserID, client.ClientID)
			if txErr == nil && userIdentity != nil {
				userIdentitySub = userIdentity.Sub
			}
		}

		return nil // No error, continue with authentication logic outside transaction
	})

	if err != nil {
		return nil, err
	}

	// The pre-lookup check above meters the identifier as typed (so unknown
	// accounts are metered too). Once the account resolves, its username and
	// email must share one budget, so the account key is checked and charged too.
	var accountLockoutKeys []string
	accountGate := ""
	if user != nil {
		accountLockoutKeys = []string{lockoutUserKey(user.UserID)}
		accountGate = fmt.Sprintf("%d:%s", tenantIDForRL, accountLockoutKeys[0])
		releaseAccount, err := beginLoginAttempt(ctx, accountGate, lockoutPolicy)
		if err != nil {
			return nil, err
		}
		defer releaseAccount()
		if err := s.checkLockout(ctx, tenantIDForRL, accountLockoutKeys[0], lockoutPolicy); err != nil {
			return nil, err
		}
	}

	passwordPolicy, err := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, tenantIDForRL)
	if err != nil {
		return nil, err
	}
	passwordValid, hashErr := verifyLoginPassword(ctx, user, password, userLookupErr == nil, passwordPolicy.HashAlgorithm)
	if hashErr != nil {
		// Shed, not checked: the password was never compared, so it is neither
		// a failure for the lockout nor a success.
		return nil, apperror.NewServiceUnavailable("sign-in is busy, retry shortly")
	}

	// Check if authentication succeeded
	if !passwordValid || user == nil || user.Password == nil {
		s.recordFailedLogin(ctx, rateLimitIdentifier, clientIDStr, client, startTime, lockoutPolicy)
		s.recordLockoutFailure(ctx, tenantIDForRL, usernameOrEmail, user, lockoutPolicy, accountLockoutKeys...)
		if accountGate != "" {
			security.RecordFailedAttempt(ctx, accountGate)
		}
		return nil, apperror.NewUnauthorizedWithCode("invalid_credentials", "invalid credentials")
	}

	// Check if user account is active
	if user.Status != shared.StatusActive {
		if user.Status == shared.StatusPending && !user.IsEmailVerified {
			// Same stable code as enforceLoginEmailVerification, so the hosted sign-in
			// sends the person to the verification step (UIX-246).
			return nil, apperror.NewUnauthorizedWithCode("email_not_verified", "email is not verified")
		}

		security.LogSecurityEvent(ctx, security.SecurityEvent{
			EventType: "login_inactive_user",
			UserID:    user.UserUUID.String(),
			ClientID:  clientIDStr,
			Timestamp: startTime,
			Details:   "Attempt to login with inactive user account",
		})

		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    clientTenantID(client),
			ActorUserID: &user.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Attempt to login with inactive account"),
		})

		return nil, apperror.NewUnauthorized("account is not active")
	}
	if err := s.enforceLoginEmailVerification(ctx, user, clientTenantID(client)); err != nil {
		return nil, err
	}
	if err := s.enforceLoginPhoneVerification(ctx, user, clientTenantID(client)); err != nil {
		return nil, err
	}
	identity, err := ensureUserIdentityForClient(ctx, s.userIdentityRepo, user, client)
	if err != nil {
		return nil, err
	}
	userIdentitySub = identity.Sub

	// Reset failed attempts on successful authentication.
	security.ResetFailedAttemptsWithConfig(ctx, rateLimitIdentifier, lockoutPolicy)
	security.ResetFailedAttemptsWithConfig(ctx, accountGate, lockoutPolicy)
	s.clearLockout(ctx, tenantIDForRL, usernameOrEmail, lockoutPolicy)
	s.clearLockout(ctx, tenantIDForRL, lockoutUserKey(user.UserID), lockoutPolicy)

	// Check for compromised credentials at login (post-auth HIBP).
	s.checkCompromisedPassword(ctx, user, password, clientTenantID(client))

	// authevent.Log successful login
	security.LogSecurityEvent(ctx, security.SecurityEvent{
		EventType: "login_success",
		UserID:    user.UserUUID.String(),
		ClientID:  clientIDStr,
		Timestamp: startTime,
		Details:   fmt.Sprintf("Successful login for user %s", user.Username),
	})

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    clientTenantID(client),
		ActorUserID: &user.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeLoginSuccess,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Successful login for user %s", user.Username)),
	})

	// Check password expiry and set ForcePasswordChange if needed
	if err := s.checkPasswordExpiry(ctx, user, clientTenantID(client)); err != nil {
		return nil, err
	}

	if err := s.checkTemporaryPasswordExpiry(ctx, user, clientTenantID(client)); err != nil {
		return nil, err
	}

	// MFA comes BEFORE a forced password change: a breached-password flag means
	// someone else may hold this password, so the password alone must not be
	// enough to replace it. CompleteMFALogin hands out the change ticket after
	// the second factor.
	if mfaResponse, mfaErr := s.loginMFAChallengeResponse(ctx, user, client, forceStepUp); mfaErr != nil || mfaResponse != nil {
		return mfaResponse, mfaErr
	}

	if user.ForcePasswordChange {
		return s.passwordChangeRequiredLoginResponse(ctx, user, client, []string{platformjwt.AMRPassword})
	}

	// Generate token response
	return s.generateTokenResponse(ctx, userIdentitySub, user, client)
}

// GetUserByEmail looks up a user by email within an explicit tenant. A global
// fallback is intentionally forbidden because email addresses are unique only
// inside a tenant.
func (s *loginService) GetUserByEmail(ctx context.Context, email string, tenantID int64) (*User, error) {
	ctx, span := tracer.Start(ctx, "login.getUserByEmail")
	defer span.End()
	if tenantID <= 0 {
		return nil, apperror.NewValidation("tenant_id is required")
	}
	user, err := s.userRepo.FindByEmailAndTenantID(ctx, email, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get user by email failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return user, nil
}

// checkPasswordExpiry marks ForcePasswordChange on the user if the policy has an
// ExpiryDays > 0 and the password was last changed more than ExpiryDays ago.
// A nil securitySettingRepo or a user with no PasswordChangedAt is a no-op.
func (s *loginService) checkPasswordExpiry(ctx context.Context, user *User, tenantID int64) error {
	if s.securitySettingRepo == nil || user.PasswordChangedAt == nil {
		return nil
	}
	policy, err := secpolicy.LoadPasswordPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return err
	}
	if policy.ExpiryDays <= 0 {
		return nil
	}
	deadline := user.PasswordChangedAt.AddDate(0, 0, policy.ExpiryDays)
	if clock.Now(s.clock).After(deadline) {
		user.ForcePasswordChange = true
		if err := s.userRepo.UpdateByID(ctx, user.UserID, map[string]any{"force_password_change": true}); err != nil {
			slog.WarnContext(ctx, "failed to set force_password_change", "user_id", user.UserID, "error", err)
		}
	}
	return nil
}

func (s *loginService) checkTemporaryPasswordExpiry(ctx context.Context, user *User, tenantID int64) error {
	if user == nil || !user.ForcePasswordChange || user.TemporaryPasswordExpiresAt == nil {
		return nil
	}
	if clock.Now(s.clock).Before(*user.TemporaryPasswordExpiresAt) {
		return nil
	}
	slog.WarnContext(ctx, "temporary password expired", "user_id", user.UserID, "tenant_id", tenantID)
	if s.authEventService != nil {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &user.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Temporary password expired"),
		})
	}
	return apperror.NewUnauthorized("temporary password has expired")
}

// IssueMagicLinkSession issues the normal policy-aware ACR-1 session for a
// passwordless login when no second factor is required.
func (s *loginService) IssueMagicLinkSession(ctx context.Context, sub string, user *User, client *Client) (*LoginResponseDTO, error) {
	return s.generateTokenResponseWithAuth(ctx, sub, user, client, []string{platformjwt.AMRMagicLink}, platformjwt.ACRLevel1)
}

// verifyLoginPassword compares against the user's hash, or, when there is no
// usable user, against a dummy in the tenant's hash algorithm so both paths
// cost the same (PLT-004).
// comparePasswordForLogin is security.ComparePasswordContext; a var so a test
// can make the hashing slots busy.
var comparePasswordForLogin = security.ComparePasswordContext

// verifyLoginPassword compares the password, or a dummy one for an unknown
// user at the same cost. The error is security.ErrPasswordHashingBusy: the
// server's hashing slots stayed taken, so nothing was compared.
func verifyLoginPassword(ctx context.Context, user *User, password string, lookupOK bool, hashAlgorithm string) (bool, error) {
	if lookupOK && user != nil && user.Password != nil {
		return comparePasswordForLogin(ctx, []byte(*user.Password), []byte(password))
	}
	_, err := comparePasswordForLogin(ctx, security.DummyPasswordHash(ctx, hashAlgorithm), []byte(password))
	return false, err
}

func (s *loginService) recordFailedLogin(ctx context.Context, rateLimitIdentifier, clientID string, client *Client, at time.Time, lockoutPolicy *security.RateLimitConfig) {
	security.LogSecurityEvent(ctx, security.SecurityEvent{
		EventType: "login_failure",
		UserID:    rateLimitIdentifier,
		ClientID:  clientID,
		Timestamp: at,
		Details:   "Invalid credentials provided",
	})
	// CheckRateLimitWithConfig only reads this counter; without this write the
	// Redis tier never locks.
	security.RecordFailedAttempt(ctx, rateLimitIdentifier)

	if client != nil {
		threatPolicy := secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, clientTenantID(client))
		security.RecordLoginThreatFailure(ctx, clientTenantID(client), middleware.ClientIPFromContext(ctx), rateLimitIdentifier, threatPolicy)
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    clientTenantID(client),
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Invalid credentials"),
		})
	}
}

func (s *loginService) generateTokenResponse(ctx context.Context, sub string, user *User, Client *Client) (*LoginResponseDTO, error) {
	// Plain password login is single-factor (acr=1).
	return s.generateTokenResponseWithAuth(ctx, sub, user, Client, []string{platformjwt.AMRPassword}, platformjwt.ACRLevel1)
}

func ensureUserIdentityForClient(ctx context.Context, identities UserIdentityRepository, user *User, client *Client) (*UserIdentity, error) {
	// A user is only ever given an identity inside their OWN tenant. Without the
	// tenant check this provisioned a foothold in any tenant whose client the
	// caller named (AUN-001).
	if user == nil || client == nil || client.ClientID == 0 || clientTenantID(client) == 0 ||
		user.TenantID != clientTenantID(client) {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	identity, err := identities.FindByUserIDAndClientReachable(ctx, user.UserID, client.ClientID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load user identity", err)
	}
	if identity != nil {
		if identity.Sub == "" {
			return nil, apperror.NewUnauthorized("authentication failed")
		}
		return identity, nil
	}

	idpID := connectedSystemIdentityProviderID(client)
	if idpID == nil {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	created, err := identities.Create(ctx, &UserIdentity{
		TenantID:           clientTenantID(client),
		UserID:             user.UserID,
		IdentityProviderID: *idpID,
		Provider:           shared.ProviderMaintainerd,
		Sub:                uuid.NewString(),
		Metadata:           datatypes.JSON([]byte(`{}`)),
	})
	if err != nil {
		return nil, apperror.NewInternal("failed to create user identity", err)
	}
	return created, nil
}

// connectedSystemIdentityProviderID returns the id of the client's connected
// built-in system IdP, used to anchor a password-authenticated user's local
// identity. Selection keys off the system flag (is_system / provider_type ==
// system), NEVER the "maintainerd" provider string, so a connected EXTERNAL
// maintainerd (enterprise) IdP is never mistaken for the built-in one.
func connectedSystemIdentityProviderID(client *Client) *int64 {
	if client == nil {
		return nil
	}
	if client.ConnectedProviders != nil {
		for i := range *client.ConnectedProviders {
			conn := (*client.ConnectedProviders)[i]
			if !conn.Enabled || conn.IdentityProvider == nil {
				continue
			}
			if isSystemIdentityProvider(conn.IdentityProvider) {
				id := conn.IdentityProviderID
				if id == 0 {
					id = conn.IdentityProvider.IdentityProviderID
				}
				if id > 0 {
					return &id
				}
			}
		}
	}
	if client.IdentityProvider != nil && isSystemIdentityProvider(client.IdentityProvider) {
		id := client.IdentityProvider.IdentityProviderID
		if id == 0 {
			id = client.IdentityProviderID
		}
		if id > 0 {
			return &id
		}
	}
	return nil
}

// isSystemIdentityProvider reports whether an IdP is the built-in system
// provider by its authoritative flags, independent of the provider slug.
func isSystemIdentityProvider(idp *IdentityProvider) bool {
	return idp != nil && (idp.IsSystem || idp.ProviderType == shared.IDPTypeSystem)
}

// generateTokenResponseWithAuth issues a full session token set with the given
// amr/acr. Password login uses acr=1; the login MFA second step uses acr=2 so
// the whole session satisfies step-up routes without per-action re-prompts.
func (s *loginService) generateTokenResponseWithAuth(ctx context.Context, sub string, user *User, Client *Client, amr []string, acr string) (*LoginResponseDTO, error) {
	return s.generateTokenResponseForSession(ctx, sub, user, Client, amr, acr, nil)
}

// federatedSessionAttrs returns the upstream provider and session a federated
// login MFA challenge carries (nil for any other login), for the session the
// second factor creates (OAU-006).
func federatedSessionAttrs(primaryAMR string, claims map[string]any) *SessionAttributes {
	if primaryAMR != platformjwt.AMRFederated {
		return nil
	}
	idpID, ok := claims[federatedIDPClaim].(float64)
	if !ok || idpID <= 0 {
		return nil
	}
	id := int64(idpID)
	attrs := &SessionAttributes{IdentityProviderID: &id}
	if sid, _ := claims[federatedIDPSIDClaim].(string); sid != "" {
		attrs.IDPSessionID = &sid
	}
	return attrs
}

// generateTokenResponseForSession is generateTokenResponseWithAuth; federated,
// when set, names the upstream provider and session the new session records.
func (s *loginService) generateTokenResponseForSession(ctx context.Context, sub string, user *User, Client *Client, amr []string, acr string, federated *SessionAttributes) (*LoginResponseDTO, error) {
	Client, sub, err := browserSession(ctx, s.clientRepo, s.userIdentityRepo, user, Client, sub)
	if err != nil {
		return nil, err
	}

	// Update last_login_at and atomically increment login_count.
	s.updateLoginTimestamps(ctx, user)

	var sessionID string
	policy := resolveEffectiveSessionPolicy(ctx, s.securitySettingRepo, Client)
	tokenPolicy := resolveEffectiveTokenPolicy(ctx, s.securitySettingRepo, Client)

	// Create a session record and enforce concurrent session limit.
	if s.sessionService != nil {
		if err := enforceConcurrentLimitWithPolicy(ctx, s.sessionService, user.UserUUID, user.UserID, policy); err != nil {
			return nil, err
		}
		ipAddress := middleware.ClientIPFromContext(ctx)
		userAgent := middleware.UserAgentFromContext(ctx)
		// Record what actually authenticated this session. acr/amr are the
		// session's own facts — hardcoding "1" here made an MFA-completed login
		// indistinguishable from a password-only one.
		attrs := SessionAttributes{
			AMR:                amr,
			ACR:                acr,
			IdentityProviderID: connectedSystemIdentityProviderID(Client),
		}
		if Client != nil && Client.ClientID > 0 {
			cid := Client.ClientID
			attrs.ClientID = &cid
		}
		if federated != nil {
			attrs.IdentityProviderID, attrs.IDPSessionID = federated.IdentityProviderID, federated.IDPSessionID
		}
		sess, err := createSessionWithPolicy(ctx, s.sessionService, user.UserID, clientTenantID(Client), ipAddress, userAgent, policy, attrs)
		if err != nil {
			return nil, err
		}
		sessionID = sess.UserSessionUUID.String()
	}
	recordLoginThreatSuccess(ctx, s.authEventService, s.notify, clientTenantID(Client), user, secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, clientTenantID(Client)))

	authCtx := tokenAuthContextWithPolicy(amr, acr, sessionID, policy, tokenPolicy)
	authCtx.Roles = s.userRepo
	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(ctx, s.minter, sub, user, Client, authCtx)
	if err != nil {
		return nil, err
	}

	resp := buildLoginTokenResponse(accessToken, idToken, refreshToken, clock.Now(s.clock).Unix())
	applyLoginCookiePolicy(resp, policy)
	if policy.AccessTokenTTLSeconds > 0 {
		resp.ExpiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	resp.RequirePasswordChange = user.ForcePasswordChange
	if sessionID != "" {
		resp.SessionID = &sessionID
	}

	return resp, nil
}

func (s *loginService) userHasAdminRole(ctx context.Context, userID, tenantID int64) bool {
	if s.userRepo == nil {
		return false
	}
	roles, err := s.userRepo.FindRoles(ctx, userID)
	if err != nil {
		return false
	}
	for _, role := range roles {
		if role.TenantID == tenantID && role.Name == shared.RoleSuperAdmin {
			return true
		}
	}
	return false
}

func (s *loginService) checkCompromisedPassword(ctx context.Context, user *User, password string, tenantID int64) {
	if user == nil || password == "" {
		return
	}
	threatPolicy := secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, tenantID)
	if threatPolicy == nil || !threatPolicy.CompromisedCredentialMonitoringEnabled {
		return
	}
	if security.CheckHIBPPassword(ctx, []byte(password)) {
		slog.WarnContext(ctx, "compromised password detected at login, forcing password change", "user_id", user.UserID)
		user.ForcePasswordChange = true
		if err := s.userRepo.UpdateByID(ctx, user.UserID, map[string]any{"force_password_change": true}); err != nil {
			slog.WarnContext(ctx, "failed to set force_password_change for compromised credential", "user_id", user.UserID, "error", err)
		}
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &user.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginSuccess,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("Login succeeded with compromised password — password change forced"),
		})
	}
}

// ──────────────────────────────────────────────────────────────────────────────
// Lockout helpers
// ──────────────────────────────────────────────────────────────────────────────

func (s *loginService) updateLoginTimestamps(ctx context.Context, user *User) {
	if user == nil || user.UserID == 0 || s.userRepo == nil {
		return
	}
	now := clock.Now(s.clock)
	if err := s.userRepo.UpdateByID(ctx, user.UserID, map[string]any{
		"last_login_at": now,
		"login_count":   gorm.Expr("login_count + 1"),
	}); err != nil {
		slog.WarnContext(ctx, "failed to update login timestamps", "user_id", user.UserID, "error", err)
	}
}

// loginRateLimitError maps a lockout or limiter failure onto the typed error the
// HTTP layer knows how to render.
//
// The bare error this used to return carried no type, so a locked-out login and
// a limiter outage both fell through to 500. That is wrong twice over: a client
// cannot tell "back off" from "we broke" and so cannot back off correctly, and
// every routine lockout showed up in monitoring as a server fault, which is how
// a real brute-force attack ends up buried in noise.
//
// The two cases are kept apart because they ask the caller for different things:
//
//   - The limiter is DOWN → 503. Nothing is wrong with this caller; the service
//     cannot currently meter anyone, so it declines rather than let the attempt
//     through unmetered (see security.limiterOutage, which fails closed).
//   - The account is LOCKED → 429 with Retry-After, so the client waits the
//     lockout out instead of hammering and extending it.
//
// beginLoginAttempt takes a place for one password guess, so a burst of them
// cannot be compared before the first failure is counted. The identifier as
// typed and the account it names each have their own places.
func beginLoginAttempt(ctx context.Context, identifier string, policy *security.RateLimitConfig) (func(), error) {
	limit := security.MaxLoginAttempts
	if policy != nil {
		if !policy.Enabled {
			return func() {}, nil
		}
		if policy.MaxFailedAttempts > 0 {
			limit = policy.MaxFailedAttempts
		}
	}
	release, err := security.BeginAttempt(ctx, identifier, limit)
	if err != nil {
		return release, loginRateLimitError(err, policy)
	}
	return release, nil
}

func loginRateLimitError(err error, policy *security.RateLimitConfig) error {
	if errors.Is(err, security.ErrTooManyAtOnce) {
		return apperror.NewTooManyRequestsAfter(err.Error(), time.Second)
	}
	if errors.Is(err, security.ErrRateLimiterUnavailable) {
		return apperror.NewServiceUnavailable(err.Error())
	}
	// Retry-After comes from the tenant's configured lockout duration, falling
	// back to the package default when the tenant has not set one — the same
	// value the limiter itself locked the account for.
	retryAfter := security.AccountLockoutTime
	if policy != nil && policy.LockoutDuration > 0 {
		retryAfter = policy.LockoutDuration
	}
	return apperror.NewTooManyRequestsAfter(err.Error(), retryAfter)
}
