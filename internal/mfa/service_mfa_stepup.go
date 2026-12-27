package mfa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"go.opentelemetry.io/otel/codes"
)

// codeNoSecondFactor tells the step-up dialog to offer setting up a factor
// instead of asking for one (UIX-335).
const codeNoSecondFactor = "no_second_factor"

// IssueStepUpChallenge issues a short-lived challenge token that authorizes
// a step-up authentication flow. The client must complete one of the
// allowedMethods then call VerifyStepUp.
func (s *mfaService) IssueStepUpChallenge(ctx context.Context, userUUID string, allowedMethods []string) (*StepUpChallengeResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "mfa.issue_step_up_challenge")
	defer span.End()

	user, err := s.users.FindByUUID(ctx, userUUID)
	if err != nil || user == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("step-up challenge subject not found"))
	}
	policy, err := s.userPolicy(ctx, user.UserID)
	if err != nil {
		return nil, err
	}
	if len(allowedMethods) == 0 {
		return nil, apperror.NewForbiddenWithCode(codeNoSecondFactor, "no second factor is set up on this account")
	}
	allowedMethods = filterMethodsByPolicy(allowedMethods, policy)
	if policy != nil {
		allowedMethods = preferMethodFirst(allowedMethods, policy.PreferredMethod)
	}
	if len(allowedMethods) == 0 {
		return nil, apperror.NewForbiddenWithCode(codeNoSecondFactor, "no MFA methods are permitted by tenant policy")
	}

	token, err := generateStepUpChallengeToken(ctx, userUUID, time.Duration(policy.StepUpTTLSeconds())*time.Second, allowedMethods)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("step-up challenge generation failed", err)
	}

	span.SetStatus(codes.Ok, "")
	return &StepUpChallengeResponseDTO{
		ChallengeToken: token,
		AllowedMethods: allowedMethods,
	}, nil
}

func (s *mfaService) SendStepUpSMS(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.send_step_up_sms")
	defer span.End()

	if err := s.requireMethod(ctx, userID, "sms", "SMS MFA is not permitted by tenant policy"); err != nil {
		return err
	}

	phoneRecord, err := s.mfaPhoneRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to look up MFA phone", err)
	}
	if phoneRecord == nil || !phoneRecord.IsVerified {
		return apperror.NewValidation("no verified MFA phone on file")
	}

	if err := checkAndRecordOTPSend(ctx, "mfa_sms_step_up", userID, phoneRecord.Phone); err != nil {
		return err
	}

	otpCode, err := crypto.GenerateOTP(smsStepUpOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate SMS OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otpCode)

	s.db.Where("user_id = ?", userID).Delete(&notifier.UserOTP{})

	record := &notifier.UserOTP{
		UserID:    userID,
		Channel:   "sms",
		Recipient: phoneRecord.Phone,
		OTPHash:   otpHash,
		ExpiresAt: clock.Now(s.clock).Add(smsStepUpTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, record); err != nil {
		return apperror.NewInternal("failed to store SMS OTP", err)
	}

	tenantID := mfaUserTenantID(ctx, s.users, userID)
	provider, smsErr := sms.NewProviderFromConfig(ctx, s.messenger, tenantID)
	if smsErr != nil {
		slog.WarnContext(ctx, "SMS provider init failed; MFA step-up OTP not delivered", "error", smsErr, "phone", phoneRecord.Phone, "otp", security.RedactedOTP(otpCode))
		if err := security.OTPUndelivered(); err != nil {
			return err
		}
	} else if provider != nil {
		data := struct{ OTP string }{OTP: otpCode}
		msg, tplErr := sms.RenderTemplate(ctx, s.messenger, "sms:mfa:stepup", tenantID, data)
		if tplErr != nil {
			slog.WarnContext(ctx, "SMS template render failed, using fallback", "error", tplErr)
			msg = fmt.Sprintf("Your step-up code is: %s", otpCode)
		}
		if sendErr := provider.Send(ctx, phoneRecord.Phone, msg); sendErr != nil {
			slog.ErrorContext(ctx, "SMS step-up send failed", "error", sendErr)
			if err := security.OTPUndelivered(); err != nil {
				return err
			}
		}
	} else if err := security.OTPUndelivered(); err != nil {
		return err
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *mfaService) SendStepUpEmailOTP(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "mfa.send_step_up_email_otp")
	defer span.End()

	if err := s.requireMethod(ctx, userID, "email_otp", "Email OTP MFA is not permitted by tenant policy"); err != nil {
		return err
	}

	emailRecord, err := s.emailOTPRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("failed to look up MFA email", err)
	}
	if emailRecord == nil || !emailRecord.IsVerified {
		return apperror.NewValidation("no verified MFA email on file")
	}

	if err := checkAndRecordOTPSend(ctx, "mfa_email_otp_step_up", userID, emailRecord.Email); err != nil {
		return err
	}

	otpCode, err := crypto.GenerateOTP(smsStepUpOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate email OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otpCode)

	s.db.Where("user_id = ? AND channel = ?", userID, "email").Delete(&notifier.UserOTP{})

	record := &notifier.UserOTP{
		UserID:    userID,
		Channel:   "email",
		Recipient: emailRecord.Email,
		OTPHash:   otpHash,
		ExpiresAt: clock.Now(s.clock).Add(smsStepUpTTL),
	}
	if _, err := s.smsOtpRepo.Create(ctx, record); err != nil {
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
	rendered, renderErr := email.RenderTemplate(ctx, s.mailer, "user:mfa:stepup", tenantID, data)
	if renderErr != nil {
		slog.WarnContext(ctx, "email OTP template render failed", "error", renderErr)
		return apperror.NewInternal("failed to render email OTP template", renderErr)
	}
	if sendErr := email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		// Without this the provider lookup runs with tenant 0, misses, and silently
		// falls back to the SYSTEM tenant's SMTP config — so a tenant's mail would go
		// out through another tenant's server and From address.
		TenantID:  tenantID,
		To:        emailRecord.Email,
		Subject:   rendered.Subject,
		BodyHTML:  rendered.BodyHTML,
		BodyPlain: rendered.BodyPlain,
	}); sendErr != nil {
		slog.ErrorContext(ctx, "email OTP send failed", "error", sendErr)
		if err := security.OTPUndelivered(); err != nil {
			return err
		}
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// VerifyStepUp validates the step-up challenge token, verifies the provided
// MFA factor, then issues a new access token with acr=2 and the appropriate
// amr claims.
func (s *mfaService) VerifyStepUp(ctx context.Context, req StepUpVerifyRequestDTO, userID int64) (*StepUpVerifyResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "mfa.verify_step_up")
	defer span.End()

	// Validate the challenge token.
	claims, err := validateStepUpChallengeToken(ctx, req.ChallengeToken)
	if errors.Is(err, jwt.ErrRevocationUnknown) {
		return nil, apperror.NewInternal("the MFA challenge could not be checked", err)
	}
	if err != nil {
		span.SetStatus(codes.Error, "invalid challenge token")
		return nil, apperror.NewUnauthorized("invalid or expired step-up challenge token")
	}
	userUUID, _ := claims["sub"].(string)
	if userUUID == "" {
		return nil, apperror.NewUnauthorized("step-up challenge token missing sub")
	}

	tokenUser, err := s.users.FindByUUID(ctx, userUUID)
	if err != nil || tokenUser == nil {
		return nil, apperror.OnMiss(err, apperror.NewUnauthorized("step-up challenge token references unknown user"))
	}
	if tokenUser.UserID != userID {
		return nil, apperror.NewUnauthorized("step-up challenge token subject does not match authenticated user")
	}
	if !stepUpMethodAllowed(claims["allowed_methods"], req.Method) {
		return nil, apperror.NewValidation(fmt.Sprintf("step-up method not allowed: %s", req.Method))
	}

	// Verify the provided MFA factor.
	amr, err := s.verifyFactor(ctx, userID, req.Method, req.Code, req.Assertion)
	if err != nil {
		span.SetStatus(codes.Error, "factor verification failed")
		return nil, err
	}

	// Fetch user for token generation.
	user, err := s.users.FindByID(ctx, userID)
	if err != nil || user == nil {
		return nil, apperror.NewInternal("user lookup failed", err)
	}

	// Re-issue the elevated token as a faithful copy of the current session,
	// only bumping acr/amr. The subject MUST stay the original token's `sub`:
	// UserContextMiddleware resolves the caller via user_identities.sub, which
	// is the login subject — not necessarily the user UUID — so substituting the
	// UUID makes the retried request fail user lookup (401). client_id/provider_id
	// must also be carried (the generator rejects empty values).
	var sub, clientID, providerID, scope, sessionID, tenantUUID string
	// The elevated token ends when the token it replaces ends: step-up proves a
	// factor, it does not extend (or cut short) the tenant's session lifetime.
	// It replaces the browser's access cookie (UIX-114), so a fixed TTL would
	// outlive a short tenant policy or sign a long one out early.
	ttl := jwt.AccessTokenTTL
	if claims := middleware.JWTClaimsFromContext(ctx); claims != nil {
		if claims.Exp > 0 {
			if left := time.Until(time.Unix(claims.Exp, 0)); left > 0 {
				ttl = left.Truncate(time.Second)
			}
		}
		sub = claims.Sub
		clientID = claims.ClientID
		providerID = claims.ProviderID
		scope = claims.Scope
		sessionID = claims.SessionID
		if claims.TenantUUID != uuid.Nil {
			tenantUUID = claims.TenantUUID.String()
		}
	}
	if sub == "" {
		sub = user.UserUUID.String()
	}

	// No Audience: the elevated token stays addressed to the client, as the
	// management-API guard requires (aud == client_id). The realm is the one the
	// session's token already carries.
	accessToken, err := s.minter.MintAccessToken(ctx, jwt.AccessTokenRequest{
		Subject:    sub,
		Scope:      scope,
		ClientID:   clientID,
		Realm:      providerID,
		TenantUUID: tenantUUID,
		Options: &jwt.AccessTokenOptions{
			AMR:       amr,
			ACR:       jwt.ACRLevel2,
			SessionID: sessionID,
			// The factor was proven just now; this is what step-up gates read.
			AuthTime:       clock.Now(s.clock),
			AccessTokenTTL: ttl,
		},
	})
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewInternal("token generation failed", err)
	}

	s.elevateSession(ctx, userID, sessionID, amr)

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    user.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Step-up authentication completed via %s", req.Method)),
	})

	span.SetStatus(codes.Ok, "")
	return &StepUpVerifyResponseDTO{
		AccessToken: accessToken,
		ExpiresIn:   int64(ttl.Seconds()),
	}, nil
}

// elevateSession records a completed step-up on the browser session row: acr 2,
// the session's amr plus the factor just proven, and auth_time now. OAuth codes
// minted from this session then assert what the user really proved, so an
// authorize request with acr_values=2 or a step-up client gets acr 2 after the
// hosted login's step-up (UIX-103). Best effort: the elevated token is valid
// either way; a failure only leaves the session at its old level.
func (s *mfaService) elevateSession(ctx context.Context, userID int64, sessionID string, amr []string) {
	sessionUUID, err := uuid.Parse(sessionID)
	if s.sessions == nil || err != nil {
		return
	}
	if err := s.sessions.ElevateSession(ctx, userID, sessionUUID, jwt.ACRLevel2, clock.Now(s.clock), amr); err != nil {
		slog.WarnContext(ctx, "step-up: could not elevate the session", "error", err)
	}
}

// stepUpMethodAllowed reports whether method is listed in the challenge token's
// allowed_methods claim (a []any of strings).
//
// A missing or wrongly-typed claim fails CLOSED. It used to return true, so a
// challenge token whose allowed_methods was absent or malformed authorised
// EVERY method — including one the tenant policy had disallowed for this user.
// The login-side twin (authn.loginMFAMethodAllowed) already fails closed on the
// identical parse; the two must not disagree about what a challenge authorises.
func stepUpMethodAllowed(raw any, method string) bool {
	if method == "" {
		return false
	}
	values, ok := raw.([]any)
	if !ok {
		return false
	}
	for _, value := range values {
		if s, ok := value.(string); ok && s == method {
			return true
		}
	}
	return false
}
