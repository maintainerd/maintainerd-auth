package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func mfaStepUpTTLSeconds(policy *secpolicy.MFAPolicy) int64 {
	return policy.StepUpTTLSeconds()
}

type loginMFAPolicy struct {
	Required             bool     `json:"required"`
	EnforceMFA           bool     `json:"enforce_mfa"`
	Mode                 string   `json:"mode"`
	AllowedMethods       []string `json:"allowed_methods"`
	GracePeriodDays      int      `json:"grace_period_days"`
	PreferredMethod      string   `json:"preferred_method"`
	AdminGracePeriodDays int      `json:"admin_grace_period_days"`
	// TOTPDigits is the authenticator code length, 6 or 8. Read here so the login
	// challenge can tell the client how long a code to expect; see
	// LoginResponseDTO.MFATOTPDigits.
	TOTPDigits int `json:"totp_digits"`
}

func (s *loginService) loginMFAChallengeResponse(ctx context.Context, user *User, client *Client, forceStepUp bool) (*LoginResponseDTO, error) {
	if client == nil {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	tenantID := clientTenantID(client)
	if user == nil || s.mfaAuthenticator == nil {
		return nil, nil
	}

	var policy loginMFAPolicy
	if s.securitySettingRepo != nil {
		setting, err := s.securitySettingRepo.FindByTenantID(ctx, tenantID)
		if err != nil {
			return nil, apperror.NewInternal("failed to load the MFA policy", err)
		}
		if setting != nil && len(setting.MFAConfig) > 0 {
			if jerr := json.Unmarshal(setting.MFAConfig, &policy); jerr != nil {
				policy = loginMFAPolicy{}
			}
		}
	}
	mfaPolicy, err := secpolicy.LoadMFAPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return nil, err
	}
	if mp := mfaPolicy; mp != nil {
		policy.Mode = mp.Mode
		policy.AllowedMethods = mp.AllowedMethods
		policy.GracePeriodDays = mp.GracePeriodDays
		policy.PreferredMethod = mp.PreferredMethod
		policy.AdminGracePeriodDays = mp.AdminGracePeriodDays
	}
	if policy.Mode == mfaModeDisabled {
		return nil, nil
	}
	// Capture the TENANT's own hard requirement (mode=enforced, the enforce_mfa
	// flag, or the explicit required flag) BEFORE folding in forceStepUp — a user
	// with no usable factor is blocked only for these. Risk-based step-up
	// (forceStepUp) is a best-effort ELEVATION, not a hard requirement: it must
	// challenge a user who can step up, but must never lock out a user who has no
	// factor to step up with. Blocking the latter would let an attacker trip the
	// risk signal to deny a non-MFA victim, and would strand every non-MFA user on
	// any flagged login.
	hardRequireMFA := policy.Mode == mfaModeEnforced || policy.EnforceMFA || policy.Required

	// Check for a valid trusted-device token; skip MFA when recognized. This is a
	// security-relevant step-down, so it is audited (SOC2/ISO/NIST expect MFA
	// bypasses to be logged).
	//
	// It runs AFTER the policy load and is subordinate to it. Previously it
	// returned before the policy was read and before forceStepUp was considered,
	// so a remembered browser walked straight past a tenant that hard-requires
	// MFA, and a risk-based step-up — raised precisely because this login looked
	// wrong — was defeated by a cookie the attacker had. "I trusted this browser
	// once" is a convenience signal; it cannot outrank the tenant's standing
	// requirement or a live risk signal.
	trustedDeviceToken := trustedDeviceTokenFromContext(ctx)
	if !hardRequireMFA && !forceStepUp &&
		trustedDeviceToken != "" && s.isTrustedDeviceValid(ctx, user.UserID, tenantID, trustedDeviceToken) {
		if s.authEventService != nil {
			s.authEventService.Log(ctx, authevent.AuthEventInput{
				TenantID:    tenantID,
				ActorUserID: &user.UserID,
				IPAddress:   middleware.ClientIPFromContext(ctx),
				UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
				Category:    authevent.AuthEventCategoryAuthn,
				EventType:   authevent.AuthEventTypeMFATrustedDeviceSkip,
				Severity:    authevent.AuthEventSeverityInfo,
				Result:      authevent.AuthEventResultSuccess,
				Description: ptr.Ptr("MFA step skipped: request presented a valid trusted-device token"),
			})
		}
		return nil, nil
	}

	if hardRequireMFA || forceStepUp {
		policy.Required = true
	}
	policy.AllowedMethods = normalizeLoginMFAPolicyMethods(policy.AllowedMethods)

	// Ask the mfa service for the user's actual enrolled factors (the single
	// source of truth — covers TOTP, WebAuthn, the verified SMS phone, and backup
	// codes). Reading from the user record alone would miss SMS/WebAuthn.
	//
	// A lookup failure FAILS CLOSED. Returning (nil, nil) here — the "proceed at
	// acr=1" contract used everywhere else in this function — meant a single
	// transient repository error let a user of a mode=enforced tenant in on a
	// password alone, and silently downgraded every MFA-enrolled user on an
	// optional-mode tenant. "The user has no second factor" and "we could not
	// read the user's second factors" are not the same answer, so the login is
	// refused, exactly as the passwordless sibling below already does.
	enrolled, err := s.mfaAuthenticator.EnrolledMFAMethods(ctx, user.UserID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load enrolled MFA factors", err)
	}

	// Grace-period check: when mode=enforced and the user has no enrolled factor,
	// allow login at acr=1 if we're within the grace window from account creation.
	if policy.Mode == mfaModeEnforced && !hasPrimaryMFAFactor(enrolled) {
		graceDays := policy.GracePeriodDays
		if s.userHasAdminRole(ctx, user.UserID, tenantID) {
			graceDays = policy.AdminGracePeriodDays
		}
		if graceDays > 0 {
			deadline := user.CreatedAt.AddDate(0, 0, graceDays)
			if clock.Now(s.clock).Before(deadline) {
				return nil, nil
			}
		}
	}

	// Challenge for MFA when the tenant enforces it OR the user has a primary
	// factor enrolled. Backup codes alone never trigger MFA (recovery-only).
	if !policy.Required && !policy.EnforceMFA && !hasPrimaryMFAFactor(enrolled) {
		return nil, nil
	}

	allowedMethods := filterMFAMethodsByPolicy(enrolled, policy.AllowedMethods)
	allowedMethods = preferLoginMFAMethodFirst(allowedMethods, policy.PreferredMethod)
	if len(allowedMethods) == 0 {
		// Tenant HARD-requires MFA but the user has nothing usable enrolled →
		// block. A risk-based step-up (forceStepUp) with no usable factor instead
		// falls through to a normal (acr=1) login rather than locking the user out:
		// the login was flagged for elevation, not denial (the tenant's block
		// threshold sits above the step-up band and is enforced upstream in
		// AssessLoginThreat), and the risk event is already logged/emitted by the
		// threat layer.
		if hardRequireMFA {
			return nil, apperror.NewUnauthorized("MFA is required but no supported factors are enrolled")
		}
		return nil, nil
	}

	challengeToken, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(
		ctx,
		user.UserUUID.String(),
		client.ClientUUID.String(),
		time.Duration(mfaStepUpTTLSeconds(mfaPolicy))*time.Second,
		"",
		allowedMethods,
	)
	if err != nil {
		return nil, err
	}

	return &LoginResponseDTO{
		MFARequired:       true,
		MFAChallengeToken: &challengeToken,
		MFAAllowedMethods: allowedMethods,
		MFATOTPDigits:     totpDigitsFromPolicy(policy),
	}, nil
}

// MagicLinkMFAChallenge applies the tenant's login MFA policy after a magic
// link has established the first factor. Unlike password login, email_otp is
// removed because it would reuse the same mailbox instead of proving a distinct
// factor. Enforced mode never bypasses MFA through a grace or trusted-device
// shortcut; users without a usable non-email factor are blocked.
func (s *loginService) MagicLinkMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error) {
	// email_otp is excluded: it reuses the same mailbox the magic link arrived
	// in, so it proves no distinct second factor.
	return s.passwordlessMFAChallenge(ctx, user, client, "email_otp", platformjwt.AMRMagicLink, false, nil)
}

// SMSMFAChallenge applies the tenant's login MFA policy after an SMS one-time
// code has established the first factor. It mirrors MagicLinkMFAChallenge: an
// SMS passwordless login is a single possession factor, so when the tenant
// enforces MFA it must still be challenged for a SECOND factor rather than
// walking straight in at acr=1 — the gap that let mode=enforced be bypassed on
// this entry point entirely.
func (s *loginService) SMSMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error) {
	// sms is excluded: it reuses the same phone the OTP arrived on, so offering
	// it as the "second" factor proves nothing new (same reasoning as email_otp
	// on the magic-link path).
	return s.passwordlessMFAChallenge(ctx, user, client, "sms", platformjwt.AMRSMS, false, nil)
}

// FederatedMFAChallenge runs the login second step after an external provider
// signed the user in, for a tenant or client that requires MFA (OAU-006). The
// upstream login is the first factor and no local channel was used, so none is
// excluded. As in Auth0 and Keycloak, the IdP's MFA follows the social login
// instead of refusing it. The challenge carries the identity provider and its
// upstream `sid`, so the session the second factor creates is found by that
// provider's back-channel logout like any federated session.
func (s *loginService) FederatedMFAChallenge(ctx context.Context, userID int64, clientUUID uuid.UUID, tenantID int64, identityProviderID int64, upstreamSID string) (*LoginResponseDTO, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil || user.Status != shared.StatusActive {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, clientUUID, tenantID)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	extra := map[string]any{federatedIDPClaim: identityProviderID}
	if upstreamSID != "" {
		extra[federatedIDPSIDClaim] = upstreamSID
	}
	return s.passwordlessMFAChallenge(ctx, user, client, "", platformjwt.AMRFederated, true, extra)
}

// Claims of a federated login MFA challenge: the identity provider and the
// upstream session the completed session records (OAU-006).
const (
	federatedIDPClaim    = "idp_id"
	federatedIDPSIDClaim = "idp_sid"
)

// passwordlessMFAChallenge is the shared MFA-policy gate for passwordless
// first-factor logins (magic link, SMS). It returns a challenge when a second
// factor is required, (nil, nil) when the login may proceed at acr=1, or an
// error when the tenant enforces MFA but the user has no usable second factor.
//
// excludedMethod is the channel already used as the first factor, dropped from
// the allowed methods so it cannot masquerade as a distinct second factor.
// required forces the challenge even when the tenant mode is not enforced (a
// client whose policy requires acr 2).
func (s *loginService) passwordlessMFAChallenge(ctx context.Context, user *User, client *Client, excludedMethod, primaryAMR string, required bool, extra map[string]any) (*LoginResponseDTO, error) {
	if user == nil || client == nil {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	tenantID := clientTenantID(client)

	policy, err := secpolicy.LoadMFAPolicy(ctx, s.securitySettingRepo, tenantID)
	if err != nil {
		return nil, err
	}
	required = required || (policy != nil && policy.Mode == mfaModeEnforced)
	if !required && (policy == nil || policy.Mode == mfaModeDisabled) {
		return nil, nil
	}
	if s.mfaAuthenticator == nil {
		if required {
			return nil, apperror.NewUnauthorized("MFA is required but no supported factors are enrolled")
		}
		return nil, nil
	}

	enrolled, err := s.mfaAuthenticator.EnrolledMFAMethods(ctx, user.UserID)
	if err != nil {
		return nil, apperror.NewInternal("failed to load enrolled MFA factors", err)
	}

	registeredPrimaryFactor := hasPrimaryMFAFactor(enrolled)
	if !required && !registeredPrimaryFactor {
		return nil, nil
	}

	var policyMethods []string
	var preferredMethod string
	if policy != nil {
		policyMethods, preferredMethod = policy.AllowedMethods, policy.PreferredMethod
	}
	allowedMethods := filterMFAMethodsByPolicy(enrolled, normalizeLoginMFAPolicyMethods(policyMethods))
	allowedMethods = removeMFAMethod(allowedMethods, excludedMethod)
	allowedMethods = preferLoginMFAMethodFirst(allowedMethods, preferredMethod)
	if len(allowedMethods) == 0 {
		return nil, apperror.NewUnauthorized("MFA is required but no supported second factor is enrolled")
	}

	challengeToken, err := platformjwt.GenerateLoginMFAChallengeTokenWithClaims(
		ctx,
		user.UserUUID.String(),
		client.ClientUUID.String(),
		time.Duration(mfaStepUpTTLSeconds(policy))*time.Second,
		primaryAMR,
		allowedMethods,
		extra,
	)
	if err != nil {
		return nil, err
	}

	return &LoginResponseDTO{
		MFARequired:       true,
		MFAChallengeToken: &challengeToken,
		MFAAllowedMethods: allowedMethods,
		MFATOTPDigits:     totpDigitsFromSecPolicy(policy),
	}, nil
}

func removeMFAMethod(methods []string, excluded string) []string {
	filtered := make([]string, 0, len(methods))
	for _, method := range methods {
		if method != excluded {
			filtered = append(filtered, method)
		}
	}
	return filtered
}

// hasPrimaryMFAFactor reports whether the enrolled list contains a primary
// factor (anything other than backup_code). Backup codes are recovery-only and
// never keep MFA active on their own.
func hasPrimaryMFAFactor(enrolled []string) bool {
	for _, m := range enrolled {
		if m != mfaMethodBackupCode {
			return true
		}
	}
	return false
}

// filterMFAMethodsByPolicy restricts the enrolled methods to those the tenant
// policy allows, preserving the enrolled order. An empty policy list means "no
// restriction" — all enrolled methods are offered.
func filterMFAMethodsByPolicy(enrolled []string, policyMethods []string) []string {
	if len(policyMethods) == 0 {
		return enrolled
	}
	allowed := make(map[string]bool, len(policyMethods))
	for _, m := range policyMethods {
		if m = strings.ToLower(strings.TrimSpace(m)); m != "" {
			allowed[m] = true
		}
	}
	out := make([]string, 0, len(enrolled))
	for _, m := range enrolled {
		if allowed[m] {
			out = append(out, m)
		}
	}
	return out
}

// loginMFAMethodAllowed reports whether method is in the challenge token's
// allowed_methods claim (a []any of strings).
func loginMFAMethodAllowed(raw any, method string) bool {
	if method == "" {
		return false
	}
	values, ok := raw.([]any)
	if !ok {
		return false
	}
	for _, v := range values {
		if s, ok := v.(string); ok && s == method {
			return true
		}
	}
	return false
}

func preferLoginMFAMethodFirst(methods []string, preferred string) []string {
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

func normalizeLoginMFAPolicyMethods(methods []string) []string {
	normalized := make([]string, 0, len(methods))
	for _, method := range methods {
		if method == "recovery_code" {
			method = mfaMethodBackupCode
		}
		normalized = append(normalized, method)
	}
	return normalized
}

// resolveMFAChallengeUser validates a login MFA challenge token and returns the
// referenced user. Shared by the verify / send-sms / webauthn-begin steps.
func (s *loginService) resolveMFAChallengeUser(ctx context.Context, challengeToken string) (*User, jwtlib.MapClaims, error) {
	// Login purpose only: a step-up challenge (any signed-in user can get one)
	// must never finish a login.
	claims, err := platformjwt.ValidateLoginMFAChallengeToken(ctx, challengeToken)
	if errors.Is(err, platformjwt.ErrRevocationUnknown) {
		return nil, nil, apperror.NewInternal("the MFA challenge could not be checked", err)
	}
	if err != nil {
		return nil, nil, apperror.NewUnauthorized("invalid or expired MFA challenge")
	}
	userUUID, _ := claims["sub"].(string)
	if userUUID == "" {
		return nil, nil, apperror.NewUnauthorized("MFA challenge missing subject")
	}
	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || user == nil {
		return nil, nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	return user, claims, nil
}

// CompleteMFALogin verifies the second factor for an in-flight login (identified
// by the challenge token from step one) and, on success, issues a full session
// elevated to acr=2.
func (s *loginService) CompleteMFALogin(ctx context.Context, challengeToken, method, code string, assertion []byte, clientID, tenantID *string) (*LoginResponseDTO, error) {
	if s.mfaAuthenticator == nil {
		return nil, apperror.NewInternal("MFA is not configured", nil)
	}

	user, claims, err := s.resolveMFAChallengeUser(ctx, challengeToken)
	if err != nil {
		return nil, err
	}
	if !loginMFAMethodAllowed(claims["allowed_methods"], method) {
		return nil, apperror.NewValidation(fmt.Sprintf("MFA method not allowed: %s", method))
	}
	if user.Status != shared.StatusActive {
		return nil, apperror.NewUnauthorized("account is not active")
	}

	// Resolve the client the same way login does.
	var client *Client
	client, err = resolveClientForContext(ctx, s.tenants, s.clientRepo, clientID, tenantID)
	if err != nil || client == nil || client.Status != shared.StatusActive {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("authentication failed"))
	}
	// The challenge is bound to the client the first factor was proven against;
	// redeeming it for another client would skip that client's login checks.
	if boundClient, _ := claims["client_id"].(string); boundClient != client.ClientUUID.String() {
		return nil, apperror.NewUnauthorized("authentication failed")
	}

	amr, err := s.mfaAuthenticator.VerifyFactor(ctx, user.UserID, method, code, assertion)
	if err != nil {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    clientTenantID(client),
			ActorUserID: &user.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr(fmt.Sprintf("Login MFA verification failed via %s", method)),
		})
		return nil, err
	}
	primaryAMR, _ := claims["primary_amr"].(string)
	if primaryAMR != "" {
		amr = replacePrimaryAMR(amr, primaryAMR)
	}
	// Password login deferred a forced change until after this second factor;
	// still no session, only the change ticket.
	if primaryAMR == "" && user.ForcePasswordChange {
		return s.passwordChangeRequiredLoginResponse(ctx, user, client, amr)
	}
	identity, err := ensureUserIdentityForClient(ctx, s.userIdentityRepo, user, client)
	if err != nil {
		return nil, err
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    clientTenantID(client),
		ActorUserID: &user.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeLoginSuccess,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Login MFA completed via %s", method)),
	})

	resp, err := s.generateTokenResponseForSession(ctx, identity.Sub, user, client, amr, platformjwt.ACRLevel2, federatedSessionAttrs(primaryAMR, claims))
	if err != nil {
		return nil, err
	}

	// Issue a trusted-device token when the client opted in.
	if rememberDeviceFromContext(ctx) {
		if deviceToken, maxAge, tokenErr := s.issueTrustedDeviceToken(ctx, user.UserID, clientTenantID(client)); tokenErr == nil && deviceToken != "" {
			resp.TrustedDeviceToken = deviceToken
			resp.TrustedDeviceMaxAge = maxAge
			if s.authEventService != nil {
				s.authEventService.Log(ctx, authevent.AuthEventInput{
					TenantID:    clientTenantID(client),
					ActorUserID: &user.UserID,
					IPAddress:   middleware.ClientIPFromContext(ctx),
					UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
					Category:    authevent.AuthEventCategoryAuthn,
					EventType:   authevent.AuthEventTypeMFATrustedDeviceTrust,
					Severity:    authevent.AuthEventSeverityInfo,
					Result:      authevent.AuthEventResultSuccess,
					Description: ptr.Ptr("Device marked trusted; future logins from it may skip MFA until the trust window expires"),
				})
			}
		}
	}

	return resp, nil
}

func replacePrimaryAMR(amr []string, primaryAMR string) []string {
	replaced := false
	result := make([]string, 0, len(amr)+1)
	for _, method := range amr {
		if method == platformjwt.AMRPassword {
			if !replaced {
				result = append(result, primaryAMR)
				replaced = true
			}
			continue
		}
		result = append(result, method)
	}
	if !replaced {
		result = append([]string{primaryAMR}, result...)
	}
	return result
}

// SendMFALoginSMS sends an SMS OTP to the challenged user's phone during login.
func (s *loginService) SendMFALoginSMS(ctx context.Context, challengeToken string) error {
	if s.mfaAuthenticator == nil {
		return apperror.NewInternal("MFA is not configured", nil)
	}
	user, claims, err := s.resolveMFAChallengeUser(ctx, challengeToken)
	if err != nil {
		return err
	}
	if !loginMFAMethodAllowed(claims["allowed_methods"], "sms") {
		return apperror.NewValidation("MFA method not allowed: sms")
	}
	return s.mfaAuthenticator.SendSMSChallenge(ctx, user.UserID)
}

func (s *loginService) SendMFALoginEmailOTP(ctx context.Context, challengeToken string) error {
	if s.mfaAuthenticator == nil {
		return apperror.NewInternal("MFA is not configured", nil)
	}
	user, claims, err := s.resolveMFAChallengeUser(ctx, challengeToken)
	if err != nil {
		return err
	}
	if !loginMFAMethodAllowed(claims["allowed_methods"], "email_otp") {
		return apperror.NewValidation("MFA method not allowed: email_otp")
	}
	return s.mfaAuthenticator.SendEmailOTPChallenge(ctx, user.UserID)
}

// BeginMFALoginWebAuthn starts a passkey assertion ceremony during login and
// returns the assertion options for the browser.
func (s *loginService) BeginMFALoginWebAuthn(ctx context.Context, challengeToken string) (json.RawMessage, error) {
	if s.mfaAuthenticator == nil {
		return nil, apperror.NewInternal("MFA is not configured", nil)
	}
	user, claims, err := s.resolveMFAChallengeUser(ctx, challengeToken)
	if err != nil {
		return nil, err
	}
	if !loginMFAMethodAllowed(claims["allowed_methods"], "webauthn") {
		return nil, apperror.NewValidation("MFA method not allowed: webauthn")
	}
	return s.mfaAuthenticator.BeginWebAuthnLogin(ctx, user.UserID)
}

// totpDigitsFromPolicy reports the tenant's authenticator code length for the
// login second step, defaulting to 6 when unset.
//
// The step cannot look this up itself: the user has not authenticated yet, so
// the MFA status endpoint is closed to them. Sending it with the challenge is
// what lets the input match the code the authenticator shows.
func totpDigitsFromPolicy(policy loginMFAPolicy) int {
	return totpDigitsOrDefault(policy.TOTPDigits)
}

// totpDigitsFromSecPolicy is the same question asked of the secpolicy shape, the
// other type that reaches an MFA challenge on this path.
func totpDigitsFromSecPolicy(policy *secpolicy.MFAPolicy) int {
	if policy == nil {
		return loginTOTPDigitsDefault
	}
	return totpDigitsOrDefault(policy.TOTPDigits)
}

func totpDigitsOrDefault(digits int) int {
	if digits > 0 {
		return digits
	}
	return loginTOTPDigitsDefault
}

// loginTOTPDigitsDefault matches the seeded totp_digits policy.
const loginTOTPDigitsDefault = 6
