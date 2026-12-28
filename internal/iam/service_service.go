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
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type ServiceServiceDataResult struct {
	ServiceUUID uuid.UUID
	Name        string
	DisplayName string
	Description string
	Version     string
	IsSystem    bool
	Status      string
	APICount    int64
	PolicyCount int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ServiceServiceGetFilter struct {
	Search      *string
	Name        *string
	DisplayName *string
	Description *string
	Version     *string
	IsSystem    *bool
	Status      []string
	TenantID    *int64
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type ServiceServiceGetResult struct {
	Data       []ServiceServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type ServiceService interface {
	Get(ctx context.Context, filter ServiceServiceGetFilter) (*ServiceServiceGetResult, error)
	GetByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error)
	Create(ctx context.Context, name string, displayName string, description string, version string, isSystem bool, status string, tenantID int64) (*ServiceServiceDataResult, error)
	Update(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, name string, displayName string, description string, version string, isSystem bool, status string) (*ServiceServiceDataResult, error)
	SetStatusByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, status string) (*ServiceServiceDataResult, error)
	DeleteByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error)
	// actorUserID is the human making the change, or nil for a service principal
	// (whose grant is the PDP decision on the RPC itself).
	AssignPolicy(ctx context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, actorUserID *int64) error
	// A human (non-nil actorUserID) may not detach policies from an is_system service.
	RemovePolicy(ctx context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, actorUserID *int64) error
	// CountByStatus counts the tenant's live services; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// ServiceInTenant returns nil, nil when tenantID has no live service serviceUUID.
	ServiceInTenant(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*shared.ServiceRef, error)
	// ServiceNameInTenant returns the name of tenantID's live service serviceID,
	// or "" when it has none.
	ServiceNameInTenant(ctx context.Context, serviceID, tenantID int64) (string, error)
	// ServicePolicyDocuments returns the documents of the service's live policies.
	ServicePolicyDocuments(ctx context.Context, serviceID int64) ([][]byte, error)
}

type serviceService struct {
	db                *gorm.DB
	serviceRepo       ServiceRepository
	apiRepo           APIRepository
	servicePolicyRepo ServicePolicyRepository
	policyRepo        PolicyRepository
	actors            ActorReader // nil → a human may attach no elevated action (fail closed)
	authEventService  authevent.AuthEventService
	eventService      event.EventService
	authzInvalidator  AuthorizationTokenInvalidator
	audit             *auditlog.Recorder
}

// ServiceServiceDeps are the service service's collaborators. Audit is
// required (ARC-002). Actors nil means a human may attach no elevated action
// to a service (IAM-002, fail closed); AuthEvents, EventService and
// AuthzInvalidator may be nil.
type ServiceServiceDeps struct {
	DB                *gorm.DB
	ServiceRepo       ServiceRepository
	APIRepo           APIRepository
	ServicePolicyRepo ServicePolicyRepository
	PolicyRepo        PolicyRepository
	Actors            ActorReader
	AuthEvents        authevent.AuthEventService
	EventService      event.EventService
	AuthzInvalidator  AuthorizationTokenInvalidator
	Audit             *auditlog.Recorder
}

// NewServiceService builds the service service.
func NewServiceService(d ServiceServiceDeps) (ServiceService, error) {
	if d.Audit == nil {
		return nil, errors.New("iam: service service needs an audit recorder")
	}
	inv := d.AuthzInvalidator
	if inv == nil {
		inv = noopAuthorizationTokenInvalidator{}
	}
	return &serviceService{
		db:                d.DB,
		serviceRepo:       d.ServiceRepo,
		apiRepo:           d.APIRepo,
		servicePolicyRepo: d.ServicePolicyRepo,
		policyRepo:        d.PolicyRepo,
		actors:            d.Actors,
		authEventService:  authevent.OrNoop(d.AuthEvents),
		eventService:      d.EventService,
		authzInvalidator:  inv,
		audit:             d.Audit,
	}, nil
}

// recordService writes the audit row of a successful service mutation.
func (s *serviceService) recordService(ctx context.Context, tenantID int64, action string, serviceUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "service",
		ResourceID: serviceUUID.String(), ResourceUUID: &serviceUUID, Change: change,
	})
}

func (s *serviceService) Get(ctx context.Context, filter ServiceServiceGetFilter) (*ServiceServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "list")
	defer span.End()

	serviceFilter := ServiceRepositoryGetFilter{
		Search:      filter.Search,
		Name:        filter.Name,
		DisplayName: filter.DisplayName,
		Description: filter.Description,
		Version:     filter.Version,
		IsSystem:    filter.IsSystem,
		Status:      filter.Status,
		TenantID:    filter.TenantID,
		Page:        filter.Page,
		Limit:       filter.Limit,
		SortBy:      filter.SortBy,
		SortOrder:   filter.SortOrder,
	}

	result, err := s.serviceRepo.FindPaginated(ctx, serviceFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list services failed")
		return nil, err
	}

	var filterTenantID int64
	if filter.TenantID != nil {
		filterTenantID = *filter.TenantID
	}

	// Two COUNT queries PER ROW was 200+ round trips for a page of 100, and both
	// errors were discarded — a DB failure rendered as api_count: 0 inside a 200,
	// which is a silent wrong answer rather than a visible one.
	apiCounts, policyCounts, countErr := s.countsForServices(ctx, result.Data, filterTenantID)
	if countErr != nil {
		span.RecordError(countErr)
		span.SetStatus(codes.Error, "counting service children failed")
		return nil, countErr
	}

	services := make([]ServiceServiceDataResult, len(result.Data))
	for i, svc := range result.Data {
		services[i] = *s.toServiceServiceDataResultWithCounts(
			&svc, apiCounts[svc.ServiceID], policyCounts[svc.ServiceID])
	}

	span.SetStatus(codes.Ok, "")
	return &ServiceServiceGetResult{
		Data:       services,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *serviceService) GetByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.Int64("tenant.id", tenantID))

	service, err := s.serviceRepo.FindByUUID(ctx, serviceUUID)
	if err != nil || service == nil {
		span.SetStatus(codes.Error, "service not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("service"))
	}

	if service.TenantID != tenantID {
		span.SetStatus(codes.Error, "service not found")
		return nil, apperror.NewNotFound("service")
	}

	span.SetStatus(codes.Ok, "")
	return s.toServiceServiceDataResult(ctx, service, tenantID), nil
}

func (s *serviceService) Create(ctx context.Context, name string, displayName string, description string, version string, isSystem bool, status string, tenantID int64) (*ServiceServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	var createdService *Service

	var res *ServiceServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if service already exists for this tenant
		existingService, err := s.serviceRepo.FindByNameAndTenantID(txCtx, name, tenantID)
		if err != nil {
			return err
		}
		if existingService != nil {
			return apperror.NewConflict("a service named " + name + " already exists")
		}

		// Create service
		newService := &Service{
			TenantID:    tenantID,
			Name:        name,
			DisplayName: displayName,
			Description: description,
			Version:     version,
			IsSystem:    isSystem,
			Status:      status,
		}

		_, err = s.serviceRepo.CreateOrUpdate(txCtx, newService)
		if err != nil {
			return err
		}

		createdService = newService

		// Emit service.created inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeServiceCreated, 1, tenantID,
			).SetSubject(&createdService.ServiceUUID, "service")); emitErr != nil {
				return emitErr
			}
		}

		// In the transaction: a read through the outer ctx needs a second pool
		// connection while this one is held (OAU-041). The counts are
		// presentational and their errors are swallowed.
		res = s.toServiceServiceDataResult(txCtx, createdService, tenantID)
		s.recordService(txCtx, tenantID, "service.create", res.ServiceUUID, auditlog.Change{After: toServiceResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create service failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *serviceService) Update(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, name string, displayName string, description string, version string, isSystem bool, status string) (*ServiceServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "update")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedService *Service

	var res *ServiceServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUID)
		if err != nil || service == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("service"))
		}

		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}

		// Check if service is a system record (critical for app functionality)
		if service.IsSystem {
			return apperror.NewValidation("system service cannot be updated")
		}

		if service.Name != name {
			// Tenant-scoped, matching the uq_services_tenant_name index. A global lookup
			// refused a legitimate rename whenever another tenant used the name, and
			// leaked that tenant's service names through the 409.
			existingService, err := s.serviceRepo.FindByNameAndTenantID(txCtx, name, tenantID)
			if err != nil {
				return err
			}
			if existingService != nil && existingService.ServiceUUID != serviceUUID {
				return apperror.NewConflict("a service named " + name + " already exists")
			}
		}

		service.Name = name
		service.DisplayName = displayName
		service.Description = description
		service.Version = version
		service.IsSystem = isSystem
		service.Status = status

		_, err = s.serviceRepo.CreateOrUpdate(txCtx, service)
		if err != nil {
			return err
		}

		updatedService = service

		// Emit service.updated inside the mutation transaction so the data
		// change and the event commit (or roll back) together.
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeServiceUpdated, 1, tenantID,
			).SetSubject(&service.ServiceUUID, "service")); emitErr != nil {
				return emitErr
			}
		}
		// In the transaction: a read through the outer ctx needs a second pool
		// connection while this one is held (OAU-041). The counts are
		// presentational and their errors are swallowed.
		res = s.toServiceServiceDataResult(txCtx, updatedService, tenantID)
		s.recordService(txCtx, tenantID, "service.update", serviceUUID, auditlog.Change{After: toServiceResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update service failed")
		return nil, err
	}

	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *serviceService) SetStatusByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, status string) (*ServiceServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedService *Service

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUID)
		if err != nil || service == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("service"))
		}

		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}

		// Check if service is a system record (critical for app functionality)
		if service.IsSystem {
			return apperror.NewValidation("system service status cannot be updated")
		}

		previousStatus := service.Status
		service.Status = status

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		_, err = s.serviceRepo.UpdateByID(txCtx, service.ServiceID, map[string]any{"status": status})
		if err != nil {
			return err
		}

		updatedService = service

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeServiceStatusChanged, 1, tenantID,
			).SetSubject(&service.ServiceUUID, "service").SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}
		s.recordService(txCtx, tenantID, "service.set_status", serviceUUID, auditlog.Change{
			Before: map[string]any{auditKeyStatus: previousStatus}, After: map[string]any{auditKeyStatus: status},
		})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set service status failed")
		return nil, err
	}

	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	return s.toServiceServiceDataResult(ctx, updatedService, tenantID), nil
}

func (s *serviceService) DeleteByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*ServiceServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "delete")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.Int64("tenant.id", tenantID))

	service, err := s.serviceRepo.FindByUUID(ctx, serviceUUID)
	if err != nil || service == nil {
		span.SetStatus(codes.Error, "service not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("service"))
	}

	if service.TenantID != tenantID {
		span.SetStatus(codes.Error, "service not found")
		return nil, apperror.NewNotFound("service")
	}

	// Check if service is a system record (critical for app functionality)
	if service.IsSystem {
		span.SetStatus(codes.Error, "system service cannot be deleted")
		return nil, apperror.NewValidation("system service cannot be deleted")
	}

	// Wrap delete + event emission in one transaction so they commit together.
	var apiIDs []int64
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		// Cascade down the ownership chain: service → apis → permissions. Both FKs
		// carry ON DELETE CASCADE, but every level is SOFT-deleted so the FKs never
		// fire. Without this the APIs and their permissions survive the service and
		// stay grantable.
		deletedAt := time.Now()
		if err := tx.Model(&API{}).
			Where("service_id = ? AND tenant_id = ? AND deleted_at IS NULL", service.ServiceID, tenantID).
			Pluck("api_id", &apiIDs).Error; err != nil {
			return err
		}
		if len(apiIDs) > 0 {
			if err := tx.Model(&Permission{}).
				Where("api_id IN ? AND deleted_at IS NULL", apiIDs).
				Update("deleted_at", deletedAt).Error; err != nil {
				return err
			}
			if err := tx.Model(&API{}).
				Where("api_id IN ? AND deleted_at IS NULL", apiIDs).
				Update("deleted_at", deletedAt).Error; err != nil {
				return err
			}
		}
		if err := s.serviceRepo.DeleteByUUID(txCtx, serviceUUID); err != nil {
			return err
		}
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeServiceDeleted, 1, tenantID,
			).SetSubject(&service.ServiceUUID, "service")); emitErr != nil {
				return emitErr
			}
		}
		s.recordService(txCtx, tenantID, "service.delete", serviceUUID, auditlog.Change{Before: map[string]any{"id": serviceUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete service failed")
		return nil, err
	}

	if err := s.authzInvalidator.InvalidateAPIChange(ctx, apiIDs...); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "invalidate service permission sessions failed")
		return nil, apperror.NewInternal("failed to invalidate affected permission sessions", err)
	}
	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	return s.toServiceServiceDataResult(ctx, service, tenantID), nil
}

// Helper function to convert Service to ServiceServiceDataResult with counts
// countsForServices resolves the API and policy counts for a whole page in two
// grouped queries rather than two per row (DAT-021).
func (s *serviceService) countsForServices(ctx context.Context, services []Service, tenantID int64) (map[int64]int64, map[int64]int64, error) {
	return serviceCounts(ctx, s.apiRepo, s.serviceRepo, services, tenantID)
}

func serviceCounts(ctx context.Context, apiRepo APIRepository, serviceRepo ServiceRepository, services []Service, tenantID int64) (map[int64]int64, map[int64]int64, error) {
	if len(services) == 0 {
		return map[int64]int64{}, map[int64]int64{}, nil
	}
	ids := make([]int64, len(services))
	for i := range services {
		ids[i] = services[i].ServiceID
	}
	apiCounts, err := apiRepo.CountByServiceIDs(ctx, ids, tenantID)
	if err != nil {
		return nil, nil, err
	}
	policyCounts, err := serviceRepo.CountPoliciesByServiceIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	return apiCounts, policyCounts, nil
}

// toServiceServiceDataResultWithCounts maps a service using counts the caller has
// already resolved.
func (s *serviceService) toServiceServiceDataResultWithCounts(service *Service, apiCount, policyCount int64) *ServiceServiceDataResult {
	return &ServiceServiceDataResult{
		ServiceUUID: service.ServiceUUID,
		Name:        service.Name,
		DisplayName: service.DisplayName,
		Description: service.Description,
		Version:     service.Version,
		IsSystem:    service.IsSystem,
		Status:      service.Status,
		APICount:    apiCount,
		PolicyCount: policyCount,
		CreatedAt:   service.CreatedAt,
		UpdatedAt:   service.UpdatedAt,
	}
}

// toServiceServiceDataResult is the single-item path, where two extra queries is
// fine. Errors are still swallowed here deliberately: a count is presentational, and
// failing a successful create/update over it would be worse than showing zero.
func (s *serviceService) toServiceServiceDataResult(ctx context.Context, service *Service, tenantID int64) *ServiceServiceDataResult {
	// Get API count for this service scoped to the caller's tenant
	apiCount, _ := s.apiRepo.CountByServiceID(ctx, service.ServiceID, tenantID)

	// Get policy count for this service
	policyCount, _ := s.serviceRepo.CountPoliciesByServiceID(ctx, service.ServiceID)

	return &ServiceServiceDataResult{
		ServiceUUID: service.ServiceUUID,
		Name:        service.Name,
		DisplayName: service.DisplayName,
		Description: service.Description,
		Version:     service.Version,
		IsSystem:    service.IsSystem,
		Status:      service.Status,
		APICount:    apiCount,
		PolicyCount: policyCount,
		CreatedAt:   service.CreatedAt,
		UpdatedAt:   service.UpdatedAt,
	}
}

func (s *serviceService) AssignPolicy(ctx context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, actorUserID *int64) error {
	ctx, span := tracer.Start(ctx, "assignPolicy")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if service exists
		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUID)
		if err != nil {
			return err
		}
		if service == nil {
			return apperror.NewNotFound("service")
		}
		// Tenant isolation: the service must belong to the caller's tenant,
		// otherwise a tenant could attach/detach its policy on another tenant's
		// service.
		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}
		// Check if policy exists and belongs to the same tenant
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}
		// Check if assignment already exists
		existing, err := s.servicePolicyRepo.FindByServiceAndPolicy(txCtx, service.ServiceID, policy.PolicyID)
		if err != nil {
			return err
		}
		if existing != nil {
			// Assignment already exists, return success for idempotency
			s.recordService(txCtx, tenantID, "service.assign_policy", serviceUUID, auditlog.Change{After: map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
			return nil
		}
		// System services and policies stay attachable on purpose (ff16c7ca: core's
		// steward attaches catalog policies to setup-created system services, and
		// the console lists system policies). The escalation is closed instead by
		// requiring a human to hold everything the policy grants (IAM-002).
		if actorUserID != nil {
			if err := assertPolicyWithinActorAuthority(txCtx, s.actors, *actorUserID, tenantID, policy.Document); err != nil {
				return err
			}
		}

		// Create new service-policy assignment
		servicePolicy := &ServicePolicy{
			ServicePolicyUUID: uuid.New(),
			ServiceID:         service.ServiceID,
			PolicyID:          policy.PolicyID,
		}

		if _, err = s.servicePolicyRepo.Create(txCtx, servicePolicy); err != nil {
			return err
		}

		// Emit inside the transaction, like every other IAM mutation. Attaching a
		// policy changes what a service may do; without this the change only reached
		// a caching consumer on its next ETag poll, leaving a window where the
		// service's effective authority and its bundle disagree.
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeIAMServicePolicyAssigned, 1, tenantID,
			).SetSubject(&service.ServiceUUID, "service")); emitErr != nil {
				return emitErr
			}
		}
		s.recordService(txCtx, tenantID, "service.assign_policy", serviceUUID, auditlog.Change{After: map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "assign policy failed")
		return err
	}
	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeIAMServicePolicyAssigned,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Service policy assigned"),
	})
	return nil
}

func (s *serviceService) RemovePolicy(ctx context.Context, serviceUUID uuid.UUID, policyUUID uuid.UUID, tenantID int64, actorUserID *int64) error {
	ctx, span := tracer.Start(ctx, "removePolicy")
	defer span.End()
	span.SetAttributes(attribute.String("uuid", serviceUUID.String()), attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if service exists
		service, err := s.serviceRepo.FindByUUID(txCtx, serviceUUID)
		if err != nil {
			return err
		}
		if service == nil {
			return apperror.NewNotFound("service")
		}
		// Tenant isolation: the service must belong to the caller's tenant,
		// otherwise a tenant could attach/detach its policy on another tenant's
		// service.
		if service.TenantID != tenantID {
			return apperror.NewNotFound("service")
		}
		// IAM-002 (owner decision, overrides ff16c7ca for detach): a system
		// service's policies (the control principal, setup's catalog services) are
		// wired by setup and system principals only. A human detaching one could
		// silently disable the orchestrator.
		if actorUserID != nil && service.IsSystem {
			return apperror.NewForbidden("policies cannot be removed from a system service")
		}
		// Check if policy exists and belongs to the same tenant
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}
		// Check if assignment exists
		existing, err := s.servicePolicyRepo.FindByServiceAndPolicy(txCtx, service.ServiceID, policy.PolicyID)
		if err != nil {
			return err
		}
		if existing == nil {
			// Assignment doesn't exist, return success for idempotency
			s.recordService(txCtx, tenantID, "service.remove_policy", serviceUUID, auditlog.Change{After: map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
			return nil
		}

		// Remove the service-policy assignment
		if err := s.servicePolicyRepo.DeleteByServiceAndPolicy(txCtx, service.ServiceID, policy.PolicyID); err != nil {
			return err
		}

		// Revocation is the half that matters most: until a consumer learns the
		// policy is gone, it keeps allowing what the policy allowed.
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeIAMServicePolicyRemoved, 1, tenantID,
			).SetSubject(&service.ServiceUUID, "service")); emitErr != nil {
				return emitErr
			}
		}
		s.recordService(txCtx, tenantID, "service.remove_policy", serviceUUID, auditlog.Change{After: map[string]any{"service_id": serviceUUID.String(), "policy_id": policyUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "remove policy failed")
		return err
	}
	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeIAMServicePolicyRemoved,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("Service policy removed"),
	})
	return nil
}

// assertPolicyWithinActorAuthority refuses to hand a principal a policy whose
// allow actions the acting human does not hold themselves — the same
// containment rule role→permission and client→permission grants apply
// (shared.FirstUnheldElevatedPermission). A policy attached to a service is a
// grant to every client bound to it, so without this an admin holding only
// service:policy:assign could mint a machine credential with tenant:* (IAM-002).
func assertPolicyWithinActorAuthority(ctx context.Context, users ActorReader, actorUserID, tenantID int64, documents ...[]byte) error {
	actions, err := shared.PolicyAllowActions(documents...)
	if err != nil {
		return apperror.NewValidation("policy document must be valid JSON: " + err.Error())
	}
	if shared.FirstElevatedPermission(actions) == "" {
		return nil
	}
	if users == nil {
		return apperror.NewInternal("could not resolve the acting user's permissions", nil)
	}
	held, err := users.EffectivePermissions(ctx, actorUserID, tenantID)
	if err != nil {
		// Fail CLOSED: an unreadable permission set is not "holds everything".
		return apperror.NewInternal("could not resolve the acting user's permissions", err)
	}
	// Policy actions are names, so this edge compares names.
	if unheld := shared.FirstUnheldElevatedPermission(actions, shared.PermissionNames(held)); unheld != "" {
		return apperror.NewForbidden(fmt.Sprintf("you cannot grant %q because you do not hold it", unheld))
	}
	return nil
}

func (s *serviceService) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return s.serviceRepo.CountByStatus(ctx, tenantID, status)
}
