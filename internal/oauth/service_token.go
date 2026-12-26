package oauth

import (
	"context"
	"crypto/subtle"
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
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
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
	// refreshTokenByteLength is the byte length of the raw refresh token.
	refreshTokenByteLength = 32
)

var (
	oauthTokenGenerateRandomString       = crypto.GenerateRandomString
	oauthTokenGenerateIDTokenWithContext = jwt.GenerateIDTokenWithContext
	oauthTokenValidateTokenWithContext   = jwt.ValidateTokenWithContext
)

// OAuthTokenService handles the OAuth 2.0 token endpoint logic.
type OAuthTokenService interface {
	// Exchange processes a token request. It routes to the appropriate grant
	// handler (authorization_code, refresh_token, client_credentials).
	Exchange(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError)

	// Revoke revokes a token (access or refresh) per RFC 7009. The server
	// always responds 200 OK regardless of whether the token was found, to
	// prevent information leakage.
	Revoke(ctx context.Context, req OAuthRevokeRequestDTO, creds OAuthClientCredentials) *apperror.OAuthError

	// Introspect inspects a token per RFC 7662. Client authentication is
	// required per RFC 7662 §2.1. Returns active=false for invalid, expired,
	// or revoked tokens without revealing the reason.
	Introspect(ctx context.Context, req OAuthIntrospectRequestDTO, creds OAuthClientCredentials) (*OAuthIntrospectResponseDTO, *apperror.OAuthError)
	// IntrospectAsClient introspects for a caller whose client identity is
	// already verified (the gRPC bearer), so no client credential is presented.
	IntrospectAsClient(ctx context.Context, req OAuthIntrospectRequestDTO, clientIdentifier string) (*OAuthIntrospectResponseDTO, *apperror.OAuthError)

	// SetClientPermissionResolver injects the permission resolver for M2M
	// client_credentials tokens.
	SetClientPermissionResolver(r ClientPermissionResolver)

	// SetSessionAuthContextResolver injects the reader for a session's recorded
	// acr/amr/auth_time. Without it, tokens fall back to asserting a
	// single-factor password login regardless of how the user authenticated.
	SetSessionAuthContextResolver(r SessionAuthContextResolver)

	// SetSessionValidator injects the check that a refresh token's browser
	// session is still alive. Each refresh also touches that session, so an
	// app that keeps refreshing keeps it from idling out (TOK-020).
	SetSessionValidator(v SessionValidator)
}

// SessionValidator is the consumer-side view of authn's session service the
// token grants and introspection need. authn.SessionService satisfies it.
type SessionValidator interface {
	ValidateAndTouch(ctx context.Context, sessionUUID uuid.UUID, userID int64) error
	// ValidateForToken also returns what the login established, so the grant
	// does not read the session a second time to stamp it (DAT-028).
	ValidateForToken(ctx context.Context, sessionUUID uuid.UUID, userID int64) (*SessionAuthContext, error)
}

// tokenSession is the browser session a token is issued on.
type tokenSession struct {
	id uuid.UUID
	// auth is what validating the session returned; nil makes the token builder
	// read it.
	auth *SessionAuthContext
}

func (s *tokenSession) uuid() *uuid.UUID {
	if s == nil {
		return nil
	}
	return &s.id
}

// liveSession checks the session a code or refresh token is bound to. nil means
// the grant is not session-bound.
func (s *oauthTokenService) liveSession(ctx context.Context, sessionUUID *uuid.UUID, userID int64) (*tokenSession, error) {
	if sessionUUID == nil {
		return nil, nil
	}
	session := &tokenSession{id: *sessionUUID}
	if s.sessionValidator == nil {
		return session, nil
	}
	var err error
	session.auth, err = s.sessionValidator.ValidateForToken(ctx, *sessionUUID, userID)
	return session, err
}

// sessionError is the grant error for a session that did not validate. Only an
// ended session is invalid_grant: a client answers that by dropping its refresh
// token, so a failed lookup must not look like one (PLT-054).
func sessionError(err error, ended string) *apperror.OAuthError {
	if apperror.Classify(err).Kind == apperror.KindUnauthorized {
		return apperror.NewOAuthInvalidGrant(ended)
	}
	return apperror.NewOAuthServerError("an unexpected error occurred")
}

type oauthTokenService struct {
	assertionReplay *ClientAssertionReplay // nil → every client assertion is refused
	clock           clock.Clock
	db              *gorm.DB
	clientRepo      ClientRepository
	// audiences is the client domain's API-audience rule (client_apis).
	audiences           TokenAudiences
	authCodeRepo        OAuthAuthorizationCodeRepository
	refreshTokenRepo    OAuthRefreshTokenRepository
	userRepo            UserRepository
	userIdentityRepo    UserIdentityRepository
	authEventService    authevent.AuthEventService
	jtiDenylist         cache.JTIDenylister
	securitySettingRepo secpolicy.SecuritySettingRepository
	permResolver        ClientPermissionResolver   // nil → M2M permission resolution disabled
	sessionAuthResolver SessionAuthContextResolver // nil → fall back to pwd / acr=1
	sessionValidator    SessionValidator           // nil → refresh does not check the session
	revocations         TokenRevocationService
	minter              AccessTokenMinter
}

// NewOAuthTokenService creates a new OAuthTokenService.
func NewOAuthTokenService(
	db *gorm.DB,
	clk clock.Clock,
	clientRepo ClientRepository,
	audiences TokenAudiences,
	authCodeRepo OAuthAuthorizationCodeRepository,
	refreshTokenRepo OAuthRefreshTokenRepository,
	userRepo UserRepository,
	userIdentityRepo UserIdentityRepository,
	authEventService authevent.AuthEventService,
	jtiDenylist cache.JTIDenylister,
	revocations TokenRevocationService,
	minter AccessTokenMinter,
	assertionReplay *ClientAssertionReplay,
	securitySettingRepo ...secpolicy.SecuritySettingRepository,
) OAuthTokenService {
	var settings secpolicy.SecuritySettingRepository
	if len(securitySettingRepo) > 0 {
		settings = securitySettingRepo[0]
	}
	return &oauthTokenService{
		assertionReplay:     assertionReplay,
		clock:               clk,
		db:                  db,
		clientRepo:          clientRepo,
		audiences:           audiences,
		authCodeRepo:        authCodeRepo,
		refreshTokenRepo:    refreshTokenRepo,
		userRepo:            userRepo,
		userIdentityRepo:    userIdentityRepo,
		authEventService:    authEventService,
		jtiDenylist:         jtiDenylist,
		revocations:         revocations,
		securitySettingRepo: settings,
		minter:              minter,
	}
}

// Exchange implements OAuthTokenService.
func (s *oauthTokenService) Exchange(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.exchange")
	defer span.End()
	span.SetAttributes(attribute.String("oauth.grant_type", req.GrantType))
	// A grant reads the tenant's security settings several times and never
	// writes them: read the row once.
	ctx = secpolicy.WithSettingsReadMemo(ctx)

	switch req.GrantType {
	case GrantTypeAuthorizationCode:
		return s.exchangeAuthorizationCode(ctx, req, creds)
	case GrantTypeRefreshToken:
		return s.exchangeRefreshToken(ctx, req, creds)
	case GrantTypeClientCredentials:
		return s.exchangeClientCredentials(ctx, req, creds)
	default:
		span.SetStatus(codes.Error, "unsupported grant type")
		return nil, apperror.NewOAuthUnsupportedGrantType("unsupported grant_type")
	}
}

// exchangeAuthorizationCode handles the authorization_code grant (RFC 6749 §4.1.3).
func (s *oauthTokenService) exchangeAuthorizationCode(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.exchange_authorization_code")
	defer span.End()

	if req.Code == "" {
		return nil, apperror.NewOAuthInvalidRequest("code is required for authorization_code grant")
	}
	if req.RedirectURI == "" {
		return nil, apperror.NewOAuthInvalidRequest("redirect_uri is required for authorization_code grant")
	}

	// Authenticate the client.
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		return nil, oerr
	}

	if !clientHasGrant(client, GrantTypeAuthorizationCode) {
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for authorization_code grant")
	}

	// Look up the authorization code by hash.
	codeHash := crypto.HashAuthorizationCode(req.Code)
	authCode, err := s.authCodeRepo.FindByCodeHash(ctx, codeHash)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "authorization code lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	if authCode == nil {
		span.SetStatus(codes.Error, "authorization code not found")
		return nil, apperror.NewOAuthInvalidGrant("the authorization code is invalid")
	}

	// Check that the code has not been used.
	if authCode.Used {
		// RFC 6749 §4.1.2: If an authorization code is used more than once,
		// the authorization server MUST deny the request and SHOULD revoke all
		// tokens previously issued based on that code.
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    authCode.TenantID,
			ActorUserID: &authCode.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeTokenReuse,
			Severity:    authevent.AuthEventSeverityCritical,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Authorization code reuse detected"),
		})
		// RFC 6749 §4.1.2 says to revoke the tokens issued FROM THIS CODE. Revoking
		// every refresh token for the user-client pair does both too much and too
		// little: it destroys unrelated sessions on that client (a DoS lever — the
		// attacker only has to replay a code to sign the victim out everywhere),
		// while the access token the first redemption actually minted stays live
		// for its full TTL, which is the one credential the attacker's replay is
		// racing for. So deny that token's JTI and revoke the refresh family the
		// code minted, nothing else (OAU-036).
		s.revokeTokensIssuedFromCode(ctx, codeHash, authCode)
		span.SetStatus(codes.Error, "authorization code reuse")
		return nil, apperror.NewOAuthInvalidGrant("the authorization code has already been used")
	}

	// Check expiry.
	if authCode.IsExpired(clock.Now(s.clock)) {
		span.SetStatus(codes.Error, "authorization code expired")
		return nil, apperror.NewOAuthInvalidGrant("the authorization code has expired")
	}

	// Verify client binding.
	if authCode.ClientID != client.ClientID {
		span.SetStatus(codes.Error, "client mismatch")
		return nil, apperror.NewOAuthInvalidGrant("the authorization code was not issued to this client")
	}
	if authCode.TenantID == 0 || authCode.TenantID != client.TenantID {
		span.SetStatus(codes.Error, "tenant mismatch")
		return nil, apperror.NewOAuthInvalidGrant("the authorization code was not issued to this tenant")
	}

	if oerr := validateClientAllowedScopes(client, strings.Join([]string(authCode.Scope), " ")); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, oerr
	}

	// Verify redirect_uri matches.
	if authCode.RedirectURI != req.RedirectURI {
		span.SetStatus(codes.Error, "redirect_uri mismatch")
		return nil, apperror.NewOAuthInvalidGrant("redirect_uri does not match the value used in the authorization request")
	}

	// Validate PKCE against the challenge stored WITH THIS CODE.
	//
	// The binding is per-authorization-request, not global: /authorize only
	// demands a code_challenge when the client's RequirePKCE policy is on, so a
	// confidential web client legitimately running without PKCE receives a code
	// that has no challenge attached. This used to reject every request that
	// arrived without a code_verifier before the code was even loaded, so such a
	// client could obtain a code and then never redeem it.
	//
	// A code that DOES carry a challenge still requires a matching verifier —
	// omitting it is rejected below, so a public client cannot strip PKCE off its
	// own authorization by simply not sending the verifier.
	//
	// A PUBLIC client is the exception to "no challenge, no check". It presents
	// no credential at this endpoint at all, so without PKCE the code is the only
	// secret in the flow and anyone who observes it — custom-scheme hijack on
	// mobile, a Referer leak, a proxy log — redeems it for the victim's tokens.
	// The code is only issued without a challenge when /authorize did not demand
	// one, which is now impossible for a public client (see isPublicOAuthClient),
	// so reaching here means the code predates that rule or was minted around it.
	// RFC 9700 §2.1.1.
	if authCode.CodeChallenge == "" && isPublicOAuthClient(client) {
		span.SetStatus(codes.Error, "PKCE required for public client")
		return nil, apperror.NewOAuthInvalidGrant("PKCE is required for this client; re-authorize with a code_challenge")
	}
	if authCode.CodeChallenge != "" && req.CodeVerifier == "" {
		span.SetStatus(codes.Error, "PKCE verifier missing")
		return nil, apperror.NewOAuthInvalidGrant("code_verifier is required (PKCE)")
	}
	if authCode.CodeChallenge != "" {
		if err := crypto.ValidatePKCEChallenge(req.CodeVerifier, authCode.CodeChallenge, authCode.CodeChallengeMethod); err != nil {
			span.SetStatus(codes.Error, "PKCE validation failed")
			return nil, apperror.NewOAuthInvalidGrant("PKCE validation failed")
		}
	}
	// RFC 9700 §2.1.1 PKCE-downgrade defense: a verifier presented for a code
	// that was issued WITHOUT a challenge must be rejected, not ignored — an
	// attacker who stripped code_challenge from the authorization request would
	// otherwise redeem the code with any verifier of their choosing.
	if authCode.CodeChallenge == "" && req.CodeVerifier != "" {
		span.SetStatus(codes.Error, "PKCE downgrade rejected")
		return nil, apperror.NewOAuthInvalidGrant("code_verifier provided but the authorization request carried no code_challenge")
	}

	// RFC 9449 §10: a code bound to a DPoP key is redeemed only with that key.
	if authCode.DPoPJKT != nil && *authCode.DPoPJKT != req.DPoPThumbprint {
		span.SetStatus(codes.Error, "dpop_jkt mismatch")
		return nil, apperror.NewOAuthInvalidGrant("the DPoP proof key does not match the dpop_jkt of the authorization request")
	}

	// Mark the code as used — one-time use is enforced at the application level.
	// A conflict here is a concurrent redemption of the same code: that is the
	// caller's invalid_grant (RFC 6749 §5.2), not a server fault.
	if err := s.authCodeRepo.MarkUsed(ctx, authCode.OAuthAuthorizationCodeID); err != nil {
		var conflict *apperror.ConflictError
		if errors.As(err, &conflict) {
			span.SetStatus(codes.Error, "authorization code already redeemed")
			return nil, apperror.NewOAuthInvalidGrant("authorization code has already been used")
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to mark code as used")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// Resolve the user identity sub for token claims.
	sub, err := s.resolveUserSub(ctx, authCode.UserID, client.ClientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to resolve user sub")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	// Get user for ID token profile claims.
	user, err := s.userRepo.FindByID(ctx, authCode.UserID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if !userMayGetTokens(user) {
		span.SetStatus(codes.Error, "user not active")
		return nil, apperror.NewOAuthInvalidGrant("the user account is not active")
	}
	// The code carries the browser session it was issued from; a logout or
	// "sign out everywhere" between issuance and redemption ends it (OAU-005).
	session, err := s.liveSession(ctx, authCode.UserSessionUUID, authCode.UserID)
	if err != nil {
		span.SetStatus(codes.Error, "session no longer valid")
		return nil, sessionError(err, "the session for this authorization code has ended")
	}

	// RFC 8707 §2.2: the client may name the resource server this token is for.
	// Validated against client_apis, so a client can only ever be issued a token
	// for an API an operator granted it.
	//
	// The AUTHORIZE request's audience wins: SPAs send the audience on
	// /oauth/authorize (the Auth0 model) and the token request carries none, so
	// the value bound to the code is the one the user actually authorized. It was
	// validated when the code was issued and is re-verified here, so a grant
	// revoked between the two steps still denies. A token request may repeat the
	// same audience but must not swap in a different one — the code was not
	// authorized for it.
	requestedTarget, targetErr := normalizeRequestedTarget(req.Audience, req.Resource)
	if targetErr != nil {
		span.SetStatus(codes.Error, "invalid requested target")
		return nil, targetErr
	}
	if authCode.Audience != nil && *authCode.Audience != "" {
		// Compare the NORMALIZED token-request target (audience or resource —
		// RFC 8707 lets either carry it) so a differing `resource` is refused
		// rather than silently dropped in favor of the code's audience.
		if requestedTarget != "" && requestedTarget != *authCode.Audience {
			span.SetStatus(codes.Error, "audience mismatch with authorization request")
			return nil, newOAuthInvalidTarget("audience does not match the authorization request")
		}
		requestedTarget = *authCode.Audience
	}
	apiAudience, oerr := resolveRequestedAudience(ctx, s.audiences, client, requestedTarget, "")
	if oerr != nil {
		span.SetStatus(codes.Error, "audience not allowed")
		return nil, oerr
	}

	// Generate tokens.
	result, oerr := s.generateTokens(ctx, sub, user, client, strings.Join([]string(authCode.Scope), " "), authCode.Nonce, req.DPoPThumbprint, true, session, apiAudience, nil)
	if oerr != nil {
		span.SetStatus(codes.Error, "token generation failed")
		return nil, oerr
	}

	// Remember which access token this code produced, so a later replay of the
	// same code can actually revoke it (see the reuse branch above).
	s.rememberTokenIssuedFromCode(ctx, codeHash, result.AccessToken, result.RefreshFamilyID)

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		ActorUserID: &authCode.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthTokenExchange,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Authorization code exchanged for tokens"),
	})

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// exchangeRefreshToken handles the refresh_token grant (RFC 6749 §6).
func (s *oauthTokenService) exchangeRefreshToken(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.exchange_refresh_token")
	defer span.End()

	if req.RefreshToken == "" {
		return nil, apperror.NewOAuthInvalidRequest("refresh_token is required")
	}

	// Authenticate the client.
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		return nil, oerr
	}

	if !clientHasGrant(client, GrantTypeRefreshToken) {
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for refresh_token grant")
	}

	// Look up the refresh token by hash.
	tokenHash := crypto.HashRefreshToken(req.RefreshToken)
	storedToken, err := s.refreshTokenRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "refresh token lookup failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	if storedToken == nil {
		span.SetStatus(codes.Error, "refresh token not found")
		return nil, apperror.NewOAuthInvalidGrant("the refresh token is invalid")
	}

	// Reuse detection — if the token is already revoked, the entire family is
	// compromised.
	if storedToken.IsRevoked {
		reuseInterval := oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client).RefreshTokenReuseIntervalSeconds
		if reuseInterval > 0 && storedToken.RevokedAt != nil && clock.Now(s.clock).Sub(*storedToken.RevokedAt) <= time.Duration(reuseInterval)*time.Second {
			span.SetStatus(codes.Error, "refresh token reused within grace interval")
			return nil, apperror.NewOAuthInvalidGrant("the refresh token has already been used")
		}
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    storedToken.TenantID,
			ActorUserID: &storedToken.UserID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeTokenReuse,
			Severity:    authevent.AuthEventSeverityCritical,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr(fmt.Sprintf("Refresh token reuse detected, revoking family %s", storedToken.FamilyID)),
		})
		s.revokeStolenFamily(ctx, storedToken)
		span.SetStatus(codes.Error, "refresh token reuse")
		return nil, apperror.NewOAuthInvalidGrant("the refresh token has been revoked")
	}

	// Check expiry.
	if storedToken.IsExpired(clock.Now(s.clock)) {
		span.SetStatus(codes.Error, "refresh token expired")
		return nil, apperror.NewOAuthInvalidGrant("the refresh token has expired")
	}

	// Verify client binding.
	if storedToken.ClientID != client.ClientID {
		span.SetStatus(codes.Error, "client mismatch")
		return nil, apperror.NewOAuthInvalidGrant("the refresh token was not issued to this client")
	}
	if storedToken.TenantID == 0 || storedToken.TenantID != client.TenantID {
		span.SetStatus(codes.Error, "tenant mismatch")
		return nil, apperror.NewOAuthInvalidGrant("the refresh token was not issued to this tenant")
	}

	// Verify the DPoP binding (RFC 9449 §5). A refresh token issued to a
	// proofing client is sender-constrained: it may only be redeemed by a caller
	// that proves possession of the SAME key. Without this the binding is
	// decorative — a stolen refresh token could be replayed with any freshly
	// generated key, or with no proof at all, and be honoured.
	if storedToken.DPoPJKT != nil && *storedToken.DPoPJKT != "" {
		if req.DPoPThumbprint == "" {
			span.SetStatus(codes.Error, "dpop proof missing")
			return nil, apperror.NewOAuthInvalidGrant("the refresh token is bound to a DPoP key and requires a DPoP proof")
		}
		// Constant-time: the thumbprint is not a secret, but comparing it in
		// constant time costs nothing and keeps the token path uniform.
		if subtle.ConstantTimeCompare([]byte(*storedToken.DPoPJKT), []byte(req.DPoPThumbprint)) != 1 {
			s.authEventService.Log(ctx, authevent.AuthEventInput{
				TenantID:    storedToken.TenantID,
				ActorUserID: &storedToken.UserID,
				IPAddress:   middleware.ClientIPFromContext(ctx),
				UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
				Category:    authevent.AuthEventCategoryAuthn,
				EventType:   authevent.AuthEventTypeTokenReuse,
				Severity:    authevent.AuthEventSeverityCritical,
				Result:      authevent.AuthEventResultFailure,
				Description: ptr.Ptr(fmt.Sprintf("DPoP key mismatch on refresh, revoking family %s", storedToken.FamilyID)),
			})
			// A proof over a different key means the token is in hands other than
			// the ones it was issued to — treat it exactly like reuse.
			s.revokeStolenFamily(ctx, storedToken)
			span.SetStatus(codes.Error, "dpop key mismatch")
			return nil, apperror.NewOAuthInvalidGrant("the refresh token is bound to a different DPoP key")
		}
	}

	// The family's browser session must still be alive, and refreshing counts as
	// activity on it. Without this, an external app that only calls its own API
	// let the session idle out while refresh kept minting tokens carrying the
	// dead `sid`, which every maintainerd route then rejected (TOK-020). Same
	// rule as the first-party refresh (authn loginService). Tokens issued
	// outside a browser session (nil) are not session-bound.
	session, err := s.liveSession(ctx, storedToken.UserSessionUUID, storedToken.UserID)
	if err != nil {
		span.SetStatus(codes.Error, "session no longer valid")
		return nil, sessionError(err, "the session for this refresh token has ended")
	}

	// Rotate: revoke the old token and issue a new one in the same family.
	// When token rotation is disabled, the existing token is reused and no new
	// refresh token is issued — only access/id tokens are regenerated.
	sessionPolicy := oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	rotate := sessionPolicy.RotateRefreshTokens

	// Read and sign first, then rotate: the transaction holds its connection and
	// the token row's lock for two statements, not for two RSA signatures, and a
	// failure to sign leaves the presented token usable (DAT-028).
	refreshed, txErr := s.refreshedTokens(ctx, req, client, storedToken, session)
	if txErr == nil && rotate {
		txErr = s.rotateRefreshToken(ctx, client, storedToken, refreshed)
	}
	if txErr != nil {
		// Check if it's an OAuthError from generateTokens.
		var oe *apperror.OAuthError
		if errors.As(txErr, &oe) {
			return nil, oe
		}
		// A concurrent refresh rotated this token first: one winner, and the
		// loser's token is now revoked, so presenting it again is reuse (OAU-016).
		var conflict *apperror.ConflictError
		if errors.As(txErr, &conflict) {
			span.SetStatus(codes.Error, "refresh token already rotated")
			return nil, apperror.NewOAuthInvalidGrant("the refresh token has already been used")
		}
		span.RecordError(txErr)
		span.SetStatus(codes.Error, "refresh token rotation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	result := refreshed.tokens
	if !rotate {
		// Reuse the incoming refresh token without rotation.
		result.RefreshToken = req.RefreshToken
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		ActorUserID: &storedToken.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthTokenRefresh,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Refresh token rotated"),
	})

	span.SetStatus(codes.Ok, "")
	return result, nil
}

// refreshedGrant is what a refresh is about to issue.
type refreshedGrant struct {
	tokens   *OAuthTokenResult
	scope    string
	audience string
}

// refreshedTokens reads what the new access and ID token say and signs them. It
// changes nothing.
func (s *oauthTokenService) refreshedTokens(ctx context.Context, req OAuthTokenRequestDTO, client *Client, stored *OAuthRefreshToken, session *tokenSession) (*refreshedGrant, error) {
	sub, err := s.resolveUserSub(ctx, stored.UserID, client.ClientID)
	if err != nil {
		return nil, err
	}
	user, err := s.userRepo.FindByID(ctx, stored.UserID)
	if err != nil {
		return nil, fmt.Errorf("user lookup: %w", err)
	}
	if !userMayGetTokens(user) {
		return nil, apperror.NewOAuthInvalidGrant("the user account is not active")
	}

	// Use the same scope unless a narrower scope was requested.
	scope := strings.Join([]string(stored.Scope), " ")
	if req.Scope != "" {
		if oerr := validateRequestedScopesSubset(req.Scope, scope); oerr != nil {
			return nil, oerr
		}
		scope = req.Scope
	}
	if oerr := validateClientAllowedScopes(client, scope); oerr != nil {
		return nil, oerr
	}

	// The family's authorized audience wins, exactly like the code grant: SPA
	// libraries do not resend `audience` on refresh, and dropping it re-addressed
	// every refreshed token to the client, so the API rejected it (OAU-011). A
	// refresh may repeat that audience but not swap in another one. It is
	// re-verified so a revoked client→API grant stops refreshing.
	requestedTarget, oerr := normalizeRequestedTarget(req.Audience, req.Resource)
	if oerr != nil {
		return nil, oerr
	}
	if stored.Audience != nil && *stored.Audience != "" {
		if requestedTarget != "" && requestedTarget != *stored.Audience {
			return nil, newOAuthInvalidTarget("audience does not match the authorization request")
		}
		requestedTarget = *stored.Audience
	}
	apiAudience, oerr := resolveRequestedAudience(ctx, s.audiences, client, requestedTarget, "")
	if oerr != nil {
		return nil, oerr
	}

	tokens, oerr := s.generateTokens(ctx, sub, user, client, scope, nil, req.DPoPThumbprint, false, session, apiAudience, sessionlessFamily(stored))
	if oerr != nil {
		return nil, oerr
	}
	return &refreshedGrant{tokens: tokens, scope: scope, audience: apiAudience}, nil
}

// rotateRefreshToken revokes the presented token and stores its successor in the
// same family, together or not at all, and puts the successor in the result. A
// concurrent refresh that rotated it first is an apperror.ConflictError.
func (s *oauthTokenService) rotateRefreshToken(ctx context.Context, client *Client, stored *OAuthRefreshToken, refreshed *refreshedGrant) error {
	rawRT, err := oauthTokenGenerateRandomString(refreshTokenByteLength)
	if err != nil {
		return err
	}
	successor := &OAuthRefreshToken{
		TokenHash: crypto.HashRefreshToken(rawRT),
		FamilyID:  stored.FamilyID,
		ClientID:  client.ClientID,
		UserID:    stored.UserID,
		TenantID:  client.TenantID,
		Scope:     parseScopeFields(refreshed.scope),
		// Rotation slides the TTL but never past the family's end (OAU-026).
		ExpiresAt:         refreshExpiry(clock.Now(s.clock), s.refreshTokenTTL(ctx, client), stored.AbsoluteExpiresAt),
		AbsoluteExpiresAt: stored.AbsoluteExpiresAt,
		SubjectType:       stored.SubjectType,
		ACR:               stored.ACR,
		AMR:               stored.AMR,
		// Both bindings are properties of the family, not of the individual
		// token — carry them across rotation so a DPoP-bound family can
		// never silently downgrade to bearer on its next hop, and so a
		// rotated token stays revocable with its session.
		DPoPJKT:         stored.DPoPJKT,
		UserSessionUUID: stored.UserSessionUUID,
		Audience:        ptr.PtrOrNil(refreshed.audience),
	}
	// Both statements take txCtx: one through ctx would ask the pool for a second
	// connection while this transaction holds the first (OAU-041).
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.refreshTokenRepo.RevokeByID(txCtx, stored.OAuthRefreshTokenID); err != nil {
			return err
		}
		_, err := s.refreshTokenRepo.Create(txCtx, successor)
		return err
	})
	if err != nil {
		return err
	}
	refreshed.tokens.RefreshToken = rawRT
	return nil
}

// exchangeClientCredentials handles the client_credentials grant (RFC 6749 §4.4).
func (s *oauthTokenService) exchangeClientCredentials(ctx context.Context, req OAuthTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResult, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.exchange_client_credentials")
	defer span.End()

	// Authenticate the client.
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		return nil, oerr
	}

	// The client must have the client_credentials grant enabled.
	if !clientHasGrant(client, GrantTypeClientCredentials) {
		span.SetStatus(codes.Error, "client_credentials grant not allowed")
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for client_credentials grant")
	}

	// RFC 6749 §3.3, §4.4.2: the requested scope, within the client's
	// allow-list; omitted, the whole allow-list (OAU-023).
	scope := strings.TrimSpace(req.Scope)
	if oerr := validateClientAllowedScopes(client, scope); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, oerr
	}
	if scope == "" {
		scope = strings.Join(client.AllowedScopes, " ")
	}

	// Client credentials grant only produces an access token — no refresh or
	// ID token.
	identifier := resolveClientIdentifier(client)
	subjectType := "client"
	// RFC 8707: an m2m client naming a registered API gets a token addressed to
	// that API instead of to itself, which is the only way an api_permissions-
	// gated resource server can ever be handed a usable token.
	apiAudience, oerr := resolveRequestedAudience(ctx, s.audiences, client, req.Audience, req.Resource)
	if oerr != nil {
		span.SetStatus(codes.Error, "audience not allowed")
		return nil, oerr
	}
	subject := identifier
	serviceName := ""
	if client.Service != nil && client.Service.Name != "" {
		subject = client.Service.Name
		serviceName = client.Service.Name
		subjectType = "service"
	}
	opts := s.clientAccessTokenOpts(ctx, client, nil) // client_credentials: no user, no roles
	opts.Service = serviceName
	opts.SubjectType = subjectType
	// RFC 9449 §5: a validated proof binds the token (cnf.jkt), as on every
	// other grant; issuing Bearer here let a dpop_required client hold an
	// unbound token (TST-012).
	opts.DPoPThumbprint = req.DPoPThumbprint
	tokenType := tokenTypeBearer
	if req.DPoPThumbprint != "" {
		tokenType = jwt.TokenTypeDPoP
	}

	// Resolve inherited permissions (client_roles → role_permissions) +
	// direct client_permissions for M2M tokens.
	// Only for a named API (IAM-011). With no audience the token is addressed to
	// the client itself, and the union of its grants across every API would let
	// one API read another's same-named permission as its own — the user path
	// already issues none in that case.
	if s.permResolver != nil && client.ClientID > 0 && apiAudience != "" {
		perms, err := s.permResolver.ResolvePermissions(ctx, client.ClientID, apiAudience)
		if err != nil {
			// A failure to READ the grants is an outage, as on the user path; a
			// token without `permissions` would hide it for the token's TTL.
			span.RecordError(err)
			slog.ErrorContext(ctx, "client_credentials: resolving client permissions failed", "client_id", client.ClientID, "error", err)
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		// Only an explicit request narrows; an omitted scope keeps every grant.
		perms = scopedPermissions(perms, strings.TrimSpace(req.Scope))
		if len(perms) > maxPermissionsClaim {
			return nil, tooManyPermissions()
		}
		if len(perms) > 0 {
			if opts.ExtraClaims == nil {
				opts.ExtraClaims = map[string]any{}
			}
			opts.ExtraClaims["permissions"] = perms
		}
	}

	accessToken, err := s.minter.MintAccessToken(ctx, jwt.AccessTokenRequest{
		Subject:      subject,
		Scope:        scope,
		ClientID:     identifier,
		ClientDomain: client.Domain,
		Audience:     apiAudience,
		Realm:        tokenRealm(client),
		TenantUUID:   tokenTenantUUID(ctx, client),
		Options:      opts,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "access token generation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:  client.TenantID,
		IPAddress: middleware.ClientIPFromContext(ctx),
		UserAgent: ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:  authevent.AuthEventCategoryAuthn,
		EventType: authevent.AuthEventTypeOAuthClientAuth,
		Severity:  authevent.AuthEventSeverityInfo,
		Result:    authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Client credentials token issued for client %s",
			identifier)),
	})

	expiresIn := int64(oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client).AccessTokenTTLSeconds)

	span.SetStatus(codes.Ok, "")
	return &OAuthTokenResult{
		AccessToken: accessToken,
		TokenType:   tokenType,
		ExpiresIn:   expiresIn,
		Scope:       scope,
	}, nil
}

// revokeStolenFamily ends the family of a refresh token that was presented by
// the wrong party. The caller refuses the grant either way, so a failure is only
// visible in the log.
func (s *oauthTokenService) revokeStolenFamily(ctx context.Context, token *OAuthRefreshToken) {
	if _, err := s.refreshTokenRepo.RevokeByFamily(ctx, token.FamilyID); err != nil {
		slog.ErrorContext(ctx, "refresh token reuse detected but its family could NOT be revoked; the tokens stay usable",
			"family_id", token.FamilyID, "user_id", token.UserID, "error", err)
	}
}

// Revoke implements OAuthTokenService.
func (s *oauthTokenService) Revoke(ctx context.Context, req OAuthRevokeRequestDTO, creds OAuthClientCredentials) *apperror.OAuthError {
	ctx, span := tracer.Start(ctx, "oauth_token.revoke")
	defer span.End()

	// Authenticate the client.
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		return oerr
	}

	// Try to revoke as refresh token first (most common).
	tokenHash := crypto.HashRefreshToken(req.Token)
	storedRT, err := s.refreshTokenRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		// A 200 tells the client the token is dead (RFC 7009 §2.2).
		span.RecordError(err)
		span.SetStatus(codes.Error, "refresh token lookup failed")
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if storedRT != nil && storedRT.ClientID == client.ClientID {
		if !storedRT.IsRevoked {
			// A conflict is a rotation or another revoke that got there first.
			if err := s.refreshTokenRepo.RevokeByID(ctx, storedRT.OAuthRefreshTokenID); err != nil && apperror.Classify(err).Kind != apperror.KindConflict {
				span.RecordError(err)
				span.SetStatus(codes.Error, "refresh token revoke failed")
				return apperror.NewOAuthServerError("an unexpected error occurred")
			}
			s.authEventService.Log(ctx, authevent.AuthEventInput{
				TenantID:    client.TenantID,
				ActorUserID: &storedRT.UserID,
				IPAddress:   middleware.ClientIPFromContext(ctx),
				UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
				Category:    authevent.AuthEventCategoryAuthn,
				EventType:   authevent.AuthEventTypeOAuthTokenRevoke,
				Severity:    authevent.AuthEventSeverityInfo,
				Result:      authevent.AuthEventResultSuccess,
				Description: ptr.Ptr("Refresh token revoked"),
			})
		}
	}

	if oerr := s.revokeAccessToken(ctx, req.Token, client); oerr != nil {
		span.RecordError(oerr)
		span.SetStatus(codes.Error, "access token revoke failed")
		return oerr
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *oauthTokenService) revokeAccessToken(ctx context.Context, rawToken string, client *Client) *apperror.OAuthError {
	if s.jtiDenylist == nil {
		return nil
	}

	claims, err := oauthTokenValidateTokenWithContext(ctx, rawToken)
	if err != nil || claims == nil {
		return nil //nolint:nilerr // RFC 7009 2.2: an invalid token is not a revocation error
	}

	// A DPoP-bound access token carries token_type "DPoP" (RFC 9449 §6.1), so an
	// exact "access_token" comparison silently skipped revocation for exactly the
	// tokens a client took the trouble to sender-constrain.
	tokenType, _ := claims["token_type"].(string)
	if !jwt.IsAccessTokenType(tokenType) {
		return nil
	}

	if clientID, _ := claims["client_id"].(string); client.Identifier == nil || clientID != *client.Identifier {
		return nil
	}

	jti, _ := claims["jti"].(string)
	if strings.TrimSpace(jti) == "" {
		return nil
	}

	ttl := tokenRemainingTTL(claims["exp"])
	if ttl <= 0 {
		return nil
	}

	if err := s.revokeAccessJTI(ctx, client.TenantID, jti, "logout", time.Now().Add(ttl), &client.ClientID); err != nil {
		return apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthTokenRevoke,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Access token revoked"),
	})
	return nil
}

func tokenRemainingTTL(expClaim any) time.Duration {
	var expUnix int64
	switch exp := expClaim.(type) {
	case float64:
		expUnix = int64(exp)
	case int64:
		expUnix = exp
	case int:
		expUnix = int64(exp)
	case json.Number:
		parsed, err := exp.Int64()
		if err != nil {
			return 0
		}
		expUnix = parsed
	default:
		return 0
	}
	return time.Until(time.Unix(expUnix, 0))
}

// Introspect implements OAuthTokenService.
func (s *oauthTokenService) Introspect(ctx context.Context, req OAuthIntrospectRequestDTO, creds OAuthClientCredentials) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.introspect")
	defer span.End()

	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		return nil, oerr
	}
	// RFC 7662 §2.1: the caller is a protected resource. A public client
	// authenticates with nothing but its public client_id, so it is refused.
	if client.TokenEndpointAuthMethod == TokenAuthMethodNone {
		return nil, apperror.NewOAuthInvalidClient("public clients cannot introspect tokens")
	}
	return s.introspectFor(ctx, req, client)
}

// IntrospectAsClient implements OAuthTokenService.
func (s *oauthTokenService) IntrospectAsClient(ctx context.Context, req OAuthIntrospectRequestDTO, clientIdentifier string) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
	client, err := findActiveClientByIdentifier(s.db, clientIdentifier)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if client == nil {
		return nil, apperror.NewOAuthInvalidClient("client authentication failed")
	}
	return s.introspectFor(ctx, req, client)
}

func (s *oauthTokenService) introspectFor(ctx context.Context, req OAuthIntrospectRequestDTO, client *Client) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token.introspect_for")
	defer span.End()

	// Access tokens only: an ID token is a receipt handed to relying parties,
	// never an active credential, and a JWT refresh token is answered from its
	// stored row below.
	claims, err := oauthTokenValidateTokenWithContext(ctx, req.Token)
	if errors.Is(err, jwt.ErrRevocationUnknown) {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	tokenType, _ := claims["token_type"].(string)
	if err == nil && claims != nil && jwt.IsAccessTokenType(tokenType) {
		// The authenticated caller used to be discarded, so this endpoint reported
		// active=true plus sub, scope and client_id for ANY token this server ever
		// signed — every tenant's tokens are signed with the same key, so tenant A
		// could introspect tenant B's token and read who it belongs to and what it
		// can do. RFC 7662 §2.2: a token the caller is not authorized to introspect
		// is reported as inactive, not as an error, so the answer is
		// indistinguishable from an unknown token.
		if !s.callerMayIntrospect(claims, client) || !s.introspectedSessionIsLive(ctx, claims) {
			span.SetStatus(codes.Ok, "token inactive")
			return &OAuthIntrospectResponseDTO{Active: false}, nil
		}
		resp := &OAuthIntrospectResponseDTO{
			Active:    true,
			TokenType: tokenTypeBearer,
		}
		if tokenType == jwt.TokenTypeDPoP {
			resp.TokenType = jwt.TokenTypeDPoP
		}
		if sub, ok := claims["sub"].(string); ok {
			resp.Sub = sub
		}
		if scope, ok := claims["scope"].(string); ok {
			resp.Scope = scope
		}
		if clientID, ok := claims["client_id"].(string); ok {
			resp.ClientID = clientID
		}
		if aud, ok := claims["aud"].(string); ok {
			resp.Aud = aud
		}
		if iss, ok := claims["iss"].(string); ok {
			resp.Iss = iss
		}
		if jti, ok := claims["jti"].(string); ok {
			resp.Jti = jti
		}
		if exp, ok := claims["exp"].(float64); ok {
			resp.Exp = int64(exp)
		}
		if iat, ok := claims["iat"].(float64); ok {
			resp.Iat = int64(iat)
		}
		if nbf, ok := claims["nbf"].(float64); ok {
			resp.Nbf = int64(nbf)
		}
		if cnf, ok := claims["cnf"].(map[string]any); ok {
			resp.Cnf = cnf
		}
		resp.TenantID, _ = claims["tenant_id"].(string)
		resp.Permissions = amrClaimValues(claims["permissions"])

		span.SetStatus(codes.Ok, "")
		return resp, nil
	}

	// Try as a refresh token. Same tenant scoping as above — the stored row
	// carries the tenant it was issued for.
	tokenHash := crypto.HashRefreshToken(req.Token)
	storedRT, lookupErr := s.refreshTokenRepo.FindByTokenHash(ctx, tokenHash)
	if lookupErr == nil && storedRT != nil && storedRT.IsActive(clock.Now(s.clock)) &&
		client != nil && storedRT.TenantID == client.TenantID {
		resp := &OAuthIntrospectResponseDTO{
			Active:    true,
			TokenType: "refresh_token",
			Scope:     strings.Join([]string(storedRT.Scope), " "),
			Exp:       storedRT.ExpiresAt.Unix(),
			Iat:       storedRT.CreatedAt.Unix(),
		}

		// Resolve the user sub.
		sub, subErr := s.resolveUserSub(ctx, storedRT.UserID, storedRT.ClientID)
		if subErr == nil {
			resp.Sub = sub
		}

		span.SetStatus(codes.Ok, "")
		return resp, nil
	}

	// Token is invalid, expired, revoked, or unknown — return active=false.
	span.SetStatus(codes.Ok, "token inactive")
	return &OAuthIntrospectResponseDTO{Active: false}, nil
}

func (s *oauthTokenService) SetClientPermissionResolver(r ClientPermissionResolver) {
	s.permResolver = r
}

// introspectedSessionIsLive applies the request path's session rule to an
// introspected token (TOK-020): a token bound to a session (sid) is active only
// while that session is, so a resource server and maintainerd agree after
// logout, revocation or idle-out. Tokens without a session are not checked.
func (s *oauthTokenService) introspectedSessionIsLive(ctx context.Context, claims map[string]any) bool {
	sid, _ := claims["sid"].(string)
	if strings.TrimSpace(sid) == "" || s.sessionValidator == nil {
		return true
	}
	sessionUUID, err := uuid.Parse(sid)
	if err != nil {
		return false
	}
	sub, _ := claims["sub"].(string)
	clientID, _ := claims["client_id"].(string)
	user, err := s.userRepo.FindBySubAndClientID(ctx, sub, clientID)
	if err != nil || user == nil {
		return false
	}
	return s.sessionValidator.ValidateAndTouch(ctx, sessionUUID, user.UserID) == nil
}

// callerMayIntrospect reports whether the authenticated client is entitled to
// see this token's contents.
//
// A client may introspect its own tokens, and any token belonging to a client in
// its own tenant. Crossing the tenant boundary is refused: a shared signing key
// means a valid signature says nothing about which tenant a token came from, so
// the tenant of the token's client is the only binding available.
func (s *oauthTokenService) callerMayIntrospect(claims map[string]any, caller *Client) bool {
	if caller == nil {
		return false
	}
	tokenClientID, _ := claims["client_id"].(string)
	tokenClientID = strings.TrimSpace(tokenClientID)
	if tokenClientID == "" {
		// A token this server issued always carries client_id. One that does not
		// cannot be attributed to a tenant, so it is not introspectable.
		return false
	}
	if caller.Identifier != nil && tokenClientID == *caller.Identifier {
		return true
	}
	tokenClient, err := findActiveClientByIdentifier(s.db, tokenClientID)
	if err != nil || tokenClient == nil {
		return false
	}
	return tokenClient.TenantID != 0 && tokenClient.TenantID == caller.TenantID
}

func (s *oauthTokenService) SetSessionAuthContextResolver(r SessionAuthContextResolver) {
	s.sessionAuthResolver = r
}

func (s *oauthTokenService) SetSessionValidator(v SessionValidator) {
	s.sessionValidator = v
}

// revokeAccessJTI revokes an access token in the Redis denylist, the fast path,
// and in Postgres, the record the JTI checker trusts (PLT-034). It fails when
// the revocation is held nowhere durable: a Postgres error fails it, and a
// Redis error fails it only when Postgres was not written. reason is one of
// the values the table's CHECK allows (an RFC 7009 client revocation is the
// client's logout).
func (s *oauthTokenService) revokeAccessJTI(ctx context.Context, tenantID int64, jti, reason string, expiresAt time.Time, byClientID *int64) error {
	denyErr := s.jtiDenylist.DenyJTI(ctx, jti, time.Until(expiresAt))
	if tenantID == 0 {
		return denyErr
	}
	if err := s.revocations.Revoke(ctx, tenantID, jti, "access_token", reason, expiresAt, nil, byClientID); err != nil {
		return err
	}
	if denyErr != nil {
		slog.WarnContext(ctx, "jti denylist write failed; the revocation is held in Postgres", "error", denyErr)
	}
	return nil
}

// tokenAuthContext is the acr/amr/auth_time a token should assert.
type tokenAuthFacts struct {
	ACR      string
	AMR      []string
	AuthTime time.Time
}

// resolveSessionAuthContext reads the real authentication facts for the session
// this token is being minted from.
//
// The fallback is single-factor password, matching what the code asserted
// unconditionally before. It is only reached when there is no session (grants
// that have no browser session behind them), no resolver wired, or the session
// row cannot be read — and in the last case it is logged, because silently
// downgrading acr to 1 re-challenges a user who has already completed MFA.
func (s *oauthTokenService) resolveSessionAuthContext(ctx context.Context, session *tokenSession) tokenAuthFacts {
	fallback := tokenAuthFacts{ACR: jwt.ACRLevel1, AMR: []string{jwt.AMRPassword}}
	if session == nil {
		return fallback
	}
	sessionCtx, err := session.auth, error(nil)
	if sessionCtx == nil && s.sessionAuthResolver != nil {
		sessionCtx, err = s.sessionAuthResolver.ResolveSessionAuthContext(ctx, session.id)
	}
	if err != nil {
		slog.WarnContext(ctx, "could not read the session's authentication context; the token will assert single-factor password and step-up routes will re-challenge",
			"error", err)
		return fallback
	}
	if sessionCtx == nil {
		return fallback
	}
	facts := fallback
	if sessionCtx.ACR != "" {
		facts.ACR = sessionCtx.ACR
	}
	if len(sessionCtx.AMR) > 0 {
		facts.AMR = sessionCtx.AMR
	}
	facts.AuthTime = sessionCtx.AuthTime
	return facts
}

// ──────────────────────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────────────────────

// generateTokens creates an access token, an ID token, and — when
// issueRefreshToken is set and the scope allows it — a brand-new refresh token
// family.
//
// issueRefreshToken MUST be false on the refresh_token grant. That path owns
// rotation: it revokes the presented token and re-issues into the SAME family.
// Letting this helper also mint here inserted a second row in a NEW family on
// every refresh whose raw value was then discarded by the caller — unreachable
// rows that still counted against the per-client active-token limit and were
// written outside the rotation transaction.
// apiAudience, when non-empty, is the identifier of a registered API the client
// asked this token to be addressed to (already validated against client_apis by
// resolveRequestedAudience). It replaces the access token's `aud`; the ID token
// keeps aud = the client, because an ID token is always for the client (OIDC
// Core §2).
// sessionless, when non-nil, marks a user grant with no browser session (device,
// CIBA, or a refresh of such a family): its sub_type and the authentication
// facts recorded at approval replace the session's (OAU-009).
func (s *oauthTokenService) generateTokens(ctx context.Context, sub string, user *User, client *Client, scope string, nonce *string, dpopThumbprint string, issueRefreshToken bool, session *tokenSession, apiAudience string, sessionless *sessionlessGrant) (*OAuthTokenResult, *apperror.OAuthError) {
	identifier := resolveClientIdentifier(client)
	providerID := tokenRealm(client)
	// The ID token carries the issuer the minter stamps on the access token.
	issuer := jwt.TokenIssuerPtr(client.Domain)

	accessTokenOpts := s.clientAccessTokenOpts(ctx, client, roleNames(user))
	if dpopThumbprint != "" {
		accessTokenOpts.DPoPThumbprint = dpopThumbprint
	}
	// Carry the session's REAL authentication facts. Hardcoding pwd/acr=1 threw
	// away what the session row two lines below already records, with two
	// consequences: a user who had just completed TOTP or a passkey got acr=1, so
	// every RequireStepUp route re-challenged them immediately after a full MFA
	// login; and the token ASSERTED amr:["pwd"] for magic-link, SMS and passkey
	// logins in which no password was ever entered — a false claim about how the
	// subject authenticated (RFC 8176, OIDC Core §2).
	authCtx := s.resolveSessionAuthContext(ctx, session)
	if sessionless != nil {
		accessTokenOpts.SubjectType = sessionless.SubjectType
		authCtx.ACR, authCtx.AMR = persistedAuthContext(sessionless.ACR, nil)
		if len(sessionless.AMR) > 0 {
			authCtx.AMR = sessionless.AMR
		}
	}
	accessTokenOpts.AMR = authCtx.AMR
	accessTokenOpts.ACR = authCtx.ACR
	// Step-up gates measure freshness from auth_time (the session's real
	// authentication time), not iat, which every refresh/re-issue resets.
	accessTokenOpts.AuthTime = authCtx.AuthTime
	// Stamp the originating browser session. This is what lets logout revoke a
	// single session: without a sid the OAuth token is unattributable and logout
	// can only revoke everything or nothing.
	if session != nil {
		accessTokenOpts.SessionID = session.id.String()
	}
	perms, permErr := s.permissionNamesForAudience(ctx, user, client, apiAudience)
	if permErr != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	// A consent-requiring (third-party) client carries only the permissions the
	// user consented to, i.e. those granted as scopes, never everything the user
	// can do on the API (OAU-027).
	if client.RequireConsent {
		perms = consentedPermissions(perms, scope)
	} else {
		perms = scopedPermissions(perms, scope)
	}
	if len(perms) > maxPermissionsClaim {
		return nil, tooManyPermissions()
	}
	if len(perms) > 0 {
		if accessTokenOpts.ExtraClaims == nil {
			accessTokenOpts.ExtraClaims = map[string]any{}
		}
		accessTokenOpts.ExtraClaims["permissions"] = perms
	}

	accessToken, err := s.minter.MintAccessToken(ctx, jwt.AccessTokenRequest{
		Subject:      sub,
		Scope:        scope,
		ClientID:     identifier,
		ClientDomain: client.Domain,
		Audience:     apiAudience,
		Realm:        providerID,
		TenantUUID:   tokenTenantUUID(ctx, client),
		Options:      accessTokenOpts,
	})
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	nonceStr := ""
	if nonce != nil {
		nonceStr = *nonce
	}

	profile := buildUserProfile(user)

	idTokenParams := s.buildIDTokenParams(ctx, scope, client, roleNames(user))
	if idTokenParams == nil {
		idTokenParams = &jwt.IDTokenParams{}
	}
	idTokenParams.AMR = authCtx.AMR
	idTokenParams.ACR = authCtx.ACR
	// auth_time must be the authentication event, not this issuance, or an RP
	// enforcing max_age can never detect a stale session (OIDC Core §2). Zero
	// leaves the jwt layer's "now" fallback in place.
	idTokenParams.AuthTime = authCtx.AuthTime
	// at_hash binds the ID token to the access token delivered with it
	// (OIDC Core §3.1.3.6).
	idTokenParams.AccessToken = accessToken
	// Same session the access token above is stamped with, so a back-channel
	// logout token's sid resolves to something the RP actually holds.
	if session != nil {
		idTokenParams.SessionID = session.id.String()
	}

	// An ID token only answers an OpenID request (OIDC Core §3.1.2.1): a plain
	// OAuth grant must not receive the user's profile claims (OAU-032).
	idToken := ""
	if hasScope(scope, "openid") {
		idToken, err = oauthTokenGenerateIDTokenWithContext(ctx, sub, issuer, identifier, providerID, profile, nonceStr, idTokenParams)
		if err != nil {
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
	}

	// Refresh tokens are only issued when offline_access scope is requested
	// (RFC 6749 §1.5) or for authorization_code grant with a valid DPoP binding.
	var rawRT string
	var rtFamily uuid.UUID
	if issueRefreshToken && hasOfflineAccess(scope) {
		rtFamily = uuid.New()
		rawRT, err = oauthTokenGenerateRandomString(refreshTokenByteLength)
		if err != nil {
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		rtHash := crypto.HashRefreshToken(rawRT)

		rtTTL := s.refreshTokenTTL(ctx, client)
		// The family ends at the session policy's absolute timeout, however often
		// it is rotated (OAU-026).
		var familyEnd *time.Time
		if abs := oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client).AbsoluteTimeoutSeconds; abs > 0 {
			end := clock.Now(s.clock).Add(time.Duration(abs) * time.Second)
			familyEnd = &end
		}
		newRT := &OAuthRefreshToken{
			TokenHash:         rtHash,
			FamilyID:          rtFamily,
			ClientID:          client.ClientID,
			UserID:            user.UserID,
			TenantID:          client.TenantID,
			Scope:             parseScopeFields(scope),
			ExpiresAt:         refreshExpiry(clock.Now(s.clock), rtTTL, familyEnd),
			AbsoluteExpiresAt: familyEnd,
			// RFC 9449 §5: bind the refresh token to the proofing key so a stolen
			// token is useless without the private key that minted it.
			DPoPJKT:         ptr.PtrOrNil(dpopThumbprint),
			UserSessionUUID: session.uuid(),
			Audience:        ptr.PtrOrNil(apiAudience),
		}
		if sessionless != nil {
			newRT.SubjectType = ptr.PtrOrNil(sessionless.SubjectType)
			newRT.ACR = authCtx.ACR
			newRT.AMR = authCtx.AMR
		}
		if _, err := s.refreshTokenRepo.Create(ctx, newRT); err != nil {
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
	}

	expiresIn := int64(oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client).AccessTokenTTLSeconds)

	tokenType := tokenTypeBearer
	if dpopThumbprint != "" {
		tokenType = "DPoP"
	}

	_ = ctx // used by callers for auth event logging
	return &OAuthTokenResult{
		AccessToken:     accessToken,
		TokenType:       tokenType,
		ExpiresIn:       expiresIn,
		RefreshToken:    rawRT,
		IDToken:         idToken,
		Scope:           scope,
		RefreshFamilyID: rtFamily,
	}, nil
}

// resolveUserSub looks up the user identity sub claim for the given
// user-client pair. Identity records are created during registration and
// login — the OAuth layer only reads them. Returns an error if no identity
// exists, since a user must have an identity to participate in an OAuth flow.
func (s *oauthTokenService) resolveUserSub(ctx context.Context, userID, clientID int64) (string, error) {
	return resolveUserSub(ctx, s.userIdentityRepo, userID, clientID)
}

// userMayGetTokens reports whether tokens may still be minted for u. A code,
// refresh token, device code or CIBA request saved before the account was
// disabled or deleted must not outlive it (OAU-005). An empty status counts as
// active, as in the middleware's userStatusGrantsAccess.
func userMayGetTokens(u *User) bool {
	return u != nil && (u.Status == "" || u.Status == shared.StatusActive)
}

// resolveUserSub is shared by every user grant (code, refresh, device, CIBA),
// so one user carries one sub per client and an unreachable provider mints
// nothing (OAU-009).
func resolveUserSub(ctx context.Context, repo UserIdentityRepository, userID, clientID int64) (string, error) {
	identity, err := repo.FindByUserIDAndClientReachable(ctx, userID, clientID)
	if err != nil {
		return "", err
	}
	if identity != nil {
		return identity.Sub, nil
	}
	return "", fmt.Errorf("no identity found for user %d and client %d", userID, clientID)
}

// sessionlessGrant is a user grant with no browser session behind it.
type sessionlessGrant struct {
	SubjectType string
	ACR         string
	AMR         []string
}

// issueSessionlessUserTokens mints the device or CIBA token response through the
// same path as the code grant: an ID token for openid, a refresh token for
// offline_access, carrying the grant's sub_type and approval-time auth facts
// (OAU-009). With no refresh repository wired no refresh token is issued.
func issueSessionlessUserTokens(ctx context.Context, audiences TokenAudiences, refreshRepo OAuthRefreshTokenRepository, settings secpolicy.SecuritySettingRepository, minter AccessTokenMinter, sub string, user *User, client *Client, scope string, grant *sessionlessGrant, apiAudience string) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
	issuer := &oauthTokenService{audiences: audiences, refreshTokenRepo: refreshRepo, securitySettingRepo: settings, minter: minter}
	res, oerr := issuer.generateTokens(ctx, sub, user, client, scope, nil, "", refreshRepo != nil, nil, apiAudience, grant)
	if oerr != nil {
		return nil, oerr
	}
	return &OAuthTokenResponseDTO{
		AccessToken:  res.AccessToken,
		TokenType:    res.TokenType,
		ExpiresIn:    res.ExpiresIn,
		RefreshToken: res.RefreshToken,
		IDToken:      res.IDToken,
		Scope:        res.Scope,
	}, nil
}

// sessionlessFamily returns the sessionless grant a refresh family was minted
// for, or nil for a family bound to a login session.
func sessionlessFamily(rt *OAuthRefreshToken) *sessionlessGrant {
	if rt.SubjectType == nil || *rt.SubjectType == "" {
		return nil
	}
	return &sessionlessGrant{SubjectType: *rt.SubjectType, ACR: rt.ACR, AMR: rt.AMR}
}

// refreshExpiry is now + ttl, but never later than the family's end.
func refreshExpiry(now time.Time, ttl time.Duration, familyEnd *time.Time) time.Time {
	exp := now.Add(ttl)
	if familyEnd != nil && familyEnd.Before(exp) {
		return *familyEnd
	}
	return exp
}

// refreshTokenTTL returns the refresh token TTL for the client, falling back
// to the global default from the jwt package.
func (s *oauthTokenService) refreshTokenTTL(ctx context.Context, client *Client) time.Duration {
	policy := oauthEffectiveSessionPolicy(ctx, s.securitySettingRepo, client)
	if policy.RefreshTokenTTLSeconds > 0 {
		return time.Duration(policy.RefreshTokenTTLSeconds) * time.Second
	}
	return jwt.RefreshTokenTTL
}

// findActiveClientByIdentifier is a shared helper used by the token and
// revocation flows to look up an active client by its OAuth identifier.
func findActiveClientByIdentifier(db *gorm.DB, identifier string) (*Client, error) {
	var client Client
	err := db.
		Preload("Tenant").
		Preload("Service").
		Where("identifier = ? AND status = ?", identifier, shared.StatusActive).
		First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

// tokenRealm maps this package's client projection onto jwt.TokenRealm.
func tokenRealm(client *Client) string {
	if client == nil {
		return ""
	}
	name := ""
	if client.Tenant != nil {
		name = client.Tenant.Identifier
	}
	return jwt.TokenRealm(name, client.TenantID)
}

// tokenTenantUUID is the tenant_id every access token carries (ARC-022): the
// client's tenant, as its opaque uuid.
func tokenTenantUUID(ctx context.Context, client *Client) string {
	if client == nil {
		return ""
	}
	return shared.TenantUUIDStringByID(ctx, client.TenantID)
}

func (s *oauthTokenService) clientAccessTokenOpts(ctx context.Context, client *Client, userRoles []string) *jwt.AccessTokenOptions {
	return oauthAccessTokenOptions(ctx, s.securitySettingRepo, client, userRoles)
}

// buildUserProfile is the user's OIDC profile, shared by the ID token and
// userinfo so both release the same claims.
func buildUserProfile(user *User) *jwt.UserProfile {
	p := &jwt.UserProfile{
		Email:               user.Email,
		EmailVerified:       user.IsEmailVerified,
		PhoneNumber:         user.Phone,
		PhoneNumberVerified: user.IsPhoneVerified,
		Name:                composeUserDisplayName(user),
		PreferredUsername:   user.Username,
	}
	if !user.UpdatedAt.IsZero() {
		p.UpdatedAt = user.UpdatedAt.Unix()
	}
	if pr := user.Profile; pr != nil {
		p.GivenName = pr.FirstName
		p.FamilyName = ptr.Deref(pr.LastName)
		p.MiddleName = ptr.Deref(pr.MiddleName)
		p.Picture = ptr.Deref(pr.ProfileURL)
		p.Gender = ptr.Deref(pr.Gender)
		p.Zoneinfo = ptr.Deref(pr.Zoneinfo)
		p.Locale = ptr.Deref(pr.Locale)
		p.Address = pr.Address
		if pr.Birthdate != nil {
			p.Birthdate = pr.Birthdate.Format("2006-01-02")
		}
	}
	return p
}

func (s *oauthTokenService) buildIDTokenParams(ctx context.Context, scope string, client *Client, userRoles []string) *jwt.IDTokenParams {
	return buildIDTokenParamsWithPolicy(ctx, s.securitySettingRepo, scope, client, userRoles)
}

func buildIDTokenParams(ctx context.Context, scope string, client *Client) *jwt.IDTokenParams {
	return buildIDTokenParamsWithPolicy(ctx, nil, scope, client, nil)
}

func buildIDTokenParamsWithPolicy(ctx context.Context, repo secpolicy.SecuritySettingRepository, scope string, client *Client, userRoles []string) *jwt.IDTokenParams {
	scopes := parseScopes(scope)
	if len(scopes) == 0 {
		return nil
	}
	tokenPolicy := oauthEffectiveTokenPolicy(ctx, repo, client)

	params := &jwt.IDTokenParams{
		RequestedScopes:  scopes,
		AMR:              []string{jwt.AMRPassword},
		ACR:              jwt.ACRLevel1,
		SigningAlgorithm: tokenPolicy.SigningAlgorithm,
	}
	if client.IDTokenSignedResponseAlg != nil && *client.IDTokenSignedResponseAlg != "" {
		params.SigningAlgorithm = *client.IDTokenSignedResponseAlg
	}

	if client.ScopeClaimMappings != nil {
		var mappings map[string][]string
		if err := json.Unmarshal(client.ScopeClaimMappings, &mappings); err == nil {
			params.ScopeClaimMappings = mappings
		}
	}

	if client.ClaimMappers != nil {
		var extraClaims map[string]any
		if err := json.Unmarshal(client.ClaimMappers, &extraClaims); err == nil {
			// Strip reserved names first. These mappers are operator-configured and
			// merged into the token last, so without this a mapper of
			// {"sub":"<victim>","permissions":["*"],"exp":9999999999} would yield a
			// correctly-signed token impersonating any subject, in any tenant, that
			// never expires.
			params.ExtraClaims = jwt.SanitizeClientClaimMappers(extraClaims)
		}
	}

	for _, claim := range tokenPolicy.AdditionalIDTokenClaims {
		switch claim {
		case "tenant_id":
			// Stamp the tenant's opaque UUID, never the internal PK (least-disclosure
			// per RFC 9068). The resolver rides on the request ctx (ARC-003).
			if client != nil && client.TenantID > 0 {
				if s := shared.TenantUUIDStringByID(ctx, client.TenantID); s != "" {
					if params.ExtraClaims == nil {
						params.ExtraClaims = map[string]any{}
					}
					params.ExtraClaims["tenant_id"] = s
				}
			}
		case "roles":
			if len(userRoles) > 0 {
				if params.ExtraClaims == nil {
					params.ExtraClaims = map[string]any{}
				}
				params.ExtraClaims["roles"] = userRoles
			}
		}
	}

	return params
}

func parseScopes(scope string) []string {
	if scope == "" {
		return nil
	}
	parts := strings.Fields(scope)
	if len(parts) == 0 {
		return nil
	}
	return parts
}

func hasOfflineAccess(scope string) bool {
	return hasScope(scope, "offline_access")
}

// consentedPermissions keeps the permissions that were granted as scopes.
func consentedPermissions(perms []string, scope string) []string {
	var kept []string
	for _, p := range perms {
		if hasScope(scope, p) {
			kept = append(kept, p)
		}
	}
	return kept
}

// maxPermissionsClaim caps the `permissions` claim; past it the token is
// refused, so the caller must name a narrower scope or audience (IAM-011).
const maxPermissionsClaim = 256

func tooManyPermissions() *apperror.OAuthError {
	return apperror.NewOAuthInvalidTarget("the token would carry too many permissions; request a narrower scope")
}

// scopedPermissions narrows perms to the permissions a requested scope names
// (RFC 6749 §3.3, "narrower"). Permission names always contain ':' and OIDC
// scopes never do, so a scope with no ':' token leaves perms as they are.
func scopedPermissions(perms []string, scope string) []string {
	if !strings.Contains(scope, ":") {
		return perms
	}
	return consentedPermissions(perms, scope)
}

func hasScope(scope, want string) bool {
	for _, s := range parseScopes(scope) {
		if s == want {
			return true
		}
	}
	return false
}

func roleNames(user *User) []string {
	if user == nil || len(user.Roles) == 0 {
		return nil
	}
	names := make([]string, len(user.Roles))
	for i, r := range user.Roles {
		names[i] = r.Name
	}
	return names
}

// permissionNamesForAudience is the `permissions` claim of a user's access
// token addressed to apiAudience; the client domain owns the rule (IAM-012).
func (s *oauthTokenService) permissionNamesForAudience(ctx context.Context, user *User, client *Client, apiAudience string) ([]string, error) {
	if s == nil || s.audiences == nil || user == nil || client == nil {
		return nil, nil
	}
	return s.audiences.UserPermissionNamesForAudience(ctx, user.UserID, client.TenantID, client.ClientID, apiAudience)
}
