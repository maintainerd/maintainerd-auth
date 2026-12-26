package oauth

import (
	"context"
	"net/url"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

var oauthSessionValidateTokenWithContext = jwt.ValidateTokenWithContext

// An expired but authentic id_token_hint still names the session to end
// (OAU-007).
var oauthSessionValidateIDTokenHint = jwt.ValidateIDTokenHint

// validateLogoutTokenShape applies OIDC Back-Channel Logout 1.0 §2.6 to an
// already signature-verified logout token.
//
// Signature verification alone does not distinguish a logout token from any
// other token this server signs — all of them use one process-wide key — so the
// shape rules below are what make "this is a logout instruction" checkable:
//
//	§2.4/§2.6 point 4: a sub, a sid, or both.
//	§2.4/§2.6 point 5: an `events` claim carrying the backchannel-logout member.
//	§2.4/§2.6 point 6: NO `nonce` — a nonce is what marks an ID token, and
//	                   forbidding it is precisely how the spec stops an ID token
//	                   being replayed here.
//	§2.6 point 7:      a jti, used exactly once.
func validateLogoutTokenShape(ctx context.Context, replay *logoutTokenReplay, claims jwtlib.MapClaims) *apperror.OAuthError {
	sub, _ := claims["sub"].(string)
	sid, _ := claims["sid"].(string)
	if sub == "" && sid == "" {
		return apperror.NewOAuthInvalidRequest("logout_token must contain a sub or a sid claim")
	}
	// This server can only act on a token whose subject it can resolve.
	if sub == "" {
		return apperror.NewOAuthInvalidRequest("logout_token is missing the sub claim")
	}

	if _, present := claims["nonce"]; present {
		return apperror.NewOAuthInvalidRequest("logout_token must not contain a nonce claim")
	}

	events, ok := claims["events"].(map[string]any)
	if !ok {
		return apperror.NewOAuthInvalidRequest("logout_token is missing the events claim")
	}
	if _, ok := events[jwt.BackchannelLogoutEventURI]; !ok {
		return apperror.NewOAuthInvalidRequest("logout_token events claim does not declare a back-channel logout")
	}

	jti, _ := claims["jti"].(string)
	if jti == "" {
		return apperror.NewOAuthInvalidRequest("logout_token is missing the jti claim")
	}
	if !replay.remember(ctx, jti) {
		return apperror.NewOAuthInvalidRequest("logout_token has already been used")
	}

	return nil
}

// logoutTokenReplay makes a logout token's `jti` single-use. OIDC Back-Channel
// Logout 1.0 §2.6 point 7 requires it: without replay protection a captured
// logout token keeps terminating the user's sessions forever, which is a
// denial-of-service against that account.
//
// The in-process guard cannot deliver that across replicas: the same token
// replayed against a different instance sees an empty map and is accepted. Redis
// is already the shared JTI denylist for access-token revocation, so the
// composition root passes it to NewOAuthSessionService; a nil store falls back to
// the in-process guard.
type logoutTokenReplay struct {
	store cache.JTIDenylister
	local *clientAssertionReplayGuard
}

func newLogoutTokenReplay(store cache.JTIDenylister) *logoutTokenReplay {
	return &logoutTokenReplay{store: store, local: &clientAssertionReplayGuard{seen: map[string]time.Time{}}}
}

// remember records a logout token's jti and reports whether it was previously
// unseen. Fails CLOSED on a store error, so an unreachable Redis does not turn
// single-use into unlimited-use for a token that ends sessions, and when no
// replay check was wired at all.
func (r *logoutTokenReplay) remember(ctx context.Context, jti string) bool {
	if r == nil || jti == "" {
		return false
	}
	if r.store == nil {
		now := time.Now()
		return r.local.remember(jti, now, now.Add(assertionMaxAge))
	}
	key := "logout_token:" + jti
	seen, err := r.store.IsJTIDenied(ctx, key)
	if err != nil || seen {
		return false
	}
	return r.store.DenyJTI(ctx, key, logoutTokenReplayTTL) == nil
}

// logoutTokenReplayTTL bounds how long a spent jti is remembered. It only has to
// outlive the token itself, which is short-lived by construction.
const logoutTokenReplayTTL = 15 * time.Minute

// OAuthSessionService handles RP-Initiated Logout (OIDC Session Mgmt 1.0) and
// OIDC Back-Channel Logout 1.0.
type OAuthSessionService interface {
	// EndSession processes a GET /oauth/end_session request. Revokes the user's
	// refresh tokens and returns the post-logout redirect URI (if registered).
	EndSession(ctx context.Context, req OAuthEndSessionRequestDTO) (string, *apperror.OAuthError)

	// FrontchannelLogoutURIs returns, before the session ends, the front-channel
	// logout URIs (with iss and sid) of the relying parties the session named by
	// the id_token_hint authenticated to (OIDC Front-Channel Logout 1.0).
	FrontchannelLogoutURIs(ctx context.Context, req OAuthEndSessionRequestDTO) []string

	// BackchannelLogout processes a POST /oauth/logout/backchannel request.
	// Validates the logout_token JWT and revokes all sessions for the identified
	// user/client combination.
	BackchannelLogout(ctx context.Context, req OAuthBackchannelLogoutRequestDTO) *apperror.OAuthError
}

type oauthSessionService struct {
	db               *gorm.DB
	clientRepo       ClientRepository
	userRepo         UserRepository
	refreshTokenRepo OAuthRefreshTokenRepository
	authEventService authevent.AuthEventService
	// sessions ends the user's browser sessions (authn); nil ends none.
	sessions SessionEnder
	// replay makes a logout token's jti single-use; nil refuses every token.
	replay *logoutTokenReplay
	// tenants resolves the request host's tenant; nil leaves the host unbound.
	tenants TenantResolver
}

// OAuthSessionServiceDeps are the session service's collaborators.
type OAuthSessionServiceDeps struct {
	DB               *gorm.DB
	ClientRepo       ClientRepository
	UserRepo         UserRepository
	RefreshTokenRepo OAuthRefreshTokenRepository
	AuthEventService authevent.AuthEventService
	// ReplayStore makes a logout token's jti single-use.
	ReplayStore cache.JTIDenylister
	Sessions    SessionEnder
	// Tenants binds a logout to the tenant of the request's host (MTN-023).
	Tenants TenantResolver
}

// NewOAuthSessionService creates a new OAuthSessionService.
func NewOAuthSessionService(deps OAuthSessionServiceDeps) OAuthSessionService {
	return &oauthSessionService{
		replay:           newLogoutTokenReplay(deps.ReplayStore),
		db:               deps.DB,
		clientRepo:       deps.ClientRepo,
		userRepo:         deps.UserRepo,
		refreshTokenRepo: deps.RefreshTokenRepo,
		authEventService: deps.AuthEventService,
		sessions:         deps.Sessions,
		tenants:          deps.Tenants,
	}
}

// EndSession implements OAuthSessionService.
func (s *oauthSessionService) EndSession(ctx context.Context, req OAuthEndSessionRequestDTO) (string, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_session.end_session")
	defer span.End()

	var userID *int64
	var tenantID int64

	// If an id_token_hint was provided, identify the user from it.
	if req.IDTokenHint != "" {
		claims, err := oauthSessionValidateIDTokenHint(ctx, req.IDTokenHint)
		// Only an ID token names the session to end. An access token is a
		// credential clients and APIs hold for the user, and must not log them
		// out (OAU-007). A hint that is not a valid ID token from this OP is
		// refused: the hosted login signs out without asking when a hint is
		// present, so ignoring a bad one let any page log a browser out
		// (RP-Initiated Logout 1.0 §2 requires asking the user then).
		if err != nil || claims["token_type"] != jwt.TokenTypeID {
			return "", apperror.NewOAuthInvalidRequest("id_token_hint is not a valid ID token issued by this server")
		}
		// The hint names its client (the ID token's aud). client_id may be
		// omitted; if given it must be that client (RP-Initiated Logout §2).
		hintClient := idTokenAudience(claims)
		if req.ClientID != "" && hintClient != "" && req.ClientID != hintClient {
			return "", apperror.NewOAuthInvalidRequest("client_id does not match the id_token_hint audience")
		}
		hintInTenant := s.clientInRequestTenant(ctx, hintClient)
		if !hintInTenant {
			// A hint issued for another tenant names that tenant's session only:
			// on this host it is no hint at all, so nothing is ended and its
			// client cannot authorise the redirect either (MTN-023).
			req.ClientID = ""
		} else if req.ClientID == "" {
			req.ClientID = hintClient
		}
		if sub, ok := claims["sub"].(string); ok && sub != "" && hintInTenant {
			user, err := s.userRepo.FindBySubAndClientID(ctx, sub, req.ClientID)
			if err != nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, "user lookup failed")
				return "", apperror.NewOAuthServerError("an unexpected error occurred")
			}
			if user != nil {
				userID, tenantID = &user.UserID, user.TenantID
				sid, _ := claims["sid"].(string)
				// Terminating the SESSION is what makes this a logout. Revoking
				// refresh tokens alone left the user_sessions row live, so the very
				// next /oauth/authorize saw a valid session and issued a fresh code
				// with no re-authentication — the browser was never logged out.
				if err := s.terminateSessions(ctx, user.UserID, sid); err != nil {
					span.RecordError(err)
					span.SetStatus(codes.Error, "session termination failed")
					return "", apperror.NewOAuthServerError("an unexpected error occurred")
				}
			}
		}
	}

	if userID != nil {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: userID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategorySession,
			EventType:   authevent.AuthEventTypeSessionExpired,
			Severity:    authevent.AuthEventSeverityInfo,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("RP-initiated logout"),
		})
		span.SetAttributes(attribute.Int64("user.id", *userID))
	}

	// Build the post-logout redirect URI if provided and validated.
	postLogoutRedirectURI := ""
	if req.PostLogoutRedirectURI != "" {
		if _, err := url.ParseRequestURI(req.PostLogoutRedirectURI); err == nil {
			if err := security.ValidateRedirectURI(req.PostLogoutRedirectURI); err == nil {
				if s.clientInRequestTenant(ctx, req.ClientID) && s.validateClientPostLogoutRedirect(req.ClientID, req.PostLogoutRedirectURI) {
					postLogoutRedirectURI = appendLogoutState(req.PostLogoutRedirectURI, req.State)
				}
			}
		}
	}

	span.SetStatus(codes.Ok, "")
	return postLogoutRedirectURI, nil
}

// BackchannelLogout implements OAuthSessionService.
func (s *oauthSessionService) BackchannelLogout(ctx context.Context, req OAuthBackchannelLogoutRequestDTO) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_session.backchannel_logout")
	defer span.End()

	// Validate the logout token as a JWT.
	claims, err := oauthSessionValidateTokenWithContext(ctx, req.LogoutToken)
	if err != nil {
		span.SetStatus(codes.Error, "invalid logout token")
		return apperror.NewOAuthInvalidRequest("logout_token is invalid or expired")
	}

	// OIDC Back-Channel Logout 1.0 §2.6. The endpoint is unauthenticated, so this
	// validation IS the authentication: without it any JWT this server signed that
	// merely carried a `sub` — including an ID token every relying party is handed
	// by design — revoked all of that user's refresh tokens across every client.
	if oerr := validateLogoutTokenShape(ctx, s.replay, claims); oerr != nil {
		span.SetStatus(codes.Error, "logout token failed §2.6 validation")
		return oerr
	}

	sub, _ := claims["sub"].(string)
	sid, _ := claims["sid"].(string)

	// Resolve the client from the aud claim.
	clientID := ""
	if aud, ok := claims["client_id"].(string); ok {
		clientID = aud
	}

	// Locate the user and revoke their refresh tokens.
	user, err := s.userRepo.FindBySubAndClientID(ctx, sub, clientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user lookup failed")
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}

	if user != nil {
		if err := s.terminateSessions(ctx, user.UserID, sid); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "session termination failed")
			return apperror.NewOAuthServerError("an unexpected error occurred")
		}

		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    user.TenantID,
			ActorUserID: &user.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategorySession,
			EventType:   authevent.AuthEventTypeSessionExpired,
			Severity:    authevent.AuthEventSeverityInfo,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("Backchannel logout processed"),
		})

		span.SetAttributes(attribute.Int64("user.id", user.UserID))
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *oauthSessionService) validateClientPostLogoutRedirect(clientID string, redirectURI string) bool {
	if clientID == "" {
		return false
	}
	var client Client
	err := s.db.
		Preload("ClientURIs").
		Where("identifier = ? AND status = ?", clientID, shared.StatusActive).
		First(&client).Error
	if err != nil || client.ClientURIs == nil {
		return false
	}
	for _, uri := range *client.ClientURIs {
		// The type filter is the point: client_uris holds five distinct kinds
		// (redirect_uri, origin_uri, logout_uri, login_uri, cors_origin_uri) and the
		// match used to ignore it, so a cors_origin_uri registered purely so a
		// browser could call the API became a valid place to land a user after
		// logout. Only logout_uri is registered as a post-logout landing page —
		// compare client.redirectMatches, which applies the same rule to
		// redirect_uri.
		if uri.Type == shared.ClientURITypeLogout && uri.URI == redirectURI {
			return true
		}
	}
	return false
}

// clientInRequestTenant reports whether clientID belongs to the tenant of the
// request's host. A host that is not bound to a tenant (unrecognised, or no
// resolver) adds no binding, as in /oauth/authorize; when it is bound, a client
// that is empty, unknown or another tenant's is outside it (MTN-023).
func (s *oauthSessionService) clientInRequestTenant(ctx context.Context, clientID string) bool {
	requestTenantID, bound := resolveRequestTenantID(ctx, s.tenants)
	if !bound {
		return true
	}
	if clientID == "" || s.clientRepo == nil {
		return false
	}
	client, err := s.clientRepo.FindByIdentifier(ctx, clientID)
	return err == nil && client != nil && client.TenantID == requestTenantID
}

// terminateSessions marks the user's browser session(s) revoked, through
// authn, which owns user_sessions. Logout is the one place the OAuth layer has
// to: the whole point of RP-initiated and back-channel logout is to end the
// session, and everything downstream — session middleware's ValidateAndTouch,
// and the authorize endpoint's "already signed in" path — keys off revoked_at.
//
// When sid names a session, only that session ends; a user's other browsers and
// devices are untouched. With no usable sid, every live session for the user is
// ended, because an unscoped logout that ends nothing is worse than one that
// ends too much. The refresh tokens follow the same scope.
//
// A failure is returned: the browser is still signed in, and a page that says
// "signed out" on a shared computer would be a lie (OAU-046).
func (s *oauthSessionService) terminateSessions(ctx context.Context, userID int64, sid string) error {
	var only *uuid.UUID
	if sessionUUID, err := uuid.Parse(sid); err == nil {
		only = &sessionUUID
	}
	if s.sessions != nil {
		if err := s.sessions.EndSessions(ctx, userID, only, shared.SessionRevokeLogout); err != nil {
			return apperror.NewInternal("failed to end the sessions", err)
		}
	}
	var err error
	if only != nil {
		_, err = s.refreshTokenRepo.RevokeBySession(ctx, *only)
	} else {
		_, err = s.refreshTokenRepo.RevokeByUserID(ctx, userID)
	}
	if err != nil {
		return apperror.NewInternal("failed to revoke the refresh tokens", err)
	}
	return nil
}

// appendLogoutState adds the RP's `state` to the post-logout redirect.
//
// The old code appended "?state=" unconditionally, which produced a second '?'
// on any registered logout URI that already carried a query string — the RP then
// saw a single parameter literally named "…?state" and lost both its own
// parameters and its CSRF state.
func appendLogoutState(redirectURI, state string) string {
	if state == "" {
		return redirectURI
	}
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	q := u.Query()
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

// idTokenAudience returns the client an ID token was issued to: its aud, which
// OIDC Core §2 allows as a string or a single-element array.
func idTokenAudience(claims map[string]any) string {
	switch aud := claims["aud"].(type) {
	case string:
		return aud
	case []any:
		if len(aud) == 1 {
			s, _ := aud[0].(string)
			return s
		}
	}
	return ""
}
