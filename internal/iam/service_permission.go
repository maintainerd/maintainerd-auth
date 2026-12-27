package iam

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type PermissionServiceDataResult struct {
	PermissionUUID uuid.UUID
	Name           string
	Description    string
	API            *APIServiceDataResult
	Status         string
	IsSystem       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type PermissionServiceGetFilter struct {
	Search      *string
	TenantID    int64
	Name        *string
	Description *string
	APIUUID     *string
	RoleUUID    *string
	ClientUUID  *string
	Status      *string
	IsSystem    *bool
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type PermissionServiceGetResult struct {
	Data       []PermissionServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type PermissionService interface {
	Get(ctx context.Context, filter PermissionServiceGetFilter) (*PermissionServiceGetResult, error)
	GetByUUID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, name string, description string, status string, isSystem bool, apiUUID string) (*PermissionServiceDataResult, error)
	Update(ctx context.Context, permissionUUID uuid.UUID, tenantID int64, name string, description string, status string) (*PermissionServiceDataResult, error)
	// SetActiveStatusByUUID is gone: zero-caller, and it TOGGLED rather than setting
	// a status, so a retried call silently reversed itself. Both the REST and gRPC
	// status routes go through SetStatus, which takes the target status explicitly.
	SetStatus(ctx context.Context, permissionUUID uuid.UUID, tenantID int64, status string) (*PermissionServiceDataResult, error)
	DeleteByUUID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error)
	// PermissionInTenant returns tenantID's permission permissionUUID, or nil.
	PermissionInTenant(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*shared.APIPermissionRef, error)
}

type permissionService struct {
	db               *gorm.DB
	permissionRepo   PermissionRepository
	apiRepo          APIRepository
	roleRepo         RoleRepository
	authzInvalidator AuthorizationTokenInvalidator
	eventService     event.EventService
	audit            *auditlog.Recorder
}

// PermissionServiceDeps are the permission service's collaborators.
// EventService and AuthzInvalidator may be nil; Audit is required (ARC-002).
type PermissionServiceDeps struct {
	DB               *gorm.DB
	PermissionRepo   PermissionRepository
	APIRepo          APIRepository
	RoleRepo         RoleRepository
	EventService     event.EventService
	AuthzInvalidator AuthorizationTokenInvalidator
	Audit            *auditlog.Recorder
}

// NewPermissionService builds the permission service.
func NewPermissionService(d PermissionServiceDeps) (PermissionService, error) {
	if d.Audit == nil {
		return nil, errors.New("iam: permission service needs an audit recorder")
	}
	inv := d.AuthzInvalidator
	if inv == nil {
		inv = noopAuthorizationTokenInvalidator{}
	}
	return &permissionService{
		db:               d.DB,
		permissionRepo:   d.PermissionRepo,
		apiRepo:          d.APIRepo,
		roleRepo:         d.RoleRepo,
		authzInvalidator: inv,
		eventService:     d.EventService,
		audit:            d.Audit,
	}, nil
}

// recordPermission writes the audit row of a successful permission mutation.
func (s *permissionService) recordPermission(ctx context.Context, tenantID int64, action string, permissionUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "permission",
		ResourceID: permissionUUID.String(), ResourceUUID: &permissionUUID, Change: change,
	})
}

func (s *permissionService) Get(ctx context.Context, filter PermissionServiceGetFilter) (*PermissionServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "permission.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))
	var apiID *int64
	var roleID *int64

	// Get api if uuid exist
	if filter.APIUUID != nil {
		apiUUID, err := uuid.Parse(*filter.APIUUID)
		if err != nil {
			return nil, apperror.NewNotFound("api")
		}
		api, err := s.apiRepo.FindByUUIDAndTenantID(ctx, apiUUID, filter.TenantID)
		if err != nil || api == nil {
			return nil, apperror.OnMiss(err, apperror.NewNotFound("api"))
		}
		apiID = &api.APIID
	}

	// Get role if uuid exist
	if filter.RoleUUID != nil {
		roleUUID, err := uuid.Parse(*filter.RoleUUID)
		if err != nil {
			return nil, apperror.NewNotFound("role")
		}
		role, err := s.roleRepo.FindByUUIDAndTenantID(ctx, roleUUID, filter.TenantID)
		if err != nil || role == nil {
			return nil, apperror.OnMiss(err, apperror.NewNotFound("role"))
		}
		roleID = &role.RoleID
	}

	// Note: ClientUUID filtering is no longer supported in the new hierarchical structure
	// Auth client permissions are now managed through the client_apis -> client_permissions relationship
	// Use the auth client API endpoints instead: /clients/{client_uuid}/apis/{api_uuid}/permissions
	if filter.ClientUUID != nil {
		return nil, apperror.NewValidation("auth client filtering is no longer supported - use auth client API endpoints instead")
	}

	// Build query filter
	queryFilter := PermissionRepositoryGetFilter{
		Search:      filter.Search,
		TenantID:    filter.TenantID,
		Name:        filter.Name,
		Description: filter.Description,
		APIID:       apiID,
		RoleID:      roleID,
		Status:      filter.Status,
		IsSystem:    filter.IsSystem,
		Page:        filter.Page,
		Limit:       filter.Limit,
		SortBy:      filter.SortBy,
		SortOrder:   filter.SortOrder,
	}

	result, err := s.permissionRepo.FindPaginated(ctx, queryFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list permissions failed")
		return nil, err
	}

	// Build response data
	resData := make([]PermissionServiceDataResult, len(result.Data))
	for i, rdata := range result.Data {
		resData[i] = *toPermissionServiceDataResult(&rdata)
	}

	return &PermissionServiceGetResult{
		Data:       resData,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *permissionService) GetByUUID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "permission.get")
	defer span.End()
	span.SetAttributes(attribute.String("permission.uuid", permissionUUID.String()), attribute.Int64("tenant.id", tenantID))
	permission, err := s.permissionRepo.FindByUUIDAndTenantID(ctx, permissionUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get permission failed")
		return nil, err
	}
	if permission == nil {
		return nil, apperror.NewNotFound("permission")
	}
	span.SetStatus(codes.Ok, "")
	return toPermissionServiceDataResult(permission), nil
}

func (s *permissionService) Create(ctx context.Context, tenantID int64, name string, description string, status string, isSystem bool, apiUUID string) (*PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "permission.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))
	var createdPermission *Permission

	var res *PermissionServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Parse and validate API UUID
		apiUUIDParsed, err := uuid.Parse(apiUUID)
		if err != nil {
			return apperror.NewValidation("invalid api uuid")
		}

		// Check if api exists and belongs to the same tenant
		api, err := s.apiRepo.FindByUUIDAndTenantID(txCtx, apiUUIDParsed, tenantID)
		if err != nil {
			return err
		}
		if api == nil {
			return apperror.NewNotFound("api")
		}
		// A system API's permission set is the platform's own control surface; a
		// tenant-authored permission underneath it would appear in that API's set and
		// in every client_apis grant derived from it.
		if api.IsSystem {
			return apperror.NewValidation("permissions cannot be added to a system API")
		}

		// Permission names are unique inside the service boundary, not the whole
		// tenant. Two services may both define a local name such as
		// "users:read:all"; a second API under the same service may not.
		existingPermission, err := s.permissionRepo.FindByNameAndServiceID(txCtx, name, tenantID, api.ServiceID)
		if err != nil {
			return err
		}
		if existingPermission != nil {
			return apperror.NewConflict("a permission named " + name + " already exists for this service")
		}

		// Create permission
		newPermission := &Permission{
			Name:        name,
			Description: description,
			TenantID:    tenantID,
			APIID:       api.APIID,
			Status:      status,
			IsSystem:    isSystem,
		}

		_, err = s.permissionRepo.CreateOrUpdate(txCtx, newPermission)
		if err != nil {
			return err
		}

		// Fetch permission with api preloaded
		createdPermission, err = s.permissionRepo.FindByUUIDAndTenantID(txCtx, newPermission.PermissionUUID, tenantID)
		if err != nil {
			return err
		}

		// Emit permission.created integration event inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypePermissionCreated, 1, tenantID,
			).SetSubject(&createdPermission.PermissionUUID, "permission")); emitErr != nil {
				return emitErr
			}
		}

		res = toPermissionServiceDataResult(createdPermission)
		s.recordPermission(txCtx, tenantID, "permission.create", res.PermissionUUID, auditlog.Change{After: toPermissionResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create permission failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *permissionService) Update(ctx context.Context, permissionUUID uuid.UUID, tenantID int64, name string, description string, status string) (*PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "permission.update")
	defer span.End()
	span.SetAttributes(attribute.String("permission.uuid", permissionUUID.String()), attribute.Int64("tenant.id", tenantID))
	var updatedPermission *Permission

	var res *PermissionServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Get permission and validate tenant ownership
		permission, err := s.permissionRepo.FindByUUIDAndTenantID(txCtx, permissionUUID, tenantID)
		if err != nil {
			return err
		}
		if permission == nil {
			return apperror.NewNotFound("permission")
		}

		if permission.IsSystem {
			return apperror.NewValidation("system permission cannot be updated")
		}

		// Check if permission already exist
		if permission.Name != name {
			if permission.API == nil {
				return apperror.NewInternal("permission API service boundary missing", errors.New("permission API preload is nil"))
			}
			existingPermission, err := s.permissionRepo.FindByNameAndServiceID(txCtx, name, tenantID, permission.API.ServiceID)
			if err != nil {
				return err
			}
			if existingPermission != nil && existingPermission.PermissionUUID != permissionUUID {
				return apperror.NewConflict("a permission named " + name + " already exists for this service")
			}
		}

		// Track changed fields
		var changed []string
		if permission.Name != name {
			changed = append(changed, "name")
		}
		if permission.Description != description {
			changed = append(changed, "description")
		}
		if permission.Status != status {
			changed = append(changed, "status")
		}

		// Set values
		permission.Name = name
		permission.Description = description
		permission.Status = status

		// Update
		_, err = s.permissionRepo.CreateOrUpdate(txCtx, permission)
		if err != nil {
			return err
		}

		updatedPermission = permission

		// Emit permission.updated integration event inside the transaction
		if s.eventService != nil && len(changed) > 0 {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypePermissionUpdated, 1, tenantID,
			).SetSubject(&updatedPermission.PermissionUUID, "permission").
				SetChangedFields(changed...)); emitErr != nil {
				return emitErr
			}
		}

		res = toPermissionServiceDataResult(updatedPermission)
		s.recordPermission(txCtx, tenantID, "permission.update", permissionUUID, auditlog.Change{After: toPermissionResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update permission failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidatePermissionChange(ctx, updatedPermission.PermissionID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate permission sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected permission sessions", err)
	}
	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *permissionService) SetStatus(ctx context.Context, permissionUUID uuid.UUID, tenantID int64, status string) (*PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "permission.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("permission.uuid", permissionUUID.String()), attribute.Int64("tenant.id", tenantID))
	var updatedPermission *Permission

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {

		// Get permission and validate tenant ownership
		permission, err := s.permissionRepo.FindByUUIDAndTenantID(txCtx, permissionUUID, tenantID)
		if err != nil {
			return err
		}
		if permission == nil {
			return apperror.NewNotFound("permission")
		}
		// Update and DeleteByUUID both guard this; SetStatus was the one mutation that
		// did not, so a system permission could be deactivated.
		if permission.IsSystem {
			return apperror.NewValidation("system permissions cannot be modified")
		}

		// Set status
		previousStatus := permission.Status
		permission.Status = status

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		_, err = s.permissionRepo.UpdateByID(txCtx, permission.PermissionID, map[string]any{"status": status})
		if err != nil {
			return err
		}

		updatedPermission = permission
		s.recordPermission(txCtx, tenantID, "permission.set_status", permissionUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set status failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidatePermissionChange(ctx, updatedPermission.PermissionID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate permission sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected permission sessions", err)
	}
	span.SetStatus(codes.Ok, "")
	return toPermissionServiceDataResult(updatedPermission), nil
}

func (s *permissionService) DeleteByUUID(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "permission.delete")
	defer span.End()
	span.SetAttributes(attribute.String("permission.uuid", permissionUUID.String()), attribute.Int64("tenant.id", tenantID))
	// Get permission and validate tenant ownership
	permission, err := s.permissionRepo.FindByUUIDAndTenantID(ctx, permissionUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete permission failed")
		return nil, err
	}
	if permission == nil {
		return nil, apperror.NewNotFound("permission")
	}

	if permission.IsSystem {
		return nil, apperror.NewValidation("system permission cannot be deleted")
	}

	// Delete + event emission commit together; cache invalidation runs after.
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.permissionRepo.DeleteByUUIDAndTenantID(txCtx, permissionUUID, tenantID); err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypePermissionDeleted, 1, tenantID,
			).SetSubject(&permission.PermissionUUID, "permission")); emitErr != nil {
				return emitErr
			}
		}
		s.recordPermission(txCtx, tenantID, "permission.delete", permissionUUID, auditlog.Change{Before: map[string]any{"id": permissionUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete permission failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidatePermissionChange(ctx, permission.PermissionID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate permission sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected permission sessions", err)
	}
	span.SetStatus(codes.Ok, "")
	return toPermissionServiceDataResult(permission), nil
}

// Reponse builder
func toPermissionServiceDataResult(permission *Permission) *PermissionServiceDataResult {
	if permission == nil {
		return nil
	}

	result := &PermissionServiceDataResult{
		PermissionUUID: permission.PermissionUUID,
		Name:           permission.Name,
		Description:    permission.Description,
		Status:         permission.Status,
		IsSystem:       permission.IsSystem,
		CreatedAt:      permission.CreatedAt,
		UpdatedAt:      permission.UpdatedAt,
	}

	if permission.API != nil {
		result.API = &APIServiceDataResult{
			APIUUID:     permission.API.APIUUID,
			Name:        permission.API.Name,
			DisplayName: permission.API.DisplayName,
			Description: permission.API.Description,
			Identifier:  permission.API.Identifier,
			Status:      permission.API.Status,
			CreatedAt:   permission.API.CreatedAt,
			UpdatedAt:   permission.API.UpdatedAt,
		}
	}

	return result
}
