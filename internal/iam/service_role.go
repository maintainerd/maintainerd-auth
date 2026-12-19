package iam

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type RoleServiceDataResult struct {
	RoleUUID    uuid.UUID
	Name        string
	Description string
	Permissions *[]PermissionServiceDataResult
	IsDefault   bool
	IsSystem    bool
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type RoleServiceGetFilter struct {
	Search      *string
	Name        *string
	Description *string
	IsDefault   *bool
	IsSystem    *bool
	Status      []string
	TenantID    int64
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type RoleServiceGetResult struct {
	Data       []RoleServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type RoleServiceGetPermissionsFilter struct {
	RoleUUID  uuid.UUID
	Status    *string
	TenantID  int64
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type RoleServiceGetPermissionsResult struct {
	Data       []PermissionServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// RoleActor is the verified principal a role WIRING mutation (Create, Update,
// AddRolePermissions, RemoveRolePermissions) is attributed to. Exactly one of
// the two fields is set:
//
//   - UserUUID: a human administrator. The service layer looks the user up and
//     runs ValidateTenantAccess against the target tenant, as it always has.
//   - ServiceName: a SERVICE principal (the token's `svc` claim) acting with no
//     human behind it. This path exists because every maintainerd service ships
//     its own roles/permissions for its routes and the orchestrator provisions
//     them with a client_credentials token that can never carry a user. It is
//     deliberately confined to role WIRING — the destructive operations
//     (SetStatusByUUID, DeleteByUUID) keep their uuid.UUID signature and stay
//     human-only.
//
// A zero RoleActor is refused (fail closed): a mutation with no verifiable
// principal has no attribution and no tenant boundary to check — the exact
// hole the request-body actor field used to open.
type RoleActor struct {
	UserUUID    *uuid.UUID
	ServiceName string
}

// UserActor wraps a human administrator's UUID as the acting principal.
func UserActor(userUUID uuid.UUID) RoleActor {
	return RoleActor{UserUUID: &userUUID}
}

// ServiceActor names a service principal as the acting principal.
func ServiceActor(name string) RoleActor {
	return RoleActor{ServiceName: name}
}

type RoleService interface {
	Get(ctx context.Context, filter RoleServiceGetFilter) (*RoleServiceGetResult, error)
	GetByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (*RoleServiceDataResult, error)
	GetRolePermissions(ctx context.Context, filter RoleServiceGetPermissionsFilter) (*RoleServiceGetPermissionsResult, error)
	Create(ctx context.Context, name string, description string, isDefault bool, isSystem bool, status string, tenantUUID string, actor RoleActor) (*RoleServiceDataResult, error)
	Update(ctx context.Context, roleUUID uuid.UUID, tenantID int64, name string, description string, isDefault bool, isSystem bool, status string, actor RoleActor) (*RoleServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64, status string, actorUserUUID uuid.UUID) (*RoleServiceDataResult, error)
	DeleteByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RoleServiceDataResult, error)
	AddRolePermissions(ctx context.Context, roleUUID uuid.UUID, tenantID int64, permissionUUIDs []uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error)
	RemoveRolePermissions(ctx context.Context, roleUUID uuid.UUID, tenantID int64, permissionUUID uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error)
	AttachPolicy(ctx context.Context, roleUUID, policyUUID uuid.UUID, tenantID, actorUserID int64) error
	DetachPolicy(ctx context.Context, roleUUID, policyUUID uuid.UUID, tenantID, actorUserID int64) error
	// ListPolicies lists the policies attached to a role of tenantID (UIX-007).
	ListPolicies(ctx context.Context, roleUUID uuid.UUID, tenantID int64) ([]PolicyServiceDataResult, error)
	// ListRolesByPolicy lists the roles of tenantID a policy is attached to (UIX-007).
	ListRolesByPolicy(ctx context.Context, policyUUID uuid.UUID, tenantID int64) ([]RoleServiceDataResult, error)
	// CountByStatus counts the tenant's live roles; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// ActiveNonSystemRoles returns those of roleIDs that are tenantID's live,
	// active, non-system roles: the ones a self-service grant may name.
	ActiveNonSystemRoles(ctx context.Context, tenantID int64, roleIDs []int64) ([]shared.RoleRef, error)
	// PermissionNamesByRoleID lists the names of the role's live permissions.
	PermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error)
	// RoleIDInTenant returns the id of tenantID's role roleUUID, or 0 when it has none.
	RoleIDInTenant(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (int64, error)
	// RoleIsActive reports whether roleID is active; a deactivated role cannot be assigned.
	RoleIsActive(ctx context.Context, roleID int64) (bool, error)
	// RolePermissionRefs lists the role's live permissions, active or not.
	RolePermissionRefs(ctx context.Context, roleID int64) ([]shared.PermissionRef, error)
}

type roleService struct {
	db                 *gorm.DB
	roleRepo           RoleRepository
	permissionRepo     PermissionRepository
	rolePermissionRepo RolePermissionRepository
	policyRepo         PolicyRepository
	rolePolicyRepo     RolePolicyRepository
	actors             ActorReader
	tenants            TenantIDReader
	authzInvalidator   AuthorizationTokenInvalidator
	authEventService   authevent.AuthEventService
	eventService       event.EventService
	audit              *auditlog.Recorder
}

// RoleServiceDeps are the role service's collaborators. Audit is required
// (ARC-002). PolicyRepo and RolePolicyRepo nil make role→policy attach and
// detach fail closed (IAM-008); AuthEvents, EventService and AuthzInvalidator
// may be nil.
type RoleServiceDeps struct {
	DB                 *gorm.DB
	RoleRepo           RoleRepository
	PermissionRepo     PermissionRepository
	RolePermissionRepo RolePermissionRepository
	PolicyRepo         PolicyRepository
	RolePolicyRepo     RolePolicyRepository
	Actors             ActorReader
	Tenants            TenantIDReader
	AuthEvents         authevent.AuthEventService
	EventService       event.EventService
	AuthzInvalidator   AuthorizationTokenInvalidator
	Audit              *auditlog.Recorder
}

// NewRoleService builds the role service.
func NewRoleService(d RoleServiceDeps) (RoleService, error) {
	if d.Audit == nil {
		return nil, errors.New("iam: role service needs an audit recorder")
	}
	inv := d.AuthzInvalidator
	if inv == nil {
		inv = noopAuthorizationTokenInvalidator{}
	}
	return &roleService{
		db:                 d.DB,
		roleRepo:           d.RoleRepo,
		permissionRepo:     d.PermissionRepo,
		rolePermissionRepo: d.RolePermissionRepo,
		policyRepo:         d.PolicyRepo,
		rolePolicyRepo:     d.RolePolicyRepo,
		actors:             d.Actors,
		tenants:            d.Tenants,
		authzInvalidator:   inv,
		authEventService:   authevent.OrNoop(d.AuthEvents),
		eventService:       d.EventService,
		audit:              d.Audit,
	}, nil
}

// Keys of the flat audit snapshots (PLT-043).
const (
	auditKeyName        = "name"
	auditKeyDescription = "description"
	auditKeyStatus      = "status"
	auditKeyIsSystem    = "is_system"
)

// roleAuditSnapshot is the audited view of a role: one flat snake_case map of
// the non-secret fields a reviewer compares, for create, update and set_status.
// It is the same key style as userAuditSnapshot (PLT-043).
func roleAuditSnapshot(r *Role) map[string]any {
	if r == nil {
		return nil
	}
	return map[string]any{
		auditKeyName: r.Name, auditKeyDescription: r.Description, auditKeyStatus: r.Status,
		"is_default": r.IsDefault, auditKeyIsSystem: r.IsSystem,
	}
}

// recordRole writes the audit row of a successful role mutation.
func (s *roleService) recordRole(ctx context.Context, tenantID int64, action string, roleUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "role",
		ResourceID: roleUUID.String(), ResourceUUID: &roleUUID, Change: change,
	})
}

func (s *roleService) Get(ctx context.Context, filter RoleServiceGetFilter) (*RoleServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "role.list")
	defer span.End()

	roleFilter := RoleRepositoryGetFilter(filter)

	// Query paginated roles
	result, err := s.roleRepo.FindPaginated(ctx, roleFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list roles failed")
		return nil, err
	}

	roles := make([]RoleServiceDataResult, len(result.Data))
	for i, r := range result.Data {
		roles[i] = *toRoleServiceDataResult(&r)
	}

	span.SetStatus(codes.Ok, "")
	return &RoleServiceGetResult{
		Data:       roles,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *roleService) GetByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.get")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	role, err := s.roleRepo.FindByUUID(ctx, roleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get role failed")
		return nil, err
	}
	if role == nil {
		span.SetStatus(codes.Error, "get role failed")
		return nil, apperror.NewNotFound("role")
	}

	// Validate tenant ownership
	if role.TenantID != tenantID {
		span.SetStatus(codes.Error, "get role failed")
		return nil, apperror.NewNotFound("role")
	}

	span.SetStatus(codes.Ok, "")
	return toRoleServiceDataResult(role), nil
}

func (s *roleService) GetRolePermissions(ctx context.Context, filter RoleServiceGetPermissionsFilter) (*RoleServiceGetPermissionsResult, error) {
	ctx, span := tracer.Start(ctx, "role.listPermissions")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", filter.RoleUUID.String()), attribute.Int64("tenant.id", filter.TenantID))

	// Verify role exists and belongs to tenant
	role, err := s.roleRepo.FindByUUID(ctx, filter.RoleUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list role permissions failed")
		return nil, err
	}
	if role == nil {
		span.SetStatus(codes.Error, "list role permissions failed")
		return nil, apperror.NewNotFound("role")
	}
	if role.TenantID != filter.TenantID {
		span.SetStatus(codes.Error, "list role permissions failed")
		return nil, apperror.NewNotFound("role")
	}

	// Build repository filter
	repoFilter := RoleRepositoryGetPermissionsFilter{
		RoleUUID:  filter.RoleUUID,
		Status:    filter.Status,
		Page:      filter.Page,
		Limit:     filter.Limit,
		SortBy:    filter.SortBy,
		SortOrder: filter.SortOrder,
	}

	// Query paginated permissions
	result, err := s.roleRepo.GetPermissionsByRoleUUID(ctx, repoFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list role permissions failed")
		return nil, err
	}

	// Map to service result
	permissions := make([]PermissionServiceDataResult, len(result.Data))
	for i, p := range result.Data {
		permissions[i] = *toPermissionServiceDataResult(&p)
	}

	span.SetStatus(codes.Ok, "")
	return &RoleServiceGetPermissionsResult{
		Data:       permissions,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *roleService) Create(ctx context.Context, name string, description string, isDefault bool, isSystem bool, status string, tenantUUID string, actor RoleActor) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.create")
	defer span.End()
	span.SetAttributes(attribute.String("tenant.uuid", tenantUUID))

	var createdRole *Role
	var capturedTenantID int64
	// nil when the actor is a service principal: the event/audit actor column is
	// a user FK, and inventing a user row for a machine would be a forgery. The
	// service name is carried in the auth-event description instead.
	var capturedActorID *int64

	// Transaction
	var res *RoleServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Parse tenant UUID
		tenantUUIDParsed, err := uuid.Parse(tenantUUID)
		if err != nil {
			return apperror.NewValidation("invalid tenant UUID")
		}

		// Validate tenant exists
		targetTenantID, err := s.tenants.TenantIDByUUID(txCtx, tenantUUIDParsed)
		if err != nil || targetTenantID == 0 {
			return apperror.NewNotFound("tenant")
		}
		targetTenant := &Tenant{TenantID: targetTenantID}

		// Resolve WHO is creating this role. A human actor is looked up and
		// checked against the tenant, as always. A service principal has no user
		// row to check — the gRPC handler has already pinned its token to this
		// tenant (iamRoleMutationActor), which is the only tenant boundary a
		// machine token has.
		switch {
		case actor.UserUUID != nil:
			actorUser, err := s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.NewNotFoundWithReason("actor user not found")
			}
			if err := validateActorTenant(txCtx, actorUser, targetTenant); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			// Role wiring by the orchestrator — nothing user-scoped to validate.
		default:
			// Fail closed: a mutation with no principal has no attribution and no
			// tenant boundary to check.
			return apperror.NewForbidden("role creation requires an acting principal")
		}
		capturedTenantID = targetTenant.TenantID

		// Check if role already exist
		existingRole, err := s.roleRepo.FindByNameAndTenantID(txCtx, name, targetTenant.TenantID)
		if err != nil {
			return err
		}
		if existingRole != nil {
			return apperror.NewConflict(name + " role already exist")
		}

		// Create role
		newRole := &Role{
			Name:        name,
			Description: description,
			IsDefault:   isDefault,
			IsSystem:    isSystem,
			Status:      status,
			TenantID:    targetTenant.TenantID,
		}

		_, err = s.roleRepo.CreateOrUpdate(txCtx, newRole)
		if err != nil {
			return err
		}

		createdRole = newRole

		// Emit role.created integration event inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeRoleCreated, 1, targetTenant.TenantID,
			).SetActor(capturedActorID).SetSubject(&createdRole.RoleUUID, "role")); emitErr != nil {
				return emitErr
			}
		}

		res = toRoleServiceDataResult(createdRole)
		s.recordRole(txCtx, capturedTenantID, "role.create", res.RoleUUID, auditlog.Change{After: roleAuditSnapshot(createdRole)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create role failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    capturedTenantID,
		ActorUserID: capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(roleMutationDescription("Role created", createdRole.Name, actor)),
	})
	return res, nil
}

// roleMutationDescription names the acting service in the auth-event trail
// when there is no user to attribute the change to: with actor_user_id NULL the
// description is the only place the record answers "who did this".
func roleMutationDescription(verb string, roleName string, actor RoleActor) string {
	if actor.ServiceName != "" {
		return fmt.Sprintf("%s: %s (by service %s)", verb, roleName, actor.ServiceName)
	}
	return fmt.Sprintf("%s: %s", verb, roleName)
}

func (s *roleService) Update(ctx context.Context, roleUUID uuid.UUID, tenantID int64, name string, description string, isDefault bool, isSystem bool, status string, actor RoleActor) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.update")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedRole *Role
	// nil when the actor is a service principal — see Create.
	var capturedActorID *int64

	// Transaction
	var res *RoleServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Find existing role
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID, "Tenant")
		if err != nil {
			return err
		}
		if role == nil {
			return apperror.NewNotFound("role")
		}

		// Validate tenant ownership
		if role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}

		// Resolve WHO is updating this role — see Create for the split. A service
		// principal's tenant boundary was enforced by the gRPC handler
		// (iamRoleMutationActor); there is no user membership to validate here.
		switch {
		case actor.UserUUID != nil:
			actorUser, err := s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.NewNotFoundWithReason("actor user not found")
			}
			if err := validateActorTenant(txCtx, actorUser, role.Tenant); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			// Role wiring by the orchestrator — nothing user-scoped to validate.
		default:
			return apperror.NewForbidden("role update requires an acting principal")
		}

		// Check if role is a system record
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}

		// If role name is changed, check if duplicate
		if role.Name != name {
			existingRole, err := s.roleRepo.FindByNameAndTenantID(txCtx, name, role.TenantID)
			if err != nil {
				return err
			}
			if existingRole != nil && existingRole.RoleUUID != roleUUID {
				return apperror.NewConflict(name + " role already exists")
			}
		}

		// The audit row of an update holds what it replaced (PLT-043).
		beforeSnapshot := roleAuditSnapshot(role)

		// Track changed fields
		var changed []string
		if role.Name != name {
			changed = append(changed, "name")
		}
		if role.Description != description {
			changed = append(changed, "description")
		}
		if role.Status != status {
			changed = append(changed, "status")
		}

		// Update role. is_default/is_system are protected, system-managed flags
		// (set during seeding/registration, toggled only via their dedicated
		// repo methods) — a general update must NOT change them, so an ordinary
		// name/description/status edit can't silently downgrade a default or
		// system role. The isDefault/isSystem params are intentionally not applied.
		_ = isDefault
		_ = isSystem
		role.Name = name
		role.Description = description
		role.Status = status

		// Write only the edited columns: a full-row save would put back a stale
		// copy of every other column a concurrent writer changed (DAT-013).
		_, err = s.roleRepo.UpdateByID(txCtx, role.RoleID, map[string]any{
			"name": name, "description": description, "status": status,
		})
		if err != nil {
			return err
		}

		updatedRole = role

		// Emit role.updated integration event inside the transaction
		if s.eventService != nil && len(changed) > 0 {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeRoleUpdated, 1, tenantID,
			).SetActor(capturedActorID).
				SetSubject(&updatedRole.RoleUUID, "role").
				SetChangedFields(changed...)); emitErr != nil {
				return emitErr
			}
		}

		res = toRoleServiceDataResult(updatedRole)
		s.recordRole(txCtx, tenantID, "role.update", roleUUID, auditlog.Change{Before: beforeSnapshot, After: roleAuditSnapshot(role)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update role failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateRoleChange(ctx, updatedRole.RoleID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate role sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected role sessions", err)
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
		Description: ptr.Ptr(roleMutationDescription("Role updated", updatedRole.Name, actor)),
	})
	return res, nil
}

func (s *roleService) SetStatusByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64, status string, actorUserUUID uuid.UUID) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedRole *Role
	var capturedActorID int64

	// Transaction
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {

		// Find existing role
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID, "Tenant")
		if err != nil {
			return err
		}
		if role == nil {
			return apperror.NewNotFound("role")
		}

		// Validate tenant ownership
		if role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}

		// Get actor user with user identities for tenant validation
		actorUser, err := s.actors.FindActor(txCtx, actorUserUUID)
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}

		// Validate tenant access permissions
		if err := validateActorTenant(txCtx, actorUser, role.Tenant); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		// Check if role is a system record
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}
		// The default role is the auto-assigned registration role — deactivating
		// it would break new-user onboarding for the tenant.
		if role.IsDefault && status != shared.StatusActive {
			return apperror.NewValidation("default role cannot be deactivated")
		}

		// Update role
		previousStatus := role.Status
		role.Status = status

		_, err = s.roleRepo.UpdateByID(txCtx, role.RoleID, map[string]any{"status": status})
		if err != nil {
			return err
		}

		updatedRole = role

		s.recordRole(txCtx, tenantID, "role.set_status", roleUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set role status failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateRoleChange(ctx, updatedRole.RoleID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate role sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected role sessions", err)
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Role status set to %s: %s", status, updatedRole.Name)),
	})
	return toRoleServiceDataResult(updatedRole), nil
}

func (s *roleService) DeleteByUUID(ctx context.Context, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.delete")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	// Check role existence
	role, err := s.roleRepo.FindByUUID(ctx, roleUUID, "Tenant")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete role failed")
		return nil, err
	}
	if role == nil {
		span.SetStatus(codes.Error, "delete role failed")
		return nil, apperror.NewNotFound("role")
	}

	// Validate tenant ownership
	if role.TenantID != tenantID {
		span.SetStatus(codes.Error, "delete role failed")
		return nil, apperror.NewNotFound("role")
	}

	// Get actor user with user identities for tenant validation
	actorUser, err := s.actors.FindActor(ctx, actorUserUUID)
	if err != nil || actorUser == nil {
		span.SetStatus(codes.Error, "delete role failed")
		return nil, apperror.NewNotFoundWithReason("actor user not found")
	}

	// Validate tenant access permissions
	if err := validateActorTenant(ctx, actorUser, role.Tenant); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete role failed")
		return nil, err
	}

	// Check if role is a system record
	if role.IsSystem {
		span.SetStatus(codes.Error, "delete role failed")
		return nil, apperror.NewValidation("system role is not allowed to be deleted")
	}
	// The default role is the auto-assigned registration role — deleting it
	// would break new-user onboarding for the tenant.
	if role.IsDefault {
		span.SetStatus(codes.Error, "delete role failed")
		return nil, apperror.NewValidation("default role cannot be deleted")
	}

	// Delete role + emit role.deleted atomically; cache invalidation and the
	// audit log run after the commit.
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.roleRepo.DeleteByUUID(txCtx, roleUUID); err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeRoleDeleted, 1, tenantID,
			).SetActor(&actorUser.UserID).SetSubject(&role.RoleUUID, "role")); emitErr != nil {
				return emitErr
			}
		}
		s.recordRole(txCtx, tenantID, "role.delete", roleUUID, auditlog.Change{Before: map[string]any{"id": roleUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete role failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateRoleChange(ctx, role.RoleID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate role sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected role sessions", err)
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &actorUser.UserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Role deleted: %s", role.Name)),
	})
	return toRoleServiceDataResult(role), nil
}

// assertNoPrivilegeEscalation refuses to attach a permission the actor does not
// already hold.
//
// Without this, "may I edit roles?" silently means "may I hold any permission?":
// an admin with only role:permission:create could attach tenant:delete or
// user:delete to a role they hold and become super-admin on their next request,
// because PermissionMiddleware matches on the permission NAME reachable through
// the caller's roles. Requiring the actor to already hold what they grant is the
// standard containment rule — a super-admin is seeded with every administrative
// permission, so it does not restrict them, and it needs no special case.
//
// Only elevated (management-plane) permissions are gated: account:…:self and
// public:… confer nothing beyond the holder's own account.
func (s *roleService) assertNoPrivilegeEscalation(ctx context.Context, actorUserID, tenantID int64, granting []Permission) error {
	refs := make([]shared.PermissionRef, 0, len(granting))
	for _, p := range granting {
		refs = append(refs, shared.PermissionRef{ID: p.PermissionID, Name: p.Name})
	}
	if shared.FirstElevatedPermission(shared.PermissionNames(refs)) == "" {
		return nil
	}

	held, err := s.actors.EffectivePermissions(ctx, actorUserID, tenantID)
	if err != nil {
		// Fail CLOSED: an unreadable actor permission set must not be read as
		// "holds everything".
		return apperror.NewInternal("could not resolve the acting user's permissions", err)
	}

	if unheld := shared.FirstUnheldElevatedPermissionRef(refs, held); unheld != "" {
		return apperror.NewForbidden(fmt.Sprintf(
			"you cannot grant %q because you do not hold it", unheld))
	}
	return nil
}

// assertServiceMayWirePermissions is the permission boundary for a service
// actor wiring a role (IAM-013): its policy must allow this call's action on
// each permission's MRN (mrn:auth:<tenant>::permission/<name>). Holding the
// action alone used to let a service attach any permission of the tenant,
// tenant:delete included. A policy resource of "*" still allows everything.
func assertServiceMayWirePermissions(ctx context.Context, role *Role, permissions []Permission) error {
	tenantName := ""
	if role.Tenant != nil {
		tenantName = role.Tenant.Name
	}
	for _, p := range permissions {
		res := mrn.MRN{Service: "auth", Tenant: tenantName, ResourcePath: "permission/" + p.Name}.String()
		if err := middleware.GRPCAuthorizeResource(ctx, res); err != nil {
			return apperror.NewForbidden(fmt.Sprintf("this service may not attach %q: its policy does not allow it on %s", p.Name, res))
		}
	}
	return nil
}

func (s *roleService) AddRolePermissions(ctx context.Context, roleUUID uuid.UUID, tenantID int64, permissionUUIDs []uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.addPermissions")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	var roleWithPermissions *Role
	// nil when the actor is a service principal — see Create.
	var capturedActorID *int64

	// Transaction
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Find existing role
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID, "Tenant")
		if err != nil {
			return err
		}
		if role == nil {
			return apperror.NewNotFound("role")
		}

		// Validate tenant ownership
		if role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}

		// Resolve WHO is attaching these permissions — see Create for the split.
		// A service principal's tenant boundary was enforced by the gRPC handler
		// (iamRoleMutationActor). The privilege-escalation guard below is
		// user-actor-only by construction: it contains a human borrowing role
		// editing to grant themselves a permission they do not hold, via a role
		// they hold. A service principal authenticates as a service, never holds
		// roles, and cannot self-elevate through one — its grant is the PDP
		// decision on role:permission:create, pinned to its own tenant.
		var actorUser *shared.ActorRef
		switch {
		case actor.UserUUID != nil:
			actorUser, err = s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.NewNotFoundWithReason("actor user not found")
			}
			if err := validateActorTenant(txCtx, actorUser, role.Tenant); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			// Role wiring by the orchestrator — nothing user-scoped to validate.
		default:
			return apperror.NewForbidden("adding role permissions requires an acting principal")
		}

		// Check if role is a system record
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}

		// Convert UUIDs to strings for the repository method
		permissionUUIDStrings := make([]string, len(permissionUUIDs))
		for i, uuid := range permissionUUIDs {
			permissionUUIDStrings[i] = uuid.String()
		}

		// Find permissions by UUIDs scoped to the tenant
		permissions, err := s.permissionRepo.FindByUUIDsAndTenantID(txCtx, permissionUUIDStrings, role.TenantID)
		if err != nil {
			return err
		}

		// Validate that all permissions were found
		if len(permissions) != len(permissionUUIDs) {
			return apperror.NewNotFoundWithReason("one or more permissions not found")
		}

		if actorUser != nil {
			if err := s.assertNoPrivilegeEscalation(txCtx, actorUser.UserID, role.TenantID, permissions); err != nil {
				return err
			}
		} else if err := assertServiceMayWirePermissions(txCtx, role, permissions); err != nil {
			return err
		}

		// Create role-permission associations using the dedicated repository
		for _, permission := range permissions {

			// Check if association already exists
			existing, err := s.rolePermissionRepo.FindByRoleAndPermission(txCtx, role.RoleID, permission.PermissionID)
			if err != nil {
				return err
			}

			// Skip if association already exists
			if existing != nil {
				continue
			}

			// Create new role-permission association
			rolePermission := &RolePermission{
				RoleID:       role.RoleID,
				PermissionID: permission.PermissionID,
			}

			_, err = s.rolePermissionRepo.Create(txCtx, rolePermission)
			if err != nil {
				return err
			}
		}

		// Fetch the role with permissions for the response
		roleWithPermissions, err = s.roleRepo.FindByUUID(txCtx, roleUUID, "Permissions")
		if err != nil {
			return err
		}

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeRolePermissionsChanged, 1, tenantID,
			).SetActor(capturedActorID).SetSubject(&roleWithPermissions.RoleUUID, "role").
				SetChangedFields("permissions")); emitErr != nil {
				return emitErr
			}
		}
		s.recordRole(txCtx, tenantID, "role.add_permissions", roleUUID, auditlog.Change{After: map[string]any{"permissions": permissionUUIDs}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "add role permissions failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateRoleChange(ctx, roleWithPermissions.RoleID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate role sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected role sessions", err)
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzChange,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(roleMutationDescription("Permissions added to role", roleWithPermissions.Name, actor)),
	})
	return toRoleServiceDataResult(roleWithPermissions), nil
}

func (s *roleService) RemoveRolePermissions(ctx context.Context, roleUUID uuid.UUID, tenantID int64, permissionUUID uuid.UUID, actor RoleActor) (*RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.removePermissions")
	defer span.End()
	span.SetAttributes(attribute.String("role.uuid", roleUUID.String()), attribute.Int64("tenant.id", tenantID))

	var roleWithPermissions *Role
	// nil when the actor is a service principal — see Create.
	var capturedActorID *int64

	// Transaction
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Find existing role
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID, "Tenant")
		if err != nil {
			return err
		}
		if role == nil {
			return apperror.NewNotFound("role")
		}

		// Validate tenant ownership
		if role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}

		// Resolve WHO is detaching this permission — see Create for the split.
		// Removing a permission is rewiring, not destruction: the role and the
		// permission both survive, so the orchestrator may do it in its own
		// tenant (the handler pinned the token there).
		switch {
		case actor.UserUUID != nil:
			actorUser, err := s.actors.FindActor(txCtx, *actor.UserUUID)
			if err != nil || actorUser == nil {
				return apperror.NewNotFoundWithReason("actor user not found")
			}
			if err := validateActorTenant(txCtx, actorUser, role.Tenant); err != nil {
				return err
			}
			capturedActorID = &actorUser.UserID
		case actor.ServiceName != "":
			// Role wiring by the orchestrator — nothing user-scoped to validate.
		default:
			return apperror.NewForbidden("removing a role permission requires an acting principal")
		}

		// Check if role is a system record
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}

		// Find permission by UUID
		permission, err := s.permissionRepo.FindByUUID(txCtx, permissionUUID.String())
		if err != nil {
			return err
		}
		if permission == nil {
			return apperror.NewNotFound("permission")
		}
		if permission.TenantID != role.TenantID {
			return apperror.NewNotFound("permission")
		}

		// Check if association exists
		existing, err := s.rolePermissionRepo.FindByRoleAndPermission(txCtx, role.RoleID, permission.PermissionID)
		if err != nil {
			return err
		}

		// Skip if association doesn't exist
		if existing == nil {
			// Association doesn't exist, but we'll still return success for idempotency
			roleWithPermissions, err = s.roleRepo.FindByUUID(txCtx, roleUUID, "Permissions")
			if err != nil {
				return err
			}
			s.recordRole(txCtx, tenantID, "role.remove_permission", roleUUID, auditlog.Change{After: map[string]any{"removed_permission": permissionUUID.String()}})
			return nil
		}

		// Remove the role-permission association
		err = s.rolePermissionRepo.RemoveByRoleAndPermission(txCtx, role.RoleID, permission.PermissionID)
		if err != nil {
			return err
		}

		// Fetch the role with permissions for the response
		roleWithPermissions, err = s.roleRepo.FindByUUID(txCtx, roleUUID, "Permissions")
		if err != nil {
			return err
		}

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeRolePermissionsChanged, 1, tenantID,
			).SetActor(capturedActorID).SetSubject(&roleWithPermissions.RoleUUID, "role").
				SetChangedFields("permissions")); emitErr != nil {
				return emitErr
			}
		}
		s.recordRole(txCtx, tenantID, "role.remove_permission", roleUUID, auditlog.Change{After: map[string]any{"removed_permission": permissionUUID.String()}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "remove role permissions failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateRoleChange(ctx, roleWithPermissions.RoleID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate role sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected role sessions", err)
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzChange,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(roleMutationDescription("Permission removed from role", roleWithPermissions.Name, actor)),
	})
	return toRoleServiceDataResult(roleWithPermissions), nil
}

// Reponse builder
func toRoleServiceDataResult(role *Role) *RoleServiceDataResult {
	if role == nil {
		return nil
	}

	result := &RoleServiceDataResult{
		RoleUUID:    role.RoleUUID,
		Name:        role.Name,
		Description: role.Description,
		IsDefault:   role.IsDefault,
		IsSystem:    role.IsSystem,
		Status:      role.Status,
		CreatedAt:   role.CreatedAt,
		UpdatedAt:   role.UpdatedAt,
	}

	if role.Permissions != nil {
		permissions := make([]PermissionServiceDataResult, len(role.Permissions))
		for i, p := range role.Permissions {
			permissions[i] = *toPermissionServiceDataResult(&p)
		}
		result.Permissions = &permissions
	}

	return result
}

func ValidateTenantAccess(actor *shared.ActorRef, target *Tenant) error {
	var ids []int64
	if actor != nil {
		ids = actor.TenantIDs
	}
	var targetID int64
	if target != nil {
		targetID = target.TenantID
	}
	return tenancy.ActorAccess(actor != nil, ids, target != nil, targetID)
}

// validateActorTenant is ValidateTenantAccess, except that root IT granted
// the target tenant by the cross-tenant rule passes (MTN-004). Only
// middleware.AuthorizeCrossTenant grants that; a same-tenant call stays strict.
func validateActorTenant(ctx context.Context, actor *shared.ActorRef, target *Tenant) error {
	if target != nil && middleware.RootITOn(ctx, target.TenantID) {
		return nil
	}
	return ValidateTenantAccess(actor, target)
}

func (s *roleService) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return s.roleRepo.CountByStatus(ctx, tenantID, status)
}
