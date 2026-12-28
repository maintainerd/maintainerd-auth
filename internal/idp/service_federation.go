package idp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	oidclib "github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/oauth2"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const DefaultOIDCUserinfoEndpoint = "/userinfo"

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
	HandleSAMLResponse(ctx context.Context, samlResponse, relayState string) (*SAMLCallbackResult, error)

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
	HandleSAMLSingleLogout(ctx context.Context, in SAMLSingleLogoutInput) (*SAMLSingleLogoutResult, error)

	// SetAccountLinkService injects the account-link service so the broker
	// provisioning path can create a confirmation request instead of silently
	// merging identities on an email collision.
	SetAccountLinkService(svc authn.AccountLinkRequestService)
}

type federationService struct {
	mailer              *email.Mailer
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
	brokeredSessions    BrokeredSessionFinder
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
	audit            *auditlog.Recorder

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

// FederationServiceDeps are the federation service's collaborators.
// SessionService may be nil (no upstream session is recorded); Audit is
// required.
type FederationServiceDeps struct {
	DB                  *gorm.DB
	UserRepo            UserRepository
	UserIdentityRepo    UserIdentityRepository
	IdpRepo             IdentityProviderRepository
	EmailDomainRepo     IdentityProviderEmailDomainRepository
	ClientRepo          ClientRepository
	UserRoleRepo        UserRoleRepository
	RoleRepo            RoleRepository
	AuthEventService    authevent.AuthEventService
	EventService        event.EventService
	SecuritySettingRepo secpolicy.SecuritySettingRepository
	SAMLStore           SAMLSessionStore
	Minter              AccessTokenMinter
	SessionService      authn.SessionService
	// BrokeredSessions finds the sessions an upstream back-channel logout ends.
	BrokeredSessions BrokeredSessionFinder
	Audit            *auditlog.Recorder
	// Mailer caches the template sources the service renders; nil reads the database.
	Mailer *email.Mailer
}

// NewFederationService builds the federation service.
func NewFederationService(d FederationServiceDeps) (FederationService, error) {
	if d.Audit == nil {
		return nil, errors.New("idp: federation service needs an audit recorder")
	}
	return &federationService{
		mailer:              d.Mailer,
		db:                  d.DB,
		userRepo:            d.UserRepo,
		userIdentityRepo:    d.UserIdentityRepo,
		idpRepo:             d.IdpRepo,
		emailDomainRepo:     d.EmailDomainRepo,
		clientRepo:          d.ClientRepo,
		userRoleRepo:        d.UserRoleRepo,
		roleRepo:            d.RoleRepo,
		authEventService:    d.AuthEventService,
		sessionService:      d.SessionService,
		brokeredSessions:    d.BrokeredSessions,
		eventService:        d.EventService,
		securitySettingRepo: d.SecuritySettingRepo,
		samlStore:           d.SAMLStore,
		minter:              d.Minter,
		audit:               d.Audit,
	}, nil
}

// recordIdentity writes the audit row of a successful federated-identity
// link or unlink. The resource is named by its provider or identity id.
func (s *federationService) recordIdentity(ctx context.Context, tenantID int64, action, resourceID string, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "federated_identity",
		ResourceID: resourceID, Change: change,
	})
}

// SetAccountLinkService implements FederationService.
func (s *federationService) SetAccountLinkService(svc authn.AccountLinkRequestService) {
	s.accountLinkSvc = svc
}

// buildOIDCConfig unmarshals the non-secret JSONB config (endpoints / scopes /
// attribute_mapping). Issuer, provider client_id and the client secret are NOT
// part of this struct — read them off the model columns (idp.IssuerOrEmpty(),
// idp.ProviderClientIDOrEmpty(), idp.DecryptedProviderClientSecretStrict()).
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

// Generic OAuth2 authorization code flow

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
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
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
		slog.WarnContext(ctx, "identity link token validation failed", "provider", idp.Provider, "error", err.Error())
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

// attachResolvedIdentity attaches an already-resolved external identity
// (provider + sub + metadata) to userID, enforcing the "already linked to a
// different account" guard, writing the audit row and emitting the link events. Shared by OIDC token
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
		return identityToDTO(existing, idp), nil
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
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		c, e := s.userIdentityRepo.Create(txCtx, identity)
		if e != nil {
			return e
		}
		created = c
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeIdentityLinked, 1, idp.TenantID,
			).SetActor(&userID).SetSubject(&created.UserIdentityUUID, "identity")); emitErr != nil {
				return emitErr
			}
		}
		s.recordIdentity(txCtx, idp.TenantID, "federated_identity.link", idp.Identifier,
			auditlog.Change{After: map[string]any{"provider": idp.Provider, "provider_identifier": idp.Identifier}})
		return nil
	})
	if err != nil {
		return nil, apperror.NewInternal("failed to link identity", err)
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    idp.TenantID,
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
			email.SendSecurityNotice(ctx, s.mailer, idp.TenantID, user.Email, email.NoticeIdentityLinked)
		}
	}
	return identityToDTO(created, idp), nil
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

func (s *federationService) GetUserIdentities(ctx context.Context, userID int64) ([]IdentityDTO, error) {
	identities, err := s.userIdentityRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal("identity lookup failed", err)
	}
	result := make([]IdentityDTO, len(identities))
	for i := range identities {
		var idp *IdentityProvider
		if s.idpRepo != nil {
			if idp, err = s.idpRepo.FindByID(ctx, identities[i].IdentityProviderID); err != nil {
				return nil, apperror.NewInternal("identity provider lookup failed", err)
			}
		}
		result[i] = *identityToDTO(&identities[i], idp)
	}
	return result, nil
}

// Home Realm Discovery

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

func (s *federationService) refreshMetadata(ctx context.Context, identity *UserIdentity, meta IdentityMetadata) error {
	metaJSON, _ := json.Marshal(meta)
	return database.Conn(ctx, s.db).Model(&UserIdentity{}).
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

// identityToDTO describes an identity of provider idp, which is nil when it
// cannot be read.
func identityToDTO(ui *UserIdentity, idp *IdentityProvider) *IdentityDTO {
	d := &IdentityDTO{
		IdentityUUID: ui.UserIdentityUUID.String(),
		Provider:     ui.Provider,
		Sub:          ui.Sub,
		IsDefault:    ui.Provider == shared.ProviderMaintainerd,
		CreatedAt:    ui.CreatedAt.Format(time.RFC3339),
	}
	if idp != nil {
		d.ProviderName, d.IsDefault = idp.DisplayName, idp.IsSystem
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

// ── IdP Test Connection ──────────────────────────────────────────────────────

// TestConnection probes an unsaved IdP configuration by performing OIDC
// discovery and a JWKS endpoint validation. It uses the SSRF-safe
// idpHTTPClient (http_client.go) so external probes cannot reach local
// network resources.
func (s *federationService) TestConnection(ctx context.Context, req TestConnectionRequestDTO) (*TestConnectionResultDTO, error) {
	client := idpHTTPClientFactory()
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
	resp, err := getWithContext(ctx, client, wellKnownURL)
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
	// Both documents are capped like every other upstream read: a hostile
	// discovery or JWKS host must not stream an unbounded body into memory.
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, maxUpstreamResponseBytes)).Decode(&metadata); err != nil {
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
	jwksResp, err := getWithContext(ctx, client, metadata.JWKSURI)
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
	if err := json.NewDecoder(http.MaxBytesReader(nil, jwksResp.Body, maxUpstreamResponseBytes)).Decode(&jwks); err != nil {
		addCheck("JWKS probe", metadata.JWKSURI, false,
			fmt.Errorf("JSON decode: %w", err))
		return result, nil
	}
	addCheck("JWKS probe", metadata.JWKSURI, true, nil)

	return result, nil
}

// getWithContext is client.Get bound to ctx, so a cancelled request stops the probe.
func getWithContext(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}
