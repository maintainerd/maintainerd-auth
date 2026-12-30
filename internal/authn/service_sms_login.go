package authn

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

const smsOTPLength = 6
const smsOTPTTL = 10 * time.Minute
const smsOTPMaxFailedAttempts = 3

// smsLoginOTPChannel keeps passwordless-login codes apart from SMS-MFA codes
// ("sms"): the two have different assurance and must not verify each other.
const smsLoginOTPChannel = "sms_login"

var generateSMSOTP = crypto.GenerateOTP
var newSMSProvider = sms.NewProviderFromConfig

// SMSLoginService handles SMS one-time-code login flows.
type SMSLoginService interface {
	SendOTP(ctx context.Context, phone string, clientID, tenantID *string) error
	VerifyOTP(ctx context.Context, phone, otp string, clientID, tenantID *string) (*LoginResponseDTO, error)
	SetMFACoordinator(coordinator SMSMFACoordinator)
}

// SMSMFACoordinator applies the tenant login MFA policy after SMS OTP has
// established the first factor. It is the login service (see SMSMFAChallenge),
// injected to avoid a package cycle — the same shape magic-link uses.
type SMSMFACoordinator interface {
	SMSMFAChallenge(ctx context.Context, user *User, client *Client) (*LoginResponseDTO, error)
}

type smsLoginService struct {
	db                  *gorm.DB
	userRepo            UserRepository
	smsOtpRepo          notifier.UserOTPRepository
	clientRepo          ClientRepository
	tenants             TenantResolver
	userIdentityRepo    UserIdentityRepository
	authEventService    authevent.AuthEventService
	sessionService      SessionService
	securitySettingRepo secpolicy.SecuritySettingRepository
	mfaCoordinator      SMSMFACoordinator
	minter              AccessTokenMinter
	notify              securityNotifier
	messenger           *sms.Messenger // nil → templates read from the database every time
}

func (s *smsLoginService) SetMFACoordinator(coordinator SMSMFACoordinator) {
	s.mfaCoordinator = coordinator
}

func NewSMSLoginService(
	db *gorm.DB,
	userRepo UserRepository,
	smsOtpRepo notifier.UserOTPRepository,
	clientRepo ClientRepository,
	tenants TenantResolver,
	userIdentityRepo UserIdentityRepository,
	authEventService authevent.AuthEventService,
	minter AccessTokenMinter,
	messenger *sms.Messenger,
	options ...any,
) SMSLoginService {
	var sessions SessionService
	var settings secpolicy.SecuritySettingRepository
	var notify securityNotifier
	for _, option := range options {
		switch v := option.(type) {
		case SessionService:
			sessions = v
		case secpolicy.SecuritySettingRepository:
			settings = v
		case securityNotifier:
			notify = v
		}
	}
	return &smsLoginService{
		db:                  db,
		userRepo:            userRepo,
		smsOtpRepo:          smsOtpRepo,
		clientRepo:          clientRepo,
		tenants:             tenants,
		userIdentityRepo:    userIdentityRepo,
		authEventService:    authEventService,
		notify:              notify,
		sessionService:      sessions,
		securitySettingRepo: settings,
		minter:              minter,
		messenger:           messenger,
	}
}

// SendOTP looks up the user by phone, generates a 6-digit OTP, stores its hash,
// and sends the OTP via the configured SMS provider.
func (s *smsLoginService) SendOTP(ctx context.Context, phone string, clientID, tenantID *string) error {
	ctx, span := tracer.Start(ctx, "smsLogin.sendOTP")
	defer span.End()

	client, err := resolveClientForContext(ctx, s.tenants, s.clientRepo, clientID, tenantID)
	if err != nil {
		return apperror.NewInternal("failed to find auth client", err)
	}
	if client == nil {
		span.SetStatus(codes.Ok, "")
		return nil
	}
	tenantIDVal := clientTenantID(client)

	// Counted before the user lookup so the throttle cannot reveal who exists.
	// Keyed per tenant: the phone is unique only within one (MTN-015).
	sendKey := identifierThrottleKey(tenantIDVal, "sms-otp:send", phone)
	if err := security.CountSend(ctx, sendKey); err != nil {
		security.LogSecurityEvent(ctx, security.SecurityEvent{
			EventType: "sms_otp_rate_limited",
			UserID:    phone,
			Timestamp: time.Now(),
			Details:   err.Error(),
		})
		return apperror.NewTooManyRequests(err.Error())
	}

	// Look up user by phone within the tenant — respond generically so we don't
	// leak user existence.
	user, userErr := s.userRepo.FindByPhoneAndTenantID(ctx, phone, tenantIDVal)
	if userErr != nil {
		return apperror.NewInternal("failed to look up user", userErr)
	}
	if user == nil || user.Status != shared.StatusActive {
		span.SetStatus(codes.Ok, "")
		return nil
	}

	// Threat check before sending SMS — block if velocity threshold is breached.
	threatPolicy := secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, tenantIDVal)
	threatDecision := security.AssessLoginThreat(ctx, tenantIDVal, middleware.ClientIPFromContext(ctx), "", threatPolicy)
	if threatDecision.Blocked {
		span.SetStatus(codes.Ok, "")
		return nil // fail silently to avoid enumeration
	}

	// Generate OTP and hash it for storage.
	otp, err := generateSMSOTP(smsOTPLength)
	if err != nil {
		return apperror.NewInternal("failed to generate OTP", err)
	}
	otpHash := crypto.HashAuthorizationCode(otp)

	expiresAt := time.Now().Add(smsOTPTTL)
	record := &notifier.UserOTP{
		UserID:    user.UserID,
		Channel:   smsLoginOTPChannel,
		Recipient: phone,
		OTPHash:   otpHash,
		ExpiresAt: expiresAt,
	}
	if _, err := s.smsOtpRepo.Create(ctx, record); err != nil {
		return apperror.NewInternal("failed to store SMS OTP", err)
	}

	provider, smsErr := newSMSProvider(ctx, s.messenger, tenantIDVal)
	if smsErr != nil {
		slog.WarnContext(ctx, "SMS provider init failed; login OTP not delivered", "error", smsErr, "phone", logging.Sanitize(phone), "otp", security.RedactedOTP(otp))
	} else if provider != nil {
		data := struct{ OTP string }{OTP: otp}
		msg, tplErr := sms.RenderTemplate(ctx, s.messenger, "sms:login:otp", tenantIDVal, data)
		if tplErr != nil {
			slog.WarnContext(ctx, "SMS template render failed, using fallback", "error", tplErr)
			msg = fmt.Sprintf("Your verification code is: %s", otp)
		}
		if sendErr := provider.Send(ctx, phone, msg); sendErr != nil {
			slog.ErrorContext(ctx, "SMS send failed", "error", sendErr)
		}
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// VerifyOTP validates the submitted OTP and issues tokens on success.
func (s *smsLoginService) VerifyOTP(ctx context.Context, phone, otp string, clientID, tenantID *string) (*LoginResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "smsLogin.verifyOTP")
	defer span.End()

	var user *User
	var client *Client
	var userIdentitySub string
	// A wrong code's attempt is counted outside the transaction: the error that
	// follows rolls the transaction back and would undo the count (DAT-005).
	var failedOTPID int64
	var verifyKey string

	// Guesses for one phone are checked one at a time, so a burst cannot outrun
	// the count. Taken before the transaction: a waiting guess holds no connection.
	release, err := security.BeginAttempt(ctx, "sms-otp:"+ptr.Deref(clientID)+":"+ptr.Deref(tenantID)+":"+phone, 1)
	if err != nil {
		return nil, apperror.NewTooManyRequestsAfter(err.Error(), time.Second)
	}
	defer release()

	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		var txErr error
		client, txErr = resolveClientForContext(txCtx, s.tenants, s.clientRepo, clientID, tenantID)
		if txErr != nil || client == nil ||
			client.Status != shared.StatusActive {
			return apperror.OnMiss(txErr, apperror.NewUnauthorized("authentication failed"))
		}

		// Read-only gate, keyed per tenant (MTN-015); wrong codes feed it below.
		verifyKey = identifierThrottleKey(clientTenantID(client), "sms-otp:verify", phone)
		if err := security.CheckRateLimit(txCtx, verifyKey); err != nil {
			security.LogSecurityEvent(txCtx, security.SecurityEvent{
				EventType: "sms_otp_verify_rate_limited",
				UserID:    phone,
				Timestamp: time.Now(),
				Details:   err.Error(),
			})
			return apperror.NewTooManyRequests(err.Error())
		}

		// Find user by phone, scoped to the resolved tenant.
		user, txErr = s.userRepo.FindByPhoneAndTenantID(txCtx, phone, clientTenantID(client))
		if txErr != nil {
			return apperror.NewInternal("failed to look up user", txErr)
		}
		if user == nil || user.Status != shared.StatusActive {
			return apperror.NewUnauthorized("invalid phone or OTP")
		}

		// Find a valid (unused, not expired) OTP for this phone.
		otpRecord, txErr := s.smsOtpRepo.FindValid(txCtx, user.UserID, smsLoginOTPChannel, phone)
		if txErr != nil {
			return apperror.NewInternal("failed to look up OTP", txErr)
		}
		if otpRecord == nil {
			return apperror.NewUnauthorized("invalid or expired OTP")
		}

		// Verify hash.
		expectedHash := crypto.HashAuthorizationCode(otp)
		if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(expectedHash)) != 1 {
			// Feeds the per-phone verify throttle checked above (read-only gate).
			security.RecordFailedAttempt(txCtx, verifyKey)
			failedOTPID = otpRecord.UserOTPID
			return apperror.NewUnauthorized("invalid or expired OTP")
		}

		// Mark OTP as used (single-use).
		if txErr := s.smsOtpRepo.MarkUsed(txCtx, otpRecord.UserOTPID); txErr != nil {
			if errors.Is(txErr, notifier.ErrOTPAlreadyUsed) {
				return apperror.NewUnauthorized("invalid or expired OTP")
			}
			return apperror.NewInternal("failed to invalidate OTP", txErr)
		}

		// A successful SMS OTP IS proof of phone possession, so it satisfies the
		// tenant's require_phone_verification gate — mirroring how magic-link
		// auto-verifies email on use. This is the canonical, non-duplicated way a
		// user verifies their phone; no separate pre-auth phone-verification flow
		// is introduced.
		//
		// AUN-016 (Cognito model): possession proves the phone, not that it is the
		// account owner's. An unverified phone is accepted only on an account whose
		// email is already verified; otherwise a registrant could attach their own
		// phone to someone else's unverified email and keep SMS access.
		if !user.IsPhoneVerified && !user.IsEmailVerified {
			return apperror.NewUnauthorized("invalid phone or OTP")
		}
		if !user.IsPhoneVerified {
			if txErr := s.userRepo.UpdateByID(txCtx, user.UserID, map[string]any{
				"is_phone_verified": true,
				"phone_verified_at": time.Now(),
			}); txErr != nil {
				return apperror.NewInternal("failed to update phone verification status", txErr)
			}
			user.IsPhoneVerified = true
		}

		// Resolve user identity sub for token issuance.
		userIdentity, txErr := s.userIdentityRepo.FindByUserIDAndClientReachable(txCtx, user.UserID, client.ClientID)
		if txErr != nil || userIdentity == nil {
			return apperror.OnMiss(txErr, apperror.NewUnauthorized("authentication failed"))
		}
		userIdentitySub = userIdentity.Sub

		return nil
	})

	if failedOTPID != 0 {
		if recErr := s.smsOtpRepo.RecordFailure(ctx, failedOTPID, smsOTPMaxFailedAttempts); recErr != nil {
			err = apperror.NewInternal("failed to record OTP attempt", recErr)
		}
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "SMS OTP verification failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")

	// Apply the tenant's MFA policy before issuing a session. SMS OTP is a single
	// possession factor; when the tenant enforces MFA this login must still be
	// challenged for a distinct second factor. Without this gate mode=enforced was
	// fully bypassable via SMS login — every other passwordless path (magic link)
	// already runs this check. A nil coordinator or (nil, nil) means MFA is not
	// required and the acr=1 session proceeds.
	if s.mfaCoordinator != nil {
		mfaResponse, mfaErr := s.mfaCoordinator.SMSMFAChallenge(ctx, user, client)
		if mfaErr != nil || mfaResponse != nil {
			return mfaResponse, mfaErr
		}
	}
	return s.generateSMSTokenResponse(ctx, userIdentitySub, user, client)
}

func (s *smsLoginService) generateSMSTokenResponse(ctx context.Context, sub string, user *User, client *Client) (*LoginResponseDTO, error) {
	client, sub, err := browserSession(ctx, s.clientRepo, s.userIdentityRepo, user, client, sub)
	if err != nil {
		return nil, err
	}
	var sessionID string
	policy := resolveEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	tokenPolicy := resolveEffectiveTokenPolicy(ctx, s.securitySettingRepo, client)
	if s.sessionService != nil {
		if err := enforceConcurrentLimitWithPolicy(ctx, s.sessionService, user.UserUUID, user.UserID, policy); err != nil {
			return nil, err
		}
		// SMS OTP proves possession of a phone: amr "sms", still a single factor.
		smsAttrs := SessionAttributes{
			AMR:                []string{"sms"},
			ACR:                "1",
			IdentityProviderID: connectedSystemIdentityProviderID(client),
		}
		if client != nil && client.ClientID > 0 {
			cid := client.ClientID
			smsAttrs.ClientID = &cid
		}
		sess, err := createSessionWithPolicy(ctx, s.sessionService, user.UserID, clientTenantID(client), middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, smsAttrs)
		if err != nil {
			return nil, err
		}
		sessionID = sess.UserSessionUUID.String()
	}
	recordLoginThreatSuccess(ctx, s.authEventService, s.notify, clientTenantID(client), user, secpolicy.LoadThreatPolicy(ctx, s.securitySettingRepo, clientTenantID(client)))
	authCtx := tokenAuthContextWithPolicy([]string{jwt.AMRSMS}, jwt.ACRLevel1, sessionID, policy, tokenPolicy)
	authCtx.Roles = s.userRepo
	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(ctx, s.minter, sub, user, client, authCtx)
	if err != nil {
		return nil, err
	}
	resp := buildLoginTokenResponse(accessToken, idToken, refreshToken, time.Now().Unix())
	applyLoginCookiePolicy(resp, policy)
	if policy.AccessTokenTTLSeconds > 0 {
		resp.ExpiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	if sessionID != "" {
		resp.SessionID = &sessionID
	}
	return resp, nil
}
