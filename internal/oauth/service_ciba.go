package oauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

const (
	cibaRequestTTL    = 5 * time.Minute
	cibaRequestLength = 32
	cibaInterval      = 5 // seconds
	// cibaMaxUnanswered is how many requests one person may have been sent, and
	// not approved, within cibaRequestTTL: a stream of approval mails is how
	// somebody is worn down until they approve one.
	cibaMaxUnanswered = 3
)

// OAuthCIBAService handles Client-Initiated Backchannel Authentication (CIBA).
type OAuthCIBAService interface {
	// Initiate processes a backchannel authentication request, issues an auth_req_id,
	// and triggers an out-of-band push/notification to the user.
	Initiate(ctx context.Context, req OAuthCIBARequestDTO, creds OAuthClientCredentials) (*OAuthCIBAResponseDTO, *apperror.OAuthError)

	// ApproveRequest marks a CIBA request as approved by the user.
	//
	// userID/tenantID identify the CALLER. The request may only be approved by the
	// user the login_hint resolved to, in that user's own tenant — see
	// authorizeCIBAActor.
	ApproveRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) *apperror.OAuthError

	// DenyRequest marks a CIBA request as denied by the user. Bound to the caller
	// exactly as ApproveRequest is.
	DenyRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) *apperror.OAuthError

	// DescribeRequest shows the user the pending request they are asked to
	// approve, with the binding message from the server's record, never from
	// the URL (UIX-108). Bound to the caller exactly as ApproveRequest is.
	DescribeRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) (*OAuthPendingRequestDTO, *apperror.OAuthError)

	// ExchangeToken polls for a token using an auth_req_id.
	ExchangeToken(ctx context.Context, req OAuthCIBATokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError)
}

type oauthCIBAService struct {
	assertionReplay *ClientAssertionReplay // nil → every client assertion is refused
	clock           clock.Clock
	db              *gorm.DB
	clientRepo      ClientRepository
	// audiences is the client domain's API-audience rule (client_apis).
	audiences           TokenAudiences
	cibaRepo            OAuthCIBARequestRepository
	userRepo            UserRepository
	userIdentityRepo    UserIdentityRepository
	refreshTokenRepo    OAuthRefreshTokenRepository // nil → no refresh token for offline_access
	authEventService    authevent.AuthEventService
	securitySettingRepo secpolicy.SecuritySettingRepository
	minter              AccessTokenMinter
	mailer              *email.Mailer // nil → templates read from the database every time
}

// NewOAuthCIBAService creates a new OAuthCIBAService.
func NewOAuthCIBAService(
	db *gorm.DB,
	clk clock.Clock,
	clientRepo ClientRepository,
	audiences TokenAudiences,
	cibaRepo OAuthCIBARequestRepository,
	userRepo UserRepository,
	userIdentityRepo UserIdentityRepository,
	refreshTokenRepo OAuthRefreshTokenRepository,
	authEventService authevent.AuthEventService,
	minter AccessTokenMinter,
	assertionReplay *ClientAssertionReplay,
	mailer *email.Mailer,
	securitySettingRepo ...secpolicy.SecuritySettingRepository,
) OAuthCIBAService {
	var settings secpolicy.SecuritySettingRepository
	if len(securitySettingRepo) > 0 {
		settings = securitySettingRepo[0]
	}
	return &oauthCIBAService{
		assertionReplay:     assertionReplay,
		clock:               clk,
		db:                  db,
		clientRepo:          clientRepo,
		audiences:           audiences,
		cibaRepo:            cibaRepo,
		userRepo:            userRepo,
		userIdentityRepo:    userIdentityRepo,
		refreshTokenRepo:    refreshTokenRepo,
		authEventService:    authEventService,
		securitySettingRepo: settings,
		minter:              minter,
		mailer:              mailer,
	}
}

func tooManyCIBARequests() *apperror.OAuthError {
	return &apperror.OAuthError{Code: "temporarily_unavailable", Description: "too many unanswered requests for this user; retry later", StatusCode: http.StatusTooManyRequests}
}

// initiatePreflight authenticates the client and checks it may start a CIBA
// request — it holds the grant, can authenticate (a public client may not, so
// its public client_id cannot be used to mail users), its scopes are allowed
// and the requested audience resolves. It returns the client and the resolved
// API audience.
func (s *oauthCIBAService) initiatePreflight(ctx context.Context, span oteltrace.Span, req OAuthCIBARequestDTO, creds OAuthClientCredentials) (*Client, string, *apperror.OAuthError) {
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, "", oerr
	}
	if !clientHasGrant(client, GrantTypeCIBA) {
		span.SetStatus(codes.Error, "grant not allowed")
		return nil, "", apperror.NewOAuthUnauthorizedClient("client is not authorized for urn:openid:params:grant-type:ciba")
	}
	// Refused here too, for a client saved before the registry refused it.
	if client.TokenEndpointAuthMethod == TokenAuthMethodNone {
		span.SetStatus(codes.Error, "public client")
		return nil, "", apperror.NewOAuthUnauthorizedClient("a client that does not authenticate cannot start a backchannel request")
	}
	if oerr := validateClientAllowedScopes(client, req.Scope); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, "", oerr
	}
	apiAudience, oerr := resolveRequestedAudience(ctx, s.audiences, client, req.Audience, req.Resource)
	if oerr != nil {
		span.SetStatus(codes.Error, "audience not allowed")
		return nil, "", oerr
	}
	return client, apiAudience, nil
}

// Initiate implements OAuthCIBAService.
func (s *oauthCIBAService) Initiate(ctx context.Context, req OAuthCIBARequestDTO, creds OAuthClientCredentials) (*OAuthCIBAResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_ciba.initiate")
	defer span.End()
	span.SetAttributes(attribute.String("oauth.client_id", creds.ClientID))

	client, apiAudience, oerr := s.initiatePreflight(ctx, span, req, creds)
	if oerr != nil {
		return nil, oerr
	}

	// Resolve the user from login_hint (email or phone).
	if req.LoginHint == "" {
		return nil, apperror.NewOAuthInvalidRequest("login_hint is required")
	}

	user, err := s.userRepo.FindByEmailAndTenantID(ctx, req.LoginHint, client.TenantID)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if user == nil || !userMayGetTokens(user) {
		// CIBA Core 1.0 §13: the hint does not identify an end-user.
		return nil, &apperror.OAuthError{Code: "unknown_user_id", Description: "no user found for the provided login_hint", StatusCode: http.StatusBadRequest}
	}

	// One request at a time per person, so a burst cannot pass the count.
	release, err := security.BeginAttempt(ctx, fmt.Sprintf("ciba:%d", user.UserID), 1)
	if err != nil {
		return nil, tooManyCIBARequests()
	}
	defer release()
	unanswered, err := s.cibaRepo.CountUnanswered(ctx, client.TenantID, user.UserID, clock.Now(s.clock).Add(-cibaRequestTTL))
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if unanswered >= cibaMaxUnanswered {
		span.SetStatus(codes.Error, "too many unanswered requests")
		return nil, tooManyCIBARequests()
	}

	rawAuthReqID, err := crypto.GenerateRandomString(cibaRequestLength)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	authReqIDHash := crypto.HashAuthorizationCode(rawAuthReqID)

	cibaReq := &OAuthCIBARequest{
		AuthReqIDHash: authReqIDHash,
		ClientID:      client.ClientID,
		TenantID:      client.TenantID,
		UserID:        &user.UserID,
		Scope:         parseScopeFields(req.Scope),
		Audience:      ptr.PtrOrNil(apiAudience),
		Status:        CIBAStatusPending,
		Interval:      cibaInterval,
		ExpiresAt:     clock.Now(s.clock).Add(cibaRequestTTL),
	}
	if req.BindingMessage != "" {
		cibaReq.BindingMessage = &req.BindingMessage
	}

	if _, err := s.cibaRepo.Create(ctx, cibaReq); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "ciba request creation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// The email is the only way the person hears of the request.
	if err := s.sendCIBANotificationEmail(ctx, user, client, req.BindingMessage, rawAuthReqID); err != nil {
		slog.WarnContext(ctx, "ciba: approval email not sent", "client_id", client.ClientID, "error", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		ActorUserID: &user.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthAuthorize,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("CIBA authentication initiated"),
	})

	span.SetAttributes(attribute.Int64("user.id", user.UserID))
	span.SetStatus(codes.Ok, "")
	return &OAuthCIBAResponseDTO{
		AuthReqID: rawAuthReqID,
		ExpiresIn: int(cibaRequestTTL.Seconds()),
		Interval:  cibaInterval,
	}, nil
}

// authorizeCIBAActor checks that the caller is the user this CIBA request was
// created for, in that user's own tenant, and that the request is still pending.
//
// Approval used to look the request up by auth_req_id alone and then OVERWRITE
// user_id with whoever called the endpoint, with no tenant check and no status
// guard. Any authenticated principal that got hold of an auth_req_id — it is
// handed to the client in the clear at initiation — became the subject of the
// token, and a denied request could be re-approved.
//
// A nil record.UserID fails closed: a request with no resolved user cannot be
// approved by anyone.
func authorizeCIBAActor(record *OAuthCIBARequest, userID, tenantID int64) *apperror.OAuthError {
	if record.TenantID != tenantID || record.UserID == nil || *record.UserID != userID {
		// Deliberately the same error the "no such request" branch returns: telling
		// the caller that a request exists but belongs to someone else turns this
		// endpoint into an auth_req_id oracle.
		return apperror.NewOAuthInvalidGrant("auth_req_id not found")
	}
	if record.Status != CIBAStatusPending {
		return apperror.NewOAuthInvalidGrant("auth_req_id is no longer pending")
	}
	return nil
}

// DescribeRequest implements OAuthCIBAService.
func (s *oauthCIBAService) DescribeRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) (*OAuthPendingRequestDTO, *apperror.OAuthError) {
	record, err := s.cibaRepo.FindByAuthReqIDHash(ctx, crypto.HashAuthorizationCode(authReqID))
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil || clock.Now(s.clock).After(record.ExpiresAt) {
		return nil, apperror.NewOAuthInvalidGrant("auth_req_id not found")
	}
	if oerr := authorizeCIBAActor(record, userID, tenantID); oerr != nil {
		return nil, oerr
	}
	return pendingRequestDTO(record.Client, []string(record.Scope), record.BindingMessage, record.ExpiresAt), nil
}

// ApproveRequest implements OAuthCIBAService.
func (s *oauthCIBAService) ApproveRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_ciba.approve_request")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	hash := crypto.HashAuthorizationCode(authReqID)
	record, err := s.cibaRepo.FindByAuthReqIDHash(ctx, hash)
	if err != nil {
		span.RecordError(err)
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return apperror.NewOAuthInvalidGrant("auth_req_id not found")
	}
	if record.IsExpired(clock.Now(s.clock)) {
		_ = s.cibaRepo.UpdateStatus(ctx, record.OAuthCIBARRequestID, CIBAStatusExpired)
		return apperror.NewOAuthInvalidGrant("auth_req_id has expired")
	}
	if oerr := authorizeCIBAActor(record, userID, tenantID); oerr != nil {
		span.SetStatus(codes.Error, "ciba actor not authorized")
		return oerr
	}

	acr, amr := authContextFromContext(ctx)
	if err := s.cibaRepo.UpdateApprovalContext(ctx, record.OAuthCIBARRequestID, userID, acr, amr); err != nil {
		span.RecordError(err)
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			return apperror.NewOAuthInvalidGrant("auth_req_id is no longer pending")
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
		Description: ptr.Ptr("CIBA request approved"),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

// DenyRequest implements OAuthCIBAService.
func (s *oauthCIBAService) DenyRequest(ctx context.Context, authReqID string, userID int64, tenantID int64) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_ciba.deny_request")
	defer span.End()

	hash := crypto.HashAuthorizationCode(authReqID)
	record, err := s.cibaRepo.FindByAuthReqIDHash(ctx, hash)
	if err != nil {
		span.RecordError(err)
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return apperror.NewOAuthInvalidGrant("auth_req_id not found")
	}
	// Denial is bound to the same actor as approval: an unbound deny lets anyone
	// holding an auth_req_id cancel another user's pending login.
	if oerr := authorizeCIBAActor(record, userID, tenantID); oerr != nil {
		span.SetStatus(codes.Error, "ciba actor not authorized")
		return oerr
	}

	if err := s.cibaRepo.UpdateStatus(ctx, record.OAuthCIBARRequestID, CIBAStatusDenied); err != nil {
		span.RecordError(err)
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			return apperror.NewOAuthInvalidGrant("auth_req_id is no longer pending")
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
		Description: ptr.Ptr("CIBA request denied by user"),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

// ExchangeToken implements OAuthCIBAService (poll mode).
func (s *oauthCIBAService) ExchangeToken(ctx context.Context, req OAuthCIBATokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_ciba.exchange_token")
	defer span.End()
	span.SetAttributes(attribute.String("oauth.client_id", creds.ClientID))

	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, oerr
	}

	hash := crypto.HashAuthorizationCode(req.AuthReqID)
	record, err := s.cibaRepo.FindByAuthReqIDHash(ctx, hash)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if record == nil {
		return nil, apperror.NewOAuthInvalidGrant("auth_req_id not found")
	}

	if record.ClientID != client.ClientID {
		return nil, apperror.NewOAuthInvalidGrant("auth_req_id does not belong to this client")
	}

	if record.IsExpired(clock.Now(s.clock)) || record.Status == CIBAStatusExpired {
		return nil, &apperror.OAuthError{
			Code:        "expired_token",
			Description: "the auth_req_id has expired; restart the CIBA flow",
			StatusCode:  400,
		}
	}

	// Enforce slow-down on polling interval.
	if record.LastPollAt != nil && clock.Now(s.clock).Sub(*record.LastPollAt) < time.Duration(record.Interval)*time.Second {
		_ = s.cibaRepo.UpdateLastPollAt(ctx, record.OAuthCIBARRequestID)
		return nil, &apperror.OAuthError{
			Code:        "slow_down",
			Description: "polling too frequently; increase interval by 5 seconds",
			StatusCode:  400,
		}
	}
	_ = s.cibaRepo.UpdateLastPollAt(ctx, record.OAuthCIBARRequestID)

	switch record.Status {
	case CIBAStatusPending:
		return nil, &apperror.OAuthError{
			Code:        "authorization_pending",
			Description: "the user has not yet approved the request",
			StatusCode:  400,
		}
	case CIBAStatusDenied:
		// A token-endpoint error is 400 (CIBA Core §11, RFC 6749 §5.2), not the 403 of NewOAuthAccessDenied.
		return nil, &apperror.OAuthError{Code: errCodeAccessDenied, Description: "the user denied the CIBA request", StatusCode: 400}
	case CIBAStatusApproved:
		// An auth_req_id is single-use (CIBA Core §10.2). Without this the same
		// auth_req_id minted a fresh access token on every poll, for as long as the
		// record survived — the device flow already closes this with
		// ConsumeApproved. The transition is atomic, so a concurrent poll that lost
		// the race gets an error instead of a second token.
		if err := s.cibaRepo.ConsumeApproved(ctx, record.OAuthCIBARRequestID); err != nil {
			span.RecordError(err)
			return nil, apperror.NewOAuthInvalidGrant("auth_req_id has already been redeemed")
		}
	default:
		return nil, apperror.NewOAuthInvalidGrant("auth_req_id has already been used")
	}

	if record.UserID == nil {
		return nil, apperror.NewOAuthServerError("approved CIBA request has no associated user")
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

	// The user consents out of band, so the token has no browser session behind
	// it: sub_type ciba, as for the device grant. aud = the API verified at
	// initiation, else the client (ARC-022).
	acr, amr := persistedAuthContext(record.AuthACR, record.AuthAMR)
	result, oerr := issueSessionlessUserTokens(ctx, s.audiences, s.refreshTokenRepo, s.securitySettingRepo, s.minter, sub, user, client,
		strings.Join([]string(record.Scope), " "), &sessionlessGrant{SubjectType: subjectTypeCIBA, ACR: acr, AMR: amr}, ptr.Deref(record.Audience))
	if oerr != nil {
		return nil, oerr
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    record.TenantID,
		ActorUserID: record.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("CIBA token issued"),
	})

	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *oauthCIBAService) sendCIBANotificationEmail(ctx context.Context, user *User, client *Client, bindingMessage, authReqID string) error {
	if user.Email == "" {
		return nil
	}
	tenantID := client.TenantID
	// A tenant answers on its own subdomain, the system tenant on the bare host.
	tenantName, isSystem := "", true
	if client.Tenant != nil {
		tenantName, isSystem = client.Tenant.Name, client.Tenant.IsSystem
	}
	approveURL := shared.FrontendURL(shared.FrontendSurfaceIdentity, tenantName, isSystem, "/ciba") +
		"?" + url.Values{"auth_req_id": {authReqID}}.Encode()

	data := struct {
		ClientName     string
		BindingMessage string
		ApproveURL     string
		LogoURL        string
	}{
		ClientName:     client.DisplayName,
		BindingMessage: bindingMessage,
		ApproveURL:     approveURL,
		LogoURL:        email.GetLogoURL(ctx, s.mailer, tenantID),
	}
	rendered, err := email.RenderTemplate(ctx, s.mailer, "user:ciba:notification", tenantID, data)
	if err != nil {
		return fmt.Errorf("failed to render ciba notification email template: %w", err)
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
