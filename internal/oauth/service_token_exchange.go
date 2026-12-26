package oauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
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
	// tokenTypeAccessToken is the RFC 8693 token type URI for access tokens.
	tokenTypeAccessToken = "urn:ietf:params:oauth:token-type:access_token" // #nosec G101 -- a protocol identifier or name, not a credential
	// tokenTypeIDTokenURI and tokenTypeRefreshTokenURI are accepted by the DTO
	// validator as syntactically valid subject_token_type values, so the service
	// has to name them to refuse them.
	tokenTypeIDTokenURI      = "urn:ietf:params:oauth:token-type:id_token"      // #nosec G101 -- a protocol identifier or name, not a credential
	tokenTypeRefreshTokenURI = "urn:ietf:params:oauth:token-type:refresh_token" // #nosec G101 -- a protocol identifier or name, not a credential
)

var (
	// Both the subject and the actor token are validated with the ACCESS-token
	// validator. The generic jwt.ValidateTokenWithContext deliberately does not
	// check what kind of token it was handed, so using it here meant an ID token —
	// which every relying party is handed by design — could be exchanged for a
	// first-class access token for its subject.
	oauthTokenExchangeValidateTokenWithContext = jwt.ValidateAccessTokenWithContext
)

// OAuthTokenExchangeService handles the Token Exchange grant (RFC 8693).
type OAuthTokenExchangeService interface {
	// Exchange validates the subject_token and issues a new token of the
	// requested type. Supports access-token-for-access-token exchanges within
	// the same authorization server.
	Exchange(ctx context.Context, req OAuthTokenExchangeRequestDTO, creds OAuthClientCredentials) (*OAuthTokenExchangeResponseDTO, *apperror.OAuthError)
}

type oauthTokenExchangeService struct {
	assertionReplay *ClientAssertionReplay // nil → every client assertion is refused
	db              *gorm.DB
	clientRepo      ClientRepository
	// audiences is the client domain's API-audience rule (client_apis).
	audiences           ExchangeAudiences
	userRepo            UserRepository
	authEventService    authevent.AuthEventService
	exchangeRepo        OAuthTokenExchangeRepository
	securitySettingRepo secpolicy.SecuritySettingRepository
	minter              AccessTokenMinter
	// upstream performs the external-to-internal exchange (subject_issuer)
	// through the idp domain; nil refuses subject_issuer.
	upstream UpstreamTokenExchanger
}

// NewOAuthTokenExchangeService creates a new OAuthTokenExchangeService.
func NewOAuthTokenExchangeService(
	db *gorm.DB,
	clientRepo ClientRepository,
	audiences ExchangeAudiences,
	userRepo UserRepository,
	authEventService authevent.AuthEventService,
	exchangeRepo OAuthTokenExchangeRepository,
	upstream UpstreamTokenExchanger,
	minter AccessTokenMinter,
	assertionReplay *ClientAssertionReplay,
	securitySettingRepo ...secpolicy.SecuritySettingRepository,
) OAuthTokenExchangeService {
	var settings secpolicy.SecuritySettingRepository
	if len(securitySettingRepo) > 0 {
		settings = securitySettingRepo[0]
	}
	return &oauthTokenExchangeService{
		assertionReplay:     assertionReplay,
		db:                  db,
		clientRepo:          clientRepo,
		audiences:           audiences,
		userRepo:            userRepo,
		authEventService:    authEventService,
		exchangeRepo:        exchangeRepo,
		securitySettingRepo: settings,
		minter:              minter,
		upstream:            upstream,
	}
}

// Exchange implements OAuthTokenExchangeService.
func (s *oauthTokenExchangeService) Exchange(ctx context.Context, req OAuthTokenExchangeRequestDTO, creds OAuthClientCredentials) (*OAuthTokenExchangeResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_token_exchange.exchange")
	defer span.End()
	span.SetAttributes(
		attribute.String("oauth.client_id", creds.ClientID),
		attribute.String("oauth.subject_token_type", req.SubjectTokenType),
	)

	// Authenticate the requesting client.
	client, oerr := authenticateOAuthClient(ctx, s.db, s.authEventService, s.assertionReplay, creds)
	if oerr != nil {
		span.SetStatus(codes.Error, "client auth failed")
		return nil, oerr
	}

	if !clientHasGrant(client, GrantTypeTokenExchange) {
		span.SetStatus(codes.Error, "grant not allowed")
		return nil, apperror.NewOAuthUnauthorizedClient("client is not authorized for token-exchange grant")
	}

	if req.SubjectIssuer != "" {
		return exchangeUpstreamToken(ctx, s.upstream, req, client)
	}

	// RFC 8693 §2.1: subject_token_type declares what was presented, and the server
	// must honour it. Only access tokens this server issued can be exchanged: an
	// ID token is an authentication receipt handed to the relying party (OIDC Core
	// §2) and a refresh token is a credential, so exchanging either would turn a
	// token the client legitimately holds into authority it was never granted.
	switch req.SubjectTokenType {
	case tokenTypeAccessToken, subjectTokenTypeJWT:
	case tokenTypeIDTokenURI, tokenTypeRefreshTokenURI:
		span.SetStatus(codes.Error, "unsupported subject_token_type")
		return nil, apperror.NewOAuthInvalidRequest("only access tokens may be exchanged as subject_token")
	default:
		span.SetStatus(codes.Error, "unsupported subject_token_type")
		return nil, apperror.NewOAuthInvalidRequest("unsupported subject_token_type")
	}

	// Validate the subject token.
	claims, err := oauthTokenExchangeValidateTokenWithContext(ctx, req.SubjectToken)
	if errors.Is(err, jwt.ErrRevocationUnknown) {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if err != nil {
		span.SetStatus(codes.Error, "subject token invalid")
		return nil, apperror.NewOAuthInvalidGrant("subject_token is invalid or expired")
	}

	subjectSub, ok := claims["sub"].(string)
	if !ok || subjectSub == "" {
		span.SetStatus(codes.Error, "subject claim missing")
		return nil, apperror.NewOAuthInvalidGrant("subject_token is missing the sub claim")
	}

	// Tenant binding. Every access token this server mints carries provider_id =
	// the issuing tenant's slug (see tokenRealm), and it is non-empty by
	// construction because GenerateAccessToken rejects an empty providerID.
	// Without this check any tenant's token was exchangeable by any other
	// tenant's client — one process-wide signing key means the signature alone
	// proves nothing about which tenant the assertion came from.
	if oerr := assertSameTenantToken(claims, client); oerr != nil {
		span.SetStatus(codes.Error, "subject token tenant mismatch")
		return nil, oerr
	}
	// The subject token must be the requester's own: issued to it, or addressed
	// to it or to an API of the service it runs. Same-tenant alone let any
	// client holding the grant turn another app's token into its own (OAU-019).
	if !subjectTokenAddressedTo(ctx, s.audiences, claims, client) {
		span.SetStatus(codes.Error, "subject token not addressed to the requester")
		return nil, apperror.NewOAuthInvalidGrant("subject_token was not issued to or addressed to this client")
	}

	// Determine the issued token type; default to access_token.
	issuedTokenType := req.RequestedTokenType
	if issuedTokenType == "" {
		issuedTokenType = tokenTypeAccessToken
	}

	// Only access_token issuance is supported for now.
	if issuedTokenType != tokenTypeAccessToken {
		span.SetStatus(codes.Error, "unsupported requested_token_type")
		return nil, apperror.NewOAuthInvalidRequest("only access_token issuance is supported as requested_token_type")
	}

	clientIdentifier := resolveClientIdentifier(client)

	// The caller's `audience`/`resource` used to be copied straight onto the token,
	// so a client could mint a token addressed to any resource server it liked and
	// that resource server's `aud` check would pass. It must name an API the client
	// is actually granted (client_apis), or nothing at all.
	audience, oerr := resolveRequestedAudience(ctx, s.audiences, client, req.Audience, req.Resource)
	if oerr != nil {
		span.SetStatus(codes.Error, "audience not allowed")
		return nil, oerr
	}

	scope := req.Scope
	if scope == "" {
		if s, ok := claims["scope"].(string); ok {
			scope = s
		}
	}
	if req.Scope != "" {
		if sourceScope, ok := claims["scope"].(string); ok {
			if oerr := validateRequestedScopesSubset(req.Scope, sourceScope); oerr != nil {
				return nil, oerr
			}
		}
	}
	if oerr := validateClientAllowedScopes(client, scope); oerr != nil {
		span.SetStatus(codes.Error, "scope not allowed")
		return nil, oerr
	}

	// RFC 8693 §4.1: delegation is only a delegation if the actor is
	// authenticated and recorded. actor_token used to be read for one purpose —
	// labelling the audit row "delegation" — with no signature check, no binding
	// to the authenticated client and no `act` claim on the result, so the
	// delegation chain the RFC requires simply did not exist.
	actorClaims, oerr := s.validateActorToken(ctx, req, client)
	if oerr != nil {
		span.SetStatus(codes.Error, "actor token invalid")
		return nil, oerr
	}

	// Delegation (RFC 8693 §1.1, IAM-019): the subject_token is a USER's token and
	// the issued token names that user by their tenant-wide UUID. The subject's sub
	// is pairwise to the client the user signed in to, and the issued token is
	// addressed to the actor, so the pairwise value would resolve to nobody there.
	issuedSub := subjectSub
	if actorClaims != nil {
		subjectUser, oerr := s.delegatingUser(ctx, claims, subjectSub)
		if oerr != nil {
			span.SetStatus(codes.Error, "subject is not an active user")
			return nil, oerr
		}
		issuedSub = subjectUser.UserUUID.String()
	}

	// The exchanged token carries no roles: the subject's are not loaded here.
	accessTokenOpts := oauthAccessTokenOptions(ctx, s.securitySettingRepo, client, nil)
	// Never outlive the subject token, or chained exchanges launder a
	// short-lived token into an endless one (OAU-019).
	expiresIn := oauthAccessTokenExpiresIn(ctx, s.securitySettingRepo, client)
	if exp, ok := claims["exp"].(float64); ok {
		if left := int64(exp) - time.Now().Unix(); left < expiresIn {
			expiresIn = left
		}
	}
	if expiresIn <= 0 {
		return nil, apperror.NewOAuthInvalidGrant("subject_token is invalid or expired")
	}
	accessTokenOpts.AccessTokenTTL = time.Duration(expiresIn) * time.Second
	// A DPoP-bound subject token stays bound: the exchange needs a proof over the
	// same key, and the new token is bound to it, or a stolen DPoP token could
	// be laundered into a bearer one (OAU-038).
	tokenType := tokenTypeBearer
	if cnf, ok := claims["cnf"].(map[string]any); ok {
		if jkt, _ := cnf["jkt"].(string); jkt != "" {
			if subtle.ConstantTimeCompare([]byte(jkt), []byte(req.DPoPThumbprint)) != 1 {
				span.SetStatus(codes.Error, "dpop proof missing or for another key")
				return nil, apperror.NewOAuthInvalidGrant("subject_token is bound to a DPoP key; a DPoP proof with that key is required")
			}
			accessTokenOpts.DPoPThumbprint = jkt
			tokenType = "DPoP"
		}
	}
	accessTokenOpts.AMR = amrClaimValues(claims["amr"])
	if acr, ok := claims["acr"].(string); ok {
		accessTokenOpts.ACR = acr
	}
	// The subject's auth_time rides along so step-up freshness is measured from
	// the user's real proof, never reset by the exchange.
	if at, ok := claims["auth_time"].(float64); ok && at > 0 {
		accessTokenOpts.AuthTime = time.Unix(int64(at), 0)
	}
	// Carry the subject token's session through the exchange. Stamping
	// sub_type=exchange unconditionally made the issued token SESSIONLESS to the
	// session middleware, so a client holding the token-exchange grant could
	// launder a session-bound user token into one that survives logout, "sign out
	// everywhere", session revocation and password change for its full TTL.
	// The sessionless label is now only used when the subject token genuinely has
	// no session behind it (a machine principal, or another sessionless grant).
	if sid, ok := claims["sid"].(string); ok && sid != "" {
		accessTokenOpts.SessionID = sid
	} else {
		accessTokenOpts.SubjectType = subjectTypeExchange
	}
	if actorClaims != nil {
		if accessTokenOpts.ExtraClaims == nil {
			accessTokenOpts.ExtraClaims = map[string]any{}
		}
		// act.sub is the actor CLIENT (RFC 8693 §4.1): the party that
		// authenticated here and presented its own token as actor_token.
		accessTokenOpts.ExtraClaims["act"] = map[string]any{"sub": actorClaims.ClientID}
		// The actor's service identity is what the PDP evaluates; the delegating
		// user then bounds it (gRPC interceptor and Authorize).
		accessTokenOpts.Service = actorClaims.Service
	}

	newToken, err := s.minter.MintAccessToken(ctx, jwt.AccessTokenRequest{
		Subject:    issuedSub,
		Scope:      scope,
		ClientID:   clientIdentifier,
		Audience:   audience,
		Realm:      tokenRealm(client),
		TenantUUID: tokenTenantUUID(ctx, client),
		Options:    accessTokenOpts,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token generation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    client.TenantID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeOAuthTokenExchange,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Token exchange completed"),
	})

	// B2: Record the exchange for audit. Best-effort — do not fail the exchange if this fails.
	if s.exchangeRepo != nil {
		exchangeType := "impersonation"
		if actorClaims != nil {
			exchangeType = "delegation"
		}
		record := &OAuthTokenExchange{
			TenantID:           client.TenantID,
			ActorClientID:      client.ClientID,
			ExchangeType:       exchangeType,
			SubjectTokenType:   req.SubjectTokenType,
			RequestedTokenType: issuedTokenType,
			Scope:              parseScopeFields(scope),
			IPAddress:          ptr.PtrOrNil(middleware.ClientIPFromContext(ctx)),
			IssuedJTI:          ptr.PtrOrNil(tokenJTI(newToken)),
		}
		s.fillExchangeSubject(ctx, record, claims, subjectSub)
		if err := s.exchangeRepo.Record(ctx, record); err != nil {
			span.RecordError(err)
			// Intentionally not returning — audit failure must not block the exchange.
		}
	}

	span.SetStatus(codes.Ok, "")
	return &OAuthTokenExchangeResponseDTO{
		AccessToken:     newToken,
		IssuedTokenType: issuedTokenType,
		TokenType:       tokenType,
		ExpiresIn:       expiresIn,
		Scope:           scope,
	}, nil
}

// subjectTokenAddressedTo reports whether claims belong to the requesting
// client: its client_id or aud is the requester, or its aud is an API of the
// service the requester is linked to (a resource server exchanging the token
// it received, on behalf of the user).
func subjectTokenAddressedTo(ctx context.Context, audiences ExchangeAudiences, claims map[string]any, client *Client) bool {
	id := resolveClientIdentifier(client)
	if id == "" {
		return false
	}
	if cid, _ := claims["client_id"].(string); cid == id {
		return true
	}
	auds := assertionAudienceValues(claims["aud"])
	for _, aud := range auds {
		if aud == id {
			return true
		}
	}
	if client.ServiceID == nil || len(auds) == 0 || audiences == nil {
		return false
	}
	ok, err := audiences.IsServiceAPI(ctx, client.TenantID, *client.ServiceID, auds)
	return err == nil && ok
}

// exchangeActor is the authenticated party acting on the subject's behalf.
type exchangeActor struct {
	Sub      string
	ClientID string
	// Service is the actor token's svc claim ("" for a client with no service).
	Service string
}

// delegatingUser resolves the subject_token of a delegation to an active user.
// A service or other non-user subject cannot delegate.
// fillExchangeSubject records who the subject token belonged to (OAU-019):
// the client it was issued to and, for a user token, the user. Best-effort —
// a lookup miss leaves the column empty, it never fails the exchange.
func (s *oauthTokenExchangeService) fillExchangeSubject(ctx context.Context, record *OAuthTokenExchange, claims jwtlib.MapClaims, subjectSub string) {
	subjectClient, _ := claims["client_id"].(string)
	if subjectClient == "" || s.clientRepo == nil {
		return
	}
	if c, err := s.clientRepo.FindByIdentifier(ctx, subjectClient); err == nil && c != nil && c.TenantID == record.TenantID {
		record.SubjectClientID = &c.ClientID
	}
	if s.userRepo == nil {
		return
	}
	if u, err := s.userRepo.FindBySubAndClientID(ctx, subjectSub, subjectClient); err == nil && u != nil {
		record.SubjectUserID = &u.UserID
	}
}

// tokenJTI reads the jti of a token this server just signed.
func tokenJTI(token string) string {
	claims := jwtlib.MapClaims{}
	if _, _, err := jwtlib.NewParser().ParseUnverified(token, claims); err != nil {
		return ""
	}
	jti, _ := claims["jti"].(string)
	return jti
}

func (s *oauthTokenExchangeService) delegatingUser(ctx context.Context, claims jwtlib.MapClaims, subjectSub string) (*User, *apperror.OAuthError) {
	subjectClientID, _ := claims["client_id"].(string)
	if s.userRepo == nil || subjectClientID == "" {
		return nil, apperror.NewOAuthInvalidGrant("delegation requires a user's subject_token")
	}
	u, err := s.userRepo.FindBySubAndClientID(ctx, subjectSub, subjectClientID)
	if err != nil {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if u == nil || u.UserUUID == uuid.Nil || u.Status != shared.StatusActive {
		return nil, apperror.NewOAuthInvalidGrant("delegation requires an active user's subject_token")
	}
	return u, nil
}

// validateActorToken verifies the RFC 8693 actor_token and binds it to the
// client that authenticated at the token endpoint.
//
// Returns (nil, nil) when the request carries no actor_token — that is a plain
// impersonation exchange, which is still allowed.
func (s *oauthTokenExchangeService) validateActorToken(ctx context.Context, req OAuthTokenExchangeRequestDTO, client *Client) (*exchangeActor, *apperror.OAuthError) {
	if req.ActorToken == "" {
		return nil, nil
	}

	switch req.ActorTokenType {
	case tokenTypeAccessToken, subjectTokenTypeJWT:
	default:
		return nil, apperror.NewOAuthInvalidRequest("only access tokens may be presented as actor_token")
	}

	actorClaims, err := oauthTokenExchangeValidateTokenWithContext(ctx, req.ActorToken)
	if errors.Is(err, jwt.ErrRevocationUnknown) {
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	if err != nil {
		return nil, apperror.NewOAuthInvalidGrant("actor_token is invalid or expired")
	}

	if oerr := assertSameTenantToken(actorClaims, client); oerr != nil {
		return nil, apperror.NewOAuthInvalidGrant("actor_token was not issued to this tenant")
	}

	actorSub, _ := actorClaims["sub"].(string)
	if actorSub == "" {
		return nil, apperror.NewOAuthInvalidGrant("actor_token is missing the sub claim")
	}

	// The actor must be the party that authenticated. Accepting an actor_token
	// minted for a different client would let a caller name any principal as the
	// delegate and have this server attest to it.
	actorClientID, _ := actorClaims["client_id"].(string)
	if actorClientID == "" || actorClientID != resolveClientIdentifier(client) {
		return nil, apperror.NewOAuthInvalidGrant("actor_token was not issued to the authenticated client")
	}

	actorService, _ := actorClaims["svc"].(string)
	return &exchangeActor{Sub: actorSub, ClientID: actorClientID, Service: actorService}, nil
}

// assertSameTenantToken checks that a presented token was issued to the same
// tenant as the client that authenticated at the token endpoint.
//
// Fails CLOSED on a missing provider_id: a token this server issued always has
// one, so its absence means the token came from somewhere this check cannot
// reason about.
func assertSameTenantToken(claims jwtlib.MapClaims, client *Client) *apperror.OAuthError {
	providerID, _ := claims["provider_id"].(string)
	if providerID == "" || providerID != tokenRealm(client) {
		return apperror.NewOAuthInvalidGrant("subject_token was not issued to this tenant")
	}
	return nil
}

func amrClaimValues(raw any) []string {
	values, ok := raw.([]any)
	if !ok {
		return nil
	}
	amr := make([]string, 0, len(values))
	for _, value := range values {
		if s, ok := value.(string); ok && s != "" {
			amr = append(amr, s)
		}
	}
	return amr
}

// exchangeUpstreamToken is RFC 8693 with a subject_token from an upstream
// identity provider (Keycloak's external-to-internal exchange, IDP-029). The
// client is already authenticated and holds the token-exchange grant; the idp
// domain validates the token against the provider (an access token by its
// accepted audiences, an ID token by our upstream client id), enforces the
// provider's and the client connection's allow_token_exchange, makes the token
// single-use and resolves (or provisions) its user. It is the only way an
// upstream token reaches auth's API; see
// docs/adr/0004-upstream-idp-tokens-via-token-exchange.md.
func exchangeUpstreamToken(ctx context.Context, upstreamTokenExchanger UpstreamTokenExchanger, req OAuthTokenExchangeRequestDTO, client *Client) (*OAuthTokenExchangeResponseDTO, *apperror.OAuthError) {
	if upstreamTokenExchanger == nil {
		return nil, apperror.NewOAuthInvalidRequest("subject_issuer is not supported")
	}
	if req.ActorToken != "" {
		return nil, apperror.NewOAuthInvalidRequest("actor_token is not supported with subject_issuer")
	}
	if req.RequestedTokenType != "" && req.RequestedTokenType != tokenTypeAccessToken {
		return nil, apperror.NewOAuthInvalidRequest("only access_token issuance is supported as requested_token_type")
	}
	if req.SubjectTokenType == tokenTypeRefreshTokenURI {
		return nil, apperror.NewOAuthInvalidRequest("an upstream refresh token cannot be exchanged")
	}
	result, err := upstreamTokenExchanger.ExchangeUpstreamToken(ctx, UpstreamTokenExchangeInput{
		ProviderIdentifier: req.SubjectIssuer,
		SubjectToken:       req.SubjectToken,
		SubjectTokenType:   req.SubjectTokenType,
		ClientID:           resolveClientIdentifier(client),
		Audience:           req.Audience,
		Resource:           req.Resource,
	})
	if err != nil {
		var forbidden *apperror.ForbiddenError
		var unauthorized *apperror.UnauthorizedError
		var notFound *apperror.NotFoundError
		var validationErr *apperror.ValidationError
		var conflict *apperror.ConflictError
		switch {
		case errors.As(err, &forbidden):
			return nil, apperror.NewOAuthUnauthorizedClient(err.Error())
		case errors.As(err, &unauthorized), errors.As(err, &conflict):
			return nil, apperror.NewOAuthInvalidGrant(err.Error())
		case errors.As(err, &notFound), errors.As(err, &validationErr):
			return nil, apperror.NewOAuthInvalidRequest(err.Error())
		default:
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
	}
	return &OAuthTokenExchangeResponseDTO{
		AccessToken:     result.AccessToken,
		IssuedTokenType: tokenTypeAccessToken,
		TokenType:       tokenTypeBearer,
		ExpiresIn:       result.ExpiresIn,
	}, nil
}
