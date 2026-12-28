package oauth

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	clientpkg "github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

const (
	clientIDLength     = 24
	clientSecretLength = 48
)

var (
	oauthRegisterGenerateRandomString = crypto.GenerateRandomString
	oauthRegisterHashClientSecret     = security.HashClientSecret
)

// dcrAllowedGrantTypes is the set a dynamically registered client may ask for.
//
// The registration endpoint used to accept arbitrary grant_types. Combined with
// token_endpoint_auth_method=none that let a caller create a client that mints
// tokens with no credential, and token-exchange/CIBA/device are administrative
// capabilities that should be granted deliberately, not self-served.
var dcrAllowedGrantTypes = map[string]struct{}{
	GrantTypeAuthorizationCode: {},
	GrantTypeRefreshToken:      {},
	GrantTypeClientCredentials: {},
}

// OAuthRegisterService handles Dynamic Client Registration (RFC 7591).
type OAuthRegisterService interface {
	// Register creates a new OAuth client from the supplied metadata and returns
	// the client_id (and client_secret for confidential clients).
	//
	// tenantID is the CALLER's tenant, taken from the authenticated registration
	// request. It used to be the system tenant unconditionally, so every
	// dynamically registered client landed in the tenant that owns the platform's
	// own seeded clients.
	Register(ctx context.Context, req OAuthClientRegistrationRequestDTO, tenantID int64) (*OAuthClientRegistrationResponseDTO, *apperror.OAuthError)

	// Read returns the registered metadata for a client (RFC 7592 §2.1), scoped to
	// the caller's tenant. It never returns the client secret: the secret is shown
	// exactly once, at registration.
	Read(ctx context.Context, clientIdentifier string, tenantID int64) (*OAuthClientRegistrationResponseDTO, *apperror.OAuthError)
}

type oauthRegisterService struct {
	db               *gorm.DB
	clientRepo       ClientRepository
	clientURIRepo    ClientURIRepository
	tenantRepo       TenantRepository
	authEventService authevent.AuthEventService
}

// NewOAuthRegisterService creates a new OAuthRegisterService.
func NewOAuthRegisterService(
	db *gorm.DB,
	clientRepo ClientRepository,
	clientURIRepo ClientURIRepository,
	tenantRepo TenantRepository,
	authEventService authevent.AuthEventService,
) OAuthRegisterService {
	return &oauthRegisterService{
		db:               db,
		clientRepo:       clientRepo,
		clientURIRepo:    clientURIRepo,
		tenantRepo:       tenantRepo,
		authEventService: authEventService,
	}
}

// Register implements OAuthRegisterService.
func (s *oauthRegisterService) Register(ctx context.Context, req OAuthClientRegistrationRequestDTO, tenantID int64) (*OAuthClientRegistrationResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_register.register")
	defer span.End()

	// The tenant is the authenticated caller's, never a default. Falling back to
	// the system tenant would put a caller-created client alongside the platform's
	// own seeded clients.
	if tenantID <= 0 {
		span.SetStatus(codes.Error, "no caller tenant")
		return nil, apperror.NewOAuthInvalidRequest("registration requires an authenticated tenant context")
	}

	// Default grant type is authorization_code when not specified.
	grantTypes := req.GrantTypes
	if len(grantTypes) == 0 {
		grantTypes = []string{GrantTypeAuthorizationCode}
	}
	for _, g := range grantTypes {
		if _, ok := dcrAllowedGrantTypes[g]; !ok {
			return nil, invalidClientMetadata("grant_type is not available through dynamic registration: " + g)
		}
	}
	// Only a flow that sends the browser back needs a redirect URI (RFC 7591 §2).
	usesRedirect := slices.Contains(grantTypes, GrantTypeAuthorizationCode)

	// Default response type mirrors the grant type.
	responseTypes := req.ResponseTypes
	if len(responseTypes) == 0 {
		responseTypes = []string{}
		if usesRedirect {
			responseTypes = []string{"code"}
		}
	}

	// OIDC Registration §2: only an alg this server signs with (TOK-011).
	var idTokenAlg *string
	if alg := strings.TrimSpace(req.IDTokenSignedResponseAlg); alg != "" {
		if !clientpkg.ValidIDTokenSigningAlgs[alg] {
			return nil, invalidClientMetadata("id_token_signed_response_alg must be RS256 or PS256")
		}
		idTokenAlg = &alg
	}

	tokenEndpointAuthMethod := req.TokenEndpointAuthMethod
	if tokenEndpointAuthMethod == "" {
		tokenEndpointAuthMethod = TokenAuthMethodSecretBasic
	}

	// client_type must be one of the four values chk_clients_client_type admits.
	// The old code wrote "public"/"confidential", which are not in that set, so
	// every registration violated the constraint and 500'd — the endpoint had
	// never actually worked.
	clientType := shared.ClientTypeTraditional
	switch {
	case tokenEndpointAuthMethod == TokenAuthMethodNone:
		clientType = shared.ClientTypeSPA
	case !usesRedirect:
		clientType = shared.ClientTypeM2M
	}

	// Validate redirect URIs BEFORE anything is written, with the console's
	// rule: absolute, https (http only on loopback), no fragment or userinfo,
	// custom schemes only for native apps (OAU-034). Registration is what makes
	// a redirect target trusted for the rest of the flow.
	redirectURIs := make([]string, 0, len(req.RedirectURIs))
	for _, uri := range req.RedirectURIs {
		safeURI := security.SanitizeInput(uri)
		if safeURI == "" {
			continue
		}
		if err := clientpkg.ValidateRegisteredRedirectURI(clientType, safeURI); err != nil {
			return nil, invalidRedirectURI(err.Error())
		}
		redirectURIs = append(redirectURIs, safeURI)
	}
	if len(redirectURIs) == 0 && usesRedirect {
		return nil, invalidRedirectURI("at least one redirect_uri is required")
	}

	rawClientID, err := oauthRegisterGenerateRandomString(clientIDLength)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	clientName := security.SanitizeInput(req.ClientName)
	if clientName == "" {
		clientName = "Registered Client"
	}

	// RFC 7591 `scope` becomes the client's allowed_scopes. It is load-bearing for
	// a machine credential: an empty allowlist means "the baseline OIDC scopes"
	// (see validateClientAllowedScopes), and ValidateClientOAuthMatrix refuses a
	// client_credentials client that declares none at all.
	allowedScopes := []string(parseScopeFields(security.SanitizeInput(req.Scope)))

	requirePKCE := true
	client := &Client{
		// The domain is optional (TEN-014); the registry's convention is the
		// app's host, so take it from the first redirect URI (TEN-013).
		Domain: registeredClientDomain(redirectURIs),
		// A dynamically registered client is third-party: the user consents
		// before it gets a token (Keycloak's anonymous-DCR default).
		RequireConsent: true,
		// Lets operators find and review self-registered apps (UIX-021).
		RegisteredVia: "dcr",
		// GORM writes a nil pointer and a zero UUID literally; the columns are
		// NOT NULL (require_pkce defaults TRUE), so set both as the DB would.
		ClientUUID:  uuid.New(),
		RequirePKCE: &requirePKCE,
		TenantID:    tenantID,
		// RFC 7591 client_name need not be unique, but clients.name is per
		// tenant; key it on the generated client_id and show client_name.
		Name:                     rawClientID,
		DisplayName:              clientName,
		Identifier:               ptr.Ptr(rawClientID),
		Status:                   shared.StatusActive,
		GrantTypes:               grantTypes,
		ResponseTypes:            responseTypes,
		ClientType:               clientType,
		TokenEndpointAuthMethod:  tokenEndpointAuthMethod,
		AllowedScopes:            allowedScopes,
		IDTokenSignedResponseAlg: idTokenAlg,
		// Validated as https display links by the request DTO (UIX-109).
		LogoURI:   ptr.PtrOrNil(req.LogoURI),
		PolicyURI: ptr.PtrOrNil(req.PolicyURI),
		TOSURI:    ptr.PtrOrNil(req.TOSURI),
	}

	// Confidential clients get a generated secret (hashed at rest, returned once).
	clientSecret := ""
	if tokenEndpointAuthMethod != TokenAuthMethodNone {
		rawSecret, serr := oauthRegisterGenerateRandomString(clientSecretLength)
		if serr != nil {
			span.RecordError(serr)
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		secretHash, herr := oauthRegisterHashClientSecret(ctx, rawSecret)
		if herr != nil {
			span.RecordError(herr)
			return nil, apperror.NewOAuthServerError("an unexpected error occurred")
		}
		clientSecret = rawSecret
		client.SecretHash = ptr.Ptr(secretHash)
		// Only client_secret_jwt needs the plaintext back (to verify the HMAC),
		// as on the console path; every other method keeps the hash alone.
		if tokenEndpointAuthMethod == TokenAuthMethodClientSecretJWT {
			secretEncrypted, encErr := crypto.EncryptAtRest(rawSecret, crypto.AtRestContext(crypto.PurposeClientSecret, client.TenantID))
			if encErr != nil {
				span.RecordError(encErr)
				return nil, apperror.NewOAuthServerError("an unexpected error occurred")
			}
			client.SecretEncrypted = ptr.Ptr(secretEncrypted)
		}
	}

	// The same client-type / auth-method / grant matrix the console write path
	// enforces. Applying it here is what stops registration creating the one
	// combination authenticateOAuthClient has to refuse at runtime: a
	// credential-less confidential or m2m client.
	if err := clientpkg.ValidateClientOAuthMatrix(
		clientType,
		tokenEndpointAuthMethod,
		grantTypes,
		allowedScopes,
		clientSecret != "",
		false,
	); err != nil {
		span.SetStatus(codes.Error, "client matrix rejected")
		return nil, invalidClientMetadata(err.Error())
	}

	// The client and its redirect URIs are one write: a URI that fails to insert
	// must not leave a client nobody can redirect to (OAU-034).
	var createdClient *Client
	if err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		created, err := s.clientRepo.Create(txCtx, client)
		if err != nil {
			return err
		}
		createdClient = created
		// Nobody signs in to a client without a redirect.
		if usesRedirect {
			if err := connectBuiltInProvider(tx, tenantID, created.ClientID); err != nil {
				return err
			}
		}
		for _, safeURI := range redirectURIs {
			if _, err := s.clientURIRepo.Create(txCtx, &ClientURI{
				TenantID: tenantID,
				ClientID: created.ClientID,
				URI:      safeURI,
				Type:     shared.ClientURITypeRedirect,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client creation failed")
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}

	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategorySystem,
		EventType:   authevent.AuthEventTypeOAuthAuthorize,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Dynamic client registration"),
	})

	span.SetAttributes(attribute.Int64("client.id", createdClient.ClientID))
	span.SetStatus(codes.Ok, "")

	resp := &OAuthClientRegistrationResponseDTO{
		ClientID:                 rawClientID,
		ClientIDIssuedAt:         time.Now().Unix(),
		ClientSecretExpiresAt:    0, // 0 = does not expire per RFC 7591
		ClientName:               clientName,
		RedirectURIs:             redirectURIs,
		GrantTypes:               grantTypes,
		ResponseTypes:            responseTypes,
		TokenEndpointAuthMethod:  tokenEndpointAuthMethod,
		Scope:                    strings.Join(allowedScopes, " "),
		IDTokenSignedResponseAlg: ptr.Deref(idTokenAlg),
		LogoURI:                  req.LogoURI,
		PolicyURI:                req.PolicyURI,
		TOSURI:                   req.TOSURI,
	}
	if clientSecret != "" {
		resp.ClientSecret = clientSecret
	}

	return resp, nil
}

// Read implements OAuthRegisterService (RFC 7592 §2.1).
func (s *oauthRegisterService) Read(ctx context.Context, clientIdentifier string, tenantID int64) (*OAuthClientRegistrationResponseDTO, *apperror.OAuthError) {
	ctx, span := tracer.Start(ctx, "oauth_register.read")
	defer span.End()

	if tenantID <= 0 {
		return nil, apperror.NewOAuthInvalidRequest("registration requires an authenticated tenant context")
	}

	client, err := s.clientRepo.FindByIdentifier(ctx, clientIdentifier)
	if err != nil {
		span.RecordError(err)
		return nil, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	// A cross-tenant hit is reported as "not found", not "forbidden": the
	// difference would confirm that a client_id exists in another tenant.
	if client == nil || client.TenantID != tenantID {
		return nil, apperror.NewOAuthInvalidRequest("client not found")
	}

	redirectURIs := []string{}
	if client.ClientURIs != nil {
		for _, uri := range *client.ClientURIs {
			if uri.Type == shared.ClientURITypeRedirect {
				redirectURIs = append(redirectURIs, uri.URI)
			}
		}
	}

	span.SetStatus(codes.Ok, "")
	// No ClientSecret field is populated: RFC 7592 lets the AS return one, but the
	// secret is only ever stored hashed, and returning the decryptable copy would
	// turn a read endpoint into a secret-exfiltration endpoint.
	return &OAuthClientRegistrationResponseDTO{
		ClientID:                 ptr.Deref(client.Identifier),
		ClientIDIssuedAt:         client.CreatedAt.Unix(),
		ClientSecretExpiresAt:    0,
		ClientName:               client.DisplayName,
		RedirectURIs:             redirectURIs,
		GrantTypes:               []string(client.GrantTypes),
		ResponseTypes:            []string(client.ResponseTypes),
		TokenEndpointAuthMethod:  client.TokenEndpointAuthMethod,
		Scope:                    strings.Join(client.AllowedScopes, " "),
		IDTokenSignedResponseAlg: ptr.Deref(client.IDTokenSignedResponseAlg),
		LogoURI:                  ptr.Deref(client.LogoURI),
		PolicyURI:                ptr.Deref(client.PolicyURI),
		TOSURI:                   ptr.Deref(client.TOSURI),
	}, nil
}

// connectBuiltInProvider connects the tenant's built-in identity provider, as
// the console's create does, so the hosted login has a sign-in method to offer.
func connectBuiltInProvider(tx *gorm.DB, tenantID, clientID int64) error {
	var idp IdentityProvider
	if err := tx.Where("tenant_id = ? AND provider = ? AND is_system = ? AND status = ?",
		tenantID, shared.IDPProviderMaintainerd, true, shared.StatusActive).First(&idp).Error; err != nil {
		return err
	}
	return tx.Create(&ClientIdentityProvider{
		TenantID:           tenantID,
		ClientID:           clientID,
		IdentityProviderID: idp.IdentityProviderID,
		IsDefault:          true,
		Enabled:            true,
	}).Error
}

// registeredClientDomain is the host of the first redirect URI (already
// validated as an absolute https or loopback URI); nil when there is none.
func registeredClientDomain(redirectURIs []string) *string {
	if len(redirectURIs) == 0 {
		return nil
	}
	u, err := url.Parse(redirectURIs[0])
	if err != nil {
		return ptr.Ptr("")
	}
	return ptr.Ptr(u.Hostname())
}

// The two error codes of RFC 7591 §3.2.2. A registering client reads the code,
// not our words, to learn which part it has to change.
func invalidClientMetadata(description string) *apperror.OAuthError {
	return &apperror.OAuthError{Code: "invalid_client_metadata", Description: description, StatusCode: http.StatusBadRequest}
}

func invalidRedirectURI(description string) *apperror.OAuthError {
	return &apperror.OAuthError{Code: "invalid_redirect_uri", Description: description, StatusCode: http.StatusBadRequest}
}
