package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

const (
	deviceCodeTTL      = 15 * time.Minute
	deviceCodeLength   = 32
	devicePollInterval = 5 // seconds
	userCodeLength     = 8
)

// OAuthDeviceService handles the Device Authorization Grant (RFC 8628).
type OAuthDeviceService interface {
	// Authorize processes a device authorization request and returns the
	// device_code, user_code, and verification_uri.
	Authorize(ctx context.Context, req OAuthDeviceAuthorizationRequestDTO, creds OAuthClientCredentials) (*OAuthDeviceAuthorizationResponseDTO, *apperror.OAuthError)

	// VerifyUserCode is called when the authenticated user submits the user_code
	// at the verification URI. Marks the device code as approved.
	//
	// tenantID is the CALLER's tenant and is required: a user_code is only eight
	// human-typed characters out of a 29-symbol alphabet, so the tenant scope is
	// what stops a guessed code being approved from another tenant entirely.
	VerifyUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, userID int64, tenantID int64) *apperror.OAuthError

	// DenyUserCode is called when the user explicitly rejects the request. Scoped
	// to the caller's tenant exactly as VerifyUserCode is.
	DenyUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, userID int64, tenantID int64) *apperror.OAuthError

	// DescribeUserCode shows the signed-in user what a pending user_code would
	// authorize before they approve it (UIX-108). Scoped to the caller's tenant
	// and answered like VerifyUserCode for any other code, so it is no oracle.
	DescribeUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, tenantID int64) (*OAuthPendingRequestDTO, *apperror.OAuthError)

	// ExchangeToken polls for an access token using a device_code. Returns
	// authorization_pending, slow_down, or a full token set.
	ExchangeToken(ctx context.Context, req OAuthDeviceTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError)
}

type oauthDeviceService struct {
	assertionReplay *ClientAssertionReplay // nil → every client assertion is refused
	clock           clock.Clock
	db              *gorm.DB
	clientRepo      ClientRepository
	// audiences is the client domain's API-audience rule (client_apis).
	audiences           TokenAudiences
	deviceCodeRepo      OAuthDeviceCodeRepository
	userRepo            UserRepository
	userIdentityRepo    UserIdentityRepository
	refreshTokenRepo    OAuthRefreshTokenRepository // nil → no refresh token for offline_access
	authEventService    authevent.AuthEventService
	securitySettingRepo secpolicy.SecuritySettingRepository
	minter              AccessTokenMinter
	mailer              *email.Mailer // nil → templates read from the database every time
}

// NewOAuthDeviceService creates a new OAuthDeviceService.
func NewOAuthDeviceService(
	db *gorm.DB,
	clk clock.Clock,
	clientRepo ClientRepository,
	audiences TokenAudiences,
	deviceCodeRepo OAuthDeviceCodeRepository,
	userRepo UserRepository,
	userIdentityRepo UserIdentityRepository,
	refreshTokenRepo OAuthRefreshTokenRepository,
	authEventService authevent.AuthEventService,
	minter AccessTokenMinter,
	assertionReplay *ClientAssertionReplay,
	mailer *email.Mailer,
	securitySettingRepo ...secpolicy.SecuritySettingRepository,
) OAuthDeviceService {
	var settings secpolicy.SecuritySettingRepository
	if len(securitySettingRepo) > 0 {
		settings = securitySettingRepo[0]
	}
	return &oauthDeviceService{
		assertionReplay:     assertionReplay,
		clock:               clk,
		db:                  db,
		clientRepo:          clientRepo,
		audiences:           audiences,
		deviceCodeRepo:      deviceCodeRepo,
		userRepo:            userRepo,
		userIdentityRepo:    userIdentityRepo,
		refreshTokenRepo:    refreshTokenRepo,
		authEventService:    authEventService,
		securitySettingRepo: settings,
		minter:              minter,
		mailer:              mailer,
	}
}

// Authorize implements OAuthDeviceService.
func (s *oauthDeviceService) Authorize(ctx context.Context, req OAuthDeviceAuthorizationRequestDTO, creds OAuthClientCredentials) (*OAuthDeviceAuthorizationResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_device.authorize")
	defer span.End()
	span.SetAttributes(attribute.String("oauth.client_id", creds.ClientID))

	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, oerr
	}

	if !clientHasGrant(client, GrantTypeDeviceCode) {
		span.SetStatus(codes.Error, "grant not allowed")
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for device_code grant")
	}

	if oerr := validateClientAllowedScopes(client, req.Scope); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, oerr
	}

	apiAudience, oerr := resolveRequestedAudience(ctx, s.audiences, client, req.Audience, req.Resource)
	if oerr != nil {
		span.SetStatus(codes.Error, "audience not allowed")
		return nil, oerr
	}

	rawDeviceCode, err := crypto.GenerateRandomString(deviceCodeLength)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	deviceCodeHash := crypto.HashAuthorizationCode(rawDeviceCode)

	userCode, err := generateUserCode()
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	deviceCode := &OAuthDeviceCode{
		DeviceCodeHash: deviceCodeHash,
		UserCode:       userCode,
		ClientID:       client.ClientID,
		TenantID:       client.TenantID,
		Scope:          parseScopeFields(req.Scope),
		Audience:       ptr.PtrOrNil(apiAudience),
		Status:         DeviceCodeStatusPending,
		Interval:       devicePollInterval,
		ExpiresAt:      clock.Now(s.clock).Add(deviceCodeTTL),
	}

	if _, err := s.deviceCodeRepo.Create(ctx, deviceCode); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "device code creation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// The user types this URI into a browser, so it must point at the hosted
	// identity app — not the API host, which serves no /device page. Mirrors the
	// broker's account-link lookup: a regular tenant verifies on its own
	// subdomain, the system tenant on the bare host.
	verifyTenantName := ""
	verifyTenantIsSystem := true
	var verifyTenant Tenant
	if err := s.db.Select("name", "is_system").Where("tenant_id = ?", client.TenantID).First(&verifyTenant).Error; err == nil {
		verifyTenantName = verifyTenant.Name
		verifyTenantIsSystem = verifyTenant.IsSystem
	}
	verificationURI := shared.FrontendURL(shared.FrontendSurfaceIdentity, verifyTenantName, verifyTenantIsSystem, "/device")
	verificationURIComplete := fmt.Sprintf("%s?user_code=%s", verificationURI, userCode)

	span.SetStatus(codes.Ok, "")
	return &OAuthDeviceAuthorizationResponseDTO{
		DeviceCode:              rawDeviceCode,
		UserCode:                userCode,
		VerificationURI:         verificationURI,
		VerificationURIComplete: verificationURIComplete,
		ExpiresIn:               int(deviceCodeTTL.Seconds()),
		Interval:                devicePollInterval,
	}, nil
}

// authorizeDeviceActor checks that the caller may act on this device request.
//
// The lookup was by user_code alone with no tenant check and no status guard, so
// any authenticated user in ANY tenant could approve (or re-approve a denied)
// device request and become the subject of the token issued to that client.
//
// The status guard is belt-and-braces: FindByUserCode already filters
// status='pending', but nothing in the type system says so, and a future
// caller that relaxes that filter must not silently reopen this.
func authorizeDeviceActor(record *OAuthDeviceCode, tenantID int64) *apperror.OAuthError {
	if record.TenantID != tenantID {
		// Same error as "not found" on purpose: distinguishing them turns the
		// endpoint into an oracle for live user_codes in other tenants.
		return apperror.NewOAuthInvalidGrant("invalid or expired user_code")
	}
	if record.Status != DeviceCodeStatusPending {
		return apperror.NewOAuthInvalidGrant("user_code is no longer pending")
	}
	return nil
}

// VerifyUserCode implements OAuthDeviceService.
func (s *oauthDeviceService) VerifyUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, userID int64, tenantID int64) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_device.verify_user_code")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	record, err := s.deviceCodeRepo.FindByUserCode(ctx, req.UserCode)
	if err != nil {
		span.RecordError(err)
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return apperror.NewOAuthInvalidGrant("invalid or expired user_code")
	}
	if record.IsExpired(clock.Now(s.clock)) {
		_ = s.deviceCodeRepo.UpdateStatus(ctx, record.OAuthDeviceCodeID, DeviceCodeStatusExpired, nil)
		return apperror.NewOAuthInvalidGrant("user_code has expired")
	}
	if oerr := authorizeDeviceActor(record, tenantID); oerr != nil {
		span.SetStatus(codes.Error, "device actor not authorized")
		return oerr
	}

	acr, amr := authContextFromContext(ctx)
	if err := s.deviceCodeRepo.UpdateApproval(ctx, record.OAuthDeviceCodeID, userID, acr, amr); err != nil {
		span.RecordError(err)
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			return apperror.NewOAuthInvalidGrant("user_code is no longer pending")
		}
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    record.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthConsent,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Device authorization approved"),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

// DescribeUserCode implements OAuthDeviceService.
func (s *oauthDeviceService) DescribeUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, tenantID int64) (*OAuthPendingRequestDTO, *apperror.OAuthError) {
	record, err := s.deviceCodeRepo.FindByUserCode(ctx, req.UserCode)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil || record.IsExpired(clock.Now(s.clock)) {
		return nil, apperror.NewOAuthInvalidGrant("invalid or expired user_code")
	}
	if oerr := authorizeDeviceActor(record, tenantID); oerr != nil {
		return nil, oerr
	}
	return pendingRequestDTO(record.Client, []string(record.Scope), nil, record.ExpiresAt), nil
}

// DenyUserCode implements OAuthDeviceService.
func (s *oauthDeviceService) DenyUserCode(ctx context.Context, req OAuthDeviceVerifyRequestDTO, userID int64, tenantID int64) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_device.deny_user_code")
	defer span.End()

	record, err := s.deviceCodeRepo.FindByUserCode(ctx, req.UserCode)
	if err != nil {
		span.RecordError(err)
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return apperror.NewOAuthInvalidGrant("invalid or expired user_code")
	}
	// Denial is bound like approval: an unbound deny lets anyone who guesses a
	// user_code cancel another tenant's device login.
	if oerr := authorizeDeviceActor(record, tenantID); oerr != nil {
		span.SetStatus(codes.Error, "device actor not authorized")
		return oerr
	}

	if err := s.deviceCodeRepo.UpdateStatus(ctx, record.OAuthDeviceCodeID, DeviceCodeStatusDenied, nil); err != nil {
		span.RecordError(err)
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			return apperror.NewOAuthInvalidGrant("user_code is no longer pending")
		}
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    record.TenantID,
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthConsentDeny,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultFailure,
		Description: ptr.Ptr("Device authorization denied by user"),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

// ExchangeToken implements OAuthDeviceService (device polling flow).
func (s *oauthDeviceService) ExchangeToken(ctx context.Context, req OAuthDeviceTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_device.exchange_token")
	defer span.End()
	span.SetAttributes(attribute.String("oauth.client_id", creds.ClientID))

	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, oerr
	}

	deviceCodeHash := crypto.HashAuthorizationCode(req.DeviceCode)
	record, err := s.deviceCodeRepo.FindByDeviceCodeHash(ctx, deviceCodeHash)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return nil, apperror.NewOAuthInvalidGrant("device_code not found")
	}

	// Ensure the device_code belongs to the requesting client.
	if record.ClientID != client.ClientID {
		return nil, apperror.NewOAuthInvalidGrant("device_code does not belong to this client")
	}

	if record.IsExpired(clock.Now(s.clock)) || record.Status == DeviceCodeStatusExpired {
		return nil, &apperror.OAuthError{
			Code:        "expired_token",
			Description: "the device_code has expired; restart the device authorization flow",
			StatusCode:  400,
		}
	}

	// Enforce slow-down: if the client is polling too quickly, return slow_down.
	if record.LastPollAt != nil && clock.Now(s.clock).Sub(*record.LastPollAt) < time.Duration(record.Interval)*time.Second {
		_ = s.deviceCodeRepo.UpdateLastPollAt(ctx, record.OAuthDeviceCodeID)
		return nil, &apperror.OAuthError{
			Code:        "slow_down",
			Description: "polling too frequently; increase interval by 5 seconds",
			StatusCode:  400,
		}
	}
	_ = s.deviceCodeRepo.UpdateLastPollAt(ctx, record.OAuthDeviceCodeID)

	switch record.Status {
	case DeviceCodeStatusPending:
		return nil, &apperror.OAuthError{
			Code:        "authorization_pending",
			Description: "the user has not yet approved the request",
			StatusCode:  400,
		}
	case DeviceCodeStatusDenied:
		// A token-endpoint error is 400 (RFC 8628 §3.5, RFC 6749 §5.2), not the 403 of NewOAuthAccessDenied.
		return nil, &apperror.OAuthError{Code: errCodeAccessDenied, Description: "the user denied the device authorization request", StatusCode: 400}
	case DeviceCodeStatusApproved:
		// Atomically transition approved → consumed before issuing tokens.
		// A concurrent poll that already consumed this code will find 0 rows
		// affected and receive a Conflict error here.
		if err := s.deviceCodeRepo.ConsumeApproved(ctx, record.OAuthDeviceCodeID); err != nil {
			span.RecordError(err)
			return nil, apperror.NewOAuthInvalidGrant("device code already redeemed")
		}
	default:
		return nil, apperror.NewOAuthInvalidGrant("device code has already been used")
	}

	if record.UserID == nil {
		return nil, apperror.NewOAuthServerError("approved device code has no associated user")
	}

	user, err := s.userRepo.FindByID(ctx, *record.UserID)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if !userMayGetTokens(user) {
		return nil, apperror.NewOAuthInvalidGrant("the user account is not active")
	}

	sub, err := resolveUserSub(ctx, s.userIdentityRepo, user.UserID, record.ClientID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthInvalidGrant("the user has no identity reachable by this client")
	}

	// RFC 8628: the user approves on a second device, so the token goes to a
	// consumption device that was never in a browser session: sub_type device
	// stops session validation reading the missing `sid` as an unbound token.
	// aud = the API verified at initiation, else the client (ARC-022).
	acr, amr := persistedAuthContext(record.AuthACR, record.AuthAMR)
	result, oerr := issueSessionlessUserTokens(ctx, s.audiences, s.refreshTokenRepo, s.securitySettingRepo, s.minter, sub, user, client,
		strings.Join([]string(record.Scope), " "), &sessionlessGrant{SubjectType: subjectTypeDevice, ACR: acr, AMR: amr}, ptr.Deref(record.Audience))
	if oerr != nil {
		return nil, oerr
	}

	_ = s.sendDeviceApprovalEmail(ctx, user, record.Client)

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    record.TenantID,
		ActorUserID: record.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Device code token issued"),
	})

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────────────────────

// generateUserCode returns an 8-character uppercase alphanumeric code in the
// format XXXX-XXXX for easy human entry.
func generateUserCode() (string, error) {
	const charset = "BCDFGHJKLMNPQRSTVWXYZ23456789"
	result := make([]byte, userCodeLength+1) // +1 for separator
	raw, err := crypto.GenerateRandomString(16)
	if err != nil {
		return "", err
	}
	for i := 0; i < userCodeLength+1; i++ {
		if i == 4 {
			result[i] = '-'
			continue
		}
		idx := i
		if i > 4 {
			idx--
		}
		result[i] = charset[int(raw[idx])%len(charset)]
	}
	return string(result), nil
}

func authContextFromContext(ctx context.Context) (string, []string) {
	claims := middleware.JWTClaimsFromContext(ctx)
	if claims == nil {
		return jwt.ACRLevel1, []string{jwt.AMRPassword}
	}
	acr := claims.ACR
	if acr == "" {
		acr = jwt.ACRLevel1
	}
	amr := claims.AMR
	if len(amr) == 0 {
		amr = []string{jwt.AMRPassword}
	}
	return acr, amr
}

func persistedAuthContext(acr string, raw []byte) (string, []string) {
	if acr == "" {
		acr = jwt.ACRLevel1
	}
	var amr []string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &amr)
	}
	if len(amr) == 0 {
		amr = []string{jwt.AMRPassword}
	}
	return acr, amr
}

func (s *oauthDeviceService) sendDeviceApprovalEmail(ctx context.Context, user *User, client *Client) error {
	if user.Email == "" {
		return nil
	}
	clientName := "an application"
	if client != nil {
		clientName = client.DisplayName
	}

	var tenantID int64
	if client != nil {
		tenantID = client.TenantID
	}

	data := struct {
		ClientName string
		LogoURL    string
	}{
		ClientName: clientName,
		LogoURL:    email.GetLogoURL(ctx, s.mailer, tenantID),
	}
	rendered, err := email.RenderTemplate(ctx, s.mailer, "user:device:approved", tenantID, data)
	if err != nil {
		return fmt.Errorf("failed to render device approval email template: %w", err)
	}
	return email.SendEmail(ctx, s.mailer, email.SendEmailParams{
		// Without this the provider lookup runs with tenant 0, misses, and silently
		// falls back to the SYSTEM tenant's SMTP config — so a tenant's mail would go
		// out through another tenant's server and From address.
		TenantID:  tenantID,
		To:        user.Email,
		Subject:   rendered.Subject,
		BodyHTML:  rendered.BodyHTML,
		BodyPlain: rendered.BodyPlain,
	})
}
