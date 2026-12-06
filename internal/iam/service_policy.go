package iam

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type PolicyServiceDataResult struct {
	PolicyUUID  uuid.UUID
	Name        string
	Description *string
	Document    datatypes.JSON
	Version     string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PolicyServiceGetFilter struct {
	TenantID    int64
	Name        *string
	Description *string
	Version     *string
	Status      []string
	IsSystem    *bool
	ServiceID   *uuid.UUID
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type PolicyServiceGetResult struct {
	Data       []PolicyServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type PolicyServiceServiceDataResult struct {
	ServiceUUID uuid.UUID
	Name        string
	DisplayName string
	Description string
	Version     string
	Status      string
	IsSystem    bool
	APICount    int64
	PolicyCount int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PolicyServiceServicesFilter struct {
	Name        *string
	DisplayName *string
	Description *string
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type PolicyServiceServicesResult struct {
	Data       []PolicyServiceServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// PolicyChangeContext carries WHO changed a policy and WHY into the version
// history. All fields are optional: a change made by a service principal has no
// user, and a reason is only supplied when the caller offers one.
type PolicyChangeContext struct {
	ActorUserID   *int64
	ActorClientID *int64
	Reason        *string
}

type PolicyService interface {
	Get(ctx context.Context, filter PolicyServiceGetFilter) (*PolicyServiceGetResult, error)
	GetByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error)
	GetServicesByPolicyUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64, filter PolicyServiceServicesFilter) (*PolicyServiceServicesResult, error)
	Create(ctx context.Context, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, isSystem bool) (*PolicyServiceDataResult, error)
	Update(ctx context.Context, policyUUID uuid.UUID, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, change PolicyChangeContext) (*PolicyServiceDataResult, error)
	// SetStatusByUUID sets the policy's status. actorUserID is the human making
	// the change (nil for a service principal); reactivating an attached policy
	// holds them to the same containment rule as AssignPolicy (IAM-002).
	SetStatusByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64, status string, actorUserID *int64) (*PolicyServiceDataResult, error)
	DeleteByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error)
	// GetHistory returns a paginated list of version snapshots for a policy.
	GetHistory(ctx context.Context, policyUUID uuid.UUID, tenantID int64, page, limit int) (*PolicyHistoryListResult, error)
	// GetHistoryVersion returns a single version snapshot for a policy.
	GetHistoryVersion(ctx context.Context, policyUUID uuid.UUID, tenantID int64, versionNumber int) (*PolicyHistoryEntryResult, error)
}

// PolicyHistoryEntryResult is the service-layer view of a policy version snapshot.
type PolicyHistoryEntryResult struct {
	UUID          uuid.UUID
	VersionNumber int
	Name          string
	Description   *string
	Document      datatypes.JSON
	PolicyVersion string
	ChangeReason  *string
	SnapshotAt    time.Time
}

// PolicyHistoryListResult is a paginated list of policy version snapshots.
type PolicyHistoryListResult struct {
	Data       []PolicyHistoryEntryResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type policyService struct {
	db               *gorm.DB
	policyRepo       PolicyRepository
	serviceRepo      ServiceRepository
	apiRepo          APIRepository
	authEventService authevent.AuthEventService
	eventService     event.EventService
	historyRepo      PolicyVersionHistoryRepository // nil → policy version history disabled
	tenantDirectory  PolicyTenantDirectory          // nil → MRN resources are refused (fail closed)
	userRepo         UserRepository                 // nil → a human may not widen an attached policy (fail closed)
	rolePolicyRepo   RolePolicyRepository           // nil → role attachments are not seen by containment
	authzInvalidator AuthorizationTokenInvalidator  // retires the PDP's cached policy sets (D3)
	audit            *auditlog.Recorder
}

// PolicyTenantDirectory resolves tenants for the MRN tenant-boundary check on
// policy writes. Implemented by tenant.TenantService.
type PolicyTenantDirectory interface {
	GetSystem(ctx context.Context) (*tenant.TenantServiceDataResult, error)
	GetByName(ctx context.Context, name string) (*tenant.TenantServiceDataResult, error)
}

// PolicyServiceDeps are the policy service's collaborators. Audit is
// required (ARC-002); every other field may be nil:
//   - History nil disables policy version history (Update snapshots nothing and
//     the two history reads fail);
//   - TenantDirectory nil REFUSES any policy carrying an MRN resource, since the
//     tenant boundary cannot be verified without it (fail closed);
//   - UserRepo nil means a human may not widen an attached policy (IAM-002);
//   - RolePolicyRepo nil hides role attachments from that containment check (IAM-008);
//   - AuthzInvalidator nil retires no cached PDP policy sets (D3).
type PolicyServiceDeps struct {
	DB               *gorm.DB
	PolicyRepo       PolicyRepository
	ServiceRepo      ServiceRepository
	APIRepo          APIRepository
	EventService     event.EventService
	AuthEvents       authevent.AuthEventService
	AuthzInvalidator AuthorizationTokenInvalidator
	History          PolicyVersionHistoryRepository
	TenantDirectory  PolicyTenantDirectory
	UserRepo         UserRepository
	RolePolicyRepo   RolePolicyRepository
	Audit            *auditlog.Recorder
}

// NewPolicyService builds the policy service.
func NewPolicyService(d PolicyServiceDeps) (PolicyService, error) {
	if d.Audit == nil {
		return nil, errors.New("iam: policy service needs an audit recorder")
	}
	inv := d.AuthzInvalidator
	if inv == nil {
		inv = noopAuthorizationTokenInvalidator{}
	}
	return &policyService{
		db:               d.DB,
		policyRepo:       d.PolicyRepo,
		serviceRepo:      d.ServiceRepo,
		apiRepo:          d.APIRepo,
		authEventService: authevent.OrNoop(d.AuthEvents),
		eventService:     d.EventService,
		historyRepo:      d.History,
		tenantDirectory:  d.TenantDirectory,
		userRepo:         d.UserRepo,
		rolePolicyRepo:   d.RolePolicyRepo,
		authzInvalidator: inv,
		audit:            d.Audit,
	}, nil
}

// recordPolicy writes the audit row of a successful policy mutation.
func (s *policyService) recordPolicy(ctx context.Context, tenantID int64, action string, policyUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "policy",
		ResourceID: policyUUID.String(), ResourceUUID: &policyUUID, Change: change,
	})
}

func (s *policyService) Get(ctx context.Context, filter PolicyServiceGetFilter) (*PolicyServiceGetResult, error) {
	ctx, span := tracer.Start(ctx, "policy.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))
	repoFilter := PolicyRepositoryGetFilter(filter)

	result, err := s.policyRepo.FindPaginated(ctx, repoFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list policies failed")
		return nil, err
	}

	var data []PolicyServiceDataResult
	for _, policy := range result.Data {
		data = append(data, PolicyServiceDataResult{
			PolicyUUID:  policy.PolicyUUID,
			Name:        policy.Name,
			Description: policy.Description,
			Document:    policy.Document,
			Version:     policy.Version,
			Status:      policy.Status,
			IsSystem:    policy.IsSystem,
			CreatedAt:   policy.CreatedAt,
			UpdatedAt:   policy.UpdatedAt,
		})
	}

	return &PolicyServiceGetResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *policyService) GetByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "policy.get")
	defer span.End()
	span.SetAttributes(attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))
	policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get policy failed")
		return nil, err
	}
	if policy == nil {
		return nil, apperror.NewNotFound("policy")
	}

	return &PolicyServiceDataResult{
		PolicyUUID:  policy.PolicyUUID,
		Name:        policy.Name,
		Description: policy.Description,
		Document:    policy.Document,
		Version:     policy.Version,
		Status:      policy.Status,
		IsSystem:    policy.IsSystem,
		CreatedAt:   policy.CreatedAt,
		UpdatedAt:   policy.UpdatedAt,
	}, nil
}

func (s *policyService) GetServicesByPolicyUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64, filter PolicyServiceServicesFilter) (*PolicyServiceServicesResult, error) {
	ctx, span := tracer.Start(ctx, "policy.getServices")
	defer span.End()
	span.SetAttributes(attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))
	// First check if policy exists and belongs to tenant. The returned policy must
	// be inspected, not just err: FindByUUIDAndTenantID reports not-found as
	// (nil, nil), so checking err alone let a foreign policy UUID fall straight
	// through to the service listing below.
	policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get services by policy failed")
		return nil, err
	}
	if policy == nil {
		return nil, apperror.NewNotFound("policy")
	}

	// Convert filter to repository filter. TenantID is carried into the repository
	// so the join is scoped there too — the policy check above proves the caller
	// owns the POLICY, not that every service linked to it is theirs.
	repoFilter := ServiceRepositoryGetFilter{
		Name:        filter.Name,
		DisplayName: filter.DisplayName,
		Description: filter.Description,
		TenantID:    &tenantID,
		Page:        filter.Page,
		Limit:       filter.Limit,
		SortBy:      filter.SortBy,
		SortOrder:   filter.SortOrder,
	}

	// Get services that use this policy
	result, err := s.serviceRepo.FindServicesByPolicyUUID(ctx, policyUUID, repoFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get services by policy failed")
		return nil, err
	}

	// Counts for the whole page in two queries, scoped to the caller's tenant; a
	// failed count fails the request rather than reading as 0 (DAT-021).
	apiCounts, policyCounts, err := serviceCounts(ctx, s.apiRepo, s.serviceRepo, result.Data, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "counting service children failed")
		return nil, err
	}

	// Convert to service data results
	var data []PolicyServiceServiceDataResult
	for _, service := range result.Data {
		apiCount, policyCount := apiCounts[service.ServiceID], policyCounts[service.ServiceID]

		data = append(data, PolicyServiceServiceDataResult{
			ServiceUUID: service.ServiceUUID,
			Name:        service.Name,
			DisplayName: service.DisplayName,
			Description: service.Description,
			Version:     service.Version,
			Status:      service.Status,
			IsSystem:    service.IsSystem,
			APICount:    apiCount,
			PolicyCount: policyCount,
			CreatedAt:   service.CreatedAt,
			UpdatedAt:   service.UpdatedAt,
		})
	}

	return &PolicyServiceServicesResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *policyService) Create(ctx context.Context, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, isSystem bool) (*PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "policy.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))
	var createdPolicy *Policy

	// Enforced HERE — the service layer both transports (REST and gRPC) funnel
	// through — so neither surface can drift out of parity.
	if err := s.enforceMRNTenantBoundary(ctx, tenantID, document); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create policy failed")
		return nil, err
	}

	var res *PolicyServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Check if policy with same name and version already exists
		existingPolicy, err := s.policyRepo.FindByNameAndVersion(txCtx, name, version, tenantID)
		if err != nil {
			return err
		}
		if existingPolicy != nil {
			return apperror.NewConflict("policy with name '" + name + "' and version '" + version + "' already exists")
		}

		// Create new policy
		policy := &Policy{
			PolicyUUID:  uuid.New(),
			TenantID:    tenantID,
			Name:        name,
			Description: description,
			Document:    document,
			Version:     version,
			Status:      status,
			IsSystem:    isSystem,
		}

		createdPolicy, err = s.policyRepo.Create(txCtx, policy)
		if err != nil {
			return err
		}

		createdPolicy = policy

		// Emit policy.created integration event inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, tx, event.NewIntegrationEvent(
				event.EventTypePolicyCreated, 1, tenantID,
			).SetSubject(&createdPolicy.PolicyUUID, "policy")); emitErr != nil {
				return emitErr
			}
		}

		res = &PolicyServiceDataResult{
			PolicyUUID:  createdPolicy.PolicyUUID,
			Name:        createdPolicy.Name,
			Description: createdPolicy.Description,
			Document:    createdPolicy.Document,
			Version:     createdPolicy.Version,
			Status:      createdPolicy.Status,
			IsSystem:    createdPolicy.IsSystem,
			CreatedAt:   createdPolicy.CreatedAt,
			UpdatedAt:   createdPolicy.UpdatedAt,
		}
		s.recordPolicy(txCtx, tenantID, "policy.create", res.PolicyUUID, auditlog.Change{After: toPolicyDetailResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create policy failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return res, nil
}

func (s *policyService) Update(ctx context.Context, policyUUID uuid.UUID, tenantID int64, name string, description *string, document datatypes.JSON, version string, status string, change PolicyChangeContext) (*PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "policy.update")
	defer span.End()
	span.SetAttributes(attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))
	var updatedPolicy *Policy

	// Same boundary as Create: an update is just another write path for smuggling
	// a cross-tenant MRN into an already-accepted policy.
	if err := s.enforceMRNTenantBoundary(ctx, tenantID, document); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update policy failed")
		return nil, err
	}

	var res *PolicyServiceDataResult
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Check if policy exists and belongs to tenant
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}

		// Check if policy is a system record (critical for app functionality)
		if policy.IsSystem {
			return apperror.NewValidation("system policy cannot be updated")
		}

		// Editing an attached policy re-grants it to every service holding it, so a
		// human may only write actions they hold — the same rule as AssignPolicy.
		// Reactivating one through Update re-grants it too.
		reactivated := policy.Status != shared.StatusActive && status == shared.StatusActive
		if change.ActorUserID != nil && (string(policy.Document) != string(document) || reactivated) {
			if err := s.assertAttachedPolicyWithinActorAuthority(ctx, policyUUID, tenantID, *change.ActorUserID, document); err != nil {
				return err
			}
		}

		// Check if another policy with same name and version exists (excluding current policy)
		if policy.Name != name || policy.Version != version {
			existingPolicy, err := s.policyRepo.FindByNameAndVersion(txCtx, name, version, tenantID)
			if err != nil {
				return err
			}
			if existingPolicy != nil && existingPolicy.PolicyUUID != policyUUID {
				return apperror.NewConflict("policy with name '" + name + "' and version '" + version + "' already exists")
			}
		}

		// Track changed fields
		var changed []string
		if policy.Name != name {
			changed = append(changed, "name")
		}
		if policy.Description != description && (policy.Description == nil || description == nil || *policy.Description != *description) {
			changed = append(changed, "description")
		}
		if policy.Version != version {
			changed = append(changed, "version")
		}
		if policy.Status != status {
			changed = append(changed, "status")
		}
		if string(policy.Document) != string(document) {
			changed = append(changed, "document")
		}

		// Snapshot the before-state into policy_version_history (append-only,
		// same transaction) so the prior version can be audited or rolled back.
		// Attribution is recorded HERE as well as in management_audit_log. "What did
		// this policy look like" and "who changed it and why" are the same question
		// for an IAM auditor, and correlating two tables by timestamp is not an
		// answer — especially for the gRPC control plane, which writes no audit row
		// at all. The columns already existed and were never populated.
		if s.historyRepo != nil {
			nextVersion, verr := s.historyRepo.NextVersionNumber(txCtx, policy.PolicyID)
			if verr != nil {
				return verr
			}
			beforeDoc := policy.Document
			if len(beforeDoc) == 0 {
				beforeDoc = datatypes.JSON([]byte("{}"))
			}
			if _, herr := s.historyRepo.Create(txCtx, &PolicyVersionHistory{
				TenantID:          policy.TenantID,
				PolicyID:          policy.PolicyID,
				VersionNumber:     nextVersion,
				Name:              policy.Name,
				Description:       policy.Description,
				Document:          beforeDoc,
				PolicyVersion:     policy.Version,
				ChangedByUserID:   change.ActorUserID,
				ChangedByClientID: change.ActorClientID,
				ChangeReason:      change.Reason,
			}); herr != nil {
				return herr
			}
		}

		// Update policy
		policy.Name = name
		policy.Description = description
		policy.Document = document
		policy.Version = version
		policy.Status = status

		updatedPolicy, err = s.policyRepo.UpdateByUUID(txCtx, policy.PolicyUUID, policy)
		if err != nil {
			return err
		}

		// Emit policy.updated integration event inside the transaction
		if s.eventService != nil && len(changed) > 0 {
			if _, emitErr := s.eventService.Emit(txCtx, tx, event.NewIntegrationEvent(
				event.EventTypeIAMPolicyUpdated, 1, tenantID,
			).SetSubject(&updatedPolicy.PolicyUUID, "policy").
				SetChangedFields(changed...)); emitErr != nil {
				return emitErr
			}
		}

		res = &PolicyServiceDataResult{
			PolicyUUID:  updatedPolicy.PolicyUUID,
			Name:        updatedPolicy.Name,
			Description: updatedPolicy.Description,
			Document:    updatedPolicy.Document,
			Version:     updatedPolicy.Version,
			Status:      updatedPolicy.Status,
			IsSystem:    updatedPolicy.IsSystem,
			CreatedAt:   updatedPolicy.CreatedAt,
			UpdatedAt:   updatedPolicy.UpdatedAt,
		}
		s.recordPolicy(txCtx, tenantID, "policy.update", policyUUID, auditlog.Change{After: toPolicyDetailResponseDTO(*res)})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update policy failed")
		return nil, err
	}

	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeIAMPolicyUpdated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("IAM policy updated"),
	})
	return res, nil
}

// assertAttachedPolicyWithinActorAuthority applies the AssignPolicy
// containment rule to document when the policy is attached to any service.
// Unattached drafts are checked when they are attached.
func (s *policyService) assertAttachedPolicyWithinActorAuthority(ctx context.Context, policyUUID uuid.UUID, tenantID, actorUserID int64, document datatypes.JSON) error {
	attached, err := s.serviceRepo.FindServicesByPolicyUUID(ctx, policyUUID, ServiceRepositoryGetFilter{TenantID: &tenantID, Page: 1, Limit: 1})
	if err != nil {
		return err
	}
	if attached == nil || attached.Total == 0 {
		// Attached to a role is attached too (IAM-008).
		policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil || s.rolePolicyRepo == nil {
			return nil
		}
		n, err := s.rolePolicyRepo.CountByPolicyID(ctx, policy.PolicyID)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
	}
	return assertPolicyWithinActorAuthority(ctx, s.userRepo, actorUserID, tenantID, document)
}

func (s *policyService) SetStatusByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64, status string, actorUserID *int64) (*PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "policy.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))
	var updatedPolicy *Policy

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Check if policy exists and belongs to tenant
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}

		// Check if policy is a system record (critical for app functionality)
		if policy.IsSystem {
			return apperror.NewValidation("system policy status cannot be updated")
		}

		statusChanged := policy.Status != status

		// Reactivating an attached policy re-grants it like an attachment does.
		if actorUserID != nil && policy.Status != shared.StatusActive && status == shared.StatusActive {
			if err := s.assertAttachedPolicyWithinActorAuthority(ctx, policyUUID, tenantID, *actorUserID, policy.Document); err != nil {
				return err
			}
		}

		// Update status
		if err := s.policyRepo.SetStatusByUUID(txCtx, policyUUID, tenantID, status); err != nil {
			return err
		}

		// Get updated policy
		updatedPolicy, err = s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}

		// Create/Update/Delete all emit; this path did not, so deactivating a policy —
		// the revocation path, the change downstream bundle consumers most need to
		// hear about — was invisible to both the outbox and the audit trail.
		if s.eventService != nil && statusChanged {
			if _, emitErr := s.eventService.Emit(txCtx, tx, event.NewIntegrationEvent(
				event.EventTypeIAMPolicyUpdated, 1, tenantID,
			).SetSubject(&updatedPolicy.PolicyUUID, "policy").
				SetChangedFields("status")); emitErr != nil {
				return emitErr
			}
		}

		s.recordPolicy(txCtx, tenantID, "policy.set_status", policyUUID, auditlog.Change{After: map[string]any{"status": status}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "set policy status failed")
		return nil, err
	}

	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeIAMPolicyUpdated,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr("IAM policy status set to " + updatedPolicy.Status),
	})
	return &PolicyServiceDataResult{
		PolicyUUID:  updatedPolicy.PolicyUUID,
		Name:        updatedPolicy.Name,
		Description: updatedPolicy.Description,
		Document:    updatedPolicy.Document,
		Version:     updatedPolicy.Version,
		Status:      updatedPolicy.Status,
		IsSystem:    updatedPolicy.IsSystem,
		CreatedAt:   updatedPolicy.CreatedAt,
		UpdatedAt:   updatedPolicy.UpdatedAt,
	}, nil
}

func (s *policyService) DeleteByUUID(ctx context.Context, policyUUID uuid.UUID, tenantID int64) (*PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "policy.delete")
	defer span.End()
	span.SetAttributes(attribute.String("policy.uuid", policyUUID.String()), attribute.Int64("tenant.id", tenantID))
	var deletedPolicy *Policy

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Check if policy exists and belongs to tenant
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}

		// Check if policy is system policy (cannot be deleted)
		if policy.IsSystem {
			return apperror.NewValidation("system policies cannot be deleted")
		}

		deletedPolicy = policy

		// Delete policy
		if err := s.policyRepo.DeleteByUUIDAndTenantID(txCtx, policyUUID, tenantID); err != nil {
			return err
		}

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, tx, event.NewIntegrationEvent(
				event.EventTypePolicyDeleted, 1, tenantID,
			).SetSubject(&policy.PolicyUUID, "policy")); emitErr != nil {
				return emitErr
			}
		}
		s.recordPolicy(txCtx, tenantID, "policy.delete", policyUUID, auditlog.Change{Before: map[string]any{"id": policyUUID.String()}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete policy failed")
		return nil, err
	}

	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	return &PolicyServiceDataResult{
		PolicyUUID:  deletedPolicy.PolicyUUID,
		Name:        deletedPolicy.Name,
		Description: deletedPolicy.Description,
		Document:    deletedPolicy.Document,
		Version:     deletedPolicy.Version,
		Status:      deletedPolicy.Status,
		IsSystem:    deletedPolicy.IsSystem,
		CreatedAt:   deletedPolicy.CreatedAt,
		UpdatedAt:   deletedPolicy.UpdatedAt,
	}, nil
}

func (s *policyService) GetHistory(ctx context.Context, policyUUID uuid.UUID, tenantID int64, page, limit int) (*PolicyHistoryListResult, error) {
	if s.historyRepo == nil {
		return nil, apperror.NewNotFoundWithReason("policy version history is not available")
	}
	policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return nil, apperror.NewNotFound("policy")
	}
	entries, err := s.historyRepo.FindByPolicyIDPaginated(ctx, policy.PolicyID, page, limit)
	if err != nil {
		return nil, err
	}
	data := make([]PolicyHistoryEntryResult, len(entries.Data))
	for i, e := range entries.Data {
		data[i] = toHistoryEntry(&e)
	}
	return &PolicyHistoryListResult{
		Data:       data,
		Total:      entries.Total,
		Page:       entries.Page,
		Limit:      entries.Limit,
		TotalPages: entries.TotalPages,
	}, nil
}

func (s *policyService) GetHistoryVersion(ctx context.Context, policyUUID uuid.UUID, tenantID int64, versionNumber int) (*PolicyHistoryEntryResult, error) {
	if s.historyRepo == nil {
		return nil, apperror.NewNotFoundWithReason("policy version history is not available")
	}
	policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return nil, apperror.NewNotFound("policy")
	}
	entry, err := s.historyRepo.FindByPolicyIDAndVersion(ctx, policy.PolicyID, versionNumber)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, apperror.NewNotFoundWithReason("policy version not found")
	}
	result := toHistoryEntry(entry)
	return &result, nil
}

// enforceMRNTenantBoundary refuses MRN statement resources that reach outside
// the policy's owning tenant.
//
// The WHY: a policy row is tenant-scoped, but the evaluator matches on the
// resource STRING alone. Without this rule, tenant A's admin writes a policy
// granting themselves "mrn:storage:tenant-b:..." — a perfectly well-formed
// MRN — attaches it to a principal in tenant A, and the evaluator honors it,
// because nothing at evaluation time knows which tenant authored the grant.
// The write path is the only place that knows both the document AND its owner,
// so the boundary must be enforced here.
//
// The rule: a policy owned by a regular tenant may only carry MRN resources
// whose tenant segment is that tenant's own slug. "*" (every tenant) and ""
// (platform scope) are REFUSED for regular tenants — both are broader than the
// tenant itself. Only a policy owned by the singleton SYSTEM tenant (the
// control plane, resolved via the same GetSystem mechanism the gRPC
// cross-tenant guard uses) may use "*", "", or another tenant's literal.
// Legacy flat resource strings are untouched by all of this.
func (s *policyService) enforceMRNTenantBoundary(ctx context.Context, tenantID int64, document datatypes.JSON) error {
	if len(document) == 0 {
		// "Document is required" belongs to the DTO structure validation.
		return nil
	}
	var doc PolicyDocument
	if err := json.Unmarshal(document, &doc); err != nil {
		// Also rejected by DTO validation on both transports; repeated here
		// because a document this chokepoint cannot read cannot be cleared.
		return apperror.NewValidation("policy document must be valid JSON: " + err.Error())
	}

	// Resolved lazily, once, and only when an MRN resource actually appears, so
	// legacy-only policies never touch the tenant directory.
	ownerIsSystem := (*bool)(nil)
	resolveOwnerIsSystem := func() (bool, error) {
		if ownerIsSystem != nil {
			return *ownerIsSystem, nil
		}
		isSystem, err := s.ownerIsSystemTenant(ctx, tenantID)
		if err != nil {
			return false, err
		}
		ownerIsSystem = &isSystem
		return isSystem, nil
	}
	for _, stmt := range doc.Statement {
		for _, raw := range stmt.Resource {
			res := strings.TrimSpace(raw)
			if IsUniversalPattern(res) {
				isSystem, err := resolveOwnerIsSystem()
				if err != nil {
					return err
				}
				if !isSystem {
					return apperror.NewValidation("statement resource " + strconv.Quote(raw) + " is universal; only the system tenant may grant across service and instance boundaries")
				}
				continue
			}
			if !mrn.IsMRN(res) {
				continue
			}
			pattern, err := mrn.ParsePattern(res)
			if err != nil {
				return apperror.NewValidation("statement resource " + strconv.Quote(raw) + " is not a valid MRN pattern: " + err.Error())
			}

			isSystem, err := resolveOwnerIsSystem()
			if err != nil {
				return err
			}
			if isSystem {
				// The control plane writes policies about any tenant by design.
				continue
			}

			switch pattern.Tenant {
			case "*":
				return apperror.NewValidation("statement resource " + strconv.Quote(raw) + " uses a wildcard tenant segment; only the system tenant may grant across tenants")
			case "":
				return apperror.NewValidation("statement resource " + strconv.Quote(raw) + " is platform-scoped (empty tenant segment); only the system tenant may grant platform-scoped resources")
			}

			// The literal must be THIS policy's own tenant. The lookup result is
			// deliberately not distinguished from a mismatch: reporting "no such
			// tenant" vs "not your tenant" would turn this validator into an
			// existence oracle for other tenants' slugs.
			owner, err := s.tenantDirectory.GetByName(ctx, pattern.Tenant)
			if err != nil || owner == nil || owner.TenantID != tenantID {
				return apperror.NewValidation("statement resource " + strconv.Quote(raw) + " names tenant segment " + strconv.Quote(pattern.Tenant) + ", which is not this policy's own tenant")
			}
		}
	}
	return nil
}

// ownerIsSystemTenant reports whether the policy's owning tenant is the
// singleton system tenant. Every failure mode fails CLOSED: if the directory
// is not wired or the system tenant cannot be resolved, no MRN-bearing policy
// is accepted, because an unverifiable tenant boundary is indistinguishable
// from a crossed one.
func (s *policyService) ownerIsSystemTenant(ctx context.Context, tenantID int64) (bool, error) {
	if s.tenantDirectory == nil {
		return false, apperror.NewValidation("MRN resources cannot be accepted: the tenant boundary cannot be verified")
	}
	system, err := s.tenantDirectory.GetSystem(ctx)
	if err != nil || system == nil {
		return false, apperror.NewValidation("MRN resources cannot be accepted: the system tenant could not be resolved")
	}
	return system.TenantID == tenantID, nil
}

func toHistoryEntry(e *PolicyVersionHistory) PolicyHistoryEntryResult {
	return PolicyHistoryEntryResult{
		UUID:          e.PolicyVersionHistoryUUID,
		VersionNumber: e.VersionNumber,
		Name:          e.Name,
		Description:   e.Description,
		Document:      e.Document,
		PolicyVersion: e.PolicyVersion,
		ChangeReason:  e.ChangeReason,
		SnapshotAt:    e.SnapshotAt,
	}
}
