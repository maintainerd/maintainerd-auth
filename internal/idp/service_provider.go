package idp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type IdentityProviderServiceDataResult struct {
	IdentityProviderUUID uuid.UUID
	Name                 string
	DisplayName          string
	Provider             string
	ProviderType         string
	Identifier           string
	Issuer               string
	ProviderClientID     string
	AllowJITProvisioning bool
	AllowRegistration    bool
	AllowTokenFederation bool
	AllowTokenExchange   bool
	AllowedAudiences     []string
	EmailDomains         []string
	Config               *datatypes.JSON
	Tenant               *TenantServiceDataResult
	Status               string
	IsDefault            bool
	IsSystem             bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// IdentityProviderCreateInput carries every create-time input. issuer, provider_client_id,
// provider_client_secret, allow_jit_provisioning, allow_token_federation, allowed_audiences
// and email_domains are promoted out of the config JSONB blob and threaded here as
// first-class fields.
type IdentityProviderCreateInput struct {
	Name                 string
	DisplayName          string
	Provider             string
	ProviderType         string
	Issuer               string
	ProviderClientID     string
	ProviderClientSecret string
	AllowJITProvisioning bool
	AllowRegistration    bool
	AllowTokenFederation bool
	AllowTokenExchange   bool
	AllowedAudiences     []string
	EmailDomains         []string
	Config               datatypes.JSON
	Status               string
	TenantUUID           string
	TenantID             int64
	ActorUserUUID        uuid.UUID
}

// IdentityProviderUpdateInput carries every update-time input. ProviderClientSecret obeys
// the write-only contract: blank or the redaction sentinel preserves the stored
// secret.
type IdentityProviderUpdateInput struct {
	IdpUUID              uuid.UUID
	Name                 string
	DisplayName          string
	Provider             string
	ProviderType         string
	Issuer               string
	ProviderClientID     string
	ProviderClientSecret string
	AllowJITProvisioning bool
	AllowRegistration    bool
	AllowTokenFederation bool
	AllowTokenExchange   bool
	AllowedAudiences     []string
	EmailDomains         []string
	Config               datatypes.JSON
	Status               string
	TenantID             int64
	ActorUserUUID        uuid.UUID
}

type IdentityProviderServiceGetFilter struct {
	Search       *string
	Name         *string
	DisplayName  *string
	Provider     []string
	ProviderType *string
	Identifier   *string
	TenantID     int64
	Status       []string
	IsDefault    *bool
	IsSystem     *bool
	Page         int
	Limit        int
	SortBy       string
	SortOrder    string
}

type IdentityProviderServiceGetResult struct {
	Data       []IdentityProviderServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type IdentityProviderService interface {
	Get(ctx context.Context, filter IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error)
	GetByUUID(ctx context.Context, idpUUID uuid.UUID, tenantID int64) (*IdentityProviderServiceDataResult, error)
	Create(ctx context.Context, in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error)
	Update(ctx context.Context, in IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, idpUUID uuid.UUID, status string, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error)
	DeleteByUUID(ctx context.Context, idpUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error)
	// CountByStatus counts the tenant's live identity providers; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// IdentifierExists reports whether a live provider holds this public identifier.
	IdentifierExists(ctx context.Context, identifier string) (bool, error)
	// DefaultProviderID returns the tenant's default provider, 0 when it has none.
	DefaultProviderID(ctx context.Context, tenantID int64) (int64, error)
	// ProviderLabel returns a provider's uuid and name; uuid.Nil when the id is
	// unknown or belongs to another tenant.
	ProviderLabel(ctx context.Context, tenantID, id int64) (uuid.UUID, string, error)
	// ProviderInTenant returns a live provider's id and name; 0 when tenantID
	// has no provider providerUUID.
	ProviderInTenant(ctx context.Context, providerUUID uuid.UUID, tenantID int64) (int64, string, error)
	// BuiltInProviderID returns the tenant's active built-in maintainerd
	// provider, 0 when it has none.
	BuiltInProviderID(ctx context.Context, tenantID int64) (int64, error)
	// ProviderDisplayName returns the name people see for provider id of
	// tenantID, or "" when there is none.
	ProviderDisplayName(ctx context.Context, tenantID, id int64) (string, error)
	// ProviderIsSystem reports whether provider id of tenantID is the built-in
	// one; found is false when the tenant has no such provider.
	ProviderIsSystem(ctx context.Context, tenantID, id int64) (isSystem, found bool, err error)
}

type identityProviderService struct {
	db                  *gorm.DB
	idpRepo             IdentityProviderRepository
	emailDomainRepo     IdentityProviderEmailDomainRepository
	allowedAudienceRepo IdentityProviderAllowedAudienceRepository
	tenantRepo          TenantRepository
	actors              ActorReader
	// cacheInvalidator clears cached user contexts. Deactivating or deleting a
	// provider revokes every identity it issued, so it must take effect on the
	// next request rather than after the cache TTL.
	cacheInvalidator cache.Invalidator
	audit            *auditlog.Recorder
}

// invalidateUserContexts drops the tenant's cached user contexts; other
// tenants' caches are untouched (DAT-009).
func (s *identityProviderService) invalidateUserContexts(ctx context.Context, tenantID int64) {
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateTenant(ctx, tenantID)
	}
}

// IdentityProviderServiceDeps are the identity provider service's
// collaborators. CacheInvalidator may be nil (no cache drop); Audit is required.
type IdentityProviderServiceDeps struct {
	DB                  *gorm.DB
	IdpRepo             IdentityProviderRepository
	EmailDomainRepo     IdentityProviderEmailDomainRepository
	AllowedAudienceRepo IdentityProviderAllowedAudienceRepository
	TenantRepo          TenantRepository
	Actors              ActorReader
	CacheInvalidator    cache.Invalidator
	Audit               *auditlog.Recorder
}

// NewIdentityProviderService builds the identity provider service.
func NewIdentityProviderService(d IdentityProviderServiceDeps) (IdentityProviderService, error) {
	if d.Audit == nil {
		return nil, errors.New("idp: identity provider service needs an audit recorder")
	}
	return &identityProviderService{
		db:                  d.DB,
		idpRepo:             d.IdpRepo,
		emailDomainRepo:     d.EmailDomainRepo,
		allowedAudienceRepo: d.AllowedAudienceRepo,
		tenantRepo:          d.TenantRepo,
		actors:              d.Actors,
		cacheInvalidator:    d.CacheInvalidator,
		audit:               d.Audit,
	}, nil
}

// recordProvider writes the audit row of a successful provider mutation inside
// its transaction (ADR-0005). The snapshot is the response DTO, which never
// carries the client secret.
func (s *identityProviderService) recordProvider(ctx context.Context, tenantID int64, action string, idpUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "identity_provider",
		ResourceID: idpUUID.String(), ResourceUUID: &idpUUID, Change: change,
	})
}

func (s *identityProviderService) Get(ctx context.Context, filter IdentityProviderServiceGetFilter) (*IdentityProviderServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	// Build query filter
	queryFilter := IdentityProviderRepositoryGetFilter{
		Search:       filter.Search,
		Name:         filter.Name,
		DisplayName:  filter.DisplayName,
		Provider:     filter.Provider,
		ProviderType: filter.ProviderType,
		Identifier:   filter.Identifier,
		TenantID:     &filter.TenantID,
		Status:       filter.Status,
		IsDefault:    filter.IsDefault,
		IsSystem:     filter.IsSystem,
		Page:         filter.Page,
		Limit:        filter.Limit,
		SortBy:       filter.SortBy,
		SortOrder:    filter.SortOrder,
	}

	result, err := s.idpRepo.FindPaginated(ctx, queryFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to list identity providers")
		return nil, err
	}

	idps := make([]IdentityProviderServiceDataResult, len(result.Data))
	for i, idp := range result.Data {
		idps[i] = *toIdpServiceDataResult(&idp)
	}

	span.SetStatus(codes.Ok, "")
	return &IdentityProviderServiceGetResult{
		Data:       idps,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *identityProviderService) GetByUUID(ctx context.Context, idpUUID uuid.UUID, tenantID int64) (*IdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("idp.uuid", idpUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	// Safe read: never loads the encrypted secret columns. Preload the same
	// relations the create/update paths return so a re-opened provider shows its
	// saved email domains AND allowed audiences (the detail page + edit form both
	// load through here).
	idp, err := s.idpRepo.FindByUUIDSafe(ctx, idpUUID, "Tenant", "EmailDomains", "AllowedAudiences")
	if err != nil || idp == nil {
		span.SetStatus(codes.Error, "identity provider not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}

	// Validate tenant ownership
	if idp.TenantID != tenantID {
		span.SetStatus(codes.Error, "identity provider not found")
		return nil, apperror.NewNotFound("identity provider")
	}

	span.SetStatus(codes.Ok, "")
	return toIdpServiceDataResult(idp), nil
}

func (s *identityProviderService) Create(ctx context.Context, in IdentityProviderCreateInput) (*IdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", in.TenantID),
		attribute.String("idp.name", in.Name),
	)

	// The 'system' provider type is reserved for the seeded, built-in provider —
	// exactly one per tenant (is_system, undeletable), provisioned only by the
	// seeder. It can never be created through the API; every user-created
	// provider (including additional external maintainerd instances) is non-system.
	if in.ProviderType == shared.IDPTypeSystem {
		return nil, apperror.NewValidation("the 'system' provider type is reserved for the built-in provider and cannot be created")
	}

	// config is JSONB NOT NULL; a nil/empty datatypes.JSON serializes to SQL NULL
	// on write and violates the constraint, so normalize an omitted config to '{}'.
	// A JSON null is "omitted" too (chk_identity_providers_config_object, DAT-016).
	if len(in.Config) == 0 || string(in.Config) == jsonNull {
		in.Config = datatypes.JSON([]byte("{}"))
	}

	// Enforce the active-gated structural rule on every surface (HTTP + gRPC).
	if err := validateExternalProviderColumns(in.Provider, in.ProviderType, in.Status, in.Issuer, in.ProviderClientID); err != nil {
		return nil, err
	}

	var createdIdp *IdentityProvider

	err := database.RunInTx(ctx, s.db, func(ctx context.Context) error {

		// Parse and check if tenant UUID is valid
		tenantUUIDParsed, err := uuid.Parse(in.TenantUUID)
		if err != nil {
			return apperror.NewValidation("invalid tenant UUID")
		}

		// Check if tenant exist
		tenant, err := s.tenantRepo.FindByUUID(ctx, tenantUUIDParsed)
		// Another tenant answers like a missing one (no existence oracle).
		if err != nil || tenant == nil || tenant.TenantID != in.TenantID {
			return apperror.OnMiss(err, apperror.NewNotFound("tenant"))
		}

		// Get the acting user and the tenants they hold identities in
		actorUser, err := s.actors.FindActor(ctx, in.ActorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}

		// Validate tenant access permissions
		if err := ValidateTenantAccess(actorUser, tenant); err != nil {
			return err
		}

		// Check if idp already exists
		existingIdp, err := s.idpRepo.FindByName(ctx, in.Name, tenant.TenantID)
		if err != nil {
			return err
		}
		if existingIdp != nil {
			return apperror.NewConflict("an identity provider named " + in.Name + " already exists")
		}

		// Generate identifier
		idSuffix, err := crypto.GenerateIdentifier(12)
		if err != nil {
			return err
		}
		identifier := fmt.Sprintf("idp-%s", idSuffix)

		// Encrypt the upstream client secret into the dedicated column.
		encSecret, encErr := encryptProviderClientSecret(in.ProviderClientSecret, tenant.TenantID)
		if encErr != nil {
			return encErr
		}

		newIdp := &IdentityProvider{
			Name:                          in.Name,
			DisplayName:                   in.DisplayName,
			Provider:                      in.Provider,
			ProviderType:                  in.ProviderType,
			Identifier:                    identifier,
			Issuer:                        ptrIfNotBlank(in.Issuer),
			ProviderClientID:              ptrIfNotBlank(in.ProviderClientID),
			ProviderClientSecretEncrypted: encSecret,
			AllowJITProvisioning:          in.AllowJITProvisioning,
			AllowRegistration:             in.AllowRegistration,
			AllowTokenFederation:          in.AllowTokenFederation,
			AllowTokenExchange:            in.AllowTokenExchange,
			Config:                        in.Config,
			TenantID:                      tenant.TenantID,
			Status:                        in.Status,
			IsDefault:                     false,
			IsSystem:                      false,
		}

		if in.ProviderType == shared.IDPTypeSAML {
			var samlCfg SAMLProviderConfig
			if jsonErr := json.Unmarshal(in.Config, &samlCfg); jsonErr == nil && samlCfg.Certificate != "" {
				if expiry, certErr := ParsePEMCertExpiry(samlCfg.Certificate); certErr == nil {
					newIdp.CertificateExpiresAt = expiry
				}
			}
		}

		if _, err := s.idpRepo.CreateOrUpdate(ctx, newIdp); err != nil {
			return duplicateProviderConflict(err, in.Name)
		}

		if err := s.emailDomainRepo.ReplaceForProvider(ctx, tenant.TenantID, newIdp.IdentityProviderID, in.EmailDomains); err != nil {
			return err
		}
		if s.allowedAudienceRepo != nil {
			if err := s.allowedAudienceRepo.ReplaceForProvider(ctx, tenant.TenantID, newIdp.IdentityProviderID, in.AllowedAudiences); err != nil {
				return err
			}
		}

		createdIdp, err = s.idpRepo.FindByUUIDSafe(ctx, newIdp.IdentityProviderUUID, "Tenant", "EmailDomains", "AllowedAudiences")
		if err != nil {
			return err
		}
		s.recordProvider(ctx, in.TenantID, "identity_provider.create", createdIdp.IdentityProviderUUID, auditlog.Change{After: toIdpDetailResponseDTO(*toIdpServiceDataResult(createdIdp))})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create identity provider")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toIdpServiceDataResult(createdIdp), nil
}

// Unique indexes of identity_providers that a create or update can hit after
// the name pre-check (a concurrent writer, or an issuer another provider of the
// tenant already uses).
const (
	uqProviderIssuer     = "uq_identity_providers_issuer"
	uqProviderTenantName = "uq_identity_providers_tenant_name"
)

// duplicateProviderConflict names the field behind a unique-index violation so
// a client can mark it (UIX-303): a duplicate issuer used to surface only as the
// generic "A record with these values already exists". Any other error passes
// through unchanged.
func duplicateProviderConflict(err error, name string) error {
	var pgErr *pgconn.PgError
	if !errors.Is(err, gorm.ErrDuplicatedKey) || !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case uqProviderIssuer:
		return apperror.NewConflict("another identity provider already uses this issuer")
	case uqProviderTenantName:
		return apperror.NewConflict("an identity provider named " + name + " already exists")
	}
	return err
}

func (s *identityProviderService) Update(ctx context.Context, in IdentityProviderUpdateInput) (*IdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("idp.uuid", in.IdpUUID.String()),
		attribute.Int64("tenant.id", in.TenantID),
	)

	// The 'system' provider type is reserved for the built-in provider and can
	// never be assigned via the API (the built-in itself is update-blocked below).
	if in.ProviderType == shared.IDPTypeSystem {
		return nil, apperror.NewValidation("the 'system' provider type is reserved for the built-in provider and cannot be assigned")
	}

	// config is JSONB NOT NULL; a nil/empty datatypes.JSON serializes to SQL NULL
	// on write and violates the constraint, so normalize an omitted config to '{}'.
	// A JSON null is "omitted" too (chk_identity_providers_config_object, DAT-016).
	if len(in.Config) == 0 || string(in.Config) == jsonNull {
		in.Config = datatypes.JSON([]byte("{}"))
	}

	// Enforce the active-gated structural rule on every surface (HTTP + gRPC).
	if err := validateExternalProviderColumns(in.Provider, in.ProviderType, in.Status, in.Issuer, in.ProviderClientID); err != nil {
		return nil, err
	}

	var updatedIdp *IdentityProvider

	err := database.RunInTx(ctx, s.db, func(ctx context.Context) error {

		// Lock first: the full-row save below would otherwise write back a stale
		// copy over a concurrent edit (DAT-013). Under READ COMMITTED the read
		// that follows the lock sees the latest committed row.
		if err := s.idpRepo.LockByUUID(ctx, in.IdpUUID); err != nil {
			return err
		}
		// Full read — needs the existing encrypted secret to honor the write-only
		// preserve contract, and re-saving the full row avoids nulling it.
		idp, err := s.idpRepo.FindByUUID(ctx, in.IdpUUID, "Tenant")
		if err != nil || idp == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
		}

		// Validate tenant ownership
		if idp.TenantID != in.TenantID {
			return apperror.NewNotFound("identity provider")
		}

		// Get the acting user and the tenants they hold identities in
		actorUser, err := s.actors.FindActor(ctx, in.ActorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}

		// Validate tenant access permissions
		if err := ValidateTenantAccess(actorUser, idp.Tenant); err != nil {
			return err
		}

		// Check if system or default (cannot be updated)
		if idp.IsSystem {
			return apperror.NewValidation("system idp cannot be updated")
		}
		if idp.IsDefault {
			return apperror.NewValidation("default idp cannot be updated")
		}

		// Check if idp already exist
		if idp.Name != in.Name {
			existingIdp, err := s.idpRepo.FindByName(ctx, in.Name, idp.TenantID)
			if err != nil {
				return err
			}
			if existingIdp != nil && existingIdp.IdentityProviderUUID != in.IdpUUID {
				return apperror.NewConflict("an identity provider named " + in.Name + " already exists")
			}
		}

		// Preserve the stored secret when the request omits/blanks/redacts it,
		// otherwise encrypt the newly provided plaintext.
		encSecret, encErr := preserveProviderClientSecret(in.ProviderClientSecret, idp.ProviderClientSecretEncrypted, idp.TenantID)
		if encErr != nil {
			return encErr
		}

		// Set values
		idp.Name = in.Name
		idp.DisplayName = in.DisplayName
		idp.Provider = in.Provider
		idp.ProviderType = in.ProviderType
		idp.Issuer = ptrIfNotBlank(in.Issuer)
		idp.ProviderClientID = ptrIfNotBlank(in.ProviderClientID)
		idp.ProviderClientSecretEncrypted = encSecret
		idp.AllowJITProvisioning = in.AllowJITProvisioning
		idp.AllowRegistration = in.AllowRegistration
		idp.AllowTokenFederation = in.AllowTokenFederation
		idp.AllowTokenExchange = in.AllowTokenExchange
		idp.Config = in.Config
		idp.Status = in.Status

		if in.ProviderType == shared.IDPTypeSAML {
			var samlCfg SAMLProviderConfig
			if jsonErr := json.Unmarshal(in.Config, &samlCfg); jsonErr == nil && samlCfg.Certificate != "" {
				if expiry, certErr := ParsePEMCertExpiry(samlCfg.Certificate); certErr == nil {
					idp.CertificateExpiresAt = expiry
				}
			}
		}

		if _, err := s.idpRepo.CreateOrUpdate(ctx, idp); err != nil {
			return duplicateProviderConflict(err, in.Name)
		}

		if err := s.emailDomainRepo.ReplaceForProvider(ctx, idp.TenantID, idp.IdentityProviderID, in.EmailDomains); err != nil {
			return err
		}
		if s.allowedAudienceRepo != nil {
			if err := s.allowedAudienceRepo.ReplaceForProvider(ctx, idp.TenantID, idp.IdentityProviderID, in.AllowedAudiences); err != nil {
				return err
			}
		}

		updatedIdp, err = s.idpRepo.FindByUUIDSafe(ctx, in.IdpUUID, "Tenant", "EmailDomains", "AllowedAudiences")
		if err != nil {
			return err
		}
		s.recordProvider(ctx, in.TenantID, "identity_provider.update", in.IdpUUID, auditlog.Change{After: toIdpDetailResponseDTO(*toIdpServiceDataResult(updatedIdp))})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update identity provider")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	// Update writes idp.Status, so an admin can deactivate a provider here and
	// not only through SetStatusByUUID.
	s.invalidateUserContexts(ctx, in.TenantID)
	return toIdpServiceDataResult(updatedIdp), nil
}

func (s *identityProviderService) SetStatusByUUID(ctx context.Context, idpUUID uuid.UUID, status string, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.setStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("idp.uuid", idpUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("idp.status", status),
	)

	var updatedIdp *IdentityProvider

	err := database.RunInTx(ctx, s.db, func(ctx context.Context) error {

		// Full read so re-saving the row does not null the encrypted secret.
		idp, err := s.idpRepo.FindByUUID(ctx, idpUUID, "Tenant")
		if err != nil || idp == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
		}

		// Validate tenant ownership
		if idp.TenantID != tenantID {
			return apperror.NewNotFound("identity provider")
		}

		// Get the acting user and the tenants they hold identities in
		actorUser, err := s.actors.FindActor(ctx, actorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}

		// Validate tenant access permissions
		if err := ValidateTenantAccess(actorUser, idp.Tenant); err != nil {
			return err
		}

		// Check if system or default (cannot be updated)
		if idp.IsSystem {
			return apperror.NewValidation("system idp cannot be updated")
		}
		if idp.IsDefault {
			return apperror.NewValidation("default idp cannot be updated")
		}

		// Activating a provider must not bypass the structural validation the
		// create/update DTOs enforce: a draft (missing issuer/client_id/config)
		// could otherwise be flipped ACTIVE and become an unconfigured live IdP.
		// Validate the STORED provider before flipping status to active. Deactivating
		// is never gated.
		if status == shared.StatusActive {
			if err := validateStoredProviderForActivation(idp); err != nil {
				return err
			}
		}

		// Set status
		previousStatus := idp.Status
		idp.Status = status

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		if _, err := s.idpRepo.UpdateByID(ctx, idp.IdentityProviderID, map[string]any{"status": status}); err != nil {
			return err
		}

		// Re-fetch safe (no secret) for the response.
		updatedIdp, err = s.idpRepo.FindByUUIDSafe(ctx, idpUUID, "Tenant", "EmailDomains", "AllowedAudiences")
		if err != nil {
			return err
		}
		s.recordProvider(ctx, tenantID, "identity_provider.set_status", idpUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update identity provider status")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	return toIdpServiceDataResult(updatedIdp), nil
}

func (s *identityProviderService) DeleteByUUID(ctx context.Context, idpUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*IdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "identityProvider.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("idp.uuid", idpUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	// Safe read (no secret) — delete does not re-save the row.
	idp, err := s.idpRepo.FindByUUIDSafe(ctx, idpUUID, "Tenant", "EmailDomains")
	if err != nil || idp == nil {
		span.SetStatus(codes.Error, "identity provider not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("identity provider"))
	}

	// Validate tenant ownership
	if idp.TenantID != tenantID {
		span.SetStatus(codes.Error, "identity provider not found")
		return nil, apperror.NewNotFound("identity provider")
	}

	// Get the acting user and the tenants they hold identities in
	actorUser, err := s.actors.FindActor(ctx, actorUserUUID)
	if err != nil || actorUser == nil {
		span.SetStatus(codes.Error, "actor user not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
	}

	// Validate tenant access permissions
	if err := ValidateTenantAccess(actorUser, idp.Tenant); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "tenant access denied")
		return nil, err
	}

	// Check if system or default (cannot be deleted)
	if idp.IsSystem {
		span.SetStatus(codes.Error, "system idp cannot be deleted")
		return nil, apperror.NewValidation("system idp cannot be deleted")
	}
	if idp.IsDefault {
		span.SetStatus(codes.Error, "default idp cannot be deleted")
		return nil, apperror.NewValidation("default idp cannot be deleted")
	}

	// A soft delete does NOT fire the FK ON DELETE CASCADE, so the child email_domains
	// and allowed_audiences rows would be left live — later blocking domain reuse
	// (unique-constraint violation) and misrouting home-realm discovery to a deleted
	// IdP. Clear the children and soft-delete the provider atomically.
	err = database.RunInTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.emailDomainRepo.ReplaceForProvider(ctx, idp.TenantID, idp.IdentityProviderID, nil); err != nil {
			return err
		}
		if s.allowedAudienceRepo != nil {
			if err := s.allowedAudienceRepo.ReplaceForProvider(ctx, idp.TenantID, idp.IdentityProviderID, nil); err != nil {
				return err
			}
		}
		// client_identity_providers rows survive the soft delete for the same
		// reason. Every reachability query gates on the provider being live, so
		// they are no longer an access path — but leaving them would show a
		// deleted provider as still connected in the admin UI, and they would
		// come back to life if the row were ever restored.
		if err := database.Conn(ctx, s.db).Exec(`
			UPDATE client_identity_providers
			SET deleted_at = now(), enabled = FALSE
			WHERE identity_provider_id = ? AND deleted_at IS NULL`,
			idp.IdentityProviderID).Error; err != nil {
			return err
		}
		if err := s.idpRepo.DeleteByUUID(ctx, idpUUID); err != nil {
			return err
		}
		s.recordProvider(ctx, tenantID, "identity_provider.delete", idpUUID, auditlog.Change{Before: map[string]any{"id": idpUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete identity provider")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	return toIdpServiceDataResult(idp), nil
}

// validateExternalProviderColumns enforces, at the service layer (covering HTTP
// and gRPC surfaces), that an ACTIVE social/enterprise provider carries the
// issuer and provider_client_id columns. Inactive/draft providers are intentionally not
// constrained so they can be created before being fully configured. The DB does
// not enforce this (drafts are common); validation lives here and in the DTO.
func validateExternalProviderColumns(provider, providerType, status, issuer, clientID string) error {
	if status != shared.StatusActive {
		return nil
	}
	if providerType != shared.IDPTypeSocial && providerType != shared.IDPTypeEnterprise {
		return nil
	}
	// OAuth2-only providers (github/facebook/twitter) publish no OIDC discovery
	// and have no issuer — they carry explicit endpoints in config instead — so
	// the issuer column is required only for OIDC providers. Every active external
	// provider still needs a provider_client_id. Mirrors the DTO's requireIssuer.
	if !isOAuth2OnlyProvider(provider) && strings.TrimSpace(issuer) == "" {
		return apperror.NewValidation("issuer is required for active social/enterprise identity providers")
	}
	if strings.TrimSpace(clientID) == "" {
		return apperror.NewValidation("provider_client_id is required for active social/enterprise identity providers")
	}
	return nil
}

// validateStoredProviderForActivation runs the same structural + config rules the
// create/update DTOs enforce, but against the STORED provider row, so a draft can
// never be flipped ACTIVE through the status endpoint without being fully
// configured. It mirrors the DTO wiring: the column rule always runs, then the
// SAML config rule (SAML providers) or the external OIDC/OAuth2 config rule
// (social/enterprise providers). Config rule errors are ozzo validation errors, so
// they are wrapped in apperror.NewValidation to map to HTTP 400 at the service edge.
func validateStoredProviderForActivation(idp *IdentityProvider) error {
	if err := validateExternalProviderColumns(idp.Provider, idp.ProviderType, shared.StatusActive, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty()); err != nil {
		return err
	}
	switch {
	case isSAMLProviderType(idp.ProviderType):
		if err := validateSAMLConfig(true)(idp.Config); err != nil {
			return apperror.NewValidation(err.Error())
		}
	case isExternalProviderType(idp.ProviderType):
		if err := validateExternalProviderConfig(idp.Provider, isOAuth2OnlyProvider(idp.Provider))(idp.Config); err != nil {
			return apperror.NewValidation(err.Error())
		}
	}
	return nil
}

func ptrIfNotBlank(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

// Reponse builder
func toIdpServiceDataResult(idp *IdentityProvider) *IdentityProviderServiceDataResult {
	if idp == nil {
		return nil
	}

	var cfg *datatypes.JSON
	if len(idp.Config) > 0 {
		c := idp.Config
		cfg = &c
	}

	domains := make([]string, 0, len(idp.EmailDomains))
	for _, d := range idp.EmailDomains {
		domains = append(domains, d.Domain)
	}

	audiences := make([]string, 0, len(idp.AllowedAudiences))
	for _, a := range idp.AllowedAudiences {
		audiences = append(audiences, a.Audience)
	}

	result := &IdentityProviderServiceDataResult{
		IdentityProviderUUID: idp.IdentityProviderUUID,
		Name:                 idp.Name,
		DisplayName:          idp.DisplayName,
		Provider:             idp.Provider,
		ProviderType:         idp.ProviderType,
		Identifier:           idp.Identifier,
		Issuer:               idp.IssuerOrEmpty(),
		ProviderClientID:     idp.ProviderClientIDOrEmpty(),
		AllowJITProvisioning: idp.AllowJITProvisioning,
		AllowRegistration:    idp.AllowRegistration,
		AllowTokenFederation: idp.AllowTokenFederation,
		AllowTokenExchange:   idp.AllowTokenExchange,
		AllowedAudiences:     audiences,
		EmailDomains:         domains,
		Config:               cfg,
		Status:               idp.Status,
		IsDefault:            idp.IsDefault,
		IsSystem:             idp.IsSystem,
		CreatedAt:            idp.CreatedAt,
		UpdatedAt:            idp.UpdatedAt,
	}

	if idp.Tenant != nil {
		result.Tenant = toTenantServiceDataResult(idp.Tenant)
	}

	return result
}

func (s *identityProviderService) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return s.idpRepo.CountByStatus(ctx, tenantID, status)
}
