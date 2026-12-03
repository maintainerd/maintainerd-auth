package tenant

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
)

type TenantServiceDataResult struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	Status      string
	IsSystem    bool
	Metadata    datatypes.JSON
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type TenantServiceGetFilter struct {
	Name        *string
	DisplayName *string
	Description *string
	Status      []string
	IsSystem    *bool
	// TenantIDs, when non-empty, restricts results to these tenants. Used to
	// scope a regular user's listing to the tenant(s) they belong to.
	TenantIDs []int64
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type TenantServiceGetResult struct {
	Data       []TenantServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type TenantService interface {
	Get(ctx context.Context, filter TenantServiceGetFilter) (*TenantServiceGetResult, error)
	GetByUUID(ctx context.Context, tenantUUID uuid.UUID) (*TenantServiceDataResult, error)
	GetSystem(ctx context.Context) (*TenantServiceDataResult, error)
	GetByName(ctx context.Context, name string) (*TenantServiceDataResult, error)
	// Create makes a pending tenant; its first owner activates it (MTN-018).
	Create(ctx context.Context, name string, displayName string, description string) (*TenantServiceDataResult, error)
	Update(ctx context.Context, tenantUUID uuid.UUID, name string, displayName string, description string, status string) (*TenantServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status string) (*TenantServiceDataResult, error)
	DeleteByUUID(ctx context.Context, tenantUUID uuid.UUID, actorUserID int64) (*TenantServiceDataResult, error)
}

type tenantService struct {
	tenantRepo   TenantRepository
	uow          UnitOfWork
	eventService event.EventService
	seeder       TenantSeeder
	// cacheInvalidator drops the tenant's cached user contexts after a tenant
	// edit, suspension or delete, so they stop authorizing at once (DAT-009).
	cacheInvalidator cache.Invalidator
}

// SetTenantCacheInvalidator wires the user-context cache invalidator.
func SetTenantCacheInvalidator(svc TenantService, inv cache.Invalidator) {
	if impl, ok := svc.(*tenantService); ok && inv != nil {
		impl.cacheInvalidator = inv
	}
}

func (s *tenantService) invalidateTenantCache(ctx context.Context, tenantID int64) {
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateTenant(ctx, tenantID)
	}
}

// NewTenantService builds the tenant service. The optional seeder, when
// provided, runs the per-tenant baseline seed inside the create transaction so
// a newly created tenant comes up fully provisioned (roles, permissions,
// client, idp, branding, etc.). It is variadic so existing callers/tests that
// do not need seeding remain unchanged.
func NewTenantService(tenantRepo TenantRepository, uow UnitOfWork, eventService event.EventService, seeder ...TenantSeeder) TenantService {
	if uow == nil {
		uow = newDirectUnitOfWork(tenantRepo, nil)
	}
	s := &tenantService{
		tenantRepo:   tenantRepo,
		uow:          uow,
		eventService: eventService,
	}
	if len(seeder) > 0 {
		s.seeder = seeder[0]
	}
	return s
}

func (s *tenantService) Get(ctx context.Context, filter TenantServiceGetFilter) (*TenantServiceGetResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.list")
	defer span.End()

	tenantFilter := TenantRepositoryGetFilter(filter)

	result, err := s.tenantRepo.FindPaginated(tenantFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list tenants failed")
		return nil, err
	}

	resData := make([]TenantServiceDataResult, len(result.Data))
	for i, r := range result.Data {
		resData[i] = *toTenantServiceDataResult(&r)
	}

	span.SetStatus(codes.Ok, "")
	return &TenantServiceGetResult{
		Data:       resData,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *tenantService) GetByUUID(ctx context.Context, tenantUUID uuid.UUID) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	tenant, err := s.tenantRepo.FindByUUID(tenantUUID)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return nil, apperror.NewNotFound("tenant not found")
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

// GetSystem returns the unique system tenant (is_system = true).
// This is the root tenant used for no-client_id login and registration on port 8080.
func (s *tenantService) GetSystem(ctx context.Context) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.getSystem")
	defer span.End()

	tenant, err := s.tenantRepo.FindSystem()
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "system tenant not found")
		return nil, apperror.NewNotFoundWithReason("system tenant not found")
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

func (s *tenantService) GetByName(ctx context.Context, name string) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.getByName")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.name", name))

	tenant, err := s.tenantRepo.FindByName(name)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return nil, apperror.NewNotFound("tenant not found")
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

func (s *tenantService) Create(ctx context.Context, name string, displayName string, description string) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.create")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.name", name))

	var createdTenant *Tenant

	// The tenant name is the unique, DNS-safe subdomain slug. Reject reserved
	// slugs that would shadow a platform host (security-critical).
	if err := validateTenantSlug(name); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalid tenant name")
		return nil, err
	}

	err := s.uow.Do(ctx, func(tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		// Check if tenant already exists
		existingTenant, err := txTenantRepo.FindByName(name)
		if err != nil {
			return err
		}
		if existingTenant != nil {
			return apperror.NewConflict(name + " tenant already exists")
		}
		if err := refuseSlugNamedByPolicies(txTenantRepo, name); err != nil {
			return err
		}
		if err := refuseReservedSlug(txTenantRepo, name, 0); err != nil {
			return err
		}

		// A tenant is always created pending: it becomes active only when its
		// first owner is assigned by tenant member management (MTN-018).
		newTenant := &Tenant{
			Name:        name,
			DisplayName: displayName,
			Description: description,
			Status:      shared.StatusPending,
		}

		_, err = txTenantRepo.CreateOrUpdate(newTenant)
		if err != nil {
			return err
		}

		// Fetch Tenant with relationships preloaded
		createdTenant, err = txTenantRepo.FindByUUID(newTenant.TenantUUID)
		if err != nil {
			return err
		}

		// Seed the per-tenant baseline (roles, permissions, client, idp,
		// branding, etc.) inside the same transaction so the new tenant is
		// fully provisioned or not created at all. Requires a transactional
		// unit of work; the direct (non-tx) UoW cannot seed safely.
		if s.seeder != nil {
			tx := tx.Tx()
			if tx == nil {
				return apperror.NewInternal("tenant seeding requires a transactional unit of work", nil)
			}
			if err := s.seeder.SeedTenant(ctx, tx, createdTenant.TenantID); err != nil {
				return err
			}
		}

		// Emit tenant.created inside the transaction
		if err := emitTenantEvent(ctx, s.eventService, tx, createdTenant.TenantID, func(id int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantCreated, 1, id).SetSubject(&createdTenant.TenantUUID, "tenant")
		}); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create tenant failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(createdTenant), nil
}

func (s *tenantService) Update(ctx context.Context, tenantUUID uuid.UUID, name string, displayName string, description string, status string) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.update")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	var updatedTenant *Tenant

	err := s.uow.Do(ctx, func(tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		// Find existing tenant
		tenant, err := txTenantRepo.FindByUUID(tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant not found")
		}

		// The system tenant's name is its host slug and its status is the setup
		// lock (TEN-004): neither may change. Display name and description may.
		if tenant.Name != name || tenant.Status != status {
			if err := refuseSystemTenantChange(tenant, "change the name or status of"); err != nil {
				return err
			}
		}
		// Lifecycle changes go only through SetStatusByUUID, whose transports
		// carry the human-actor gate; gRPC UpdateTenant has none (TEN-007).
		if tenant.Status != status {
			return apperror.NewValidation("change a tenant's status through the status endpoint")
		}

		// Check if tenant name is taken by another tenant
		if tenant.Name != name {
			// The tenant name is the unique, DNS-safe subdomain slug. Reject
			// reserved slugs that would shadow a platform host (security-
			// critical). Only a new name is checked: the root keeps its
			// reserved name and may still edit its display name (MTN-022).
			if err := validateTenantSlug(name); err != nil {
				return err
			}
			existingTenant, err := txTenantRepo.FindByName(name)
			if err != nil {
				return err
			}
			if existingTenant != nil {
				return apperror.NewConflict(name + " tenant already exists")
			}
			if err := refuseSlugNamedByPolicies(txTenantRepo, name); err != nil {
				return err
			}
			if err := refuseReservedSlug(txTenantRepo, name, tenant.TenantID); err != nil {
				return err
			}
			// Its own MRN grants name the old slug; a rename would orphan them,
			// and a later tenant taking the old slug would inherit them.
			if named, err := txTenantRepo.PolicyReferencesSlug(tenant.Name); err != nil {
				return err
			} else if named {
				return apperror.NewValidation("policies grant MRN resources of tenant " + strconv.Quote(tenant.Name) + "; update or remove them before renaming the tenant")
			}
		}

		// Track changed fields
		var changed []string
		if tenant.Name != name {
			changed = append(changed, "name")
		}
		if tenant.DisplayName != displayName {
			changed = append(changed, "display_name")
		}
		if tenant.Description != description {
			changed = append(changed, "description")
		}
		if tenant.Status != status {
			changed = append(changed, "status")
		}

		// Update tenant
		oldName := tenant.Name
		tenant.Name = name
		tenant.DisplayName = displayName
		tenant.Description = description
		tenant.Status = status

		// Only the edited columns: a full-row save wrote back the status read
		// above and could undo a concurrent suspension (DAT-013).
		if _, err = txTenantRepo.UpdateByID(tenant.TenantID, map[string]any{
			"name": name, "display_name": displayName, "description": description,
		}); err != nil {
			return err
		}
		updatedTenant = tenant
		if oldName != name {
			if err := txTenantRepo.ReleaseSlug(oldName, tenant.TenantID); err != nil {
				return err
			}
		}
		if db := tx.Tx(); db != nil && oldName != name {
			if err := retargetSystemClientHosts(db, tenant.TenantID, oldName, name); err != nil {
				return err
			}
		}

		// Emit tenant.updated inside the transaction
		if len(changed) > 0 {
			if err := emitTenantEvent(ctx, s.eventService, tx, updatedTenant.TenantID, func(id int64) *event.IntegrationEvent {
				return event.NewIntegrationEvent(event.EventTypeTenantUpdated, 1, id).SetSubject(&updatedTenant.TenantUUID, "tenant").
					SetChangedFields(changed...)
			}); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update tenant failed")
		return nil, err
	}

	s.invalidateTenantCache(ctx, updatedTenant.TenantID)
	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(updatedTenant), nil
}

// refuseSystemTenantChange is the one Go guard on the root (system) tenant:
// its identity, status and owner are fixed by setup and it is never deleted
// (MTN-011). The tenants trigger holds the same rule in the schema; this check
// runs first so the API answers a clean 400 instead of a database error.
func refuseSystemTenantChange(t *Tenant, change string) error {
	if t.IsSystem {
		return apperror.NewValidation("cannot " + change + " the system tenant")
	}
	return nil
}

func (s *tenantService) SetStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status string) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()), attribute.String("tenant.status", status))

	var updatedTenant *Tenant
	err := s.uow.Do(ctx, func(tx Transaction) error {
		txTenantRepo := tx.TenantRepository()

		tenant, err := txTenantRepo.FindByUUID(tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant not found")
		}
		if err := refuseSystemTenantChange(tenant, "change the status of"); err != nil {
			return err
		}

		if err := txTenantRepo.SetStatusByUUID(tenantUUID, status); err != nil {
			return err
		}
		if db := tx.Tx(); db != nil && status != shared.StatusActive {
			if err := revokeTenantSessions(db, tenant.TenantID); err != nil {
				return err
			}
		}

		updatedTenant, err = txTenantRepo.FindByUUID(tenantUUID)
		if err != nil {
			return err
		}

		// Emit tenant.status_changed inside the transaction.
		if err := emitTenantEvent(ctx, s.eventService, tx, updatedTenant.TenantID, func(id int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantStatusChanged, 1, id).SetSubject(&updatedTenant.TenantUUID, "tenant").
				SetChangedFields("status")
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set tenant status failed")
		return nil, err
	}

	s.invalidateTenantCache(ctx, updatedTenant.TenantID)
	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(updatedTenant), nil
}

func (s *tenantService) DeleteByUUID(ctx context.Context, tenantUUID uuid.UUID, actorUserID int64) (*TenantServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "tenant.delete")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	var result *TenantServiceDataResult

	err := s.uow.Do(ctx, func(tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		tenant, err := txTenantRepo.FindByUUID(tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant not found")
		}
		if err := refuseSystemTenantChange(tenant, "delete"); err != nil {
			return err
		}
		// Who may delete is authorizeTenantDelete, shared by REST and gRPC.

		result = toTenantServiceDataResult(tenant)
		id := tenant.TenantID

		// tenant.deleted goes out before the cascade removes the tenant's
		// webhook endpoints, and to the root tenant (MTN-013).
		if err := emitTenantEvent(ctx, s.eventService, tx, id, func(tid int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantDeleted, 1, tid).SetSubject(&tenant.TenantUUID, "tenant")
		}); err != nil {
			return err
		}

		if db := tx.Tx(); db != nil {
			if err := deactivateTenantUsers(db, id); err != nil {
				return err
			}
		}
		if err := txTenantRepo.ReleaseSlug(tenant.Name, id); err != nil {
			return err
		}
		if err := tx.DeleteTenantCascade(ctx, id); err != nil {
			return err
		}

		if err := txTenantRepo.DeleteByUUID(tenantUUID); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete tenant failed")
		return nil, err
	}

	s.invalidateTenantCache(ctx, result.TenantID)
	span.SetStatus(codes.Ok, "")
	return result, nil
}

// emitTenantEvent writes a tenant lifecycle or membership event to the tenant
// and a copy to the root tenant, which runs the platform and receives every
// tenant's lifecycle (MTN-013). The copy's payload names the tenant. An event
// about the root itself is written once.
func emitTenantEvent(ctx context.Context, es event.EventService, tx Transaction, tenantID int64, build func(tenantID int64) *event.IntegrationEvent) error {
	if es == nil {
		return nil
	}
	if _, err := es.Emit(ctx, tx.Tx(), build(tenantID)); err != nil {
		return err
	}
	root, err := tx.TenantRepository().FindSystem()
	if err != nil {
		return err
	}
	if root == nil || root.TenantID == tenantID {
		return nil
	}
	t, err := tx.TenantRepository().FindByID(tenantID)
	if err != nil {
		return err
	}
	ev := build(root.TenantID)
	if t != nil {
		payload, _ := json.Marshal(map[string]string{"tenant_uuid": t.TenantUUID.String()})
		ev.SetPayload(payload)
	}
	_, err = es.Emit(ctx, tx.Tx(), ev)
	return err
}

func toTenantServiceDataResult(tenant *Tenant) *TenantServiceDataResult {
	return &TenantServiceDataResult{
		TenantID:    tenant.TenantID,
		TenantUUID:  tenant.TenantUUID,
		Name:        tenant.Name,
		DisplayName: tenant.DisplayName,
		Description: tenant.Description,
		Status:      tenant.Status,
		IsSystem:    tenant.IsSystem,
		Metadata:    tenant.Metadata,
		CreatedAt:   tenant.CreatedAt,
		UpdatedAt:   tenant.UpdatedAt,
	}
}

// ValidateTenantAccess validates if an actor can access the target tenant.
// Rules (strict isolation — no system-tenant override):
//   - The actor may only access tenants they have an identity in
//   - A system-tenant identity does NOT grant access to other tenants' records
//     (users/roles/clients/idps). The system tenant's ONLY cross-tenant power is
//     tenant-management (create/update/members), which is authorized separately
//     by TenantMemberService.CanManageTenant — deliberately not here.
//   - The actor must have at least one identity
//
// The actor is supplied as a consumer-defined interface so this package does
// not depend on the user domain (see deps.go).
func ValidateTenantAccess(actor AccessActor, targetTenant *Tenant) error {
	if actor == nil {
		return apperror.NewValidation("actor user is nil")
	}
	if targetTenant == nil {
		return apperror.NewValidation("target tenant is nil")
	}
	return validateTenantAccessByID(actor, targetTenant.TenantID)
}

// ValidateTenantAccessByID validates tenant access using a tenant ID.
func ValidateTenantAccessByID(actor AccessActor, targetTenantID int64) error {
	if actor == nil {
		return apperror.NewValidation("actor user is nil")
	}
	return validateTenantAccessByID(actor, targetTenantID)
}

func validateTenantAccessByID(actor AccessActor, targetTenantID int64) error {
	identities := actor.AccessIdentities()

	// Actor must have at least one identity.
	if len(identities) == 0 {
		return apperror.NewValidation("actor user has no identities")
	}

	hasAccessToTargetTenant := false
	for _, identity := range identities {
		// Strict isolation: access is granted ONLY to the actor's own tenant(s).
		// A system-tenant identity is intentionally NOT a cross-tenant override
		// here — that would let a compromised system-admin token read every
		// tenant's records, which rules #9/#10 forbid. The tenant-management
		// override lives in CanManageTenant, scoped to tenant-management only.
		if identity.TenantID == targetTenantID {
			hasAccessToTargetTenant = true
		}
	}

	if hasAccessToTargetTenant {
		return nil
	}

	return apperror.NewForbidden("access denied: user does not have access to this tenant")
}

// SlugReservationPeriod is how long a slug released by a rename or a delete
// stays reserved for the tenant that released it (MTN-018). It equals the
// purge period, so old links never reach another tenant while the released
// tenant's data still exists.
const SlugReservationPeriod = DefaultTenantRetentionPeriod

// refuseReservedSlug refuses a slug another tenant released within the
// reservation period: it is still in old links, emails and bookmarks of that
// tenant's users. tenantID 0 is a new tenant.
func refuseReservedSlug(repo TenantRepository, slug string, tenantID int64) error {
	reserved, err := repo.SlugReservedForOther(slug, tenantID, time.Now().Add(-SlugReservationPeriod))
	if err != nil {
		return err
	}
	if reserved {
		return apperror.NewConflict("tenant name " + strconv.Quote(slug) + " was released recently and is reserved for 30 days")
	}
	return nil
}

// refuseSlugNamedByPolicies refuses a slug that existing MRN policy grants
// already name (IAM-015). Grants are stored and matched by slug, so a tenant
// taking it would inherit grants written about another tenant.
func refuseSlugNamedByPolicies(repo TenantRepository, slug string) error {
	named, err := repo.PolicyReferencesSlug(slug)
	if err != nil {
		return err
	}
	if named {
		return apperror.NewConflict("tenant name " + strconv.Quote(slug) + " is named by existing policy grants and cannot be used")
	}
	return nil
}
