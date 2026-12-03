package iam

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"go.opentelemetry.io/otel"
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
}

type apiService struct {
	db               *gorm.DB
	apiRepo          APIRepository
	serviceRepo      ServiceRepository
	eventService     event.EventService
	authzInvalidator AuthorizationTokenInvalidator
}

// SetAPIAuthzInvalidator wires the cache/session invalidation an API delete
// needs, since it removes every permission of the API (DAT-009).
func SetAPIAuthzInvalidator(svc APIService, inv AuthorizationTokenInvalidator) {
	if impl, ok := svc.(*apiService); ok && inv != nil {
		impl.authzInvalidator = inv
	}
}

func NewAPIService(
	db *gorm.DB,
	apiRepo APIRepository,
	serviceRepo ServiceRepository,
	eventService ...event.EventService,
) APIService {
	evtSvc := event.EventService(nil)
	if len(eventService) > 0 {
		evtSvc = eventService[0]
	}
	return &apiService{
		db:               db,
		apiRepo:          apiRepo,
		serviceRepo:      serviceRepo,
		eventService:     evtSvc,
		authzInvalidator: noopAuthorizationTokenInvalidator{},
	}
}

func (s *apiService) Get(ctx context.Context, filter APIServiceGetFilter) (*APIServiceGetResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	apiFilter := APIRepositoryGetFilter(filter)

	result, err := s.apiRepo.FindPaginated(apiFilter)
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
	_, span := otel.Tracer("service").Start(ctx, "api.get")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	api, err := s.apiRepo.FindByUUIDAndTenantID(apiUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch api")
		return nil, err
	}
	if api == nil {
		span.SetStatus(codes.Error, "api not found")
		return nil, apperror.NewNotFound("api not found")
	}

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(api), nil
}

func (s *apiService) GetServiceIDByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (int64, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.getServiceID")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()))

	service, err := s.serviceRepo.FindByUUID(serviceUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch service")
		return 0, apperror.NewNotFound("service not found")
	}
	if service == nil {
		span.SetStatus(codes.Error, "service not found")
		return 0, apperror.NewNotFound("service not found")
	}
	if service.TenantID != tenantID {
		span.SetStatus(codes.Error, "service not found")
		return 0, apperror.NewNotFound("service not found")
	}

	span.SetStatus(codes.Ok, "")
	return service.ServiceID, nil
}

func (s *apiService) Create(ctx context.Context, tenantID int64, name string, displayName string, description string, status string, isSystem bool, serviceUUID string, identifier string) (*APIServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.create")
	defer span.End()
	span.SetAttributes(
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.name", name),
	)

	var createdAPI *API

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAPIRepo := s.apiRepo.WithTx(tx)
		txServiceRepo := s.serviceRepo.WithTx(tx)

		// Check if api already exists
		existingAPI, err := txAPIRepo.FindByName(name, tenantID)
		if err != nil {
			return err
		}
		if existingAPI != nil {
			return apperror.NewConflict(name + " api already exists")
		}

		// Check if service exist
		service, err := txServiceRepo.FindByUUID(serviceUUID)
		if err != nil || service == nil {
			return apperror.NewNotFound("service not found")
		}
		// Tenant isolation: the referenced service must belong to the caller's
		// tenant, otherwise an API could be created against another tenant's service.
		if service.TenantID != tenantID {
			return apperror.NewNotFoundWithReason("service not found or access denied")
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
			existing, err := txAPIRepo.FindByIdentifier(identifier)
			if err != nil {
				return err
			}
			if existing != nil {
				return apperror.NewConflict("an api with this identifier already exists; api identifiers are unique across all tenants")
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

		_, err = txAPIRepo.CreateOrUpdate(newAPI)
		if err != nil {
			return err
		}

		// Fetch API with Service preloaded
		createdAPI, err = txAPIRepo.FindByUUID(newAPI.APIUUID, "Service")
		if err != nil {
			return err
		}

		// Emit api.created inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeAPICreated, 1, tenantID,
			).SetSubject(&createdAPI.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create api")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(createdAPI), nil
}

func (s *apiService) Update(ctx context.Context, apiUUID uuid.UUID, tenantID int64, name string, displayName string, description string, status string, serviceUUID string, includePermissionsInToken *bool) (*APIServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.update")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedAPI *API

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAPIRepo := s.apiRepo.WithTx(tx)
		txServiceRepo := s.serviceRepo.WithTx(tx)

		// Get api and validate tenant ownership
		api, err := txAPIRepo.FindByUUIDAndTenantID(apiUUID, tenantID)
		if err != nil {
			return err
		}
		if api == nil {
			return apperror.NewNotFoundWithReason("api not found or access denied")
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

		service, err := txServiceRepo.FindByUUID(serviceUUIDParsed)
		if err != nil || service == nil {
			return apperror.NewNotFound("service not found")
		}

		if service.TenantID != tenantID {
			return apperror.NewNotFoundWithReason("service not found or access denied")
		}

		// Check if api already exist
		if api.Name != name {
			existingAPI, err := txAPIRepo.FindByName(name, tenantID)
			if err != nil {
				return err
			}
			if existingAPI != nil && existingAPI.APIUUID != apiUUID {
				return apperror.NewConflict(name + " api already exists")
			}
		}

		// Permission names are unique per service (IAM-003); moving the API must
		// not bring a name the target service already defines.
		if api.ServiceID != service.ServiceID {
			collisions, err := txAPIRepo.CountPermissionNameCollisions(api.APIID, service.ServiceID)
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
		_, err = txAPIRepo.CreateOrUpdate(api)
		if err != nil {
			return err
		}

		updatedAPI = api

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeAPIUpdated, 1, tenantID,
			).SetSubject(&api.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update api")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(updatedAPI), nil
}

func (s *apiService) SetStatusByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64, status string) (*APIServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.setStatus")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.status", status),
	)

	var updatedAPI *API

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAPIRepo := s.apiRepo.WithTx(tx)

		// Get api and validate tenant ownership
		api, err := txAPIRepo.FindByUUIDAndTenantID(apiUUID, tenantID)
		if err != nil {
			return err
		}
		if api == nil {
			return apperror.NewNotFoundWithReason("api not found or access denied")
		}

		// Check if API is a system record (critical for app functionality)
		if api.IsSystem {
			return apperror.NewValidation("system API status cannot be updated")
		}

		api.Status = status

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		_, err = txAPIRepo.UpdateByID(api.APIID, map[string]any{"status": status})
		if err != nil {
			return err
		}

		updatedAPI = api

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeAPIStatusChanged, 1, tenantID,
			).SetSubject(&api.APIUUID, "api").SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update api status")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toAPIServiceDataResult(updatedAPI), nil
}

func (s *apiService) DeleteByUUID(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (*APIServiceDataResult, error) {
	_, span := otel.Tracer("service").Start(ctx, "api.delete")
	defer span.End()
	span.SetAttributes(
		attribute.String("api.uuid", apiUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	// Get api and validate tenant ownership
	api, err := s.apiRepo.FindByUUIDAndTenantID(apiUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch api")
		return nil, err
	}
	if api == nil {
		span.SetStatus(codes.Error, "api not found or access denied")
		return nil, apperror.NewNotFoundWithReason("api not found or access denied")
	}

	// Check if API is a system record (critical for app functionality)
	if api.IsSystem {
		span.SetStatus(codes.Error, "system API cannot be deleted")
		return nil, apperror.NewValidation("system API cannot be deleted")
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Cascade to the API's permissions. The FK carries ON DELETE CASCADE, but the
		// API is SOFT-deleted, so the FK never fires: the permissions would survive
		// pointing at a dead API, still attached to roles and clients, and
		// still resolvable into tokens.
		if err := tx.Model(&Permission{}).
			Where("api_id = ? AND tenant_id = ? AND deleted_at IS NULL", api.APIID, tenantID).
			Update("deleted_at", time.Now()).Error; err != nil {
			return err
		}
		if err := s.apiRepo.WithTx(tx).DeleteByUUIDAndTenantID(apiUUID, tenantID); err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(ctx, tx, event.NewIntegrationEvent(
				event.EventTypeAPIDeleted, 1, tenantID,
			).SetSubject(&api.APIUUID, "api")); emitErr != nil {
				return emitErr
			}
		}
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
