package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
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
	Search      *string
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
	// TenantSlug returns the live tenant's name (its DNS slug) and whether it
	// is the system tenant; name is "" when there is no such tenant.
	TenantSlug(ctx context.Context, tenantID int64) (name string, isSystem bool, err error)
	// TenantDisplayName is the name people see, for an email or a page title.
	TenantDisplayName(ctx context.Context, tenantID int64) (string, error)
	// TenantIDByUUID returns a live tenant's id, 0 when there is none.
	TenantIDByUUID(ctx context.Context, tenantUUID uuid.UUID) (int64, error)
	// SystemTenantID returns the system tenant's id, 0 when there is none.
	SystemTenantID(ctx context.Context) (int64, error)
	// Create makes a pending tenant; its first owner activates it (MTN-018).
	Create(ctx context.Context, name string, displayName string, description string) (*TenantServiceDataResult, error)
	Update(ctx context.Context, tenantUUID uuid.UUID, name string, displayName string, description string, status string) (*TenantServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status string) (*TenantServiceDataResult, error)
	// SetBillingStatusByUUID suspends or reactivates a tenant for billing
	// (IAM-033): only suspended and active, with the reason in the audit row.
	SetBillingStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status, reason string) (*TenantServiceDataResult, error)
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
	audit            *auditlog.Recorder
}

func (s *tenantService) invalidateTenantCache(ctx context.Context, tenantID int64) {
	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateTenant(ctx, tenantID)
	}
}

// TenantServiceDeps are the tenant service's collaborators. A nil UOW writes
// without a transaction. Seeder, when set, runs the per-tenant baseline seed
// inside the create transaction so a new tenant comes up fully provisioned
// (roles, permissions, client, idp, branding, etc.). CacheInvalidator, when
// set, drops a tenant's cached user contexts after an edit (DAT-009). Audit is
// required.
type TenantServiceDeps struct {
	TenantRepo       TenantRepository
	UOW              UnitOfWork
	Events           event.EventService
	Seeder           TenantSeeder
	CacheInvalidator cache.Invalidator
	Audit            *auditlog.Recorder
}

// NewTenantService builds the tenant service.
func NewTenantService(d TenantServiceDeps) (TenantService, error) {
	if d.Audit == nil {
		return nil, errors.New("tenant: tenant service needs an audit recorder")
	}
	uow := d.UOW
	if uow == nil {
		uow = newDirectUnitOfWork(d.TenantRepo, nil)
	}
	return &tenantService{
		tenantRepo:       d.TenantRepo,
		uow:              uow,
		eventService:     d.Events,
		seeder:           d.Seeder,
		cacheInvalidator: d.CacheInvalidator,
		audit:            d.Audit,
	}, nil
}

// recordTenant writes the audit row of a successful tenant mutation, in the
// tenant it changed; the logger twins it into a cross-tenant actor's own
// tenant (MTN-013).
func (s *tenantService) recordTenant(ctx context.Context, action string, t *TenantServiceDataResult, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: t.TenantID, Action: action, ResourceType: "tenant",
		ResourceID: t.TenantUUID.String(), ResourceUUID: &t.TenantUUID, Change: change,
	})
}

func (s *tenantService) Get(ctx context.Context, filter TenantServiceGetFilter) (*TenantServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "tenant.list")
	defer span.End()

	tenantFilter := TenantRepositoryGetFilter(filter)

	result, err := s.tenantRepo.FindPaginated(ctx, tenantFilter)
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
	ctx, span := tracer.Start(ctx, "tenant.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	tenant, err := s.tenantRepo.FindByUUID(ctx, tenantUUID)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("tenant"))
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

// GetSystem returns the unique system tenant (is_system = true).
// This is the root tenant used for no-client_id login and registration on port 8080.
func (s *tenantService) GetSystem(ctx context.Context) (*TenantServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenant.getSystem")
	defer span.End()

	tenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "system tenant not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("system tenant not found"))
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

// TenantSlug implements TenantService.
func (s *tenantService) TenantSlug(ctx context.Context, tenantID int64) (string, bool, error) {
	t, err := s.tenantRepo.FindByID(ctx, tenantID)
	if err != nil || t == nil {
		return "", false, err
	}
	return t.Name, t.IsSystem, nil
}

// TenantDisplayName implements TenantService.
func (s *tenantService) TenantDisplayName(ctx context.Context, tenantID int64) (string, error) {
	t, err := s.tenantRepo.FindByID(ctx, tenantID)
	if err != nil || t == nil {
		return "", err
	}
	if t.DisplayName == "" {
		return t.Name, nil
	}
	return t.DisplayName, nil
}

// TenantIDByUUID implements TenantService.
func (s *tenantService) TenantIDByUUID(ctx context.Context, tenantUUID uuid.UUID) (int64, error) {
	return tenantIDOf(s.tenantRepo.FindByUUID(ctx, tenantUUID))
}

// SystemTenantID implements TenantService.
func (s *tenantService) SystemTenantID(ctx context.Context) (int64, error) {
	return tenantIDOf(s.tenantRepo.FindSystem(ctx))
}

func tenantIDOf(t *Tenant, err error) (int64, error) {
	if err != nil || t == nil {
		return 0, err
	}
	return t.TenantID, nil
}

func (s *tenantService) GetByName(ctx context.Context, name string) (*TenantServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenant.getByName")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.name", name))

	tenant, err := s.tenantRepo.FindByName(ctx, name)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("tenant"))
	}

	span.SetStatus(codes.Ok, "")
	return toTenantServiceDataResult(tenant), nil
}

func (s *tenantService) Create(ctx context.Context, name string, displayName string, description string) (*TenantServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenant.create")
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

	err := s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		// Check if tenant already exists
		existingTenant, err := txTenantRepo.FindByName(txCtx, name)
		if err != nil {
			return err
		}
		if existingTenant != nil {
			return apperror.NewConflict("a tenant named " + name + " already exists")
		}
		if err := refuseSlugNamedByPolicies(txCtx, txTenantRepo, name); err != nil {
			return err
		}
		if err := refuseReservedSlug(txCtx, txTenantRepo, name, 0); err != nil {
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

		_, err = txTenantRepo.CreateOrUpdate(txCtx, newTenant)
		if err != nil {
			return err
		}

		// Fetch Tenant with relationships preloaded
		createdTenant, err = txTenantRepo.FindByUUID(txCtx, newTenant.TenantUUID)
		if err != nil {
			return err
		}

		// Seed the per-tenant baseline (roles, permissions, client, idp,
		// branding, etc.) inside the same transaction so the new tenant is
		// fully provisioned or not created at all; the seed joins the
		// transaction txCtx carries.
		if s.seeder != nil {
			if err := s.seeder.SeedTenant(txCtx, createdTenant.TenantID); err != nil {
				return err
			}
		}

		// Emit tenant.created inside the transaction
		if err := emitTenantEvent(txCtx, s.eventService, tx, createdTenant.TenantID, func(id int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantCreated, 1, id).SetSubject(&createdTenant.TenantUUID, "tenant")
		}); err != nil {
			return err
		}

		t := toTenantServiceDataResult(createdTenant)
		s.recordTenant(txCtx, "tenant.create", t, auditlog.Change{After: toTenantResponseDTO(*t)})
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
	ctx, span := tracer.Start(ctx, "tenant.update")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	var updatedTenant *Tenant

	err := s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		// Find existing tenant
		tenant, err := txTenantRepo.FindByUUID(txCtx, tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant")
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
			existingTenant, err := txTenantRepo.FindByName(txCtx, name)
			if err != nil {
				return err
			}
			if existingTenant != nil {
				return apperror.NewConflict("a tenant named " + name + " already exists")
			}
			if err := refuseSlugNamedByPolicies(txCtx, txTenantRepo, name); err != nil {
				return err
			}
			if err := refuseReservedSlug(txCtx, txTenantRepo, name, tenant.TenantID); err != nil {
				return err
			}
			// Its own MRN grants name the old slug; a rename would orphan them,
			// and a later tenant taking the old slug would inherit them.
			if named, err := txTenantRepo.PolicyReferencesSlug(txCtx, tenant.Name); err != nil {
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
		if _, err = txTenantRepo.UpdateByID(txCtx, tenant.TenantID, map[string]any{
			"name": name, "display_name": displayName, "description": description,
		}); err != nil {
			return err
		}
		updatedTenant = tenant
		if oldName != name {
			if err := txTenantRepo.ReleaseSlug(txCtx, oldName, tenant.TenantID); err != nil {
				return err
			}
		}
		if oldName != name {
			if err := tx.RetargetSystemClientHosts(txCtx, tenant.TenantID, oldName, name); err != nil {
				return err
			}
		}

		// Emit tenant.updated inside the transaction
		if len(changed) > 0 {
			if err := emitTenantEvent(txCtx, s.eventService, tx, updatedTenant.TenantID, func(id int64) *event.IntegrationEvent {
				return event.NewIntegrationEvent(event.EventTypeTenantUpdated, 1, id).SetSubject(&updatedTenant.TenantUUID, "tenant").
					SetChangedFields(changed...)
			}); err != nil {
				return err
			}
		}

		t := toTenantServiceDataResult(updatedTenant)
		s.recordTenant(txCtx, "tenant.update", t, auditlog.Change{After: toTenantResponseDTO(*t)})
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
	return s.setStatus(ctx, tenantUUID, status, "tenant.set_status", "", nil)
}

// SetBillingStatusByUUID re-checks the status here too, so no transport can
// widen the billing action to inactive, pending or deleted.
func (s *tenantService) SetBillingStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status, reason string) (*TenantServiceDataResult, error) {
	if err := (TenantSetBillingStatusRequestDTO{Status: status, Reason: reason}).Validate(); err != nil {
		return nil, apperror.NewValidation(err.Error())
	}
	// Only an active or suspended tenant: billing never activates a pending
	// tenant before its owner does (MTN-018) nor revives an inactive one.
	return s.setStatus(ctx, tenantUUID, status, "tenant.set_billing_status", reason, []string{shared.StatusActive, shared.StatusSuspended})
}

// checkStatusChange refuses the root tenant and, when from is set, a tenant
// whose current status is not in it.
func checkStatusChange(tenant *Tenant, from []string) error {
	if err := refuseSystemTenantChange(tenant, "change the status of"); err != nil {
		return err
	}
	if from != nil && !slices.Contains(from, tenant.Status) {
		return apperror.NewConflict("a " + tenant.Status + " tenant cannot be suspended or reactivated for billing")
	}
	return nil
}

// setStatus changes the status; from, when set, lists the statuses the tenant
// may currently have.
func (s *tenantService) setStatus(ctx context.Context, tenantUUID uuid.UUID, status, auditAction, reason string, from []string) (*TenantServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenant.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()), attribute.String("tenant.status", status))

	var updatedTenant *Tenant
	err := s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		txTenantRepo := tx.TenantRepository()

		tenant, err := txTenantRepo.FindByUUID(txCtx, tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant")
		}
		if err := checkStatusChange(tenant, from); err != nil {
			return err
		}
		previousStatus := tenant.Status

		if err := txTenantRepo.SetStatusByUUID(txCtx, tenantUUID, status); err != nil {
			return err
		}
		if status != shared.StatusActive {
			if err := tx.RevokeTenantSessions(txCtx, tenant.TenantID); err != nil {
				return err
			}
		}

		updatedTenant, err = txTenantRepo.FindByUUID(txCtx, tenantUUID)
		if err != nil {
			return err
		}

		// Emit tenant.status_changed inside the transaction.
		if err := emitTenantEvent(txCtx, s.eventService, tx, updatedTenant.TenantID, func(id int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantStatusChanged, 1, id).SetSubject(&updatedTenant.TenantUUID, "tenant").
				SetChangedFields("status")
		}); err != nil {
			return err
		}
		t := toTenantServiceDataResult(updatedTenant)
		s.recordTenant(txCtx, auditAction, t, auditlog.Change{
			Before: map[string]any{"status": previousStatus}, After: toTenantResponseDTO(*t), Reason: reason,
		})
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
	ctx, span := tracer.Start(ctx, "tenant.delete")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID.String()))

	var result *TenantServiceDataResult

	err := s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		txTenantRepo := tx.TenantRepository()
		tenant, err := txTenantRepo.FindByUUID(txCtx, tenantUUID)
		if err != nil {
			return err
		}
		if tenant == nil {
			return apperror.NewNotFound("tenant")
		}
		if err := refuseSystemTenantChange(tenant, "delete"); err != nil {
			return err
		}
		// Who may delete is authorizeTenantDelete, shared by REST and gRPC.

		result = toTenantServiceDataResult(tenant)
		id := tenant.TenantID

		// tenant.deleted goes out before the cascade removes the tenant's
		// webhook endpoints, and to the root tenant (MTN-013).
		if err := emitTenantEvent(txCtx, s.eventService, tx, id, func(tid int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantDeleted, 1, tid).SetSubject(&tenant.TenantUUID, "tenant")
		}); err != nil {
			return err
		}

		if err := tx.DeactivateTenantUsers(txCtx, id); err != nil {
			return err
		}
		if err := txTenantRepo.ReleaseSlug(txCtx, tenant.Name, id); err != nil {
			return err
		}
		if err := tx.DeleteTenantCascade(txCtx, id); err != nil {
			return err
		}

		if err := txTenantRepo.DeleteByUUID(txCtx, tenantUUID); err != nil {
			return err
		}

		s.recordTenant(txCtx, "tenant.delete", result, auditlog.Change{Before: map[string]any{"id": result.TenantUUID.String()}})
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
	if _, err := es.Emit(ctx, build(tenantID)); err != nil {
		return err
	}
	t, err := tx.TenantRepository().FindByID(ctx, tenantID)
	if err != nil || t == nil || t.IsSystem {
		return err
	}
	root, err := tx.TenantRepository().FindSystem(ctx)
	if err != nil || root == nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{"tenant_uuid": t.TenantUUID.String()})
	_, err = es.Emit(ctx, build(root.TenantID).SetPayload(payload))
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

// SlugReservationPeriod is how long a slug released by a rename or a delete
// stays reserved for the tenant that released it (MTN-018). It equals the
// purge period, so old links never reach another tenant while the released
// tenant's data still exists.
const SlugReservationPeriod = DefaultTenantRetentionPeriod

// refuseReservedSlug refuses a slug another tenant released within the
// reservation period: it is still in old links, emails and bookmarks of that
// tenant's users. tenantID 0 is a new tenant.
func refuseReservedSlug(ctx context.Context, repo TenantRepository, slug string, tenantID int64) error {
	reserved, err := repo.SlugReservedForOther(ctx, slug, tenantID, time.Now().Add(-SlugReservationPeriod))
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
func refuseSlugNamedByPolicies(ctx context.Context, repo TenantRepository, slug string) error {
	named, err := repo.PolicyReferencesSlug(ctx, slug)
	if err != nil {
		return err
	}
	if named {
		return apperror.NewConflict("tenant name " + strconv.Quote(slug) + " is named by existing policy grants and cannot be used")
	}
	return nil
}
