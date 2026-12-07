package setup

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	clientmodel "github.com/maintainerd/maintainerd-auth/internal/client"
	iammodel "github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// This file is the orchestrator-provisioning half of setup: everything an
// orchestrator (core) needs configured before the setup window closes for good.
//
// Every RPC here is get-or-create, never create-or-fail. Provisioning is driven
// by a machine over a network, so a lost response is routine; a Create* that
// answered a retry with a conflict would leave core unable to tell "I already
// did this" from "someone else took the name", and its only recovery would be to
// tear the instance down. Declarative Ensure* makes an interrupted provision
// resumable by replaying it, which is also why none of this needs a server-side
// replay ledger.

// DefaultControlPolicyName is the policy an orchestrator's service principal
// carries. Built during setup from an explicit request, not seeded.
const DefaultControlPolicyName = "auth-control"

// EnsureControlClientRequestDTO registers the machine client an orchestrator
// authenticates as after setup closes.
type EnsureControlClientRequestDTO struct {
	Name        string
	DisplayName string
	ServiceName string
	JWKS        string
	JWKSUri     string
	Audience    string
	// BoundCertThumbprint names the certificate to bind instead of the
	// caller's own (ECO-039). PeerCertThumbprint is the caller's verified
	// client certificate, filled by the transport, never by the request.
	BoundCertThumbprint string
	PeerCertThumbprint  string
}

type EnsureControlClientResponseDTO struct {
	ClientUUID              string
	ClientID                string
	TokenEndpointAuthMethod string
	ServiceUUID             string
	AlreadyExisted          bool
	BoundCertThumbprint     string
}

// EnsureControlClient creates (or returns) the orchestrator's machine client.
//
// Authentication is private_key_jwt (RFC 7523) and nothing else is offered. The
// caller registers a PUBLIC key; this service stores no credential for it, so a
// dump of this database yields nothing that can impersonate the orchestrator —
// unlike a client secret, which has to exist in plaintext at least once, travel
// over this RPC, and then live in the orchestrator's configuration forever.
//
// It is also what makes this call idempotent for free: with no
// returned-exactly-once secret, replaying the request returns the same client
// instead of stranding a live credential the caller never received.
func (s *setupService) EnsureControlClient(ctx context.Context, req EnsureControlClientRequestDTO) (*EnsureControlClientResponseDTO, error) {
	if err := s.ensureSetupOpen(ctx); err != nil {
		return nil, err
	}
	if err := s.requireProvisioningDeps(); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.NewValidation("control client name is required")
	}
	serviceName := strings.TrimSpace(req.ServiceName)
	if serviceName == "" {
		return nil, apperror.NewValidation("service_name is required: an unbound client authenticates but is then denied every permission-gated method, because its token names no principal for the control policy to attach to")
	}
	jwks := strings.TrimSpace(req.JWKS)
	jwksURI := strings.TrimSpace(req.JWKSUri)
	if jwks == "" && jwksURI == "" {
		// No key means no way to ever authenticate. Registering the client anyway
		// would produce a principal that looks provisioned and cannot be used, and
		// the orchestrator would only discover it after setup had closed.
		return nil, apperror.NewValidation("either jwks or jwks_uri is required: this client authenticates with private_key_jwt and is issued no secret")
	}
	if jwks != "" && !json.Valid([]byte(jwks)) {
		return nil, apperror.NewValidation("jwks is not valid JSON")
	}
	if jwks != "" && jwksURI != "" {
		// Two sources of truth for the verification key is one too many: they can
		// disagree, and which one wins decides who can authenticate.
		return nil, apperror.NewValidation("supply either jwks or jwks_uri, not both")
	}
	if jwksURI != "" && !strings.HasPrefix(strings.ToLower(jwksURI), "https://") {
		// The key set decides who may act as the orchestrator; fetched over plain
		// HTTP it is whatever the network says it is.
		return nil, apperror.NewValidation("jwks_uri must be https")
	}
	boundCert, err := controlClientCertBinding(req)
	if err != nil {
		return nil, err
	}

	sysTenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil {
		return nil, err
	}
	if sysTenant == nil {
		return nil, apperror.NewValidation("tenant must be created first")
	}

	var out EnsureControlClientResponseDTO
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// The service must already exist. Creating it here would let a client be
		// bound to a principal that carries no policy — authentication would work
		// and authorization would not, which is the harder failure to diagnose.
		boundSvc, err := s.serviceRepo.FindByNameAndTenantID(txCtx, serviceName, sysTenant.TenantID)
		if err != nil {
			return err
		}
		if boundSvc == nil {
			return apperror.NewValidation(fmt.Sprintf("service %q is not registered; call RegisterControlService first so the control policy exists to bind to", serviceName))
		}

		existing, err := s.clientRepo.FindByNameAndTenantID(txCtx, name, sysTenant.TenantID)
		if err != nil {
			return err
		}
		if existing != nil {
			out = EnsureControlClientResponseDTO{
				ClientUUID:              existing.ClientUUID.String(),
				ClientID:                derefStr(existing.Identifier),
				TokenEndpointAuthMethod: existing.TokenEndpointAuthMethod,
				ServiceUUID:             boundSvc.ServiceUUID.String(),
				AlreadyExisted:          true,
				// The binding is never rewritten here: bootstrap credentials must
				// not be a way to move core's control token to another certificate.
				BoundCertThumbprint: derefStr(existing.MTLSBoundCertThumbprint),
			}
			return nil
		}

		identifier, err := crypto.GenerateIdentifier(32)
		if err != nil {
			return apperror.NewInternal("generate control client identifier", err)
		}

		record := &clientmodel.Client{
			ClientUUID:  uuid.New(),
			TenantID:    sysTenant.TenantID,
			Name:        name,
			DisplayName: displayNameOr(req.DisplayName, name),
			ClientType:  shared.ClientTypeM2M,
			Identifier:  ptr.Ptr(identifier),
			// The binding that puts `svc` in this client's tokens; the interceptor
			// resolves the control policy by that claim.
			ServiceID: &boundSvc.ServiceID,
			// No SecretHash: private_key_jwt authenticates with a signature over a
			// key this service never holds.
			SecretHash:              nil,
			TokenEndpointAuthMethod: clientmodel.TokenAuthMethodPrivateKeyJWT,
			GrantTypes:              pq.StringArray{clientmodel.GrantTypeClientCredentials},
			Status:                  shared.StatusActive,
			IsSystem:                true,
			RequireConsent:          boolPtr(false),
			MTLSBoundCertThumbprint: ptr.PtrOrNil(boundCert),
			CreatedAt:               time.Now(),
			UpdatedAt:               time.Now(),
		}
		if jwks != "" {
			record.JWKS = datatypes.JSON([]byte(jwks))
		}
		if jwksURI != "" {
			record.JWKSUri = ptr.Ptr(jwksURI)
		}
		if aud := strings.TrimSpace(req.Audience); aud != "" {
			record.Config = datatypes.JSON([]byte(fmt.Sprintf(`{"audience":%q}`, aud)))
		}

		created, err := s.clientRepo.Create(txCtx, record)
		if err != nil {
			return err
		}
		out = EnsureControlClientResponseDTO{
			ClientUUID:              created.ClientUUID.String(),
			ClientID:                identifier,
			TokenEndpointAuthMethod: created.TokenEndpointAuthMethod,
			ServiceUUID:             boundSvc.ServiceUUID.String(),
			BoundCertThumbprint:     boundCert,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// controlClientCertBinding is the RFC 8705 thumbprint the control client's
// tokens are bound to (ECO-039): the one the request names, else the verified
// certificate the bootstrap call arrived with. The control plane forces mTLS,
// so only an in-process caller has no certificate; its client stays unbound.
func controlClientCertBinding(req EnsureControlClientRequestDTO) (string, error) {
	named := strings.TrimSpace(req.BoundCertThumbprint)
	if named == "" {
		return req.PeerCertThumbprint, nil
	}
	if raw, err := base64.RawURLEncoding.DecodeString(named); err != nil || len(raw) != sha256.Size {
		return "", apperror.NewValidation("bound_cert_thumbprint must be the base64url-encoded SHA-256 thumbprint of the certificate (43 characters)")
	}
	return named, nil
}

// EnsureResourceAPIPermissionDTO is one permission an orchestrator's API defines.
type EnsureResourceAPIPermissionDTO struct {
	Name        string
	Description string
}

type EnsureResourceAPIRequestDTO struct {
	ServiceName        string
	ServiceDisplayName string
	Name               string
	DisplayName        string
	Identifier         string
	Permissions        []EnsureResourceAPIPermissionDTO
}

type EnsureResourceAPIResponseDTO struct {
	ServiceUUID     string
	APIUUID         string
	Identifier      string
	PermissionNames []string
	AlreadyExisted  bool
}

// EnsureResourceAPI registers an API the orchestrator owns, plus the permissions
// it defines.
//
// The orchestrator is not only a caller of this service, it is also a resource
// server: its own operators are authorized by permissions that live here. Its
// API has to exist before a token can be minted with that audience, and its
// permissions have to exist before a role can carry them — which is why this
// runs inside the setup window rather than after it.
func (s *setupService) EnsureResourceAPI(ctx context.Context, req EnsureResourceAPIRequestDTO) (*EnsureResourceAPIResponseDTO, error) {
	if err := s.ensureSetupOpen(ctx); err != nil {
		return nil, err
	}
	if err := s.requireProvisioningDeps(); err != nil {
		return nil, err
	}
	serviceName := strings.TrimSpace(req.ServiceName)
	apiName := strings.TrimSpace(req.Name)
	identifier := strings.TrimSpace(req.Identifier)
	if serviceName == "" || apiName == "" || identifier == "" {
		return nil, apperror.NewValidation("service_name, name and identifier are required")
	}
	for _, p := range req.Permissions {
		if name := strings.TrimSpace(p.Name); iammodel.ReservedPermissionName(name) {
			return nil, apperror.NewValidation(fmt.Sprintf("permission %q uses a namespace reserved for the auth API", name))
		}
	}

	sysTenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil {
		return nil, err
	}
	if sysTenant == nil {
		return nil, apperror.NewValidation("tenant must be created first")
	}

	var out EnsureResourceAPIResponseDTO
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		service, err := s.serviceRepo.FindByNameAndTenantID(txCtx, serviceName, sysTenant.TenantID)
		if err != nil {
			return err
		}
		if service == nil {
			service, err = s.serviceRepo.Create(txCtx, &iammodel.Service{
				ServiceUUID: uuid.New(),
				TenantID:    sysTenant.TenantID,
				Name:        serviceName,
				DisplayName: displayNameOr(req.ServiceDisplayName, serviceName),
				Version:     "v1",
				Status:      shared.StatusActive,
				IsSystem:    true,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			})
			if err != nil {
				return err
			}
		}
		out.ServiceUUID = service.ServiceUUID.String()

		api, err := s.apiRepo.FindByIdentifier(txCtx, identifier)
		if err != nil {
			return err
		}
		if api != nil {
			// Service ids are global, so this also refuses another tenant's API.
			if api.ServiceID != service.ServiceID {
				// The identifier is the audience in issued tokens. Letting a second
				// service claim one already in use would mint tokens accepted by an
				// API the caller did not mean to reach.
				return apperror.NewConflict(fmt.Sprintf("api identifier %q is already registered to another service", identifier))
			}
			out.AlreadyExisted = true
		} else {
			api, err = s.apiRepo.Create(txCtx, &iammodel.API{
				APIUUID:     uuid.New(),
				TenantID:    sysTenant.TenantID,
				ServiceID:   service.ServiceID,
				Name:        apiName,
				DisplayName: displayNameOr(req.DisplayName, apiName),
				Identifier:  identifier,
				Status:      shared.StatusActive,
				IsSystem:    true,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			})
			if err != nil {
				return err
			}
		}
		out.APIUUID = api.APIUUID.String()
		out.Identifier = identifier

		for _, p := range req.Permissions {
			permName := strings.TrimSpace(p.Name)
			if permName == "" {
				continue
			}
			// Within the service being provisioned: names are unique per service
			// (IAM-003), so another service's same name is not a conflict.
			existing, err := s.permissionRepo.FindByNameAndServiceID(txCtx, permName, sysTenant.TenantID, service.ServiceID)
			if err != nil {
				return err
			}
			if existing == nil {
				if _, err := s.permissionRepo.Create(txCtx, &iammodel.Permission{
					PermissionUUID: uuid.New(),
					TenantID:       sysTenant.TenantID,
					APIID:          api.APIID,
					Name:           permName,
					Description:    p.Description,
					Status:         shared.StatusActive,
					IsSystem:       true,
					CreatedAt:      time.Now(),
					UpdatedAt:      time.Now(),
				}); err != nil {
					return err
				}
			} else if existing.APIID != api.APIID {
				return apperror.NewConflict(fmt.Sprintf("permission %q already belongs to a different api", permName))
			}
			out.PermissionNames = append(out.PermissionNames, permName)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

type EnsureRoleRequestDTO struct {
	Name             string
	Description      string
	PermissionNames  []string
	AssignToUserUUID string
}

type EnsureRoleResponseDTO struct {
	RoleUUID        string
	Name            string
	PermissionNames []string
	Assigned        bool
	AlreadyExisted  bool
}

// EnsureRole creates a role carrying the given permissions and optionally grants
// it to a user — how an orchestrator gives its first administrator access to
// itself.
//
// The permissions must already exist: they are looked up, never created. A role
// that silently invented its own permissions would let this one call define both
// the grant and the thing being granted, so a typo would produce a role whose
// permission no guard ever checks — access that looks configured and is not.
func (s *setupService) EnsureRole(ctx context.Context, req EnsureRoleRequestDTO) (*EnsureRoleResponseDTO, error) {
	if err := s.ensureSetupOpen(ctx); err != nil {
		return nil, err
	}
	if err := s.requireProvisioningDeps(); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.NewValidation("role name is required")
	}

	sysTenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil {
		return nil, err
	}
	if sysTenant == nil {
		return nil, apperror.NewValidation("tenant must be created first")
	}

	var out EnsureRoleResponseDTO
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		role, err := s.roleRepo.FindByNameAndTenantID(txCtx, name, sysTenant.TenantID)
		if err != nil {
			return err
		}
		if role != nil {
			out.AlreadyExisted = true
		} else {
			role, err = s.roleRepo.Create(txCtx, newSetupRole(sysTenant.TenantID, name, req.Description))
			if err != nil {
				return err
			}
		}
		out.RoleUUID = role.RoleUUID.String()
		out.Name = role.Name

		for _, permName := range req.PermissionNames {
			permName = strings.TrimSpace(permName)
			if permName == "" {
				continue
			}
			permission, err := s.permissionRepo.FindByName(txCtx, permName, sysTenant.TenantID)
			if err != nil {
				return err
			}
			if permission == nil {
				return apperror.NewValidation(fmt.Sprintf("permission %q does not exist; register it with EnsureResourceAPI first", permName))
			}
			existing, err := s.rolePermissionRepo.FindByRoleAndPermission(txCtx, role.RoleID, permission.PermissionID)
			if err != nil {
				return err
			}
			if existing == nil {
				if _, err := s.rolePermissionRepo.Assign(txCtx, &iammodel.RolePermission{
					RolePermissionUUID: uuid.New(),
					RoleID:             role.RoleID,
					PermissionID:       permission.PermissionID,
					CreatedAt:          time.Now(),
				}); err != nil {
					return err
				}
			}
			out.PermissionNames = append(out.PermissionNames, permName)
		}

		if raw := strings.TrimSpace(req.AssignToUserUUID); raw != "" {
			userUUID, err := uuid.Parse(raw)
			if err != nil {
				return apperror.NewValidation("assign_to_user_uuid is not a valid UUID")
			}
			target, err := s.userRepo.FindByUUID(txCtx, userUUID)
			if err != nil {
				return err
			}
			if target == nil {
				return apperror.NewNotFoundWithReason("user to assign the role to was not found")
			}
			if target.TenantID != sysTenant.TenantID {
				// Setup provisions THIS instance's system tenant. Reaching across a
				// tenant boundary here would grant a role to someone the orchestrator
				// does not administer.
				return apperror.NewForbidden("the user to assign the role to does not belong to the system tenant")
			}
			link, err := s.userRoleRepo.FindByUserIDAndRoleID(txCtx, target.UserID, role.RoleID)
			if err != nil {
				return err
			}
			if link == nil {
				if _, err := s.userRoleRepo.Create(txCtx, &UserRole{
					UserRoleUUID: uuid.New(),
					UserID:       target.UserID,
					RoleID:       role.RoleID,
					CreatedAt:    time.Now(),
				}); err != nil {
					return err
				}
			}
			out.Assigned = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func newSetupRole(tenantID int64, name, description string) *iammodel.Role {
	now := time.Now()
	return &iammodel.Role{
		RoleUUID:    uuid.New(),
		TenantID:    tenantID,
		Name:        name,
		Description: description,
		Status:      shared.StatusActive,
		IsSystem:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

type EnsureConsoleClientRequestDTO struct {
	Name                   string
	DisplayName            string
	Domain                 string
	RedirectURIs           []string
	PostLogoutRedirectURIs []string
	// APIIdentifiers are the registered APIs this console may request a token for
	// (apis.identifier). Without the client_apis link they produce, the token
	// endpoint refuses the audience as invalid_target — see
	// oauth.VerifyClientAudience — so the console signs in and still cannot call
	// anything.
	APIIdentifiers []string
}

type EnsureConsoleClientResponseDTO struct {
	ClientUUID             string
	ClientID               string
	RedirectURIs           []string
	PostLogoutRedirectURIs []string
	AlreadyExisted         bool
}

// EnsureConsoleClient registers the browser application an orchestrator's
// operators sign in to.
//
// It is a PUBLIC client: authorization_code with PKCE (S256) and no credential.
// A single-page app cannot keep a secret — issuing one would ship it in the
// bundle to every visitor and produce a client that is confidential in the
// database and public in reality.
func (s *setupService) EnsureConsoleClient(ctx context.Context, req EnsureConsoleClientRequestDTO) (*EnsureConsoleClientResponseDTO, error) {
	if err := s.ensureSetupOpen(ctx); err != nil {
		return nil, err
	}
	if err := s.requireProvisioningDeps(); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperror.NewValidation("console client name is required")
	}
	if len(name) < 3 || len(name) > 50 {
		return nil, apperror.NewValidation("console client name must be 3 to 50 characters")
	}
	// The converge path below clears is_system and adds the caller's URIs on a
	// same-name row; on a seeded name that would capture and demote auth's own
	// management console (TEN-016).
	if strings.EqualFold(name, shared.SystemClientNameAuthConsole) || strings.EqualFold(name, shared.SystemClientNameAuthIdentity) {
		return nil, apperror.NewValidation("console client name '" + name + "' is reserved")
	}
	redirects, err := validateHTTPSURIs(req.RedirectURIs, "redirect_uris")
	if err != nil {
		return nil, err
	}
	if len(redirects) == 0 {
		return nil, apperror.NewValidation("at least one redirect_uri is required")
	}
	logouts, err := validateHTTPSURIs(req.PostLogoutRedirectURIs, "post_logout_redirect_uris")
	if err != nil {
		return nil, err
	}

	sysTenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil {
		return nil, err
	}
	if sysTenant == nil {
		return nil, apperror.NewValidation("tenant must be created first")
	}

	var out EnsureConsoleClientResponseDTO
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		record, err := s.clientRepo.FindByNameAndTenantID(txCtx, name, sysTenant.TenantID)
		if err != nil {
			return err
		}
		if record != nil {
			out.AlreadyExisted = true
			// ENSURE MEANS CONVERGE, not "skip if present". A row left over from a
			// version of this RPC that marked the client is_system is a client the
			// public auth surface refuses as a client_id — so returning it unchanged
			// hands the caller a client id that cannot log anyone in, and reports
			// success. Clearing the flag is safe: is_system is not operator-editable
			// (the management API refuses updating a system client), so there is no
			// operator intent here to overwrite.
			if record.IsSystem {
				record.IsSystem = false
				if err := tx.Model(&clientmodel.Client{}).
					Where("client_id = ?", record.ClientID).
					Update("is_system", false).Error; err != nil {
					return err
				}
			}
		} else {
			// A console client id is public. Make setup-created console clients
			// addressable by a stable id so the service that owns the console can
			// publish it in runtime config without hand-copying a random value out of
			// Auth after first boot.
			identifier := consoleClientIdentifier(name)
			record, err = s.clientRepo.Create(txCtx,
				newConsoleClientRecord(sysTenant.TenantID, name, req.DisplayName, req.Domain, identifier),
			)
			if err != nil {
				return err
			}
		}

		// Connect the client to the tenant's identity provider.
		//
		// REQUIRED, not decoration. Identities are keyed on the PROVIDER: the login
		// page reads its options from client_identity_providers (no row → no password
		// form and no provider buttons, so nothing to sign in WITH), and resolving a
		// user's `sub` for a client goes through the same link. Every other
		// registration path does this — the seeder calls seedClientIdentityProvider
		// and the management API calls ensureClientIdentityProviderConnection — and
		// this RPC was the one that did not, so a console registered through it
		// reached a login page with no way to log in.
		if err := ensureConsoleIdentityProviderLink(tx, sysTenant.TenantID, record.ClientID); err != nil {
			return err
		}

		// Grant the APIs this console may request a token for. Without it the whole
		// authorization-code flow completes and the EXCHANGE fails: the token
		// endpoint only stamps an `aud` the client is linked to through client_apis
		// (oauth.VerifyClientAudience), so an unlinked audience is invalid_target.
		if err := ensureConsoleAPIGrants(tx, sysTenant.TenantID, record.ClientID, req.APIIdentifiers); err != nil {
			return err
		}
		out.ClientUUID = record.ClientUUID.String()
		out.ClientID = derefStr(record.Identifier)

		// The browser origins this console calls the API from, registered as
		// cors_origin_uri.
		//
		// WITHOUT THEM THE TOKEN EXCHANGE IS BLOCKED BY THE BROWSER, and it never
		// reaches this service at all. A single-page app on its own host does a
		// CROSS-ORIGIN POST to the token endpoint; CORSMiddleware emits
		// Access-Control-Allow-Origin only for an allow-listed origin, and one of the
		// three sources it draws from is exactly this — a cors_origin_uri an operator
		// registers against the client. Absent it, the response carries no ACAO, the
		// browser discards it, and the console reports "could not complete sign-in"
		// with nothing in this service's request log, because no request was ever
		// sent. That is the least debuggable failure in the whole flow.
		//
		// Derived from the redirect URIs rather than taken as a parameter: a redirect
		// URI is where this service sends the authorization code, so its origin is by
		// definition the origin the app runs on and will exchange from. Asking the
		// caller for the same fact twice invites the two to disagree.
		corsOrigins := originsOf(redirects)

		for _, spec := range []struct {
			uris    []string
			uriType string
			into    *[]string
		}{
			{redirects, shared.ClientURITypeRedirect, &out.RedirectURIs},
			{logouts, shared.ClientURITypeLogout, &out.PostLogoutRedirectURIs},
			// into is nil: the response reports the URIs the caller supplied, and
			// these are derived rather than supplied.
			{corsOrigins, shared.ClientURITypeCORSOrigin, nil},
		} {
			for _, uri := range spec.uris {
				existing, err := s.clientURIRepo.FindByURIAndType(txCtx, uri, spec.uriType, record.ClientID, sysTenant.TenantID)
				if err != nil {
					return err
				}
				if existing == nil {
					if _, err := s.clientURIRepo.Create(txCtx, &clientmodel.ClientURI{
						ClientURIUUID: uuid.New(),
						TenantID:      sysTenant.TenantID,
						ClientID:      record.ClientID,
						URI:           uri,
						Type:          spec.uriType,
						CreatedAt:     time.Now(),
						UpdatedAt:     time.Now(),
					}); err != nil {
						return err
					}
				}
				if spec.into != nil {
					*spec.into = append(*spec.into, uri)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// originsOf reduces URLs to their distinct scheme://host[:port] origins, which is
// the form an Origin header takes and therefore the form a cors_origin_uri must be
// stored in. Order is preserved so the result is stable across runs; anything
// unparseable is skipped rather than stored as a value no Origin can ever equal.
func originsOf(uris []string) []string {
	seen := make(map[string]bool, len(uris))
	out := make([]string, 0, len(uris))
	for _, raw := range uris {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Scheme == "" || u.Host == "" {
			continue
		}
		origin := u.Scheme + "://" + u.Host
		if seen[origin] {
			continue
		}
		seen[origin] = true
		out = append(out, origin)
	}
	return out
}

func consoleClientIdentifier(name string) string {
	return strings.TrimSpace(name)
}

// newConsoleClientRecord builds the client row this RPC registers: an ORDINARY
// public browser client, indistinguishable from one an operator would create in
// the console for any third-party app.
//
// IT IS DELIBERATELY NOT is_system, and that is the whole point.
//
// This service is a UNIVERSAL authorization server. It authenticates whoever
// presents a registered client_id and does not know or care which application is
// asking — a caller's console is not special. `is_system` means something much
// narrower: a client THIS service seeded for its OWN surfaces (auth-console,
// auth-identity), which the public auth surface deliberately refuses as a
// client_id because those are internal.
//
// Marking a caller's console is_system claimed both meanings at once. The client
// was then refused at /oauth/authorize and /login ("Invalid or inactive client
// configuration") despite a perfectly valid row, and the only way to make it work
// would have been to teach this server to recognise other people's applications —
// exactly the special-casing it must not have.
//
// Extracted from the transaction so the shape is assertable without a database:
// every field here is one the login and authorize paths read.
func newConsoleClientRecord(tenantID int64, name, displayName, domain, identifier string) *clientmodel.Client {
	return &clientmodel.Client{
		ClientUUID:  uuid.New(),
		TenantID:    tenantID,
		Name:        name,
		DisplayName: displayNameOr(displayName, name),
		ClientType:  shared.ClientTypeSPA,
		Domain:      ptr.Ptr(strings.TrimSpace(domain)),
		Identifier:  ptr.Ptr(identifier),
		// No secret: a single-page app cannot keep one, so issuing it would ship a
		// credential in the bundle to every visitor and produce a client that is
		// confidential in the database and public in reality.
		SecretHash: nil,
		Config: datatypes.JSON([]byte(`{
			"grant_types": ["authorization_code", "refresh_token"],
			"response_type": "code",
			"pkce": true
		}`)),
		TokenEndpointAuthMethod: clientmodel.TokenAuthMethodNone,
		GrantTypes:              pq.StringArray{clientmodel.GrantTypeAuthorizationCode, clientmodel.GrantTypeRefreshToken},
		ResponseTypes:           pq.StringArray{clientmodel.ResponseTypeCode},
		Status:                  shared.StatusActive,
		IsSystem:                false,
		RequireConsent:          boolPtr(false),
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
	}
}

// ensureConsoleAPIGrants links a console client to the registered APIs it may
// request a token for, idempotently.
//
// Each identifier must resolve to an ACTIVE api in the SAME tenant. An unknown or
// inactive one is a validation error rather than a skip: the caller asked for a
// grant, and silently returning success would hand back a console that signs in
// and then fails at the token exchange with `invalid_target` — the failure this
// grant exists to prevent, now moved somewhere much harder to diagnose.
//
// An empty list is a no-op, not an error. A console that only calls endpoints
// requiring no audience needs no grant.
//
// Grants are only ADDED. A link an operator created by hand is left alone, and
// nothing is revoked here — this call is a convenience for first-run provisioning,
// not the authority on what a client may reach.
func ensureConsoleAPIGrants(tx *gorm.DB, tenantID, clientID int64, identifiers []string) error {
	for _, raw := range identifiers {
		identifier := strings.TrimSpace(raw)
		if identifier == "" {
			continue
		}

		var api iammodel.API
		err := tx.
			Where("tenant_id = ? AND identifier = ? AND status = ? AND deleted_at IS NULL",
				tenantID, identifier, shared.StatusActive).
			First(&api).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.NewValidation(fmt.Sprintf(
				"cannot grant the console access to %q: no active API is registered with that identifier", identifier))
		}
		if err != nil {
			return err
		}

		var existing clientmodel.ClientAPI
		err = tx.
			Where("client_id = ? AND api_id = ?", clientID, api.APIID).
			First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		if err := tx.Create(&clientmodel.ClientAPI{
			ClientAPIUUID: uuid.New(),
			ClientID:      clientID,
			APIID:         api.APIID,
			CreatedAt:     time.Now(),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// ensureConsoleIdentityProviderLink connects a registered console client to the
// tenant's identity provider, idempotently.
//
// It picks the tenant's DEFAULT provider, falling back to its system provider —
// the same provider the seeded clients are wired to, which is the one holding the
// username/password form a console operator signs in with. A tenant with no
// provider at all is a validation error rather than a silent success: returning OK
// here would hand back a client that can start an authorization request and then
// present the operator an empty login page.
//
// Not is_default on the connection: that flag marks the provider a client prefers
// among several, and it is uniquely indexed per client. A console has exactly one
// provider, so leaving it false keeps this call safe to re-run and safe to run
// after an operator has connected additional providers by hand.
func ensureConsoleIdentityProviderLink(tx *gorm.DB, tenantID, clientID int64) error {
	var provider clientmodel.IdentityProvider
	err := tx.
		Where("tenant_id = ? AND status = ? AND deleted_at IS NULL", tenantID, shared.StatusActive).
		Order("is_default DESC, is_system DESC, identity_provider_id ASC").
		First(&provider).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NewValidation("tenant has no active identity provider to connect the console client to")
	}
	if err != nil {
		return err
	}

	var existing clientmodel.ClientIdentityProvider
	err = tx.
		Where("client_id = ? AND identity_provider_id = ? AND deleted_at IS NULL", clientID, provider.IdentityProviderID).
		First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	enabled := true
	return tx.Create(&clientmodel.ClientIdentityProvider{
		ClientIdentityProviderUUID: uuid.New(),
		TenantID:                   tenantID,
		ClientID:                   clientID,
		IdentityProviderID:         provider.IdentityProviderID,
		Enabled:                    &enabled,
		IsDefault:                  false,
		DisplayOrder:               0,
		CreatedAt:                  time.Now(),
		UpdatedAt:                  time.Now(),
	}).Error
}

// validateHTTPSURIs rejects a redirect target that is not an absolute https URL.
//
// A redirect URI is where this service sends an authorization code, so a
// relative or non-https value is an open redirect with a credential attached.
// http://localhost (and loopback IPs) is allowed because a local development
// client has no other option and the loopback interface is not on the network.
//
// It is the management API's registration rule for a browser client, applied to
// the parsed host — never a string prefix, which let
// http://localhost.attacker.example through as "loopback" (TEN-026) — plus a
// wildcard ban.
func validateHTTPSURIs(uris []string, field string) ([]string, error) {
	out := make([]string, 0, len(uris))
	for _, raw := range uris {
		uri := strings.TrimSpace(raw)
		if uri == "" {
			continue
		}
		if strings.Contains(uri, "*") {
			// A wildcard redirect matches hosts the operator never enumerated, which
			// is how authorization codes end up delivered to an attacker's origin.
			return nil, apperror.NewValidation(fmt.Sprintf("%s must not contain wildcards: %q", field, uri))
		}
		if err := clientmodel.ValidateRegisteredRedirectURI(shared.ClientTypeSPA, uri); err != nil {
			return nil, apperror.NewValidation(fmt.Sprintf("%s: %v: %q", field, err, uri))
		}
		out = append(out, uri)
	}
	return out, nil
}

func displayNameOr(displayName string, fallback string) string {
	if d := strings.TrimSpace(displayName); d != "" {
		return d
	}
	return fallback
}

// requireProvisioningDeps fails closed when the orchestrator-provisioning repos
// were not wired, rather than half-completing a provision.
func (s *setupService) requireProvisioningDeps() error {
	if s.db == nil || s.serviceRepo == nil || s.apiRepo == nil || s.permissionRepo == nil ||
		s.rolePermissionRepo == nil || s.clientURIRepo == nil {
		return apperror.NewInternal("orchestrator provisioning dependencies are not configured", nil)
	}
	return nil
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func boolPtr(v bool) *bool { return &v }

// ensureControlPolicy creates or returns the orchestrator control policy for
// this tenant (IAM-028). The document comes from, in order: the caller's
// statements; the caller's legacy action list, granted on "*" as it always was;
// or the MRN-scoped default for the root tenant rootSlug.
//
// An existing policy is returned UNCHANGED rather than widened to match the
// request. Setup is reachable with only the bootstrap credential, so letting a
// later call rewrite the policy would make "re-run registration" a way to
// escalate an already-registered principal without going through the reviewed
// policy-management path.
func (s *setupService) ensureControlPolicy(ctx context.Context, repo PolicyRepository, tenantID int64, rootSlug string, req RegisterControlServiceRequestDTO) (*Policy, error) {
	name := strings.TrimSpace(req.PolicyName)
	if name == "" {
		name = DefaultControlPolicyName
	}
	existing, err := repo.FindByNameAndVersion(ctx, name, "v1", tenantID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	document, err := controlPolicyDocument(rootSlug, req)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return nil, apperror.NewInternal("encode control policy document", err)
	}

	return repo.Create(ctx, &Policy{
		PolicyUUID:  uuid.New(),
		TenantID:    tenantID,
		Name:        name,
		Description: ptr.Ptr("Service-to-service control policy for orchestrator-managed auth administration."),
		Document:    datatypes.JSON(raw),
		Version:     "v1",
		Status:      shared.StatusActive,
		IsSystem:    true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	})
}

// controlPolicyDocument builds the control policy a registration asks for.
func controlPolicyDocument(rootSlug string, req RegisterControlServiceRequestDTO) (iammodel.PolicyDocument, error) {
	if len(req.Statements) > 0 {
		if len(req.AllowedActions) > 0 {
			// Ignoring one of two grants the caller sent would leave it believing
			// it holds the other.
			return iammodel.PolicyDocument{}, apperror.NewValidation("send statements or allowed_actions, not both")
		}
		return controlStatementsDocument(req.Statements)
	}
	if actions := normalizeControlActions(req.AllowedActions); len(actions) > 0 {
		// Compatibility: an explicit action list keeps its "*" resource, so an
		// orchestrator registered before IAM-028 gets the grant it asked for.
		return iammodel.PolicyDocument{
			Version:   "v1",
			Statement: []iammodel.PolicyStatement{{Effect: "allow", Action: actions, Resource: []string{"*"}}},
		}, nil
	}
	doc := seeder.DefaultControlPolicy(rootSlug)
	// A root name that is not an MRN segment would store a policy the PDP
	// refuses on every decision; fail the registration instead.
	if err := doc.Validate(); err != nil {
		return iammodel.PolicyDocument{}, apperror.NewInternal("build the default control policy", err)
	}
	return doc, nil
}

// controlStatementsDocument validates caller-supplied control statements like
// any policy document, then holds allows to MRN resources in the auth service:
// "*" or a flat resource would bring back the unscoped grant IAM-028 removed.
// Denies may name any resource. Each allow also names ControlRPCSurface, the
// resource the interceptor's coarse check asks about.
func controlStatementsDocument(statements []iammodel.PolicyStatement) (iammodel.PolicyDocument, error) {
	doc := iammodel.PolicyDocument{Version: "v1", Statement: make([]iammodel.PolicyStatement, 0, len(statements))}
	hasAllow := false
	for i, st := range statements {
		st.Effect = strings.ToLower(strings.TrimSpace(st.Effect))
		if err := st.Validate(); err != nil {
			return iammodel.PolicyDocument{}, apperror.NewValidation(fmt.Sprintf("statements[%d]: %v", i, err))
		}
		if st.Effect == shared.PolicyEffectAllow {
			if err := validateControlAllow(i, st); err != nil {
				return iammodel.PolicyDocument{}, err
			}
			hasAllow = true
			st.Resource = append(append([]string(nil), st.Resource...), seeder.ControlRPCSurface)
		}
		doc.Statement = append(doc.Statement, st)
	}
	if !hasAllow {
		return iammodel.PolicyDocument{}, apperror.NewValidation("statements must contain at least one allow")
	}
	if err := doc.Validate(); err != nil {
		return iammodel.PolicyDocument{}, apperror.NewValidation(err.Error())
	}
	return doc, nil
}

// validateControlAllow refuses an allow that is not scoped: a universal action,
// or a resource that is not an MRN pattern of the auth service.
func validateControlAllow(i int, st iammodel.PolicyStatement) error {
	for _, a := range st.Action {
		if iammodel.IsUniversalPattern(a) {
			return apperror.NewValidation(fmt.Sprintf("statements[%d]: an allow may not grant every action (%q)", i, a))
		}
	}
	for _, r := range st.Resource {
		p, err := mrn.ParsePattern(strings.TrimSpace(r))
		if err != nil || p.Service != "auth" {
			return apperror.NewValidation(fmt.Sprintf("statements[%d]: an allow resource must be an mrn:auth: pattern, got %q", i, r))
		}
	}
	return nil
}

// normalizeControlActions trims and de-duplicates the requested actions. Empty
// means the caller asked for none, and gets the default policy.
//
// A bare "*" is refused. An orchestrator asking for every action on every
// resource is asking for a grant that cannot be reviewed and that silently
// absorbs every permission family added later — exactly the failure the seeded
// policy had.
func normalizeControlActions(requested []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(requested))
	for _, a := range requested {
		a = strings.TrimSpace(a)
		if a == "" || iammodel.IsUniversalPattern(a) {
			continue
		}
		if _, dup := seen[a]; dup {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	return out
}
