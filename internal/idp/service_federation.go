package idp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	oidclib "github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/oauth2"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const DefaultOIDCUserinfoEndpoint = "/userinfo"

// oidcClockSkewLeeway is the allowed clock skew when verifying upstream provider
// id_tokens. go-oidc's expiry check (t.Expiry.Before(now)) has no built-in
// tolerance, so a small clock difference between us and the IdP would spuriously
// reject freshly-issued tokens. We shift the verifier's notion of "now" slightly
// into the past via oidc.Config.Now, which the library supports natively. This
// only tolerates a bounded skew — it never disables the expiry check.
const oidcClockSkewLeeway = 1 * time.Minute

// oidcSkewedNow returns the clock function passed to oidc.Config.Now so token
// verification tolerates a small clock skew without weakening expiry enforcement.
func oidcSkewedNow() func() time.Time {
	return func() time.Time { return time.Now().Add(-oidcClockSkewLeeway) }
}

// errEmailCollision is returned by provisionUser when a verified email already
// belongs to an existing user and the account-link service is wired. The
// ResolveBrokerUser caller catches it and creates a confirmation request.
type errEmailCollision struct {
	tenantID           int64
	existingUserID     int64
	identityProviderID int64
	providerName       string
	providerSub        string
	providerEmail      string
	providerClaims     []byte
}

func (e *errEmailCollision) Error() string {
	return "account link required: email collision detected"
}

// handleEmailCollision converts an errEmailCollision surfaced from provisionUser
// into a caller-appropriate error for the direct-token federation flows
// (ExchangeExternalToken, HandleSAMLResponse). Those flows
// return tokens directly and have no redirect surface for the account-link
// confirmation UI, so they must NOT silently merge. When the account-link
// service is wired we still create the pending confirmation request (so the user
// can later confirm and link); either way we return a Conflict so the collision
// is surfaced for explicit resolution rather than silently linked. Returns nil
// when err is not a collision (the caller then handles the original error).
func (s *federationService) handleEmailCollision(ctx context.Context, err error) error {
	var collision *errEmailCollision
	if !errors.As(err, &collision) {
		return nil
	}
	if s.accountLinkSvc != nil {
		if _, initErr := s.accountLinkSvc.Initiate(ctx, authn.InitiateAccountLinkInput{
			TenantID:           collision.tenantID,
			ExistingUserID:     collision.existingUserID,
			IdentityProviderID: collision.identityProviderID,
			ProviderName:       collision.providerName,
			ProviderSubject:    collision.providerSub,
			ProviderEmail:      collision.providerEmail,
			ProviderClaims:     collision.providerClaims,
			IPAddress:          middleware.ClientIPFromContext(ctx),
		}); initErr != nil {
			return initErr
		}
	}
	return apperror.NewConflict("this email is already associated with an existing account; sign in and link this provider to continue")
}

var (
	errIdentityCreatedConcurrently = errors.New("external identity was created concurrently")

	idpValidateOIDCToken = (*federationService).validateOIDCToken
	idpOAuth2Exchange    = func(ctx context.Context, cfg *oauth2.Config, code string) (*oauth2.Token, error) {
		octx := context.WithValue(ctx, oauth2.HTTPClient, idpHTTPClientFactory())
		return cfg.Exchange(octx, code)
	}
	idpOAuth2GetUserinfo = func(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token, url string) (*http.Response, error) {
		octx := context.WithValue(ctx, oauth2.HTTPClient, idpHTTPClientFactory())
		return cfg.Client(octx, tok).Get(url)
	}
	idpOAuth2ExchangeWithPKCE = func(ctx context.Context, cfg *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
		octx := context.WithValue(ctx, oauth2.HTTPClient, idpHTTPClientFactory())
		return cfg.Exchange(octx, code, oauth2.SetAuthURLParam("code_verifier", verifier))
	}
	// idpOIDCDiscover resolves a provider's authorize/token endpoints via OIDC
	// discovery. It is a var so tests can stub it without network access.
	idpOIDCDiscover = func(ctx context.Context, issuer string) (authorize, token string, err error) {
		octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
		provider, perr := newOIDCProviderTolerant(octx, issuer)
		if perr != nil {
			return "", "", perr
		}
		ep := provider.Endpoint()
		return ep.AuthURL, ep.TokenURL, nil
	}
	idpGenerateIDTokenWithContext      = jwtlib.GenerateIDTokenWithContext
	idpGenerateRefreshTokenWithContext = jwtlib.GenerateRefreshTokenWithContext
)

// FederationService handles external identity provider flows:
// OIDC token exchange, JIT user provisioning, identity linking/unlinking,
// and home-realm discovery.
type FederationService interface {
	// ExchangeExternalToken validates an external OIDC ID token, finds or
	// provisions the user, and returns our own JWT. This is the entry point
	// for frontends that authenticate entirely with an upstream provider
	// (Google, Cognito, Auth0, …) and want to check permissions via our system.
	ExchangeExternalToken(ctx context.Context, req FederationTokenRequestDTO) (*LoginResponseDTO, error)
	// ExchangeUpstreamToken is the RFC 8693 exchange of an upstream token at
	// /oauth/token (subject_issuer), for an already authenticated client (IDP-029).
	ExchangeUpstreamToken(ctx context.Context, in UpstreamTokenExchangeInput) (*LoginResponseDTO, error)

	// LinkIdentity attaches an external provider identity to an already
	// authenticated user. If the identity is already linked to a different user,
	// the call fails.
	LinkIdentity(ctx context.Context, userID, tenantID int64, req LinkIdentityRequestDTO) (*IdentityDTO, error)

	// UnlinkIdentity removes an external provider identity from a user.
	// The built-in "default" identity cannot be removed.
	UnlinkIdentity(ctx context.Context, userID int64, identityUUIDStr string) error

	// AdminUnlinkIdentity removes an external provider identity from another
	// user on behalf of a tenant admin. The target user is resolved by UUID and
	// strictly scoped to the admin's tenant (a cross-tenant target is reported
	// as NotFound to avoid leaking existence); the actor recorded in the audit
	// trail is the admin (actorUserID), not the target user. The built-in
	// "default" identity cannot be removed.
	AdminUnlinkIdentity(ctx context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error

	// GetUserIdentities returns all identities (builtin + external) linked to a user.
	GetUserIdentities(ctx context.Context, userID int64) ([]IdentityDTO, error)

	// HomeRealmDiscoveryByClient resolves the tenant from the public client_id and
	// then performs home-realm discovery. This is the public-surface entry point —
	// the public API never accepts tenant_id, only client_id.
	HomeRealmDiscoveryByClient(ctx context.Context, clientID string, email string) (*HRDResponseDTO, error)

	// ResolveBrokerProvider returns the upstream OAuth2 authorize parameters for a
	// brokered identity provider (its authorization endpoint, client_id, and
	// scopes), decrypting the provider config and resolving the endpoint via the
	// explicit authorization_endpoint or OIDC discovery. No secrets are returned.
	ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*BrokerProviderInfo, error)
	// BrokerSAMLRequestURL starts the SAML leg of an /authorize?idp_hint
	// sign-in; the ACS finishes it at the OAuth broker callback (IDP-017).
	BrokerSAMLRequestURL(ctx context.Context, providerIdentifier, brokerState string) (string, error)

	// SetIdentityLinkStore wires the in-flight account-link request store.
	SetIdentityLinkStore(store IdentityLinkRequestStore)

	// SetTokenAudienceResolver wires the OAuth token endpoint's API-audience and
	// permissions rules into the federation token builder.
	SetTokenAudienceResolver(r TokenAudienceResolver)

	// StartIdentityLink begins attaching a provider identity to an already
	// signed-in account; CompleteIdentityLink finishes it. Neither issues a
	// session — see service_identity_link.go.
	StartIdentityLink(ctx context.Context, userID, tenantID, clientID int64, providerIdentifier, redirectURI string) (*StartIdentityLinkResult, error)
	CompleteIdentityLink(ctx context.Context, userID int64, state, code, redirectURI string) (*IdentityDTO, error)

	// ResolveBrokerUser exchanges an upstream provider authorization code (with
	// PKCE verifier), validates the returned id_token (nonce-checked when
	// present), provisions the user if needed, and returns the authenticated
	// maintainerd user and their identity sub. It does NOT mint tokens — the
	// caller (the broker flow) uses the resolved user to issue its own
	// authorization code.
	ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error)

	// HandleOIDCBackchannelLogout ends the local sessions an upstream OpenID
	// provider's logout token names (TOK-015).
	HandleOIDCBackchannelLogout(ctx context.Context, providerIdentifier, logoutToken string) error

	// TestConnection probes the unsaved IdP configuration: OIDC discovery and
	// JWKS endpoint validation. Reuses the SSRF-safe idpHTTPClient so external
	// probes cannot reach local network resources.
	TestConnection(ctx context.Context, req TestConnectionRequestDTO) (*TestConnectionResultDTO, error)

	// InitiateSAMLSSO generates a SAML AuthnRequest and returns the IdP redirect URL.
	// The returned URL includes the SAMLRequest query parameter (deflate+base64) and
	// a signed RelayState that carries the client context back to the ACS endpoint.
	InitiateSAMLSSO(ctx context.Context, in SAMLInitiateInput) (*SAMLInitiateResult, error)

	// HandleSAMLResponse validates the IdP-POST SAML Response, provisions or
	// authenticates the user, and returns a short-lived exchange code that the
	// frontend can use to obtain tokens without putting them in the URL.
	HandleSAMLResponse(ctx context.Context, r *http.Request, relayState string) (*SAMLCallbackResult, error)

	// ExchangeSAMLCode redeems a one-time SAML exchange code (issued by HandleSAMLResponse)
	// and returns the full login response (access token, refresh token, id token).
	ExchangeSAMLCode(ctx context.Context, in SAMLExchangeInput) (*LoginResponseDTO, error)

	// SAMLMetadata returns the SP metadata XML for the IdP identified by identifier.
	// IdPs import this XML to configure the trust relationship.
	SAMLMetadata(ctx context.Context, identifier string) ([]byte, error)

	// InitiateSAMLLogout starts SP-initiated SAML Single Logout: it revokes the
	// subject's local sessions and returns the IdP SLO URL (SAMLRequest + signed
	// RelayState) the browser should follow.
	InitiateSAMLLogout(ctx context.Context, in SAMLLogoutInitiateInput) (*SAMLLogoutInitiateResult, error)

	// HandleSAMLSingleLogout serves the SLO endpoint published in our SP
	// metadata. It consumes the IdP's LogoutResponse (completing an SP-initiated
	// logout) and honours an IdP-initiated LogoutRequest, answering it with a
	// LogoutResponse. Both directions require a valid signature from the
	// provider's configured certificate.
	HandleSAMLSingleLogout(ctx context.Context, r *http.Request, providerIdentifier string) (*SAMLSingleLogoutResult, error)

	// SetAccountLinkService injects the account-link service so the broker
	// provisioning path can create a confirmation request instead of silently
	// merging identities on an email collision.
	SetAccountLinkService(svc authn.AccountLinkRequestService)
}

type federationService struct {
	db                  *gorm.DB
	userRepo            UserRepository
	userIdentityRepo    UserIdentityRepository
	idpRepo             IdentityProviderRepository
	emailDomainRepo     IdentityProviderEmailDomainRepository
	clientRepo          ClientRepository
	userRoleRepo        UserRoleRepository
	roleRepo            RoleRepository
	authEventService    authevent.AuthEventService
	sessionService      authn.SessionService
	minter              AccessTokenMinter
	accountLinkSvc      authn.AccountLinkRequestService
	eventService        event.EventService
	securitySettingRepo secpolicy.SecuritySettingRepository
	samlStore           SAMLSessionStore
	// linkStore holds in-flight account-link requests. Nil disables linking.
	linkStore IdentityLinkRequestStore
	// audienceResolver validates a requested API audience and lists the user's
	// permissions on it. Nil refuses any requested audience.
	audienceResolver TokenAudienceResolver

	providerCache sync.Map
}

// SetTokenAudienceResolver implements FederationService.
func (s *federationService) SetTokenAudienceResolver(r TokenAudienceResolver) {
	s.audienceResolver = r
}

// SetIdentityLinkStore wires the store that holds in-flight account-link
// requests. A setter rather than another constructor parameter: the signature
// is already long, and internal/app must build the adapter after both the idp
// and oauth repositories exist.
func (s *federationService) SetIdentityLinkStore(store IdentityLinkRequestStore) {
	s.linkStore = store
}

func NewFederationService(
	db *gorm.DB,
	userRepo UserRepository,
	userIdentityRepo UserIdentityRepository,
	idpRepo IdentityProviderRepository,
	emailDomainRepo IdentityProviderEmailDomainRepository,
	clientRepo ClientRepository,
	userRoleRepo UserRoleRepository,
	roleRepo RoleRepository,
	authEventService authevent.AuthEventService,
	eventService event.EventService,
	securitySettingRepo secpolicy.SecuritySettingRepository,
	samlStore SAMLSessionStore,
	minter AccessTokenMinter,
	sessionService ...authn.SessionService,
) FederationService {
	var sessions authn.SessionService
	if len(sessionService) > 0 {
		sessions = sessionService[0]
	}
	return &federationService{
		db:                  db,
		userRepo:            userRepo,
		userIdentityRepo:    userIdentityRepo,
		idpRepo:             idpRepo,
		emailDomainRepo:     emailDomainRepo,
		clientRepo:          clientRepo,
		userRoleRepo:        userRoleRepo,
		roleRepo:            roleRepo,
		authEventService:    authEventService,
		sessionService:      sessions,
		eventService:        eventService,
		securitySettingRepo: securitySettingRepo,
		samlStore:           samlStore,
		minter:              minter,
	}
}

// SetAccountLinkService implements FederationService.
func (s *federationService) SetAccountLinkService(svc authn.AccountLinkRequestService) {
	s.accountLinkSvc = svc
}

// buildOIDCConfig unmarshals the non-secret JSONB config (endpoints / scopes /
// attribute_mapping). Issuer, provider client_id and the client secret are NOT
// part of this struct — read them off the model columns (idp.IssuerOrEmpty(),
// idp.ProviderClientIDOrEmpty(), idp.DecryptedProviderClientSecret()).
func buildOIDCConfig(idp *IdentityProvider) (OIDCProviderConfig, error) {
	var cfg OIDCProviderConfig
	if len(idp.Config) > 0 {
		if err := json.Unmarshal(idp.Config, &cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

// Token exchange

func (s *federationService) ExchangeExternalToken(ctx context.Context, req FederationTokenRequestDTO) (*LoginResponseDTO, error) {
	return s.exchangeExternalToken(ctx, req, false, false)
}

// exchangeExternalToken is /federation/token and, through ExchangeUpstreamToken,
// the RFC 8693 upstream exchange at /oauth/token (IDP-029). accessToken: the
// token is an upstream access token, validated as one. clientAuthenticated: the
// OAuth token endpoint already authenticated req.ClientID with its own method.
func (s *federationService) exchangeExternalToken(ctx context.Context, req FederationTokenRequestDTO, accessToken, clientAuthenticated bool) (*LoginResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.exchange_external_token")
	defer span.End()
	span.SetAttributes(attribute.String("provider_identifier", req.ProviderIdentifier))

	// 1. Look up the configured external IDP.
	idp, err := s.idpRepo.FindByIdentifier(ctx, req.ProviderIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}
	// Off unless an admin enabled it for this provider. Before, every "Sign in
	// with X" connection silently exposed this exchange as well (IDP-015).
	if !idp.AllowTokenExchange {
		return nil, apperror.NewForbidden("token exchange is not enabled for this identity provider")
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil || idp.IssuerOrEmpty() == "" {
		return nil, apperror.NewValidation("identity provider is not configured for OIDC")
	}

	// 2. Validate the external ID token using OIDC discovery.
	// Uses the same idpValidateOIDCToken shared with resolveFederatedPrincipal.
	var claims map[string]interface{}
	if accessToken {
		claims, err = idpValidateUpstreamAccessToken(s, ctx, idp, cfg, req.ExternalToken)
	} else {
		claims, err = idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), req.ExternalToken)
	}
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "oidc validation failed")
		return nil, apperror.NewUnauthorized("external token validation failed")
	}
	if err := s.consumeExternalToken(ctx, req.ExternalToken, claims); err != nil {
		return nil, err
	}

	externalSub := stringClaim(claims, "sub")
	if externalSub == "" {
		return nil, apperror.NewValidation("external token missing 'sub' claim")
	}
	span.SetAttributes(attribute.String("external_sub", externalSub))

	// 3. Build metadata from claims with attribute mapping.
	meta := extractMetadata(claims, cfg.AttributeMapping)
	email := meta.Email
	if email == "" {
		email = stringClaim(claims, "email")
	}

	// 4. Resolve the client lazily. Unknown identities should still honor the
	// JIT-disabled branch without requiring a client lookup, but JIT writes must
	// never happen before the client/provider connection is proven.
	var client *Client
	resolveClient := func() (*Client, error) {
		if client != nil {
			return client, nil
		}
		if s.clientRepo == nil {
			return nil, apperror.NewNotFound("client not found for this provider")
		}

		found, lookupErr := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, req.ClientID, req.ProviderIdentifier)
		if lookupErr != nil {
			return nil, apperror.NewInternal("client lookup failed", lookupErr)
		}
		// There is deliberately no fallback here. This used to retry the lookup
		// against the tenant's DEFAULT identity provider and accept whatever it
		// found, which meant a client not connected to the requesting provider
		// still authenticated as long as it was connected to the default one —
		// and, once the lookup started rejecting disabled connections, it became
		// the way to route around a connection an admin had just disabled.
		// A client is reachable from a provider only via an enabled connection.
		if found == nil {
			return nil, apperror.NewNotFound("client not found for this provider")
		}
		// The connection must allow this client to exchange the provider's
		// tokens, and a confidential client must prove it is that client
		// (IDP-015, Keycloak's per-client token-exchange permission).
		grant, grantErr := s.clientRepo.FindTokenExchangeGrant(ctx, req.ClientID, req.ProviderIdentifier)
		if grantErr != nil {
			return nil, apperror.NewInternal("client lookup failed", grantErr)
		}
		if grant == nil || !grant.AllowTokenExchange {
			return nil, apperror.NewForbidden("this client may not exchange tokens from this identity provider")
		}
		if !clientAuthenticated && !grant.authenticates(req.ClientSecret, time.Now()) {
			return nil, apperror.NewUnauthorized("client authentication failed")
		}
		client = found
		return client, nil
	}

	// 5. Find or provision the user — same logic as resolveFederatedPrincipal
	// (shared validation/JIT path: idpValidateOIDCToken → extractMetadata →
	// find-or-provision via provisionUser/refreshMetadata).
	var user *User
	var isNew bool

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		existing, err := txUserIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if err != nil {
			return apperror.NewInternal("identity lookup failed", err)
		}

		if existing != nil {
			user, err = txUserRepo.FindByID(ctx, existing.UserID)
			if err != nil || user == nil {
				return apperror.NewInternal("user not found for existing identity", err)
			}
			if err := assertUserCanAuthenticate(user); err != nil {
				return err
			}
			_ = s.refreshMetadata(tx, existing, meta)
		} else {
			// JIT is NOT gated here. provisionUser enforces it in ONE place, and
			// crucially it checks the email collision FIRST — so an existing account
			// reached by a new provider's email is routed to account-linking (see
			// handleEmailCollision below) rather than being refused by a premature
			// JIT check. Gating here pre-empted that and blocked existing users from
			// linking whenever JIT was off.
			resolvedClient, clientErr := resolveClient()
			if clientErr != nil {
				return clientErr
			}
			var provisionErr error
			user, isNew, provisionErr = s.provisionUser(ctx, tx, idp, externalSub, email, meta, &resolvedClient.ClientID)
			if provisionErr != nil {
				return provisionErr
			}
		}
		return nil
	})
	if errors.Is(err, errIdentityCreatedConcurrently) {
		user, _, err = s.resolveExistingUserIdentity(ctx, idp, externalSub, false)
	}
	if collisionErr := s.handleEmailCollision(ctx, err); collisionErr != nil {
		return nil, collisionErr
	}
	if err != nil {
		return nil, err
	}
	if client == nil {
		client, err = resolveClient()
		if err != nil {
			return nil, err
		}
	}

	// 6. authevent.Log auth event.
	userID := user.UserID
	desc := fmt.Sprintf("external login via %s", idp.Provider)
	if isNew {
		desc = fmt.Sprintf("JIT-provisioned via %s", idp.Provider)
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(desc),
	})

	span.SetStatus(codes.Ok, "")
	return s.generateTokens(ctx, user, client, req.Audience, req.Resource, false)
}

// federationTokenReplayPrefix namespaces the single-use marker of an upstream
// ID token exchanged at /federation/token.
const federationTokenReplayPrefix = "federation:exchanged:"

// consumeExternalToken makes an upstream ID token single-use here: its hash is
// recorded until the token expires, and a second exchange is refused, so a
// captured ID token cannot mint session after session (IDP-015).
func (s *federationService) consumeExternalToken(ctx context.Context, rawToken string, claims map[string]any) error {
	if s.samlStore == nil {
		return apperror.NewInternal("token replay store not configured", nil)
	}
	ttl := time.Minute
	if exp, ok := claims["exp"].(float64); ok {
		if d := time.Until(time.Unix(int64(exp), 0)); d > ttl {
			ttl = d
		}
	}
	sum := sha256.Sum256([]byte(rawToken))
	stored, err := s.samlStore.SetSessionNX(ctx, federationTokenReplayPrefix+hex.EncodeToString(sum[:]), true, ttl)
	if err != nil {
		return apperror.NewInternal("failed to record token use", err)
	}
	if !stored {
		return apperror.NewUnauthorized("external token has already been exchanged")
	}
	return nil
}

// Generic OAuth2 authorization code flow

// resolveTokenEndpoint returns the provider's token endpoint: explicit
// token_endpoint → OIDC discovery → issuer-based legacy default. Providers
// like Google/Facebook/Cognito whose token endpoint is not at the issuer root
// are now resolved automatically via discovery.
func resolveTokenEndpoint(ctx context.Context, issuer string, cfg OIDCProviderConfig) string {
	if e := strings.TrimSpace(cfg.TokenEndpoint); e != "" {
		return e
	}
	if iss := strings.TrimSpace(issuer); iss != "" {
		if _, token, err := idpOIDCDiscover(ctx, iss); err == nil && strings.TrimSpace(token) != "" {
			return token
		}
	}
	return strings.TrimRight(issuer, "/") + "/oauth/token"
}

// Identity linking / unlinking

func (s *federationService) LinkIdentity(ctx context.Context, userID, tenantID int64, req LinkIdentityRequestDTO) (*IdentityDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.link_identity")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("user.id", userID),
		attribute.String("provider_identifier", req.ProviderIdentifier),
	)

	idp, err := s.idpRepo.FindByIdentifier(ctx, req.ProviderIdentifier)
	// Identifiers are global: without the tenant check a user could attach an
	// identity at another tenant's provider and then sign in to that tenant
	// (same guard as StartIdentityLink).
	if err != nil || idp == nil || idp.TenantID != tenantID {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil || idp.IssuerOrEmpty() == "" {
		return nil, apperror.NewValidation("identity provider is not configured for OIDC")
	}

	claims, err := idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), req.ExternalToken)
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		// Verifier errors carry discovery URLs and resolved IPs; keep them server-side.
		slog.Warn("identity link token validation failed", "provider", idp.Provider, "err", err.Error())
		return nil, apperror.NewUnauthorized("external token validation failed")
	}

	externalSub := stringClaim(claims, "sub")
	if externalSub == "" {
		return nil, apperror.NewValidation("external token missing 'sub' claim")
	}

	meta := extractMetadata(claims, cfg.AttributeMapping)
	span.SetStatus(codes.Ok, "")
	return s.attachResolvedIdentity(ctx, userID, idp, externalSub, meta)
}

// authenticates reports whether secret proves the caller is the client: a
// public client (auth method none) has no secret to prove; every other client
// must present its current secret, or the previous one while it is still in its
// rotation grace period. A client that authenticates only with a key
// (private_key_jwt) cannot use this endpoint.
func (g *TokenExchangeGrant) authenticates(secret string, now time.Time) bool {
	if g.TokenEndpointAuthMethod == "none" {
		return true
	}
	if secret == "" {
		return false
	}
	if g.SecretHash != nil && security.CompareClientSecret(secret, *g.SecretHash) {
		return true
	}
	return g.PreviousSecretHash != nil && g.PreviousSecretExpiresAt != nil && now.Before(*g.PreviousSecretExpiresAt) &&
		security.CompareClientSecret(secret, *g.PreviousSecretHash)
}

// attachResolvedIdentity attaches an already-resolved external identity
// (provider + sub + metadata) to userID, enforcing the "already linked to a
// different account" guard and emitting the link events. Shared by OIDC token
// linking (LinkIdentity) and OAuth2-only broker linking (linkOAuth2OnlyIdentity)
// so both paths behave identically and neither can silently steal an identity
// already claimed by another account.
func (s *federationService) attachResolvedIdentity(ctx context.Context, userID int64, idp *IdentityProvider, externalSub string, meta IdentityMetadata) (*IdentityDTO, error) {
	if strings.TrimSpace(externalSub) == "" {
		return nil, apperror.NewValidation("provider did not return a subject identifier")
	}
	// Ensure this external identity isn't already claimed by another user.
	// (tenant, sub) is the uniqueness key, so a row held by another user or by
	// another provider in this tenant can never be this link.
	existing, err := s.userIdentityRepo.FindByTenantAndSub(ctx, idp.TenantID, externalSub)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if existing.UserID != userID || existing.IdentityProviderID != idp.IdentityProviderID {
			return nil, apperror.NewValidation("this external identity is already linked to a different account")
		}
		// Already linked to this user — idempotent success.
		return identityToDTO(existing), nil
	}

	metaJSON, _ := json.Marshal(meta)
	identity := &UserIdentity{
		UserID:             userID,
		TenantID:           idp.TenantID,
		IdentityProviderID: idp.IdentityProviderID,
		Provider:           idp.Provider,
		Sub:                externalSub,
		Metadata:           datatypes.JSON(metaJSON),
	}

	var created *UserIdentity
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		c, e := s.userIdentityRepo.WithTx(tx).Create(ctx, identity)
		if e != nil {
			return e
		}
		created = c
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeIdentityLinked, 1, idp.TenantID,
			).SetActor(&userID).SetSubject(&created.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, apperror.NewInternal("failed to link identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("linked external identity: %s", idp.Provider)),
	})
	// Tell the account holder a new way into the account exists (IDP-003/IDP-005).
	if s.userRepo != nil {
		if user, uerr := s.userRepo.FindByID(ctx, userID); uerr == nil && user != nil {
			email.SendSecurityNotice(ctx, s.db, idp.TenantID, user.Email, email.NoticeIdentityLinked)
		}
	}
	return identityToDTO(created), nil
}

// linkOAuth2OnlyIdentity completes a settings-initiated link for a pure-OAuth2
// provider (github/facebook/twitter) that issues no id_token: it exchanges the
// code, reads the profile from the userinfo endpoint (the same resolver the
// sign-in broker uses), and attaches the identity to the already-signed-in user.
func (s *federationService) linkOAuth2OnlyIdentity(ctx context.Context, userID int64, idp *IdentityProvider, cfg OIDCProviderConfig, clientSecret, code, pkceVerifier, redirectURI string) (*IdentityDTO, error) {
	oauth2Cfg := &oauth2.Config{
		ClientID:     idp.ProviderClientIDOrEmpty(),
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Endpoint: oauth2.Endpoint{
			TokenURL:  resolveTokenEndpoint(ctx, idp.IssuerOrEmpty(), cfg),
			AuthStyle: profileFor(idp.Provider).tokenAuthStyle,
		},
		Scopes: cfg.Scopes,
	}
	// An empty verifier means this provider's leg ran without PKCE (LinkedIn is
	// OIDC so it never reaches here, but keep the same rule as the sign-in path).
	tok, err := func() (*oauth2.Token, error) {
		if pkceVerifier == "" {
			return idpOAuth2Exchange(ctx, oauth2Cfg, code)
		}
		return idpOAuth2ExchangeWithPKCE(ctx, oauth2Cfg, code, pkceVerifier)
	}()
	if err != nil {
		return nil, apperror.NewUnauthorized("failed to exchange authorization code")
	}
	claims, err := s.fetchUserinfoClaims(ctx, idp, cfg, oauth2Cfg, tok)
	if err != nil {
		return nil, err
	}
	return s.attachResolvedIdentity(ctx, userID, idp, stringClaim(claims, "sub"), extractMetadata(claims, cfg.AttributeMapping))
}

func (s *federationService) UnlinkIdentity(ctx context.Context, userID int64, identityUUIDStr string) error {
	ctx, span := tracer.Start(ctx, "federation.unlink_identity")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("user.id", userID),
		attribute.String("identity.uuid", identityUUIDStr),
	)

	identities, err := s.userIdentityRepo.FindByUserID(ctx, userID)
	if err != nil {
		return apperror.NewInternal("identity lookup failed", err)
	}

	var target *UserIdentity
	for i := range identities {
		if identities[i].UserIdentityUUID.String() == identityUUIDStr {
			target = &identities[i]
			break
		}
	}
	if target == nil {
		return apperror.NewNotFound("identity not found")
	}
	isBuiltin, err := s.isSystemBuiltinIdentity(ctx, target)
	if err != nil {
		return err
	}
	if isBuiltin {
		return apperror.NewValidation("the built-in identity cannot be unlinked")
	}
	if err := s.refuseLastSignInMethod(ctx, userID, identities, target); err != nil {
		return err
	}

	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.userIdentityRepo.WithTx(tx).DeleteByID(ctx, target.UserIdentityID); e != nil {
			return e
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeIdentityUnlinked, 1, target.TenantID,
			).SetActor(&userID).SetSubject(&target.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	}); err != nil {
		return apperror.NewInternal("failed to unlink identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &userID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("unlinked external identity: %s", target.Provider)),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

// errLastSignInMethod is what the identity app shows when self-service unlink
// would leave the account with no way to sign in.
const errLastSignInMethod = "this is your only way to sign in: set a password (use \"Forgot password\" on the sign-in page) or connect another account before disconnecting it"

// refuseLastSignInMethod keeps a self-service unlink from locking the user out
// (IDP-035). JIT users have no password, and the built-in identity carries no
// credential for them, so unlinking their only external identity left an
// account nobody could sign in to. Another external identity or a password is
// enough to proceed. Passkeys are MFA-only here, so they do not count.
func (s *federationService) refuseLastSignInMethod(ctx context.Context, userID int64, identities []UserIdentity, target *UserIdentity) error {
	for i := range identities {
		other := &identities[i]
		if other.UserIdentityID == target.UserIdentityID {
			continue
		}
		builtin, err := s.isSystemBuiltinIdentity(ctx, other)
		if err != nil {
			return err
		}
		if !builtin {
			return nil
		}
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return apperror.NewInternal("user lookup failed", err)
	}
	if user.Password != nil && *user.Password != "" {
		return nil
	}
	return apperror.NewValidation(errLastSignInMethod)
}

func (s *federationService) AdminUnlinkIdentity(ctx context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error {
	ctx, span := tracer.Start(ctx, "federation.admin_unlink_identity")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.Int64("actor.user.id", actorUserID),
		attribute.String("user.uuid", userUUID.String()),
		attribute.String("identity.uuid", identityUUID),
	)

	// Resolve the target user, strictly scoped to the admin's tenant. A missing
	// or cross-tenant target is reported as NotFound so we never leak whether a
	// user exists in another tenant.
	target, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		return apperror.NewInternal("user lookup failed", err)
	}
	if target == nil || target.TenantID != tenantID {
		return apperror.NewNotFound("user not found")
	}

	identities, err := s.userIdentityRepo.FindByUserID(ctx, target.UserID)
	if err != nil {
		return apperror.NewInternal("identity lookup failed", err)
	}

	var targetIdentity *UserIdentity
	for i := range identities {
		if identities[i].UserIdentityUUID.String() == identityUUID {
			targetIdentity = &identities[i]
			break
		}
	}
	if targetIdentity == nil {
		return apperror.NewNotFound("identity not found")
	}
	// Defense-in-depth: the identity itself must belong to the admin's tenant.
	if targetIdentity.TenantID != tenantID {
		return apperror.NewNotFound("identity not found")
	}
	isBuiltin, err := s.isSystemBuiltinIdentity(ctx, targetIdentity)
	if err != nil {
		return err
	}
	if isBuiltin {
		return apperror.NewValidation("the built-in identity cannot be unlinked")
	}

	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.userIdentityRepo.WithTx(tx).DeleteByID(ctx, targetIdentity.UserIdentityID); e != nil {
			return e
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeIdentityUnlinked, 1, targetIdentity.TenantID,
			).SetActor(&actorUserID).SetSubject(&targetIdentity.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	}); err != nil {
		return apperror.NewInternal("failed to unlink identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		ActorUserID: &actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeTokenCreated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("admin unlinked external identity %s from user %s", targetIdentity.Provider, target.UserUUID)),
	})

	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *federationService) GetUserIdentities(ctx context.Context, userID int64) ([]IdentityDTO, error) {
	identities, err := s.userIdentityRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal("identity lookup failed", err)
	}
	result := make([]IdentityDTO, len(identities))
	for i := range identities {
		result[i] = *identityToDTO(&identities[i])
	}
	return result, nil
}

// Home Realm Discovery

// homeRealmDiscovery maps an email domain to the tenant's provider for it. A
// match is returned only when that provider is active and usable reports it
// usable (connected to the calling client); otherwise the tenant default is
// returned, so login is never routed into a provider that will refuse (IDP-032).
func (s *federationService) homeRealmDiscovery(ctx context.Context, tenantID int64, email string, usable func(*IdentityProvider) bool) (*HRDResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "federation.hrd")
	defer span.End()

	domain := emailDomain(email)
	if domain == "" {
		return nil, apperror.NewValidation("invalid email address")
	}

	// Single indexed lookup on the child table (uq_idp_email_domain) replaces the
	// former full-scan-and-JSON-parse over every provider in the tenant.
	match, err := s.emailDomainRepo.FindByTenantAndDomain(ctx, tenantID, domain)
	if err != nil {
		return nil, apperror.NewInternal("provider lookup failed", err)
	}
	if match != nil {
		idp, lookupErr := s.idpRepo.FindByID(ctx, match.IdentityProviderID)
		if lookupErr == nil && idp != nil && idp.Status == shared.StatusActive && usable(idp) {
			span.SetStatus(codes.Ok, "")
			return hrdResponseFrom(idp), nil
		}
	}

	// No domain mapped to an external provider — return the default (maintainerd) IDP.
	defaultIDP, _ := s.idpRepo.FindDefaultByTenantID(ctx, tenantID)
	if defaultIDP == nil {
		return nil, apperror.NewNotFound("no identity provider found for this tenant")
	}
	span.SetStatus(codes.Ok, "")
	return hrdResponseFrom(defaultIDP), nil
}

// HomeRealmDiscoveryByClient resolves the tenant from the public client_id and
// delegates to HomeRealmDiscovery. The public surface only ever accepts client_id.
func (s *federationService) HomeRealmDiscoveryByClient(ctx context.Context, clientID string, email string) (*HRDResponseDTO, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, apperror.NewValidation("client_id is required")
	}

	client, err := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, clientID, "")
	if err != nil {
		return nil, apperror.NewInternal("client lookup failed", err)
	}
	if client == nil {
		return nil, apperror.NewNotFound("unknown client")
	}

	connected := func(idp *IdentityProvider) bool {
		c, cerr := s.clientRepo.FindByClientIDAndIdentityProvider(ctx, clientID, idp.Identifier)
		return cerr == nil && c != nil
	}
	return s.homeRealmDiscovery(ctx, client.TenantID, email, connected)
}

// resolveAuthorizeEndpoint resolves a provider's authorization endpoint: the
// explicit authorization_endpoint when configured, otherwise via OIDC discovery
// from the issuer.
func (s *federationService) resolveAuthorizeEndpoint(ctx context.Context, issuer string, cfg OIDCProviderConfig) (string, error) {
	if e := strings.TrimSpace(cfg.AuthorizationEndpoint); e != "" {
		return e, nil
	}
	if strings.TrimSpace(issuer) == "" {
		return "", apperror.NewValidation("identity provider has no authorization_endpoint or issuer")
	}
	authorize, _, err := idpOIDCDiscover(ctx, issuer)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(authorize) == "" {
		return "", apperror.NewValidation("OIDC discovery returned no authorization endpoint")
	}
	return authorize, nil
}

// ResolveBrokerProvider implements FederationService.
func (s *federationService) ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*BrokerProviderInfo, error) {
	idp, err := s.idpRepo.FindByIdentifier(ctx, idpIdentifier)
	if err != nil || idp == nil {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return nil, apperror.NewValidation("identity provider configuration is invalid")
	}
	if strings.TrimSpace(idp.ProviderClientIDOrEmpty()) == "" {
		return nil, apperror.NewValidation("identity provider missing OAuth2 client_id")
	}

	authorize, err := s.resolveAuthorizeEndpoint(ctx, idp.IssuerOrEmpty(), cfg)
	if err != nil {
		return nil, err
	}

	return &BrokerProviderInfo{
		AuthorizationEndpoint: authorize,
		ClientID:              idp.ProviderClientIDOrEmpty(),
		Scopes:                brokerScopesOrDefault(idp.Provider, cfg.Scopes),
	}, nil
}

// brokerScopesOrDefault resolves the scopes sent to the upstream authorize URL.
//
// oauth2-only providers (github/facebook/twitter) do NOT understand the OIDC
// scopes (openid/profile/email) — GitHub in particular treats `openid`/`profile`
// as unknown and `email` is not even a valid GitHub scope (it is `user:email`).
// So for these providers we use their REQUIRED provider-specific scopes verbatim,
// ignoring whatever OIDC-style scopes the form saved — otherwise the token has no
// access to the user's email and the login yields an emailless account. OIDC
// providers keep their configured scopes (or the openid minimum when empty), so
// the id_token is issued.
func brokerScopesOrDefault(provider string, scopes []string) []string {
	if p := profileFor(provider); p.oauth2Only {
		// oauth2-only providers use their registry scopes verbatim (OIDC scopes
		// don't apply). Fall back to a minimal email read if a profile omits them.
		if len(p.brokerScopes) > 0 {
			return p.brokerScopes
		}
		return []string{"email"}
	}
	if len(scopes) > 0 {
		return scopes
	}
	return []string{"openid", "profile", "email"}
}

// exchangeUpstreamCode performs the provider leg of an OAuth2/OIDC round trip:
// redeem the authorization code with PKCE, then validate the returned id_token
// against the provider's issuer and our registered client_id, and confirm the
// nonce matches the one this flow generated.
//
// Shared by brokered sign-in and account linking. Both need exactly these
// checks, and a second copy would be free to drift — a missing nonce comparison
// in either path reopens id_token replay.
func (s *federationService) exchangeUpstreamCode(
	ctx context.Context,
	idp *IdentityProvider,
	cfg OIDCProviderConfig,
	clientSecret, code, pkceVerifier, nonce, redirectURI string,
) (string, map[string]any, error) {
	oauth2Cfg := &oauth2.Config{
		ClientID:     idp.ProviderClientIDOrEmpty(),
		ClientSecret: clientSecret,
		RedirectURL:  redirectURI,
		Endpoint: oauth2.Endpoint{
			TokenURL:  resolveTokenEndpoint(ctx, idp.IssuerOrEmpty(), cfg),
			AuthStyle: profileFor(idp.Provider).tokenAuthStyle,
		},
	}

	// An empty verifier means the broker ran this provider's leg WITHOUT PKCE
	// (e.g. LinkedIn, which rejects PKCE + client_secret): omit code_verifier and
	// do a plain confidential-client exchange. Otherwise complete PKCE.
	tok, err := func() (*oauth2.Token, error) {
		if pkceVerifier == "" {
			return idpOAuth2Exchange(ctx, oauth2Cfg, code)
		}
		return idpOAuth2ExchangeWithPKCE(ctx, oauth2Cfg, code, pkceVerifier)
	}()
	if err != nil {
		// Surface the upstream provider's actual error (oauth2.RetrieveError
		// carries the token endpoint's status + response body) so a broker
		// exchange failure is diagnosable instead of an opaque 401.
		slog.Warn("idp code exchange failed",
			"provider", idp.Provider, "token_url", oauth2Cfg.Endpoint.TokenURL, "err", err.Error())
		return "", nil, apperror.NewUnauthorized("failed to exchange authorization code")
	}

	// Pure-OAuth2 providers (github/facebook/twitter) never return an id_token —
	// there is nothing to validate a nonce against. The code itself is already
	// bound to this browser by PKCE (S256) and to this flow by the single-use
	// broker session/state, which is the same protection the OIDC path relies on
	// beyond the id_token. Identity therefore comes from the userinfo endpoint.
	if isOAuth2OnlyProvider(idp.Provider) {
		claims, uerr := s.fetchUserinfoClaims(ctx, idp, cfg, oauth2Cfg, tok)
		if uerr != nil {
			return "", nil, uerr
		}
		return "", claims, nil
	}

	rawIDTok, ok := tok.Extra("id_token").(string)
	if !ok || strings.TrimSpace(rawIDTok) == "" {
		return "", nil, apperror.NewUnauthorized("provider did not return an id_token")
	}
	claims, err := s.validateOIDCToken(ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), rawIDTok)
	if err == nil {
		err = checkMicrosoftTenantAllowed(idp, claims)
	}
	if err != nil {
		return "", nil, apperror.NewUnauthorized("failed to validate provider token")
	}
	// Every flow that reaches here generated and stored a nonce, so an empty one
	// means a corrupted or forged session — fail closed rather than skipping the
	// id_token replay check.
	if nonce == "" {
		return "", nil, apperror.NewUnauthorized("missing nonce for provider token validation")
	}
	// Nonce is verified when the provider echoes it. LinkedIn's OIDC does NOT
	// return the nonce claim; requiring it unconditionally made every LinkedIn
	// login fail. When the claim is ABSENT we accept (PKCE + single-use broker
	// session still bind the exchange); when it is PRESENT it MUST match, so a
	// provider that does echo it cannot have a replayed/forged value slip past.
	tokNonce, hasNonce := claims["nonce"].(string)
	if hasNonce && strings.TrimSpace(tokNonce) != "" && tokNonce != nonce {
		return "", nil, apperror.NewUnauthorized("provider token nonce mismatch")
	}
	return rawIDTok, claims, nil
}

// fetchUserinfoClaims retrieves the profile of a pure-OAuth2 provider from its
// userinfo endpoint, normalizing the subject: GitHub/Twitter return a numeric
// `id` rather than `sub`, and stringClaim now formats those. Returns a claims
// map shaped like an OIDC id_token so the rest of the pipeline is unchanged.
func (s *federationService) fetchUserinfoClaims(
	ctx context.Context,
	idp *IdentityProvider,
	cfg OIDCProviderConfig,
	oauth2Cfg *oauth2.Config,
	tok *oauth2.Token,
) (map[string]any, error) {
	userinfoURL := strings.TrimSpace(cfg.UserinfoEndpoint)
	if userinfoURL == "" {
		// Validation requires an explicit userinfo endpoint for active oauth2-only
		// providers, so this is a misconfiguration rather than a user error.
		return nil, apperror.NewValidation("identity provider missing userinfo endpoint")
	}
	// X only returns the email when confirmed_email is explicitly requested on the
	// /2/users/me call (in addition to the users.email scope + the app's email
	// permission). Add it here so a provider configured with the bare endpoint
	// still gets the address, without the operator editing the userinfo URL.
	if idp.Provider == shared.IDPProviderTwitter && !strings.Contains(userinfoURL, "user.fields=") {
		sep := "?"
		if strings.Contains(userinfoURL, "?") {
			sep = "&"
		}
		userinfoURL += sep + "user.fields=confirmed_email"
	}
	resp, err := idpOAuth2GetUserinfo(ctx, oauth2Cfg, tok, userinfoURL)
	if err != nil {
		return nil, apperror.NewUnauthorized("failed to fetch user info from provider")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamResponseBytes))
	if err != nil {
		return nil, apperror.NewUnauthorized("failed to read user info response")
	}
	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, apperror.NewUnauthorized("failed to parse user info response")
	}
	// Apply this provider's registry quirks: claim normalization (numeric id →
	// sub, provider-specific avatar/data-envelope) then any second-fetch
	// augmentation (GitHub /user/emails for the verified email). See profileFor
	// in provider_profiles.go — the one place a provider's uniqueness lives.
	profile := profileFor(idp.Provider)
	if profile.normalizeClaims != nil {
		profile.normalizeClaims(claims)
	}
	if profile.augmentClaims != nil {
		profile.augmentClaims(ctx, oauth2Cfg, tok, userinfoURL, claims)
	}
	return claims, nil
}

// ResolveBrokerUser implements FederationService.
// mfaPending means the caller runs the login MFA step next (OAU-006): no
// session is created here, the MFA step creates the acr=2 one.
// brokerUpstreamIdentity is the verified upstream identity of a broker sign-in:
// for OIDC/OAuth2 the code exchange, for SAML the assertion the ACS verified
// and handed over under code (IDP-017). upstreamSID is the provider's session
// (OIDC sid, SAML SessionIndex).
func (s *federationService) brokerUpstreamIdentity(ctx context.Context, idp *IdentityProvider, code, pkceVerifier, nonce, redirectURI string) (externalSub, email string, meta IdentityMetadata, upstreamSID string, err error) {
	if idp.ProviderType == shared.IDPTypeSAML {
		a, err := s.takeSAMLBrokerAssertion(ctx, code, idp.Identifier)
		if err != nil {
			return "", "", meta, "", err
		}
		return a.ExternalSub, a.Meta.Email, a.Meta, a.SessionIndex, nil
	}

	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return "", "", meta, "", apperror.NewValidation("identity provider configuration is invalid")
	}
	// Fail closed: a key/corruption failure must abort the exchange, never POST the
	// raw ciphertext blob upstream as if it were the client secret.
	clientSecret, err := idp.DecryptedProviderClientSecretStrict()
	if err != nil {
		return "", "", meta, "", apperror.NewInternal("provider client secret unavailable", err)
	}
	if idp.ProviderClientIDOrEmpty() == "" || clientSecret == "" {
		return "", "", meta, "", apperror.NewValidation("identity provider missing OAuth2 client credentials")
	}

	_, claims, err := s.exchangeUpstreamCode(ctx, idp, cfg, clientSecret, code, pkceVerifier, nonce, redirectURI)
	if err != nil {
		return "", "", meta, "", err
	}

	// stringClaim (not a bare type assertion): GitHub/Twitter subjects arrive as
	// JSON numbers, which would otherwise read as "" and fail here.
	externalSub = stringClaim(claims, "sub")
	if externalSub == "" {
		return "", "", meta, "", apperror.NewUnauthorized("provider returned no subject claim")
	}

	meta = extractMetadata(claims, cfg.AttributeMapping)
	email = meta.Email
	if email == "" {
		email = stringClaim(claims, "email")
	}
	upstreamSID, _ = claims["sid"].(string)
	return externalSub, email, meta, upstreamSID, nil
}

func (s *federationService) ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error) {
	idp, err := s.idpRepo.FindByID(ctx, idpID)
	if err != nil || idp == nil {
		return nil, apperror.NewNotFound("identity provider not found")
	}
	if idp.Status != shared.StatusActive {
		return nil, apperror.NewValidation("identity provider is not active")
	}
	// Without the MFA step, refuse before the upstream exchange, so no account
	// is provisioned for a sign-in that cannot complete.
	if !mfaPending {
		if err := s.refuseWhenMFAEnforced(ctx, idp.TenantID); err != nil {
			return nil, err
		}
	}

	externalSub, email, meta, upstreamSID, err := s.brokerUpstreamIdentity(ctx, idp, code, pkceVerifier, nonce, redirectURI)
	if err != nil {
		return nil, err
	}

	var user *User
	var identitySub string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		existing, txErr := txUserIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
		if txErr != nil {
			return apperror.NewInternal("identity lookup failed", txErr)
		}
		if existing != nil {
			var lookupErr error
			user, lookupErr = txUserRepo.FindByID(ctx, existing.UserID)
			if lookupErr != nil || user == nil {
				return apperror.NewInternal("user not found for existing identity", lookupErr)
			}
			if lookupErr = assertUserCanAuthenticate(user); lookupErr != nil {
				return lookupErr
			}
		} else {
			u, _, txErr := s.provisionUser(ctx, tx, idp, externalSub, email, meta, &clientID)
			if txErr != nil {
				return txErr
			}
			user = u
		}

		identity, txErr := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, idp.IdentityProviderID)
		if txErr != nil || identity == nil {
			return apperror.NewInternal("failed to resolve internal identity", txErr)
		}
		identitySub = identity.Sub
		return nil
	})
	if errors.Is(err, errIdentityCreatedConcurrently) {
		user, identitySub, err = s.resolveExistingUserIdentity(ctx, idp, externalSub, false)
	}
	var collision *errEmailCollision
	if errors.As(err, &collision) {
		// Fail closed: without an account-link service we cannot create a
		// confirmation request, and we must never silently merge. Surface the
		// collision as an error instead of dereferencing a nil service.
		if s.accountLinkSvc == nil {
			return nil, apperror.NewConflict("this email is already associated with an existing account and account linking is not available")
		}
		req, initErr := s.accountLinkSvc.Initiate(ctx, authn.InitiateAccountLinkInput{
			TenantID:           collision.tenantID,
			ExistingUserID:     collision.existingUserID,
			IdentityProviderID: collision.identityProviderID,
			ProviderName:       collision.providerName,
			ProviderSubject:    collision.providerSub,
			ProviderEmail:      collision.providerEmail,
			ProviderClaims:     collision.providerClaims,
			IPAddress:          middleware.ClientIPFromContext(ctx),
		})
		if initErr != nil {
			return nil, initErr
		}
		return &BrokerResolvedUser{
			AccountLinkToken:    req.ConfirmationToken,
			AccountLinkProvider: collision.providerName,
			AccountLinkEmail:    collision.providerEmail,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if mfaPending {
		return &BrokerResolvedUser{UserID: user.UserID, UserUUID: user.UserUUID, IdentitySub: identitySub, UpstreamSID: strings.TrimSpace(upstreamSID)}, nil
	}
	// Record the upstream session: idp_session_id is how an upstream provider's
	// back-channel logout locates the session it just ended. The column and its
	// index already existed and were never written.
	brokerAttrs := authn.SessionAttributes{
		AMR:                []string{"federated"},
		ACR:                "1",
		IdentityProviderID: &idp.IdentityProviderID,
	}
	if strings.TrimSpace(upstreamSID) != "" {
		brokerAttrs.IDPSessionID = &upstreamSID
	}
	sessionID, err := s.createBrokerSession(ctx, user, clientID, brokerAttrs)
	if err != nil {
		return nil, err
	}

	return &BrokerResolvedUser{
		UserID:      user.UserID,
		UserUUID:    user.UserUUID,
		IdentitySub: identitySub,
		SessionID:   sessionID,
	}, nil
}

// validateOIDCToken fetches the provider's OIDC discovery doc, verifies the
// token's signature + standard claims, and returns the raw claims map.
func (s *federationService) validateOIDCToken(ctx context.Context, issuer, clientID, rawToken string) (map[string]interface{}, error) {
	octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
	provider, err := s.getOrDiscoverProvider(octx, issuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery failed for %s: %w", issuer, err)
	}

	if clientID == "" {
		return nil, fmt.Errorf("OIDC client_id is required")
	}
	// For Azure AD multi-tenant, go-oidc cannot check `iss` against the
	// "{tenantid}" template it discovered, so we skip its issuer check and
	// re-impose it manually below against the token's concrete `tid`. Every
	// other provider keeps go-oidc's standard issuer verification.
	msMultiTenant := isMicrosoftMultiTenantIssuer(issuer)
	verifierCfg := &oidclib.Config{ClientID: clientID, Now: oidcSkewedNow(), SkipIssuerCheck: msMultiTenant}
	verifier := provider.Verifier(verifierCfg)

	// No evict-and-rediscover on failure: go-oidc's key set already refetches the
	// JWKS on an unknown kid, and evicting on every bad token let anonymous
	// callers drive unbounded discovery fetches upstream (IDP-030).
	idToken, verr := verifier.Verify(ctx, rawToken)
	if verr != nil {
		return nil, fmt.Errorf("token verification failed: %w", verr)
	}

	var claims map[string]interface{}
	_ = idToken.Claims(&claims)

	if msMultiTenant {
		if err := validateMicrosoftMultiTenantIssuer(issuer, idToken.Issuer, claims); err != nil {
			return nil, err
		}
	}
	return claims, nil
}

// checkMicrosoftTenantAllowed applies the provider's optional allowed_tenant_ids
// to a token from a Microsoft multi-tenant authority (common/organizations).
// Like Auth0 and Keycloak, such an issuer admits any Entra tenant by default:
// validateOIDCToken already pins `iss` to the {tenantid} template filled with the
// token's own `tid`, and its email is untrusted without xms_edov. When the list
// is set, only those tenants are admitted; "*" admits any (IDP-007).
func checkMicrosoftTenantAllowed(idp *IdentityProvider, claims map[string]any) error {
	if !isMicrosoftMultiTenantIssuer(idp.IssuerOrEmpty()) {
		return nil
	}
	cfg, err := buildOIDCConfig(idp)
	if err != nil {
		return err
	}
	if len(cfg.AllowedTenantIDs) == 0 {
		return nil
	}
	tid, _ := claims["tid"].(string)
	for _, allowed := range cfg.AllowedTenantIDs {
		if allowed == "*" || (tid != "" && strings.EqualFold(allowed, tid)) {
			return nil
		}
	}
	return fmt.Errorf("microsoft tenant %q is not allowed for this provider", tid)
}

// validateMicrosoftMultiTenantIssuer re-imposes issuer validation that go-oidc
// skipped for an Azure multi-tenant authority. The rule (Microsoft identity
// platform docs): the id_token's `iss` MUST equal
// "https://login.microsoftonline.com/{tid}/v2.0" where {tid} is the token's own
// `tid` claim — a GUID. This confirms the token was minted by the SAME
// authority host we discovered against and that its issuer path segment is the
// tenant the token itself declares (so a token cannot claim one tenant in `tid`
// while being issued by another).
func validateMicrosoftMultiTenantIssuer(configuredIssuer, tokenIssuer string, claims map[string]any) error {
	tid := stringClaim(claims, "tid")
	if tid == "" || !microsoftTenantIDPattern.MatchString(tid) {
		return apperror.NewUnauthorized("Microsoft token missing a valid tenant id (tid) claim")
	}
	// Rebuild the expected issuer on the SAME authority host the operator
	// configured (common/organizations/consumers → concrete tenant).
	authority := strings.SplitN(strings.TrimPrefix(configuredIssuer, "https://"), "/", 2)[0]
	expected := "https://" + authority + "/" + tid + "/v2.0"
	if strings.TrimRight(tokenIssuer, "/") != expected {
		return apperror.NewUnauthorized("Microsoft token issuer does not match its tenant id")
	}
	return nil
}

// microsoftMultiTenantIssuer matches the Azure AD v2 "shared" authorities
// (common / organizations / consumers). Their discovery document declares a
// LITERAL "{tenantid}" template as the issuer, so go-oidc's byte-for-byte
// issuer check rejects it. Host is pinned to the Microsoft login authorities,
// including the US-gov and China clouds.
var microsoftMultiTenantIssuer = regexp.MustCompile(
	`^https://login\.(microsoftonline\.com|microsoftonline\.us|partner\.microsoftonline\.cn)/(common|organizations|consumers)/v2\.0/?$`)

// microsoftTenantIDPattern matches an Azure tenant GUID, so a token's `tid`
// claim cannot smuggle path segments into the reconstructed issuer.
var microsoftTenantIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isMicrosoftMultiTenantIssuer(issuer string) bool {
	return microsoftMultiTenantIssuer.MatchString(strings.TrimSpace(issuer))
}

// newOIDCProviderTolerant performs OIDC discovery, absorbing two provider
// quirks that otherwise fail go-oidc's strict issuer match:
//
//   - Trailing-slash disagreement: Auth0 declares "https://tenant.auth0.com/"
//     (slash) while its dashboard shows the bare domain; Cognito declares no
//     slash. An operator pasting the console value can be off by one character.
//     Retried with the alternate slash form. The Provider carries the DISCOVERED
//     issuer, so id_token `iss`/JWKS verification is unchanged — only the lookup
//     key is relaxed, both forms targeting the same operator-configured host.
//   - Azure AD multi-tenant: the "{tenantid}" template issuer is accepted via
//     InsecureIssuerURLContext, and issuer validation is re-imposed MANUALLY at
//     token-verify time against the token's own `tid` (see validateOIDCToken),
//     so this does not weaken the issuer boundary — it moves it to where the
//     concrete tenant id is known.
func newOIDCProviderTolerant(ctx context.Context, issuer string) (*oidclib.Provider, error) {
	if isMicrosoftMultiTenantIssuer(issuer) {
		ictx := oidclib.InsecureIssuerURLContext(ctx, strings.TrimRight(issuer, "/"))
		if p, perr := oidclib.NewProvider(ictx, strings.TrimRight(issuer, "/")); perr == nil {
			return p, nil
		}
	}
	provider, err := oidclib.NewProvider(ctx, issuer)
	if err == nil {
		return provider, nil
	}
	alt := strings.TrimSuffix(issuer, "/")
	if alt == issuer {
		alt = issuer + "/"
	}
	if altProvider, altErr := oidclib.NewProvider(ctx, alt); altErr == nil {
		return altProvider, nil
	}
	// Report the error for the value the operator actually configured.
	return nil, err
}

func (s *federationService) getOrDiscoverProvider(ctx context.Context, issuer string) (*oidclib.Provider, error) {
	if cached, ok := s.providerCache.Load(issuer); ok {
		if c := cached.(cachedOIDCProvider); time.Since(c.at) < oidcProviderCacheTTL {
			return c.provider, nil
		}
	}
	provider, err := newOIDCProviderTolerant(ctx, issuer)
	if err != nil {
		return nil, err
	}
	// Cached under the CONFIGURED issuer, so every later lookup with the stored
	// value hits the cache regardless of which slash form discovery accepted.
	s.providerCache.Store(issuer, cachedOIDCProvider{provider: provider, at: time.Now()})
	return provider, nil
}

// oidcProviderCacheTTL bounds how long discovery metadata is reused, so an
// upstream's changed endpoints are eventually picked up (IDP-030).
const oidcProviderCacheTTL = 24 * time.Hour

type cachedOIDCProvider struct {
	provider *oidclib.Provider
	at       time.Time
}

// resolveFederatedEmailVerified decides the email_verified flag for a
// JIT-provisioned federated user. A user authenticated by an external IdP should
// not be forced through maintainerd's OWN email-verification flow (that control
// is for password self-signup). The rule, matching Keycloak's "Trust Email" and
// Auth0's email_verified passthrough:
//   - The upstream explicitly sent email_verified → honor it verbatim (an
//     explicit false is respected, e.g. an unverified Auth0 database user).
//   - The upstream OMITTED email_verified (Entra, Okta do) → the email is
//     trusted only for ENTERPRISE providers, which are admin-configured
//     single-organization trust anchors. Social providers are NOT auto-trusted
//     on omission (anyone can hold such an account).
//   - SAML has no verification claim: HandleSAMLResponse sets the flag from the
//     provider's email_domains allow-list, and a SAML email that reaches here
//     without that answer is not trusted (IDP-010).
//   - Microsoft is never trusted on omission: any Entra tenant admin can set a
//     user's `email` to any address ("nOAuth"), and a common/organizations
//     authority admits every Entra tenant. Only Entra's own `xms_edov` (email
//     domain owner verified, read by extractMetadata) proves it.
//
// It sets the flag for brand-new accounts, and decides whether an email that
// collides with an existing account may be offered as an account link.
func resolveFederatedEmailVerified(idp *IdentityProvider, email string, meta IdentityMetadata) bool {
	if meta.EmailVerifiedPresent {
		return meta.EmailVerified
	}
	if email == "" || idp.Provider == shared.IDPProviderMicrosoft {
		return false
	}
	return idp.ProviderType == shared.IDPTypeEnterprise
}

// provisionUser creates a new User + default identity + external identity for
// a first-time external login. Runs inside the caller's transaction.
func (s *federationService) provisionUser(
	ctx context.Context,
	tx *gorm.DB,
	idp *IdentityProvider,
	externalSub string,
	email string,
	meta IdentityMetadata,
	clientID *int64,
) (*User, bool, error) {
	txUserRepo := s.userRepo.WithTx(tx)
	txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)

	// Email-collision detection uses the upstream email to find a candidate
	// existing account. Every collision is surfaced (never merged): the broker
	// flow turns it into an account-link request that only the existing account
	// can confirm. That re-authentication proves ownership of the LOCAL account
	// only — not that the confirmer controls the upstream identity — and the
	// link URL works in any browser. So an upstream account that merely claims
	// the victim's address (unverified) could be planted on the victim by
	// sending them the link. A link is therefore offered only for an email the
	// upstream vouches for; otherwise the user must sign in and link from
	// account settings, which is bound to the browser that started it.
	var user *User
	var isNew bool
	if email != "" {
		existing, err := txUserRepo.FindByEmailAndTenantID(ctx, email, idp.TenantID)
		if err != nil {
			return nil, false, apperror.NewInternal("email lookup failed", err)
		}
		if existing != nil {
			if !resolveFederatedEmailVerified(idp, email, meta) {
				return nil, false, apperror.NewConflict("an account with this email already exists; sign in with it and link this provider from your account settings")
			}
			return nil, false, &errEmailCollision{
				tenantID:           idp.TenantID,
				existingUserID:     existing.UserID,
				identityProviderID: idp.IdentityProviderID,
				providerName:       idp.Provider,
				providerSub:        externalSub,
				providerEmail:      email,
				providerClaims:     func() []byte { b, _ := json.Marshal(meta); return b }(),
			}
		}
	}

	if user == nil {
		// The per-provider JIT toggle is enforced at the CREATE itself, not only
		// in (some) callers: the broker flow called provisionUser without any
		// gate, so disabling allow_jit_provisioning on a provider still let a
		// brand-new upstream user mint an account through browser login. The
		// email-collision path above is deliberately NOT gated — attaching an
		// identity to an EXISTING account (after re-authentication) is not
		// provisioning a new one.
		if !idp.AllowJITProvisioning {
			return nil, false, apperror.NewUnauthorized("user not found and JIT provisioning is disabled for this provider")
		}
		// Social/federated JIT provisioning creates a brand-new account, so the
		// tenant's registration policy applies here exactly as it does to
		// self-signup — otherwise these controls are trivially bypassed by
		// logging in through any enabled social IdP. Existing-user federated
		// LOGIN (handled above) is unaffected; only the CREATE is gated.
		regPolicy := secpolicy.LoadRegistrationPolicy(ctx, s.securitySettingRepo, idp.TenantID)
		if regPolicy != nil {
			// blocked_email_domains is a hard org policy ("this org will never
			// hold an identity at these domains") and must hold regardless of the
			// provisioning mechanism.
			if regPolicy.EmailDomainBlocked(email) {
				return nil, false, apperror.NewValidation("email domain is not permitted")
			}
			// A closed directory (self_registration_enabled=false) must not be
			// openable via social login. The allowlist is intentionally NOT
			// applied — it is a self-signup gate, whereas federated identity is a
			// separate, admin-configured trust path.
			if !regPolicy.SelfRegistrationEnabled {
				return nil, false, apperror.NewUnauthorized("registration is disabled for this tenant")
			}
		}

		// Create a new user from the external profile. Unlike user.User, this
		// package's User struct has no BeforeCreate hook and no column defaults,
		// so the NOT NULL columns (user_uuid, status, metadata) must be set here
		// explicitly — otherwise the insert writes a zero UUID / empty status /
		// NULL metadata and fails the metadata NOT NULL constraint. A user vouched
		// for by a configured, admin-enabled IdP is provisioned active.
		username, err := availableUsername(ctx, txUserRepo, deriveUsername(meta, email), idp.TenantID)
		if err != nil {
			return nil, false, err
		}
		newUser := &User{
			UserUUID:        uuid.New(),
			TenantID:        idp.TenantID,
			Email:           email,
			Username:        username,
			IsEmailVerified: resolveFederatedEmailVerified(idp, email, meta),
			Status:          shared.StatusActive,
			Metadata:        datatypes.JSON([]byte("{}")),
		}
		created, err := txUserRepo.Create(ctx, newUser)
		if err != nil || created == nil {
			// Defense in depth: the collision check above already routes an existing
			// email to the account-link flow, so reaching a uniqueness violation here
			// means a concurrent provision of the same email raced between that check
			// and this insert. Surface it as the same actionable collision rather
			// than an opaque "failed to provision user" — the caller turns it into an
			// account-link request / conflict, never a silent merge.
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				if email == "" {
					// No email, so the username index fired: a concurrent JIT took
					// the name. Never look up '' — it matched a stranger's account.
					return nil, false, apperror.NewConflict("could not allocate a username; try again")
				}
				existing, lookupErr := txUserRepo.FindByEmailAndTenantID(ctx, email, idp.TenantID)
				if lookupErr == nil && existing != nil && resolveFederatedEmailVerified(idp, email, meta) {
					return nil, false, &errEmailCollision{
						tenantID:           idp.TenantID,
						existingUserID:     existing.UserID,
						identityProviderID: idp.IdentityProviderID,
						providerName:       idp.Provider,
						providerSub:        externalSub,
						providerEmail:      email,
						providerClaims:     func() []byte { b, _ := json.Marshal(meta); return b }(),
					}
				}
				return nil, false, apperror.NewConflict("an account with this email already exists; sign in with it and link this provider from your account settings")
			}
			return nil, false, apperror.NewInternal("failed to provision user", err)
		}
		user = created
		isNew = true

		// Assign default role if available.
		if defaultRole, _ := s.findDefaultRole(ctx, s.roleRepo.WithTx(tx), idp.TenantID); defaultRole != nil {
			if err := tx.Create(&UserRole{UserRoleUUID: uuid.New(), UserID: user.UserID, RoleID: defaultRole.RoleID}).Error; err != nil {
				return nil, false, apperror.NewInternal("failed to assign default role", err)
			}
		}
	}

	// Create the built-in (system maintainerd) identity if it doesn't exist yet.
	// This ensures our RBAC system always has a stable sub for the user. The
	// built-in identity is keyed to the tenant's system IdP — never the provider
	// string — so it stays distinct from any external "maintainerd" identity
	// federated in as an enterprise IdP.
	systemIDP, sysErr := s.idpRepo.FindSystemByTenantID(ctx, idp.TenantID)
	if sysErr != nil {
		return nil, false, apperror.NewInternal("system identity provider lookup failed", sysErr)
	}
	if systemIDP == nil {
		return nil, false, apperror.NewInternal("tenant has no system identity provider", nil)
	}
	defaultIdentity, err := txUserIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, systemIDP.IdentityProviderID)
	if err != nil {
		return nil, false, apperror.NewInternal("default identity lookup failed", err)
	}
	if defaultIdentity == nil {
		systemIDPID := systemIDP.IdentityProviderID
		defIdentity := &UserIdentity{
			UserIdentityUUID:   uuid.New(),
			TenantID:           idp.TenantID,
			UserID:             user.UserID,
			IdentityProviderID: systemIDPID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                uuid.New().String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}
		if _, err := txUserIdentityRepo.Create(ctx, defIdentity); err != nil {
			return nil, false, apperror.NewInternal("failed to create default identity", err)
		}
	}

	// Create the external identity.
	idpID := idp.IdentityProviderID
	metaJSON, _ := json.Marshal(meta)
	jitNow := time.Now()
	provisioningSource := "jit"
	extIdentity := &UserIdentity{
		UserIdentityUUID:   uuid.New(),
		TenantID:           idp.TenantID,
		UserID:             user.UserID,
		IdentityProviderID: idpID,
		Provider:           idp.Provider,
		Sub:                externalSub,
		Metadata:           datatypes.JSON(metaJSON),
		JITProvisionedAt:   &jitNow,
		ProvisioningSource: &provisioningSource,
	}
	existing, created, err := txUserIdentityRepo.CreateByTenantProviderSubIfAbsent(ctx, extIdentity)
	if err != nil {
		return nil, false, apperror.NewInternal("failed to create external identity", err)
	}
	if !created {
		// The insert was refused, so something already owns this subject. Never
		// fall through here: the user row was created moments ago and has no
		// external identity, so continuing would mint tokens for a half-built
		// account and do it again on every retry.
		switch {
		case existing == nil:
			return nil, false, apperror.NewInternal("external identity could not be resolved after a conflict", nil)
		case existing.IdentityProviderID != idpID:
			// A DIFFERENT provider in this tenant already issued this subject.
			// `sub` is unique per issuer (OIDC Core §2) and the tenant is the
			// issuer, so this is unresolvable without operator input — refuse
			// rather than guess which human the subject refers to.
			return nil, false, apperror.NewConflict(
				"this provider returned a subject that is already in use by another identity provider in this tenant")
		case existing.UserID != user.UserID:
			// Same provider, same subject, different user: a concurrent request
			// won the race. The caller re-resolves against the winning row.
			return nil, false, errIdentityCreatedConcurrently
		}
	}

	return user, isNew, nil
}

// resolveExistingUserIdentity is the fallback taken when the external identity
// was created concurrently. It resolves the user by the IdP that issued the
// external identity and its sub — never by the provider slug, which an external
// "maintainerd" IdP shares with every built-in identity. When
// useSystemIdentity is true the returned sub is that of the user's built-in
// system identity (resolved via the tenant's system IdP id); otherwise it is the
// external identity's own sub.
func (s *federationService) resolveExistingUserIdentity(ctx context.Context, idp *IdentityProvider, externalSub string, useSystemIdentity bool) (*User, string, error) {
	existing, err := s.userIdentityRepo.FindByIdentityProviderAndSub(ctx, idp.TenantID, idp.IdentityProviderID, externalSub)
	if err != nil {
		return nil, "", apperror.NewInternal("identity lookup failed", err)
	}
	if existing == nil {
		return nil, "", apperror.NewUnauthorized("unable to resolve provider identity")
	}
	user, err := s.userRepo.FindByID(ctx, existing.UserID)
	if err != nil || user == nil {
		return nil, "", apperror.NewInternal("user lookup failed", err)
	}
	if err := assertUserCanAuthenticate(user); err != nil {
		return nil, "", err
	}
	if !useSystemIdentity {
		return user, existing.Sub, nil
	}
	systemIDPID, err := s.systemIdentityProviderID(ctx, idp.TenantID)
	if err != nil {
		return nil, "", err
	}
	identity, err := s.userIdentityRepo.FindByUserIDAndIdentityProviderID(ctx, user.UserID, systemIDPID)
	if err != nil || identity == nil {
		return nil, "", apperror.NewInternal("identity resolution failed", err)
	}
	return user, identity.Sub, nil
}

// assertUserCanAuthenticate is the rule every first-party login path enforces
// (authn login and refresh): only an active account may sign in. Federation
// mints its own tokens and sessions, so it must apply the same rule before it
// touches the account — a suspended user must not get in through their IdP.
func assertUserCanAuthenticate(user *User) error {
	if user.Status != shared.StatusActive {
		return apperror.NewUnauthorized("account is not active")
	}
	return nil
}

// systemIdentityProviderID resolves the identity_provider_id of the tenant's
// built-in system IdP. Built-in identity lookups key off this id rather than the
// "maintainerd" provider string so they never collide with an external
// (enterprise) maintainerd IdP federated into the same tenant.
func (s *federationService) systemIdentityProviderID(ctx context.Context, tenantID int64) (int64, error) {
	systemIDP, err := s.idpRepo.FindSystemByTenantID(ctx, tenantID)
	if err != nil {
		return 0, apperror.NewInternal("system identity provider lookup failed", err)
	}
	if systemIDP == nil {
		return 0, apperror.NewInternal("tenant has no system identity provider", nil)
	}
	return systemIDP.IdentityProviderID, nil
}

// isSystemBuiltinIdentity reports whether an identity is the tenant's built-in
// system identity, which may never be unlinked. It decides via the identity's
// IdentityProviderID → the tenant's system IdP id, NOT the provider string, so
// an external federated "maintainerd" identity is correctly treated as
// unlinkable. IdentityProviderID is NOT NULL (migration 030), so the provider
// is always known and the comparison is exact — no provider-name guessing.
func (s *federationService) isSystemBuiltinIdentity(ctx context.Context, identity *UserIdentity) (bool, error) {
	if identity == nil {
		return false, nil
	}
	if s.idpRepo == nil {
		// Fail closed: with no way to resolve the tenant's system provider, treat
		// a built-in-looking identity as built-in rather than allowing the user to
		// unlink their only means of signing in.
		return identity.Provider == shared.ProviderMaintainerd, nil
	}
	systemIDP, err := s.idpRepo.FindSystemByTenantID(ctx, identity.TenantID)
	if err != nil {
		return false, apperror.NewInternal("system identity provider lookup failed", err)
	}
	if systemIDP == nil {
		return identity.Provider == shared.ProviderMaintainerd, nil
	}
	return identity.IdentityProviderID == systemIDP.IdentityProviderID, nil
}

func (s *federationService) createBrokerSession(ctx context.Context, user *User, clientID int64, attrs authn.SessionAttributes) (string, error) {
	if s.sessionService == nil {
		return "", nil
	}
	var client *Client
	if clientID > 0 && s.clientRepo != nil {
		client, _ = s.clientRepo.FindByID(ctx, clientID)
	}
	var clientTenantID int64
	if client != nil {
		clientTenantID = client.TenantID
	}
	policy := s.resolveFederationSessionPolicy(ctx, client)
	if svc, ok := s.sessionService.(policyAwareSessionService); ok {
		if err := svc.EnforceConcurrentLimitWithPolicy(ctx, user.UserUUID, user.UserID, policy); err != nil {
			return "", apperror.NewInternal("session limit enforcement failed", err)
		}
		if client != nil && client.ClientID > 0 {
			cid := client.ClientID
			attrs.ClientID = &cid
		}
		sess, err := svc.CreateSessionWithPolicy(ctx, user.UserID, clientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, attrs)
		if err != nil {
			return "", apperror.NewInternal("session creation failed", err)
		}
		return sess.UserSessionUUID.String(), nil
	}
	if err := s.sessionService.EnforceConcurrentLimit(ctx, user.UserUUID, user.UserID); err != nil {
		return "", apperror.NewInternal("session limit enforcement failed", err)
	}
	sess, err := s.sessionService.CreateSession(ctx, user.UserID, clientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx))
	if err != nil {
		return "", apperror.NewInternal("session creation failed", err)
	}
	return sess.UserSessionUUID.String(), nil
}

func (s *federationService) refreshMetadata(tx *gorm.DB, identity *UserIdentity, meta IdentityMetadata) error {
	metaJSON, _ := json.Marshal(meta)
	return tx.Model(&UserIdentity{}).
		Where("user_identity_id = ?", identity.UserIdentityID).
		Update("metadata", datatypes.JSON(metaJSON)).Error
}

// refuseWhenMFAEnforced blocks federated sign-in for a tenant whose MFA mode is
// "enforced" (session policy RequiredACR "2"). Every federated path mints an
// acr=1 session with no second factor, so letting it through bypassed the
// tenant's MFA requirement that password, magic-link and SMS login all honour
// (OAU-006). Tenants without enforced MFA are unaffected.
func (s *federationService) refuseWhenMFAEnforced(ctx context.Context, tenantID int64) error {
	if s.resolveFederationSessionPolicy(ctx, &Client{TenantID: tenantID}).RequiredACR == "2" {
		return apperror.NewUnauthorized("this organization requires multi-factor authentication, which external sign-in cannot provide")
	}
	return nil
}

// federatedAMR is what every federated credential asserts: the upstream login
// was not verified as multi-factor here, so `mfa` would be a false claim
// (IDP-012). It matches the session row the same login records.
var federatedAMR = []string{"federated"}

// federationSub is the `sub` the user carries at this client, by the same rule
// as the OAuth grants (resolveUserSub): the built-in identity first, else the
// first identity whose provider is enabled on the client. Each entry point used
// to pick its own identity row, so SAML and oauth2-callback minted the upstream
// NameID / provider user id as `sub` (IDP-014).
func (s *federationService) federationSub(ctx context.Context, userID, clientID int64) (string, error) {
	identity, err := s.userIdentityRepo.FindByUserIDAndClientReachable(ctx, userID, clientID)
	if err != nil {
		return "", apperror.NewInternal("identity resolution failed", err)
	}
	if identity == nil {
		return "", apperror.NewUnauthorized("no sign-in method of this account is enabled for this application")
	}
	return identity.Sub, nil
}

// resolveTokenAudience applies the OAuth token endpoint's rule: a requested API
// audience must be verified against the client's linked APIs; nothing
// requested keeps aud = client_id.
func (s *federationService) resolveTokenAudience(client *Client, audience, resource string) (string, error) {
	if strings.TrimSpace(audience) == "" && strings.TrimSpace(resource) == "" {
		return "", nil
	}
	if s.audienceResolver == nil {
		return "", apperror.NewValidation("the requested audience could not be verified")
	}
	return s.audienceResolver.ResolveAudience(client.TenantID, client.ClientID, audience, resource)
}

// generateTokens mints the federated login's tokens. issueRefresh is false for
// /federation/token, which trades a short-lived upstream ID token and must not
// turn it into a long-lived refresh credential (IDP-015).
func (s *federationService) generateTokens(ctx context.Context, user *User, client *Client, audience, resource string, issueRefresh bool) (*LoginResponseDTO, error) {
	var sessionID string
	var genClientTenantID int64
	if client != nil {
		genClientTenantID = client.TenantID
	}
	if err := s.refuseWhenMFAEnforced(ctx, genClientTenantID); err != nil {
		return nil, err
	}
	sub, err := s.federationSub(ctx, user.UserID, client.ClientID)
	if err != nil {
		return nil, err
	}
	apiAudience, err := s.resolveTokenAudience(client, audience, resource)
	if err != nil {
		return nil, err
	}
	policy := s.resolveFederationSessionPolicy(ctx, client)
	if s.sessionService != nil {
		if svc, ok := s.sessionService.(policyAwareSessionService); ok {
			if err := svc.EnforceConcurrentLimitWithPolicy(ctx, user.UserUUID, user.UserID, policy); err != nil {
				return nil, apperror.NewInternal("session limit enforcement failed", err)
			}
			genAttrs := authn.SessionAttributes{AMR: federatedAMR, ACR: "1"}
			if client != nil && client.ClientID > 0 {
				cid := client.ClientID
				genAttrs.ClientID = &cid
			}
			sess, err := svc.CreateSessionWithPolicy(ctx, user.UserID, genClientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx), policy, genAttrs)
			if err != nil {
				return nil, apperror.NewInternal("session creation failed", err)
			}
			sessionID = sess.UserSessionUUID.String()
		} else {
			if err := s.sessionService.EnforceConcurrentLimit(ctx, user.UserUUID, user.UserID); err != nil {
				return nil, apperror.NewInternal("session limit enforcement failed", err)
			}
			sess, err := s.sessionService.CreateSession(ctx, user.UserID, genClientTenantID, middleware.ClientIPFromContext(ctx), middleware.UserAgentFromContext(ctx))
			if err != nil {
				return nil, apperror.NewInternal("session creation failed", err)
			}
			sessionID = sess.UserSessionUUID.String()
		}
	}

	accessOpts := &jwtlib.AccessTokenOptions{
		AMR:       federatedAMR,
		ACR:       jwtlib.ACRLevel1,
		SessionID: sessionID,
		// These tokens are handed to the calling app, so they are its credential,
		// not a hosted-login session (OAU-001): /authorize and consent must not
		// accept them unless the app is first-party.
		ExtraClaims: map[string]any{middleware.OAuthIssuedClaim: true},
	}
	if policy.AccessTokenTTLSeconds > 0 {
		accessOpts.AccessTokenTTL = time.Duration(policy.AccessTokenTTLSeconds) * time.Second
	}
	if apiAudience != "" && s.audienceResolver != nil {
		perms, permErr := s.audienceResolver.PermissionNames(ctx, user.UserID, client.TenantID, client.ClientID, apiAudience)
		if permErr != nil {
			return nil, apperror.NewInternal("permission lookup failed", permErr)
		}
		if len(perms) > 0 {
			accessOpts.ExtraClaims["permissions"] = perms
		}
	}

	realm := federationTokenRealm(client)
	accessToken, err := s.minter.MintAccessToken(ctx, jwtlib.AccessTokenRequest{
		Subject:      sub,
		Scope:        shared.DefaultTokenScope,
		ClientID:     *client.Identifier,
		ClientDomain: client.Domain,
		Audience:     apiAudience,
		Realm:        realm,
		TenantUUID:   shared.TenantUUIDStringByID(ctx, client.TenantID),
		Options:      accessOpts,
	})
	if err != nil {
		return nil, apperror.NewInternal("access token generation failed", err)
	}

	profile := &jwtlib.UserProfile{
		Email:         user.Email,
		EmailVerified: user.IsEmailVerified,
		Phone:         user.Phone,
		PhoneVerified: user.IsPhoneVerified,
	}
	idToken, err := idpGenerateIDTokenWithContext(ctx, sub, jwtlib.TokenIssuerPtr(client.Domain), *client.Identifier, realm, profile, "", &jwtlib.IDTokenParams{
		RequestedScopes: strings.Fields(shared.DefaultTokenScope),
		AMR:             federatedAMR,
		ACR:             jwtlib.ACRLevel1,
		// The session id lets an SP-initiated SAML logout end just this session (IDP-028).
		SessionID: sessionID,
	})
	if err != nil {
		return nil, apperror.NewInternal("id token generation failed", err)
	}

	// Same issuer as the access and ID tokens above: this authorization server.
	var refreshToken string
	if issueRefresh {
		refreshToken, err = idpGenerateRefreshTokenWithContext(ctx, sub, jwtlib.TokenIssuerPtr(client.Domain), *client.Identifier, realm)
		if err != nil {
			return nil, apperror.NewInternal("refresh token generation failed", err)
		}
	}

	var expiresIn int64 = shared.DefaultAccessTokenExpiresIn
	if policy.AccessTokenTTLSeconds > 0 {
		expiresIn = int64(policy.AccessTokenTTLSeconds)
	}
	resp := &LoginResponseDTO{
		AccessToken:  accessToken,
		IDToken:      idToken,
		RefreshToken: refreshToken,
		ExpiresIn:    expiresIn,
		TokenType:    "Bearer",
		IssuedAt:     time.Now().Unix(),
	}
	if sessionID != "" {
		resp.SessionID = &sessionID
	}
	return resp, nil
}

// federationTokenRealm maps this package's client projection onto jwtlib.TokenRealm.
func federationTokenRealm(client *Client) string {
	if client == nil {
		return ""
	}
	name := ""
	if client.Tenant != nil {
		name = client.Tenant.Name
	}
	return jwtlib.TokenRealm(name, client.TenantID)
}

func (s *federationService) resolveFederationSessionPolicy(ctx context.Context, client *Client) secpolicy.EffectiveSessionPolicy {
	if s.securitySettingRepo == nil || client == nil || client.TenantID <= 0 {
		policy, _ := secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
		return policy
	}
	ss, err := s.securitySettingRepo.FindByTenantID(ctx, client.TenantID)
	if err != nil || ss == nil {
		policy, _ := secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
		return policy
	}
	sessionConfig := mapFromJSON(ss.SessionConfig)
	mfaConfig := mapFromJSON(ss.MFAConfig)
	policy, err := secpolicy.ResolveEffectiveSessionPolicy(sessionConfig, mfaConfig, secpolicy.SecuritySettingClientOverrides{})
	if err != nil {
		policy, _ = secpolicy.ResolveEffectiveSessionPolicy(nil, nil, secpolicy.SecuritySettingClientOverrides{})
	}
	return policy
}

func mapFromJSON(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

type policyAwareSessionService interface {
	EnforceConcurrentLimitWithPolicy(ctx context.Context, userUUID uuid.UUID, userID int64, policy secpolicy.EffectiveSessionPolicy) error
	CreateSessionWithPolicy(ctx context.Context, userID, tenantID int64, ipAddress, userAgent string, policy secpolicy.EffectiveSessionPolicy, attrs authn.SessionAttributes) (*authn.UserSession, error)
}

// findDefaultRole mirrors the logic in registerService to locate the tenant's
// default role without requiring a separate repository method.
func (s *federationService) findDefaultRole(ctx context.Context, roleRepo RoleRepository, tenantID int64) (*Role, error) {
	isDefault := true
	result, err := roleRepo.FindPaginated(ctx, RoleRepositoryGetFilter{
		IsDefault: &isDefault,
		TenantID:  tenantID,
		Page:      1,
		Limit:     1,
	})
	if err == nil && len(result.Data) > 0 {
		return &result.Data[0], nil
	}
	return roleRepo.FindByNameAndTenantID(ctx, shared.RoleRegistered, tenantID)
}

// Pure helpers

func stringClaim(claims map[string]interface{}, key string) string {
	v, ok := claims[key]
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		// A JSON number decodes to float64; the `sub`/`id` claim of GitHub,
		// Twitter and other non-OIDC providers is a numeric user id. %v would
		// print "1.2345e+07" for large ids, so format as a plain integer when
		// the value is integral (all real user ids are).
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	}
	return ""
}

// boolClaimPresent reads a claim that SHOULD be a boolean but arrives in inconsistent
// shapes across providers: a real JSON bool (Google, Cognito, GitLab), the
// STRING "true"/"false" (Azure AD B2C, several SAML-to-OIDC bridges), or a
// numeric 1/0. Reading only `v.(bool)` silently treated the string and numeric
// forms as false — which for `email_verified` disables verified-email account
// linking for exactly those providers and pushes their users into an opaque
// provisioning error on an existing email. Parse every common encoding.
//
// It parses a boolean-ish claim and also reports whether the claim
// was present at all. The "present" signal lets callers distinguish an explicit
// false from an omitted claim — which matters for email_verified: enterprise
// providers (Entra, Okta) and SAML IdPs simply omit it, and their asserted email
// should be trusted, whereas an explicit false must be respected.
func boolClaimPresent(claims map[string]interface{}, key string) (value bool, present bool) {
	v, ok := claims[key]
	if !ok {
		return false, false
	}
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		b, _ := strconv.ParseBool(strings.TrimSpace(t))
		return b, true
	case float64:
		return t != 0, true
	case json.Number:
		return t.String() != "0" && t.String() != "", true
	case int:
		return t != 0, true
	case int64:
		return t != 0, true
	}
	return false, true
}

func extractMetadata(claims map[string]interface{}, mapping map[string]string) IdentityMetadata {
	claimName := func(field string) string {
		if mapping != nil {
			if v, ok := mapping[field]; ok {
				return v
			}
		}
		return field
	}
	emailVerified, emailVerifiedPresent := boolClaimPresent(claims, claimName("email_verified"))
	if !emailVerifiedPresent {
		// Microsoft never sends email_verified; its optional xms_edov claim is the
		// proof that the email's domain is verified by the user's Entra tenant.
		emailVerified, emailVerifiedPresent = boolClaimPresent(claims, "xms_edov")
	}
	return IdentityMetadata{
		Email:                stringClaim(claims, claimName("email")),
		EmailVerified:        emailVerified,
		EmailVerifiedPresent: emailVerifiedPresent,
		Name:                 stringClaim(claims, claimName("name")),
		GivenName:            stringClaim(claims, claimName("given_name")),
		FamilyName:           stringClaim(claims, claimName("family_name")),
		Picture:              stringClaim(claims, claimName("picture")),
		Locale:               stringClaim(claims, claimName("locale")),
	}
}

// Username rule shared with registration and rename (authn
// validation_register.go): 3–50 chars of [A-Za-z0-9._-]. Above all no `@`:
// password login resolves the username column first, so a JIT user named
// "alice@corp.com" would capture Alice's email login (IDP-013).
const (
	minUsernameLen = 3
	maxUsernameLen = 50
)

// deriveUsername turns the upstream display name (or the email local part) into
// a username that obeys that rule. The upstream controls the input, so anything
// outside the allow-list is dropped, not trusted.
func deriveUsername(meta IdentityMetadata, email string) string {
	local, _, _ := strings.Cut(email, "@")
	for _, candidate := range []string{meta.Name, local} {
		if u := sanitizeUsername(candidate); len(u) >= minUsernameLen {
			return u
		}
	}
	return randomUsername()
}

func sanitizeUsername(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('_')
		}
		if b.Len() == maxUsernameLen {
			break
		}
	}
	return b.String()
}

func randomUsername() string { return "user_" + uuid.New().String()[:8] }

// availableUsername returns base, or base with a short random suffix when it is
// taken, so two "John Smith"s can both be provisioned. Checked before the insert
// because a failed insert aborts the surrounding transaction.
func availableUsername(ctx context.Context, repo UserRepository, base string, tenantID int64) (string, error) {
	candidate := base
	for range 5 {
		taken, err := repo.FindByUsernameAndTenantID(ctx, candidate, tenantID)
		if err != nil {
			return "", apperror.NewInternal("username lookup failed", err)
		}
		if taken == nil {
			return candidate, nil
		}
		candidate = base[:min(len(base), maxUsernameLen-7)] + "_" + uuid.New().String()[:6]
	}
	return randomUsername(), nil
}

func emailDomain(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || parts[1] == "" {
		return ""
	}
	return strings.ToLower(parts[1])
}

func identityToDTO(ui *UserIdentity) *IdentityDTO {
	d := &IdentityDTO{
		IdentityUUID: ui.UserIdentityUUID.String(),
		Provider:     ui.Provider,
		Sub:          ui.Sub,
		IsDefault:    ui.Provider == shared.ProviderMaintainerd,
		CreatedAt:    ui.CreatedAt.Format(time.RFC3339),
	}

	var meta IdentityMetadata
	if len(ui.Metadata) > 0 {
		_ = json.Unmarshal(ui.Metadata, &meta)
	}
	if meta.Email != "" {
		d.Email = &meta.Email
	}
	if meta.Name != "" {
		d.Name = &meta.Name
	}
	if meta.Picture != "" {
		d.Picture = &meta.Picture
	}
	return d
}

func hrdResponseFrom(idp *IdentityProvider) *HRDResponseDTO {
	return &HRDResponseDTO{
		ProviderIdentifier: idp.Identifier,
		Provider:           idp.Provider,
		DisplayName:        idp.DisplayName,
	}
}

// ── IdP Test Connection ──────────────────────────────────────────────────────

// TestConnection probes an unsaved IdP configuration by performing OIDC
// discovery and a JWKS endpoint validation. It uses the SSRF-safe
// idpHTTPClient (http_client.go) so external probes cannot reach local
// network resources.
func (s *federationService) TestConnection(_ context.Context, req TestConnectionRequestDTO) (*TestConnectionResultDTO, error) {
	client := idpHTTPClient()
	result := &TestConnectionResultDTO{Success: true}

	addCheck := func(step, url string, ok bool, err error) {
		c := TestCheckDTO{Step: step, URL: url, OK: ok}
		if err != nil {
			c.Error = err.Error()
			result.Success = false
		}
		result.Checks = append(result.Checks, c)
	}

	// 1) OIDC Discovery
	wellKnownURL := strings.TrimRight(req.DiscoveryURL, "/") + "/.well-known/openid-configuration"
	resp, err := client.Get(wellKnownURL)
	if err != nil {
		addCheck("OIDC discovery", wellKnownURL, false, fmt.Errorf("GET failed: %w", err))
		return result, nil
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		addCheck("OIDC discovery", wellKnownURL, false,
			fmt.Errorf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode)))
		return result, nil
	}
	addCheck("OIDC discovery", wellKnownURL, true, nil)

	// 2) Parse discovery document
	var metadata struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		UserinfoEndpoint      string `json:"userinfo_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		addCheck("Parse discovery JSON", wellKnownURL, false,
			fmt.Errorf("JSON decode: %w", err))
		return result, nil
	}
	addCheck("Parse discovery JSON", wellKnownURL, true, nil)

	if metadata.JWKSURI == "" {
		addCheck("JWKS endpoint", wellKnownURL, false,
			fmt.Errorf("jwks_uri is empty in discovery document"))
		return result, nil
	}

	// 3) JWKS probe
	jwksResp, err := client.Get(metadata.JWKSURI)
	if err != nil {
		addCheck("JWKS probe", metadata.JWKSURI, false, fmt.Errorf("GET failed: %w", err))
		return result, nil
	}
	defer func() { _ = jwksResp.Body.Close() }()

	if jwksResp.StatusCode >= 400 {
		addCheck("JWKS probe", metadata.JWKSURI, false,
			fmt.Errorf("HTTP %d %s", jwksResp.StatusCode, http.StatusText(jwksResp.StatusCode)))
		return result, nil
	}

	var jwks json.RawMessage
	if err := json.NewDecoder(jwksResp.Body).Decode(&jwks); err != nil {
		addCheck("JWKS probe", metadata.JWKSURI, false,
			fmt.Errorf("JSON decode: %w", err))
		return result, nil
	}
	addCheck("JWKS probe", metadata.JWKSURI, true, nil)

	return result, nil
}
