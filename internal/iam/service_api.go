package iam

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type APIServiceDataResult struct {
	APIUUID     uuid.UUID
	Name        string
	DisplayName string
	Description string
	Identifier  string
	Service     *ServiceServiceDataResult
	Status      string
	IsSystem    bool
	// IncludePermissionsInToken: see API.IncludePermissionsInToken.
	IncludePermissionsInToken bool
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
}

type APIServiceGetFilter struct {
	Search      *string
	TenantID    int64
	Name        *string
	DisplayName *string
	Identifier  *string
	ServiceID   *int64
	Status      []string
	IsSystem    *bool
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type APIServiceGetResult struct {
	Data       []APIServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type APIService interface {
	Get(ctx context.Context, filter APIServiceGetFilter) (*APIServiceGetResult, error)
	GetByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*APIServiceDataResult, error)
	GetServiceIDByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (int64, error)
	// Create registers an API. identifier is its audience; empty generates a URN.
	Create(ctx context.Context, tenantID int64, name string, displayName string, description string, status string, isSystem bool, serviceUUID string, identifier string) (*APIServiceDataResult, error)
	Update(ctx context.Context, apiUUID uuid.UUID, tenantID int64, name string, displayName string, description string, status string, serviceUUID string, includePermissionsInToken *bool) (*APIServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64, status string) (*APIServiceDataResult, error)
	DeleteByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*APIServiceDataResult, error)
	// APIIDInTenant returns the id of tenantID's API apiUUID, or 0 when it has none.
	APIIDInTenant(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (int64, error)
}

type apiService struct {
	db               *gorm.DB
	apiRepo          APIRepository
	serviceRepo      ServiceRepository
	eventService     event.EventService
	authzInvalidator AuthorizationTokenInvalidator
	audit            *auditlog.Recorder
}

// APIServiceDeps are the API service's collaborators. EventService may be nil
// (no domain events); AuthzInvalidator may be nil (no cache/session drop on
// delete, DAT-009); Audit is required (ARC-002).
type APIServiceDeps struct {
	DB               *gorm.DB
	APIRepo          APIRepository
	ServiceRepo      ServiceRepository
	EventService     event.EventService
	AuthzInvalidator AuthorizationTokenInvalidator
	Audit            *auditlog.Recorder
}

// NewAPIService builds the API service.
func NewAPIService(d APIServiceDeps) (APIService, error) {
	if d.Audit == nil {
		return nil, errors.New("iam: api service needs an audit recorder")
	}
	inv := d.AuthzInvalidator
	if inv == nil {
		inv = noopAuthorizationTokenInvalidator{}
	}
	return &apiService{
		db:               d.DB,
		apiRepo:          d.APIRepo,
		serviceRepo:      d.ServiceRepo,
		eventService:     d.EventService,
		authzInvalidator: inv,
		audit:            d.Audit,
	}, nil
}

// recordAPI writes the audit row of a successful API mutation.
func (s *apiService) recordAPI(ctx context.Context, tenantID int64, action string, apiUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "api",
		ResourceID: apiUUID.String(), ResourceUUID: &apiUUID, Change: change,
	})
}

func (s *apiService) Get(ctx context.Context, filter APIServiceGetFilter) (*APIServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "api.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	apiFilter := APIRepositoryGetFilter(filter)

	result, err := s.apiRepo.FindPaginated(ctx, apiFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch apis")
		return nil, err
	}

	apis := make([]APIServiceDataResult, len(result.Data))
	for i, api := range result.Data {
		apis[i] = *toAPIServiceDataResult(&api)
	}

	span.SetStatus(codes.Ok, "")
	return &APIServiceGetResult{
		Data:       apis,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *apiService) GetByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*APIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "api.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	api, err := s.apiRepo.FindByUUIDAndTenantID(ctx, apiUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch api")
		return nil, err
	}
	if api == nil {
		span.SetStatus(codes.Error, "api not found")
		return nil, apperror.NewNotFound("api")
	}

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(api), nil
}

func (s *apiService) GetServiceIDByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "api.getServiceID")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()))

	service, err := s.serviceRepo.FindByUUID(ctx, serviceUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch service")
		return 0, apperror.NewNotFound("service")
	}
	if service == nil {
		span.SetStatus(codes.Error, "service not found")
		return 0, apperror.NewNotFound("service")
	}
	if service.TenantID != tenantID {
		span.SetStatus(codes.Error, "service not found")
		return 0, apperror.NewNotFound("service")
	}

	span.SetStatus(codes.Ok, "")
	return service.ServiceID, nil
}

func (s *apiService) Create(ctx context.Context, tenantID int64, name string, displayName string, description string, status string, isSystem bool, serviceUUID string, identifier string) (*APIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "api.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.name", name),
	)

	var createdAPI *API

	var res *APIServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if api already exists
		existingAPI, err := s.apiRepo.FindByName(txCtx, name, tenantID)
		if err != nil {
			return err
		}
		if existingAPI != nil {
			return &apperror.ConflictError{Reason: "an API named " + name + " already exists", ExistingID: existingAPI.APIUUID.String()}
		}

		// Check if service exist
		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUID)
		if err != nil || service == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("service"))
		}
		// Tenant isolation: the referenced service must belong to the caller's
		// tenant, otherwise an API could be created against another tenant's service.
		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}

		// The identifier is the audience tokens are minted for. A generated one is
		// a URN so RFC 8707 `resource` can name it (ECO-017).
		if identifier == "" {
			idSuffix, err := crypto.GenerateIdentifier(12)
			if err != nil {
				return err
			}
			identifier = "urn:maintainerd:api:" + idSuffix
		} else {
			// Global, not per tenant: every tenant shares one issuer, so a second
			// tenant holding the same identifier could mint tokens for it (MTN-002).
			existing, err := s.apiRepo.FindByIdentifier(txCtx, identifier)
			if err != nil {
				return err
			}
			if existing != nil {
				return identifierTaken(existing, tenantID)
			}
		}

		// Create api
		newAPI := &API{
			Name:        name,
			DisplayName: displayName,
			Description: description,
			Identifier:  identifier,
			ServiceID:   service.ServiceID,
			TenantID:    tenantID,
			Status:      status,
			IsSystem:    isSystem,
		}

		_, err = s.apiRepo.CreateOrUpdate(txCtx, newAPI)
		if err != nil {
			return err
		}

		// Fetch API with Service preloaded
		createdAPI, err = s.apiRepo.FindByUUID(txCtx, newAPI.APIUUID, "Service")
		if err != nil {
			return err
		}

		// Emit api.created inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeAPICreated, 1, tenantID,
			).SetSubject(&createdAPI.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}

		res = toAPIServiceDataResult(createdAPI)
		s.recordAPI(txCtx, tenantID, "api.create", res.APIUUID, auditlog.Change{After: toAPIResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create api")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *apiService) Update(ctx context.Context, apiUUID uuid.UUID, tenantID int64, name string, displayName string, description string, status string, serviceUUID string, includePermissionsInToken *bool) (*APIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "api.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedAPI *API

	var res *APIServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Get api and validate tenant ownership
		api, err := s.apiRepo.FindByUUIDAndTenantID(txCtx, apiUUID, tenantID)
		if err != nil {
			return err
		}
		if api == nil {
			return apperror.NewNotFound("api")
		}

		// Check if API is a system record (critical for app functionality)
		if api.IsSystem {
			return apperror.NewValidation("system API cannot be updated")
		}

		// Validate service exists
		serviceUUIDParsed, err := uuid.Parse(serviceUUID)
		if err != nil {
			return apperror.NewValidation("invalid service UUID format")
		}

		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUIDParsed)
		if err != nil || service == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("service"))
		}

		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}

		// Check if api already exist
		if api.Name != name {
			existingAPI, err := s.apiRepo.FindByName(txCtx, name, tenantID)
			if err != nil {
				return err
			}
			if existingAPI != nil && existingAPI.APIUUID != apiUUID {
				return apperror.NewConflict("an API named " + name + " already exists")
			}
		}

		// Permission names are unique per service (IAM-003); moving the API must
		// not bring a name the target service already defines.
		if api.ServiceID != service.ServiceID {
			collisions, err := s.apiRepo.CountPermissionNameCollisions(txCtx, api.APIID, service.ServiceID)
			if err != nil {
				return err
			}
			if collisions > 0 {
				return apperror.NewConflict("the target service already defines a permission with the same name as one of this api's permissions")
			}
		}

		// Set values
		api.Name = name
		api.DisplayName = displayName
		api.Description = description
		api.Status = status
		if includePermissionsInToken != nil {
			api.IncludePermissionsInToken = *includePermissionsInToken
		}
		api.ServiceID = service.ServiceID // Update the service assignment
		// api.Service is the association preloaded when the API was fetched. Moving
		// only the FK left it pointing at the OLD service, and the handler serialises
		// it — so reassigning an API answered 200 with the previous service.
		api.Service = service

		// Update
		_, err = s.apiRepo.CreateOrUpdate(txCtx, api)
		if err != nil {
			return err
		}

		updatedAPI = api

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeAPIUpdated, 1, tenantID,
			).SetSubject(&api.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}
		res = toAPIServiceDataResult(updatedAPI)
		s.recordAPI(txCtx, tenantID, "api.update", apiUUID, auditlog.Change{After: toAPIResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update api")
		return nil, err
	}
	// An API's status and service place its permissions in users' PDP policy
	// sets (IAM-029).
	s.authzInvalidator.InvalidatePolicySets(ctx)

	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *apiService) SetStatusByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64, status string) (*APIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "api.setStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.status", status),
	)

	var updatedAPI *API

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Get api and validate tenant ownership
		api, err := s.apiRepo.FindByUUIDAndTenantID(txCtx, apiUUID, tenantID)
		if err != nil {
			return err
		}
		if api == nil {
			return apperror.NewNotFound("api")
		}

		// Check if API is a system record (critical for app functionality)
		if api.IsSystem {
			return apperror.NewValidation("system API status cannot be updated")
		}

		previousStatus := api.Status
		api.Status = status

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		_, err = s.apiRepo.UpdateByID(txCtx, api.APIID, map[string]any{"status": status})
		if err != nil {
			return err
		}

		updatedAPI = api

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeAPIStatusChanged, 1, tenantID,
			).SetSubject(&api.APIUUID, "api").SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}
		s.recordAPI(txCtx, tenantID, "api.set_status", apiUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update api status")
		return nil, err
	}
	s.authzInvalidator.InvalidatePolicySets(ctx)

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(updatedAPI), nil
}

func (s *apiService) DeleteByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*APIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "api.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	// Get api and validate tenant ownership
	api, err := s.apiRepo.FindByUUIDAndTenantID(ctx, apiUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch api")
		return nil, err
	}
	if api == nil {
		span.SetStatus(codes.Error, "api not found")
		return nil, apperror.NewNotFound("api")
	}

	// Check if API is a system record (critical for app functionality)
	if api.IsSystem {
		span.SetStatus(codes.Error, "system API cannot be deleted")
		return nil, apperror.NewValidation("system API cannot be deleted")
	}

	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		// Cascade to the API's permissions. The FK carries ON DELETE CASCADE, but the
		// API is SOFT-deleted, so the FK never fires: the permissions would survive
		// pointing at a dead API, still attached to roles and clients, and
		// still resolvable into tokens.
		if err := tx.Model(&Permission{}).
			Where("api_id = ? AND tenant_id = ? AND deleted_at IS NULL", api.APIID, tenantID).
			Update("deleted_at", time.Now()).Error; err != nil {
			return err
		}
		if err := s.apiRepo.DeleteByUUIDAndTenantID(txCtx, apiUUID, tenantID); err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeAPIDeleted, 1, tenantID,
			).SetSubject(&api.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}
		s.recordAPI(txCtx, tenantID, "api.delete", apiUUID, auditlog.Change{Before: map[string]any{"id": apiUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete api")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateAPIChange(ctx, api.APIID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate api permission sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected permission sessions", err)
	}
	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(api), nil
}

// Reponse builder
func toAPIServiceDataResult(api *API) *APIServiceDataResult {
	if api == nil {
		return nil
	}

	result := &APIServiceDataResult{
		APIUUID:                   api.APIUUID,
		Name:                      api.Name,
		DisplayName:               api.DisplayName,
		Description:               api.Description,
		Identifier:                api.Identifier,
		Status:                    api.Status,
		IsSystem:                  api.IsSystem,
		IncludePermissionsInToken: api.IncludePermissionsInToken,
		CreatedAt:                 api.CreatedAt,
		UpdatedAt:                 api.UpdatedAt,
	}

	if api.Service != nil {
		result.Service = &ServiceServiceDataResult{
			ServiceUUID: api.Service.ServiceUUID,
			Name:        api.Service.Name,
			DisplayName: api.Service.DisplayName,
			Description: api.Service.Description,
			Version:     api.Service.Version,
			IsSystem:    api.Service.IsSystem,
			Status:      api.Service.Status,
			APICount:    0, // Not needed in API context
			PolicyCount: 0, // Not needed in API context
			CreatedAt:   api.Service.CreatedAt,
			UpdatedAt:   api.Service.UpdatedAt,
		}
	}

	return result
}

// identifierTaken is the conflict for an API identifier already in use. It
// names the existing API only within the caller's tenant: another tenant's
// API stays unnamed, so the error is no cross-tenant oracle (ECO-037).
func identifierTaken(existing *API, tenantID int64) error {
	conflict := &apperror.ConflictError{Reason: "an API with this identifier already exists; identifiers are unique across all tenants"}
	if existing.TenantID == tenantID {
		conflict.ExistingID = existing.APIUUID.String()
	}
	return conflict
}
