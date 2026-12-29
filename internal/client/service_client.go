package client

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ClientSecretServiceDataResult existed only as the return type of the removed
// GetSecretByUUID, which could never populate it. Creation and rotation return
// their one-time plaintext through ClientCreateServiceResult and RotateSecret's
// string return instead.

// ClientCreateServiceResult wraps the new client data together with the one-time
// plaintext secret. The secret is returned exactly once and cannot be retrieved later.
type ClientCreateServiceResult struct {
	Client           *ClientServiceDataResult
	ClientIdentifier string // OAuth client_id (the identifier string)
	PlaintextSecret  string
}

type ClientURIServiceDataResult struct {
	ClientURIUUID uuid.UUID
	URI           string
	Type          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ClientServiceDataResult struct {
	ClientUUID uuid.UUID
	// Identifier is the OAuth client_id an application presents. Operators need
	// it to configure their app.
	Identifier *string
	// ServiceUUID is the service this client authenticates as, when bound.
	ServiceUUID *string

	Name              string
	DisplayName       string
	ClientType        string
	Domain            *string
	ClientURIs        *[]ClientURIServiceDataResult
	IdentityProvider  *IdentityProviderServiceDataResult
	Connections       *[]ClientIdentityProviderServiceDataResult
	Permissions       *[]PermissionServiceDataResult
	Status            string
	IsDefault         bool
	IsSystem          bool
	BrandingUUID      *uuid.UUID
	AllowRegistration bool
	AllowMagicLink    bool

	// OIDC Session Management
	BackchannelLogoutURI             *string
	FrontchannelLogoutURI            *string
	BackchannelLogoutSessionRequired bool
	DPoPRequired                     bool
	RegisteredVia                    string
	// RFC 7591 §2 display links a DCR client registered (UIX-109).
	LogoURI   *string
	PolicyURI *string
	TOSURI    *string

	// OAuth metadata as enforced by the runtime (real columns, not the config blob)
	TokenEndpointAuthMethod string
	GrantTypes              []string
	ResponseTypes           []string
	AllowedScopes           []string
	RequireConsent          *bool
	AccessTokenTTL          *int
	RefreshTokenTTL         *int

	// Security posture / per-client overrides (nil = inherit tenant default)
	RequirePKCE            *bool
	RequiredACR            *string
	SessionIdleTimeout     *int
	SessionAbsoluteTimeout *int

	CreatedAt time.Time
	UpdatedAt time.Time
}

type ClientAPIServiceDataResult struct {
	ClientAPIUUID uuid.UUID
	Api           APIServiceDataResult
	Permissions   []PermissionServiceDataResult
	CreatedAt     time.Time
}

type ClientServiceGetFilter struct {
	Search               *string
	TenantID             int64
	Name                 *string
	DisplayName          *string
	ClientType           []string
	IdentityProviderUUID *string
	Status               []string
	IsDefault            *bool
	IsSystem             *bool
	RegisteredVia        *string
	Page                 int
	Limit                int
	SortBy               string
	SortOrder            string
}

type ClientServiceGetResult struct {
	Data       []ClientServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// ClientActor is the verified principal a client Create/Update is attributed
// to. Exactly one of the two fields is set:
//
//   - UserUUID: a human administrator. The service layer looks the user up and
//     runs ValidateTenantAccess against the target tenant, as it always has.
//   - ServiceName: a SERVICE principal (the token's `svc` claim) acting with no
//     human behind it. This path exists so an orchestrator can provision machine
//     identities for the services it manages (the AWS service-linked pattern),
//     and it is deliberately narrow: the resulting client must be m2m AND
//     service-bound, so a lone service token can never mint a user-facing login
//     client or an unbound m2m credential.
//
// A zero ClientActor is refused (fail closed): a mutation with no verifiable
// principal has no attribution and no tenant boundary to check — the exact
// hole the request-body actor field used to open.
type ClientActor = shared.MutationActor

type ClientService interface {
	Get(ctx context.Context, filter ClientServiceGetFilter) (*ClientServiceGetResult, error)
	// IsManagementClient reports whether the client identified by
	// clientIdentifier is a first-party management client (the seeded
	// auth-console system client) permitted to call the internal management API.
	IsManagementClient(ctx context.Context, clientIdentifier string) bool
	// IsFirstPartyClient reports whether the client is one this deployment owns,
	// as opposed to a third-party application a tenant registered.
	IsFirstPartyClient(ctx context.Context, clientIdentifier string) bool
	// BoundCertThumbprint returns the certificate this client's tokens are bound
	// to (RFC 8705), or "" when the client is not certificate-bound.
	BoundCertThumbprint(ctx context.Context, clientIdentifier string) string
	GetByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) (*ClientServiceDataResult, error)
	// There is deliberately no secret read: secrets are bcrypt hashed at rest and
	// cannot be recovered. RotateSecret is the only way to obtain one after
	// creation.
	GetConfigByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) (datatypes.JSON, error)
	Create(ctx context.Context, tenantID int64, name string, displayName string, clientType string, domain string, config datatypes.JSON, status string, identityProviderUUID string, brandingUUID *uuid.UUID, allowRegistration bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, serviceUUID *string) (*ClientCreateServiceResult, error)
	Update(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, name string, displayName string, clientType string, domain string, config datatypes.JSON, status string, brandingUUID *uuid.UUID, allowRegistration *bool, allowMagicLink *bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, expectedUpdatedAt *time.Time, serviceUUID *string) (*ClientServiceDataResult, error)
	// RotateSecret generates a new secret, hashes and persists it, and keeps the old
	// hash valid for the specified grace period (gracePeriodHours=0 revokes immediately).
	// Returns the new plaintext secret once — it cannot be retrieved again.
	RotateSecret(ctx context.Context, clientUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, gracePeriodHours int) (string, error)
	// SetLogo sets the application's own logo; an empty address takes it away.
	SetLogo(ctx context.Context, clientUUID uuid.UUID, tenantID int64, logoURI string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, status string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	DeleteByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	CreateURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, uri string, uriType string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	UpdateURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, ClientURIUUID uuid.UUID, uri string, uriType string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	DeleteURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, ClientURIUUID uuid.UUID, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	ReplaceURIs(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, uris map[string][]string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)

	// Auth Client identity provider connection methods
	GetConnections(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) ([]ClientIdentityProviderServiceDataResult, error)
	AddConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, identityProviderUUID uuid.UUID, isDefault bool, enabled bool, displayOrder int, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	UpdateConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, connectionUUID uuid.UUID, isDefault *bool, enabled *bool, displayOrder *int, allowTokenExchange *bool, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)
	RemoveConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, connectionUUID uuid.UUID, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error)

	// Auth Client API methods
	GetClientAPIs(ctx context.Context, tenantID int64, ClientUUID uuid.UUID) ([]ClientAPIServiceDataResult, error)
	AddClientAPIs(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUIDs []uuid.UUID, actor ClientActor) error
	RemoveClientAPI(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, actorUserUUID uuid.UUID) error
	// IsClientAudience reports whether target is the identifier of an active API
	// of tenantID that clientID is linked to: the one audience rule for every
	// token the server mints (oauth.VerifyClientAudience).
	IsClientAudience(ctx context.Context, tenantID, clientID int64, target string) (bool, error)
	// APIDisplayName is the name a person is shown for tenantID's API named by
	// identifier (its display name, else its name), or "" when there is none.
	APIDisplayName(ctx context.Context, tenantID int64, identifier string) (string, error)
	// IsServiceAPI reports whether any of identifiers names an API of tenantID's
	// service serviceID (a resource server exchanging a token it received).
	IsServiceAPI(ctx context.Context, tenantID, serviceID int64, identifiers []string) (bool, error)
	// ResolvePermissions lists, deduplicated, the permissions a machine client
	// holds directly (client_permissions) and through its roles (client_roles);
	// when audience is not empty, only those of that API. It is what a
	// client_credentials token carries.
	ResolvePermissions(ctx context.Context, clientID int64, audience string) ([]string, error)
	// UserPermissionNamesForAudience is the `permissions` claim of userID's
	// access token from clientID addressed to apiAudience: the user's role
	// permissions on that API, limited to the client's grants on it when it has
	// any (IAM-012). Sorted, deduplicated, nil when nothing was asked.
	UserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error)

	// Auth Client API Permission methods
	GetClientAPIPermissions(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID) ([]PermissionServiceDataResult, error)
	AddClientAPIPermissions(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, permissionUUIDs []uuid.UUID, actor ClientActor) error
	RemoveClientAPIPermission(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, permissionUUID uuid.UUID, actorUserUUID uuid.UUID) error

	// Client role assignment
	AssignClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*ClientRole, error)
	RemoveClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error
	ListClientRoles(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) ([]ClientRole, error)
	// CountByStatus counts the tenant's live clients; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// SystemIdentityClient returns the tenant's active auth-identity system
	// client, or nil when it has none.
	SystemIdentityClient(ctx context.Context, tenantID int64) (*shared.ClientRef, error)
	// ClientRef returns the live client with this internal id, or nil.
	ClientRef(ctx context.Context, clientID int64) (*shared.ClientRef, error)
	// WorkloadClientByID returns the live client with this internal id, or nil.
	WorkloadClientByID(ctx context.Context, clientID int64) (*shared.WorkloadClientRef, error)
	// WorkloadClientByUUID returns tenantID's live client clientUUID, or nil;
	// another tenant's client answers like a miss.
	WorkloadClientByUUID(ctx context.Context, tenantID int64, clientUUID uuid.UUID) (*shared.WorkloadClientRef, error)
	// ClientUUIDs maps each of tenantID's live clients among clientIDs to its
	// public UUID; a client that no longer resolves is absent.
	ClientUUIDs(ctx context.Context, tenantID int64, clientIDs []int64) (map[int64]uuid.UUID, error)
	// BackchannelLogoutTargets keeps, of clientIDs, the live active clients
	// that registered a back-channel logout URI.
	BackchannelLogoutTargets(ctx context.Context, clientIDs []int64) ([]shared.ClientLogoutTarget, error)
	// MatchRedirectURI checks candidate against the client's live redirect URIs
	// in tenantID: mismatch says why it does not match, err is a failed read.
	MatchRedirectURI(ctx context.Context, tenantID, clientID int64, candidate string) (mismatch, err error)
}

// clientAuditKeyStatus is the key of a status change in an audit snapshot.
const clientAuditKeyStatus = "status"

var (
	generateClientIdentifier = crypto.GenerateIdentifier
	hashClientSecret         = security.HashClientSecret
	encryptClientSecret      = crypto.EncryptAtRest
)

const (
	// clientIdentifierLength is the length of a generated OAuth client_id. 12
	// symbols from crypto.GenerateIdentifier's 62-symbol alphabet is ~71 bits.
	clientIdentifierLength = 12
	// clientIdentifierAttempts bounds the collision retry below.
	clientIdentifierAttempts = 5
)

// generateUniqueClientIdentifier mints an OAuth client_id that no client — active,
// inactive or soft-deleted — already holds, retrying on a collision instead of
// failing on uq_clients_identifier. Soft-deleted rows count because a
// resurrected row would collide and a reused client_id would silently re-point
// anything still holding it.
func generateUniqueClientIdentifier(ctx context.Context, repo ClientRepository) (string, error) {
	for attempt := 0; attempt < clientIdentifierAttempts; attempt++ {
		candidate, err := generateClientIdentifier(clientIdentifierLength)
		if err != nil {
			return "", err
		}
		taken, err := repo.ExistsByIdentifier(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	// Exhausting the retries points at a broken generator, not bad luck — at ~71
	// bits the odds of five collisions are not worth writing down. Fail rather
	// than hand out an identifier that was never checked.
	return "", apperror.NewInternal("could not allocate a unique client identifier", nil)
}

type clientService struct {
	db                         *gorm.DB
	clientRepo                 ClientRepository
	clientURIRepo              ClientURIRepository
	clientIdentityProviderRepo ClientIdentityProviderRepository
	providers                  IdentityProviderReader
	brandings                  BrandingReader
	permissions                PermissionReader
	clientPermissionRepo       ClientPermissionRepository
	clientAPIRepo              ClientAPIRepository
	clientRoleRepo             ClientRoleRepository
	apis                       APIReader
	roles                      RoleReader
	services                   ServiceReader
	actors                     ActorReader
	federations                FederationRemover
	authEventService           authevent.AuthEventService
	eventService               event.EventService
	// cacheInvalidator clears the middleware's user-context cache. Reachability
	// is resolved through client_identity_providers, so a connection change is
	// an authorization change — without this, a disabled connection keeps
	// authenticating from cache for the full TTL.
	cacheInvalidator cache.Invalidator
	audit            *auditlog.Recorder
}

// invalidateUserContexts drops the tenant's cached user contexts after an
// authorization change. One connection can cover many subjects, so the whole
// tenant is invalidated rather than guessing the affected set; other tenants'
// caches are untouched (DAT-009).
func (s *clientService) invalidateUserContexts(ctx context.Context, tenantID int64) {
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateTenant(ctx, tenantID)
	}
}

// ClientServiceDeps are the client service's collaborators. Audit is required
// (ARC-002). AuthEvents, EventService and CacheInvalidator may be nil; a nil
// CacheInvalidator leaves connection changes to the user-context cache TTL.
type ClientServiceDeps struct {
	DB                   *gorm.DB
	ClientRepo           ClientRepository
	ClientURIRepo        ClientURIRepository
	Providers            IdentityProviderReader
	Brandings            BrandingReader
	Permissions          PermissionReader
	ClientPermissionRepo ClientPermissionRepository
	ClientAPIRepo        ClientAPIRepository
	ClientRoleRepo       ClientRoleRepository
	Roles                RoleReader
	APIs                 APIReader
	Services             ServiceReader
	Actors               ActorReader
	// Federations removes the client's workload identity federations when it is
	// deleted; the composition root always wires it (nil skips, for unit tests).
	Federations      FederationRemover
	AuthEvents       authevent.AuthEventService
	EventService     event.EventService
	CacheInvalidator cache.Invalidator
	Audit            *auditlog.Recorder
}

// NewClientService builds the client service.
func NewClientService(d ClientServiceDeps) (ClientService, error) {
	if d.Audit == nil {
		return nil, errors.New("client: client service needs an audit recorder")
	}
	return &clientService{
		db:            d.DB,
		clientRepo:    d.ClientRepo,
		clientURIRepo: d.ClientURIRepo,
		// The client_identity_providers table is an internal detail of the
		// client service, so its repository is built over its db.
		clientIdentityProviderRepo: NewClientIdentityProviderRepository(d.DB),
		providers:                  d.Providers,
		brandings:                  d.Brandings,
		permissions:                d.Permissions,
		clientPermissionRepo:       d.ClientPermissionRepo,
		clientAPIRepo:              d.ClientAPIRepo,
		clientRoleRepo:             d.ClientRoleRepo,
		roles:                      d.Roles,
		apis:                       d.APIs,
		services:                   d.Services,
		actors:                     d.Actors,
		federations:                d.Federations,
		cacheInvalidator:           d.CacheInvalidator,
		authEventService:           authevent.OrNoop(d.AuthEvents),
		eventService:               d.EventService,
		audit:                      d.Audit,
	}, nil
}

// record writes the audit row of a successful client mutation.
func (s *clientService) record(ctx context.Context, tenantID int64, action, resourceType string, id uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: resourceType,
		ResourceID: id.String(), ResourceUUID: &id, Change: change,
	})
}

func (s *clientService) Get(ctx context.Context, filter ClientServiceGetFilter) (*ClientServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "client.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	var idpID *int64

	// Get identity provider
	if filter.IdentityProviderUUID != nil {
		providerUUID, err := uuid.Parse(*filter.IdentityProviderUUID)
		var providerID int64
		if err == nil {
			providerID, _, err = s.providers.ProviderInTenant(ctx, providerUUID, filter.TenantID)
		}
		if err != nil || providerID == 0 {
			// Return empty result instead of error when identity provider not found
			return &ClientServiceGetResult{
				Data:       []ClientServiceDataResult{},
				Total:      0,
				Page:       filter.Page,
				Limit:      filter.Limit,
				TotalPages: 0,
			}, nil
		}
		idpID = &providerID
	}

	// Build query filter
	queryFilter := ClientRepositoryGetFilter{
		Search:             filter.Search,
		TenantID:           filter.TenantID,
		Name:               filter.Name,
		DisplayName:        filter.DisplayName,
		ClientType:         filter.ClientType,
		IdentityProviderID: idpID,
		Status:             filter.Status,
		IsDefault:          filter.IsDefault,
		IsSystem:           filter.IsSystem,
		RegisteredVia:      filter.RegisteredVia,
		Page:               filter.Page,
		Limit:              filter.Limit,
		SortBy:             filter.SortBy,
		SortOrder:          filter.SortOrder,
	}

	result, err := s.clientRepo.FindPaginated(ctx, queryFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch clients")
		return nil, err
	}

	// Build response data
	resData := make([]ClientServiceDataResult, len(result.Data))
	for i, rdata := range result.Data {
		resData[i] = *ToClientServiceDataResult(&rdata)
	}

	span.SetStatus(codes.Ok, "")
	return &ClientServiceGetResult{
		Data:       resData,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *clientService) GetByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	Client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client")
		return nil, err
	}
	if Client == nil {
		span.SetStatus(codes.Error, "auth client not found")
		return nil, apperror.NewNotFound("auth client")
	}

	span.SetStatus(codes.Ok, "")
	return ToClientServiceDataResult(Client), nil
}

func (s *clientService) GetConfigByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) (datatypes.JSON, error) {
	ctx, span := tracer.Start(ctx, "client.getConfig")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	Client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client")
		return nil, err
	}
	if Client == nil {
		span.SetStatus(codes.Error, "auth client not found")
		return nil, apperror.NewNotFound("auth client")
	}

	span.SetStatus(codes.Ok, "")
	// Report the EFFECTIVE config (blob overlaid with the authoritative columns).
	// Serving the raw blob let the console show stale values and round-trip them
	// back on save.
	return effectiveClientConfig(Client), nil
}

func (s *clientService) resolveBrandingID(ctx context.Context, tenantID int64, brandingUUID uuid.UUID) (*int64, error) {
	id, err := s.brandings.BrandingIDInTenant(ctx, brandingUUID, tenantID)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, apperror.NewNotFoundWithReason("branding not found")
	}
	return &id, nil
}

func (s *clientService) Create(ctx context.Context, tenantID int64, name string, displayName string, clientType string, domain string, config datatypes.JSON, status string, identityProviderUUID string, brandingUUID *uuid.UUID, allowRegistration bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, serviceUUID *string) (*ClientCreateServiceResult, error) {
	ctx, span := tracer.Start(ctx, "client.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("client.name", name),
	)

	var createdClient *Client
	var plaintextSecret string
	// nil when the actor is a service principal: created_by-style attribution
	// columns are user FKs, and inventing a user row for a machine would be a
	// forgery. The service name is carried in the auth-event description instead.
	var capturedActorID *int64

	var result *ClientServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		identityProviderID, err := s.resolveInitialIdentityProvider(txCtx, tenantID, identityProviderUUID)
		if err != nil {
			return err
		}

		// Resolve WHO is creating this client. A human actor is looked up and
		// checked against the tenant, as always. A service principal has no user
		// row to check — the gRPC handler has already pinned its token to this
		// tenant — but it may only mint another service's credential: an m2m
		// client that is service-bound. Enforced here as well as in the handler
		// (defense in depth), so a future transport cannot forget the rule.
		switch {
		case actor.UserUUID != nil:
			actorUser, err := s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
			}
			if err := validateActorTenant(txCtx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			if clientType != shared.ClientTypeM2M || serviceUUID == nil || *serviceUUID == "" {
				return apperror.NewForbidden(
					"a service principal may only create an m2m client bound to a service")
			}
		default:
			// Fail closed: a mutation with no principal has no attribution and no
			// tenant boundary to check.
			return apperror.NewForbidden("client creation requires an acting principal")
		}

		// Binding this client to a service makes its tokens carry the `svc` claim,
		// which is the principal the policy bundle and the gRPC authorizer resolve.
		// It is a privilege grant, so it is validated here rather than trusted.
		bound, err := s.resolveServiceBinding(txCtx, tenantID, clientType, serviceUUID)
		if err != nil {
			return err
		}
		if err := s.assertServiceBindingWithinActorAuthority(txCtx, capturedActorID, tenantID, bound); err != nil {
			return err
		}
		boundServiceID := boundServiceIDOf(bound)

		existingClient, err := s.clientRepo.FindByNameAndTenantID(txCtx, name, tenantID)
		if err != nil {
			return err
		}
		if existingClient != nil {
			return apperror.NewConflict("a client named " + name + " already exists")
		}

		clientID, err := generateUniqueClientIdentifier(txCtx, s.clientRepo)
		if err != nil {
			return err
		}
		// Only a confidential client gets a secret. A public client (spa, mobile)
		// cannot keep one — it ships in code the user can read — so issuing it
		// would be a false sense of security, and it would leave the client on the
		// column default of client_secret_basic instead of "none".
		var secretHashPtr *string
		if !IsPublicClientType(clientType) {
			rawSecret, err := generateClientIdentifier(64)
			if err != nil {
				return err
			}
			secretHash, err := hashClientSecret(txCtx, rawSecret)
			if err != nil {
				return err
			}
			secretHashPtr = &secretHash
			plaintextSecret = rawSecret
		}

		newClient := &Client{
			ServiceID:   boundServiceID,
			Name:        name,
			DisplayName: displayName,
			ClientType:  clientType,
			Domain:      ptr.PtrOrNil(strings.TrimSpace(domain)),
			Identifier:  &clientID,
			SecretHash:  secretHashPtr,
			Config:      config,

			TenantID: tenantID,
			Status:   status,
			// is_default is platform-owned, not tenant-admin input: it is set once by
			// the seeder on the bootstrap client, the table enforces one per tenant
			// (uq_clients_tenant_default), and Update/SetStatus/Delete all refuse a
			// default client. Letting a caller set it at create therefore minted a
			// client that could never be edited, deactivated or deleted again — the
			// same reason is_system is hard-coded below.
			IsDefault:         false,
			IsSystem:          false,
			AllowRegistration: &allowRegistration,
			// Passwordless email sign-in is opt-in: a new client starts with it
			// off and an operator turns it on deliberately.
			AllowMagicLink: &magicLinkDisabledByDefault,

			BackchannelLogoutURI:  backchannelLogoutURI,
			FrontchannelLogoutURI: frontchannelLogoutURI,
		}
		if backchannelLogoutSessionRequired != nil {
			newClient.BackchannelLogoutSessionRequired = *backchannelLogoutSessionRequired
		}
		if dPoPRequired != nil {
			newClient.DPoPRequired = *dPoPRequired
		}

		if brandingUUID != nil {
			brandingID, err := s.resolveBrandingID(txCtx, tenantID, *brandingUUID)
			if err != nil {
				return err
			}
			newClient.BrandingID = brandingID
		}

		// Mirror OAuth settings from config into the first-class columns the
		// authorization and token-issuance paths read at runtime.
		applyConfigToClientColumns(newClient, config)

		// A public client defaults to "none": the column default is
		// client_secret_basic, which is wrong for a client with no secret.
		if IsPublicClientType(newClient.ClientType) && newClient.TokenEndpointAuthMethod == "" {
			newClient.TokenEndpointAuthMethod = TokenAuthMethodNone
		}

		// secret_encrypted is reversible (AES under one app-wide key), so it is
		// recoverable plaintext at rest. Only client_secret_jwt needs it — that
		// method HMACs the assertion with the secret, so the server must hold the
		// plaintext (see clientSecretJWTSecrets). client_secret_basic/_post verify
		// against the bcrypt hash and never read it, so storing it for them was a
		// credential store with no consumer. It is written after
		// applyConfigToClientColumns because that is what resolves the auth method.
		if plaintextSecret != "" && newClient.TokenEndpointAuthMethod == TokenAuthMethodClientSecretJWT {
			secretEncrypted, err := encryptClientSecret(plaintextSecret, crypto.AtRestContext(crypto.PurposeClientSecret, newClient.TenantID))
			if err != nil {
				return err
			}
			newClient.SecretEncrypted = &secretEncrypted
		}

		if err := ValidateClientOAuthMatrix(
			newClient.ClientType,
			newClient.TokenEndpointAuthMethod,
			newClient.GrantTypes,
			newClient.AllowedScopes,
			newClient.SecretHash != nil,
			newClient.JWKS != nil || newClient.JWKSUri != nil,
		); err != nil {
			return err
		}

		_, err = s.clientRepo.CreateOrUpdate(txCtx, newClient)
		if err != nil {
			return err
		}
		if err := s.ensureClientIdentityProviderConnection(tx, newClient, identityProviderID, true, true, 0, capturedActorID); err != nil {
			return err
		}

		createdClient, err = s.clientRepo.FindByUUID(txCtx, newClient.ClientUUID, "Tenant", "Branding", "ConnectedProviders.IdentityProvider", "ClientURIs")
		if err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeClientCreated, 1, tenantID,
			).SetActor(capturedActorID).SetSubject(&createdClient.ClientUUID, "client")); emitErr != nil {
				return emitErr
			}
		}
		result = ToClientServiceDataResult(createdClient)
		s.record(txCtx, tenantID, "create", "client", result.ClientUUID, auditlog.Change{After: toClientResponseDTO(*result)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create client")
		return nil, err
	}

	identifier := ""
	if createdClient.Identifier != nil {
		identifier = *createdClient.Identifier
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(clientMutationDescription("Client created", createdClient.Name, actor)),
	})
	return &ClientCreateServiceResult{
		Client:           result,
		ClientIdentifier: identifier,
		PlaintextSecret:  plaintextSecret,
	}, nil
}

// clientMutationDescription names the acting service in the auth-event trail
// when there is no user to attribute the change to: with actor_user_id NULL the
// description is the only place the record answers "who did this".
func clientMutationDescription(verb string, clientName string, actor ClientActor) string {
	if actor.ServiceName != "" {
		return fmt.Sprintf("%s: %s (by service %s)", verb, clientName, actor.ServiceName)
	}
	return fmt.Sprintf("%s: %s", verb, clientName)
}

// resolveInitialIdentityProvider returns the provider a new client connects to:
// the requested one, else the tenant's active built-in provider.
func (s *clientService) resolveInitialIdentityProvider(ctx context.Context, tenantID int64, identityProviderUUID string) (int64, error) {
	identityProviderUUID = strings.TrimSpace(identityProviderUUID)
	if identityProviderUUID == "" {
		id, err := s.providers.BuiltInProviderID(ctx, tenantID)
		if err != nil {
			return 0, err
		}
		if id == 0 {
			return 0, apperror.NewNotFoundWithReason("system identity provider not found")
		}
		return id, nil
	}
	idpUUIDParsed, err := uuid.Parse(identityProviderUUID)
	if err != nil {
		return 0, apperror.NewValidation("invalid identity provider UUID")
	}
	// Another tenant's provider answers like a missing one: no existence oracle (TST-013).
	id, _, err := s.providers.ProviderInTenant(ctx, idpUUIDParsed, tenantID)
	if err != nil || id == 0 {
		return 0, apperror.OnMiss(err, apperror.NewNotFoundWithReason("identity provider not found"))
	}
	return id, nil
}

// ensureClientIdentityProviderConnection wires the client to its identity
// provider. actorUserID is nil when the creation was performed by a service
// principal: created_by/updated_by are nullable user FKs, so NULL is the honest
// value — pointing them at any user would fabricate an attribution.
func (s *clientService) ensureClientIdentityProviderConnection(tx *gorm.DB, client *Client, identityProviderID int64, isDefault bool, enabled bool, displayOrder int, actorUserID *int64) error {
	if client == nil || identityProviderID == 0 {
		return apperror.NewValidation("client and identity provider are required")
	}
	connection := &ClientIdentityProvider{
		TenantID:           client.TenantID,
		ClientID:           client.ClientID,
		IdentityProviderID: identityProviderID,
		IsDefault:          isDefault,
		Enabled:            &enabled,
		DisplayOrder:       displayOrder,
		CreatedBy:          actorUserID,
		UpdatedBy:          actorUserID,
	}
	var existing ClientIdentityProvider
	err := tx.
		Where("client_id = ? AND identity_provider_id = ? AND deleted_at IS NULL", client.ClientID, identityProviderID).
		First(&existing).Error
	if err == nil {
		existing.IsDefault = isDefault
		existing.Enabled = &enabled
		existing.DisplayOrder = displayOrder
		existing.UpdatedBy = actorUserID
		return tx.Save(&existing).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return tx.Create(connection).Error
}

// magicLinkDisabledByDefault backs the AllowMagicLink pointer on newly created
// clients. A pointer is required so an explicit false is distinguishable from
// "unset" (see the field comment on the model).
var magicLinkDisabledByDefault = false

func (s *clientService) Update(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, name string, displayName string, clientType string, domain string, config datatypes.JSON, status string, brandingUUID *uuid.UUID, allowRegistration *bool, allowMagicLink *bool, backchannelLogoutURI *string, frontchannelLogoutURI *string, backchannelLogoutSessionRequired *bool, dPoPRequired *bool, actor ClientActor, expectedUpdatedAt *time.Time, serviceUUID *string) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	// nil when the actor is a service principal — see Create.
	var capturedActorID *int64

	var result *ClientServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Get auth client
		Client, err := s.clientRepo.FindByUUIDAndTenantIDForUpdate(txCtx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("auth client not found"))
		}

		// Optimistic concurrency. An update replaces the whole client (config
		// included), so two operators editing the same client silently overwrote each
		// other and the loser's change vanished behind a 200. When the caller states
		// which version it loaded, a newer one is a conflict rather than a clobber.
		if err := assertClientUnchangedSince(Client, expectedUpdatedAt); err != nil {
			return err
		}

		// Resolve WHO is updating this client — see Create for the split. On the
		// service-actor path the client must stay a valid service credential:
		// the type must remain m2m, an explicit empty service_id (unbind) is
		// refused, and an omitted one is acceptable only because the client is
		// already bound. Without these rules a lone service token could turn the
		// credential it just minted into a user-facing login client or strip the
		// binding that scopes it. Enforced here as well as in the gRPC handler
		// (defense in depth), so a future transport cannot forget the rule.
		switch {
		case actor.UserUUID != nil:
			actorUser, err := s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
			}
			if err := validateActorTenant(txCtx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			if clientType != shared.ClientTypeM2M {
				return apperror.NewForbidden(
					"a service principal cannot change a client's type away from m2m")
			}
			if serviceUUID != nil && *serviceUUID == "" {
				return apperror.NewForbidden(
					"a service principal cannot unbind a client from its service")
			}
			if serviceUUID == nil && Client.ServiceID == nil {
				return apperror.NewForbidden(
					"a service principal may only update an m2m client bound to a service")
			}
		default:
			return apperror.NewForbidden("client update requires an acting principal")
		}

		// System clients back the console and the hosted login UI and are resolved
		// by name, so renaming, retyping or deactivating one breaks the tenant.
		// Guarded before is_default because auth-identity is is_system WITHOUT
		// being is_default, so the is_default check alone let it through.
		if Client.IsSystem {
			return apperror.NewValidation("system auth client cannot be updated")
		}
		if Client.IsDefault {
			return apperror.NewValidation("default auth client cannot be updated")
		}

		// Check if auth client already exist
		if Client.Name != name {
			existingClient, err := s.clientRepo.FindByNameAndTenantID(txCtx, name, tenantID)
			if err != nil {
				return err
			}
			if existingClient != nil && existingClient.ClientUUID != ClientUUID {
				return apperror.NewConflict("a client named " + name + " already exists")
			}
		}

		// Set values
		Client.Name = name
		Client.DisplayName = displayName
		Client.ClientType = clientType
		Client.Domain = ptr.PtrOrNil(strings.TrimSpace(domain))
		// A nil config means "unchanged". config JSONB is NOT NULL, so assigning nil
		// unconditionally would violate the column on any caller that omits it.
		if config != nil {
			Client.Config = config
		}
		Client.Status = status
		// is_default is deliberately NOT assigned here. It is platform-owned (set by
		// the seeder, one per tenant via uq_clients_tenant_default) and every mutating
		// path above refuses a client that carries it, so promoting one through this
		// endpoint would turn an ordinary client into one nobody can edit,
		// deactivate or delete again.
		// nil means "unchanged"; an explicit empty string unbinds. The client type
		// used for the check is the one the update is applying, so a client cannot be
		// converted away from m2m while keeping a service binding.
		if serviceUUID != nil {
			bound, bindErr := s.resolveServiceBinding(txCtx, tenantID, clientType, serviceUUID)
			if bindErr != nil {
				return bindErr
			}
			// Only a NEW binding is a grant; re-sending the current one is not.
			if bound != nil && (Client.ServiceID == nil || *Client.ServiceID != bound.ServiceID) {
				if err := s.assertServiceBindingWithinActorAuthority(txCtx, capturedActorID, tenantID, bound); err != nil {
					return err
				}
			}
			Client.ServiceID = boundServiceIDOf(bound)
		}
		if allowRegistration != nil {
			Client.AllowRegistration = allowRegistration
		}
		if allowMagicLink != nil {
			Client.AllowMagicLink = allowMagicLink
		}
		// A nil pointer means "unchanged"; an EMPTY string means "clear". Without the
		// empty-string case a logout URI could be set but never removed: JSON null
		// decodes to the same nil pointer as an omitted key, so the caller had no way
		// to express removal at all.
		Client.BackchannelLogoutURI = resolveOptionalString(Client.BackchannelLogoutURI, backchannelLogoutURI)
		Client.FrontchannelLogoutURI = resolveOptionalString(Client.FrontchannelLogoutURI, frontchannelLogoutURI)
		if backchannelLogoutSessionRequired != nil {
			Client.BackchannelLogoutSessionRequired = *backchannelLogoutSessionRequired
		}
		if dPoPRequired != nil {
			Client.DPoPRequired = *dPoPRequired
		}

		if brandingUUID == nil {
			Client.BrandingID = nil
		} else {
			brandingID, err := s.resolveBrandingID(txCtx, tenantID, *brandingUUID)
			if err != nil {
				return err
			}
			Client.BrandingID = brandingID
		}

		// Mirror OAuth settings from config into the first-class columns the
		// authorization and token-issuance paths read at runtime.
		previousAuthMethod := Client.TokenEndpointAuthMethod
		applyConfigToClientColumns(Client, config)

		if err := assertClientSecretJWTHasKeyMaterial(Client, previousAuthMethod); err != nil {
			return err
		}

		if err := ValidateClientOAuthMatrix(
			Client.ClientType,
			Client.TokenEndpointAuthMethod,
			Client.GrantTypes,
			Client.AllowedScopes,
			Client.SecretHash != nil,
			Client.JWKS != nil || Client.JWKSUri != nil,
		); err != nil {
			return err
		}

		// Update
		_, err = s.clientRepo.CreateOrUpdate(txCtx, Client)
		if err != nil {
			return err
		}

		updatedClient = Client

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeClientUpdated, 1, tenantID,
			).SetActor(capturedActorID).SetSubject(&updatedClient.ClientUUID, "client")); emitErr != nil {
				return emitErr
			}
		}
		result = ToClientServiceDataResult(updatedClient)
		s.record(txCtx, tenantID, "update", "client", ClientUUID, auditlog.Change{After: toClientResponseDTO(*result)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update client")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(clientMutationDescription("Client updated", updatedClient.Name, actor)),
	})
	return result, nil
}

func (s *clientService) SetLogo(ctx context.Context, clientUUID uuid.UUID, tenantID int64, logoURI string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.setLogo")
	defer span.End()
	span.SetAttributes(attribute.String("client.uuid", clientUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updated *Client
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		client, err := s.clientRepo.FindByUUIDAndTenantIDForUpdate(txCtx, clientUUID, tenantID)
		if err != nil || client == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("auth client not found"))
		}
		actor, err := s.actors.FindActor(txCtx, actorUserUUID)
		if err != nil || actor == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}
		if err := validateActorTenant(txCtx, actor, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		if client.IsSystem {
			return apperror.NewValidation("system auth client cannot be updated")
		}

		previous := client.LogoURI
		client.LogoURI = ptr.PtrOrNil(logoURI)
		if _, err := s.clientRepo.CreateOrUpdate(txCtx, client); err != nil {
			return err
		}
		updated = client

		if s.eventService != nil {
			if _, err := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeClientUpdated, 1, tenantID,
			).SetActor(&actor.UserID).SetSubject(&client.ClientUUID, "client").SetChangedFields("logo_uri")); err != nil {
				return err
			}
		}
		s.record(txCtx, tenantID, "set_logo", "client", clientUUID, auditlog.Change{
			Before: map[string]any{"logo_uri": previous}, After: map[string]any{"logo_uri": client.LogoURI},
		})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set client logo failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return ToClientServiceDataResult(updated), nil
}

func (s *clientService) SetStatusByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, status string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.setStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("client.status", status),
	)

	var updatedClient *Client
	var capturedActorID int64

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Get auth client
		Client, err := s.clientRepo.FindByUUIDAndTenantIDForUpdate(txCtx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("auth client not found"))
		}

		// Get actor user with tenant info
		actorUser, err := s.actors.FindActor(txCtx, actorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}

		// Validate tenant access permissions
		if err := validateActorTenant(txCtx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		// Check if default or system
		if Client.IsDefault {
			return apperror.NewValidation("default auth client cannot be updated")
		}
		if Client.IsSystem {
			return apperror.NewValidation("system auth client cannot be updated")
		}

		// Set values
		previousStatus := Client.Status
		Client.Status = status

		// Update
		_, err = s.clientRepo.CreateOrUpdate(txCtx, Client)
		if err != nil {
			return err
		}

		updatedClient = Client

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeClientStatusChanged, 1, tenantID,
			).SetActor(&capturedActorID).SetSubject(&updatedClient.ClientUUID, "client").
				SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}
		s.record(txCtx, tenantID, "set_status", "client", ClientUUID, auditlog.Change{
			Before: map[string]any{clientAuditKeyStatus: previousStatus}, After: map[string]any{clientAuditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update client status")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Client status set to %s: %s", status, updatedClient.Name)),
	})
	return ToClientServiceDataResult(updatedClient), nil
}

func (s *clientService) DeleteByUUID(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var deletedClient *Client
	var capturedActorID int64

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Get auth client
		Client, err := s.clientRepo.FindByUUIDAndTenantID(txCtx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("auth client not found"))
		}

		// Get actor user with tenant info
		actorUser, err := s.actors.FindActor(txCtx, actorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}

		// Validate tenant access permissions
		if err := validateActorTenant(txCtx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		// Deleting a system client is unrecoverable without a re-seed and takes the
		// tenant's console or login UI with it.
		if Client.IsSystem {
			return apperror.NewValidation("system auth client cannot be deleted")
		}
		if Client.IsDefault {
			return apperror.NewValidation("default auth client cannot be deleted")
		}

		if err := s.removeClientDependents(txCtx, tx, Client); err != nil {
			return err
		}

		// Delete
		if err := s.clientRepo.DeleteByUUID(txCtx, ClientUUID); err != nil {
			return err
		}

		deletedClient = Client

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeClientDeleted, 1, tenantID,
			).SetSubject(&Client.ClientUUID, "client")); emitErr != nil {
				return emitErr
			}
		}
		s.record(txCtx, tenantID, "delete", "client", ClientUUID, auditlog.Change{Before: map[string]any{"id": ClientUUID.String()}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete client")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Client deleted: %s", deletedClient.Name)),
	})
	return ToClientServiceDataResult(deletedClient), nil
}

// removeClientDependents clears everything that hangs off a client being deleted,
// in the delete's transaction.
func (s *clientService) removeClientDependents(txCtx context.Context, tx *gorm.DB, Client *Client) error {
	// Clear the client's children BEFORE deleting it.
	//
	// clients is soft-deleted, so the ON DELETE CASCADE on these tables never
	// fires. Without this, client_uris and client_identity_providers keep
	// deleted_at IS NULL, and client_apis / client_permissions / client_roles —
	// which have no deleted_at at all — become permanent orphans that still
	// resolve: the token path's ResolvePermissions would keep granting permissions for a deleted
	// client, and its APIs would keep listing.
	//
	// GORM picks the right semantics per model: soft delete where the model has
	// a DeletedAt field, hard delete where it does not.
	//
	// client_permissions has no client_id: it hangs off client_apis, so it is
	// cleared through them before they go (DAT-003).
	if err := tx.Where("client_api_id IN (?)",
		tx.Model(&ClientAPI{}).Select("client_api_id").Where("client_id = ?", Client.ClientID)).
		Delete(&ClientPermission{}).Error; err != nil {
		return err
	}
	for _, child := range []any{
		&ClientURI{},
		&ClientIdentityProvider{},
		&ClientAPI{},
		&ClientRole{},
	} {
		if err := tx.Where("client_id = ?", Client.ClientID).Delete(child).Error; err != nil {
			return err
		}
	}

	// The client's workload identity federations go with it (IAM-043): their FK
	// cascade never fires on a soft delete, and a surviving rule would stay
	// listed and active against a deleted identity.
	if s.federations != nil {
		if err := s.federations.DeleteByClientID(txCtx, Client.TenantID, Client.ClientID); err != nil {
			return err
		}
	}
	return nil
}

// Response builder - made public for use in other services
func ToClientServiceDataResult(Client *Client) *ClientServiceDataResult {
	if Client == nil {
		return nil
	}

	result := &ClientServiceDataResult{
		ClientUUID:                       Client.ClientUUID,
		Name:                             Client.Name,
		DisplayName:                      Client.DisplayName,
		ClientType:                       Client.ClientType,
		Domain:                           Client.Domain,
		Status:                           Client.Status,
		IsDefault:                        Client.IsDefault,
		IsSystem:                         Client.IsSystem,
		Identifier:                       Client.Identifier,
		ServiceUUID:                      serviceUUIDForClient(Client),
		TokenEndpointAuthMethod:          Client.TokenEndpointAuthMethod,
		GrantTypes:                       []string(Client.GrantTypes),
		ResponseTypes:                    []string(Client.ResponseTypes),
		AllowedScopes:                    []string(Client.AllowedScopes),
		RequireConsent:                   Client.RequireConsent,
		AccessTokenTTL:                   Client.AccessTokenTTL,
		RefreshTokenTTL:                  Client.RefreshTokenTTL,
		AllowRegistration:                boolValue(Client.AllowRegistration, true),
		AllowMagicLink:                   boolValue(Client.AllowMagicLink, false),
		BackchannelLogoutURI:             Client.BackchannelLogoutURI,
		FrontchannelLogoutURI:            Client.FrontchannelLogoutURI,
		BackchannelLogoutSessionRequired: Client.BackchannelLogoutSessionRequired,
		DPoPRequired:                     Client.DPoPRequired,
		RegisteredVia:                    Client.RegisteredVia,
		LogoURI:                          Client.LogoURI,
		PolicyURI:                        Client.PolicyURI,
		TOSURI:                           Client.TOSURI,
		RequirePKCE:                      Client.RequirePKCE,
		RequiredACR:                      Client.RequiredACR,
		SessionIdleTimeout:               Client.SessionIdleTimeout,
		SessionAbsoluteTimeout:           Client.SessionAbsoluteTimeout,
		CreatedAt:                        Client.CreatedAt,
		UpdatedAt:                        Client.UpdatedAt,
	}

	if Client.Branding != nil {
		result.BrandingUUID = &Client.Branding.BrandingUUID
	}

	if Client.ConnectedProviders != nil && len(*Client.ConnectedProviders) > 0 {
		connections := make([]ClientIdentityProviderServiceDataResult, 0, len(*Client.ConnectedProviders))
		for _, connection := range *Client.ConnectedProviders {
			if connection.IdentityProvider == nil {
				continue
			}
			idp := IdentityProviderServiceDataResult{
				IdentityProviderUUID: connection.IdentityProvider.IdentityProviderUUID,
				Name:                 connection.IdentityProvider.Name,
				DisplayName:          connection.IdentityProvider.DisplayName,
				Provider:             connection.IdentityProvider.Provider,
				ProviderType:         connection.IdentityProvider.ProviderType,
				Identifier:           connection.IdentityProvider.Identifier,
				Status:               connection.IdentityProvider.Status,
				IsDefault:            connection.IdentityProvider.IsDefault,
				IsSystem:             connection.IdentityProvider.IsSystem,
				CreatedAt:            connection.IdentityProvider.CreatedAt,
				UpdatedAt:            connection.IdentityProvider.UpdatedAt,
			}
			if connection.IsDefault && result.IdentityProvider == nil {
				legacy := idp
				result.IdentityProvider = &legacy
			}
			connections = append(connections, ClientIdentityProviderServiceDataResult{
				ClientIdentityProviderUUID: connection.ClientIdentityProviderUUID,
				IdentityProvider:           idp,
				IsDefault:                  connection.IsDefault,
				Enabled:                    boolValue(connection.Enabled, true),
				DisplayOrder:               connection.DisplayOrder,
				AllowTokenExchange:         connection.AllowTokenExchange,
				CreatedAt:                  connection.CreatedAt,
				UpdatedAt:                  connection.UpdatedAt,
			})
		}
		result.Connections = &connections
	}

	// Map URIs
	if Client.ClientURIs != nil && len(*Client.ClientURIs) > 0 {
		uris := make([]ClientURIServiceDataResult, len(*Client.ClientURIs))
		for i, u := range *Client.ClientURIs {
			uris[i] = ClientURIServiceDataResult{
				ClientURIUUID: u.ClientURIUUID,
				URI:           u.URI,
				Type:          u.Type,
				CreatedAt:     u.CreatedAt,
				UpdatedAt:     u.UpdatedAt,
			}
		}
		result.ClientURIs = &uris
	}

	return result
}

// TokenEndpointAuthMethod constants for the token_endpoint_auth_method column.

// requireActorTenantAccess resolves the acting user and asserts it holds an identity
// in the target tenant, returning the actor's id for audit stamping.
//
// The tenant on these mutations comes from the middleware, which made it the sole
// trust boundary; the actor check is the second one, and it is what makes an
// unattributed call (an empty actor UUID from the gRPC surface) fail rather than
// mutate a client's API and role grants anonymously.
//
// tx may be nil for a method that does not run in a transaction.
// assertClientUnchangedSince implements the optimistic-concurrency check for a
// client update.
//
// A nil expectation opts out, so service-to-service callers and the seeder are
// unaffected; the console always sends the updated_at it loaded. Timestamps are
// compared at microsecond precision because that is what Postgres stores — an
// RFC3339 round trip through JSON can carry more digits than the column does, and a
// naive equality check would then never match.
// resolveOptionalString applies the "nil = unchanged, empty = clear" convention
// used by the optional string columns on a client update.
func resolveOptionalString(current, incoming *string) *string {
	if incoming == nil {
		return current
	}
	if strings.TrimSpace(*incoming) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*incoming)
	return &trimmed
}

func assertClientUnchangedSince(client *Client, expectedUpdatedAt *time.Time) error {
	if expectedUpdatedAt == nil {
		return nil
	}
	stored := client.UpdatedAt.UTC().Truncate(time.Microsecond)
	expected := expectedUpdatedAt.UTC().Truncate(time.Microsecond)
	if stored.Equal(expected) {
		return nil
	}
	return apperror.NewConflict(
		"this client was modified by someone else after you loaded it; reload it and reapply your changes")
}

// ──────────────────────────────────────────────────────────────────────────────
// Client role assignment
// ──────────────────────────────────────────────────────────────────────────────

func (s *clientService) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return s.clientRepo.CountByStatus(ctx, tenantID, status)
}
