package idp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RegistrationFlowServiceDataResult struct {
	RegistrationFlowUUID uuid.UUID
	Name                 string
	Description          string
	Status               string
	ClientUUID           *uuid.UUID
	ClientName           string
	ClientDisplayName    string
	ClientIdentifier     string
	ClientStatus         string
	VerificationRequired bool
	RequiredFields       datatypes.JSON
	IsSystem             bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type RegistrationFlowServiceListResult struct {
	Data       []RegistrationFlowServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type RegistrationFlowRoleServiceDataResult struct {
	RegistrationFlowRoleUUID uuid.UUID
	RegistrationFlowUUID     uuid.UUID
	RoleUUID                 uuid.UUID
	RoleName                 string
	RoleDescription          string
	RoleStatus               string
	RoleIsDefault            bool
	RoleIsSystem             bool
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type RegistrationFlowRoleServiceListResult struct {
	Data       []RegistrationFlowRoleServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

// RegistrationFlowServiceGetFilter is the list query contract.
type RegistrationFlowServiceGetFilter struct {
	TenantID   int64
	Name       *string
	Search     *string
	Status     []string
	ClientUUID *uuid.UUID
	IsSystem   *bool
	Page       int
	Limit      int
	SortBy     string
	SortOrder  string
}

// RegistrationFlowCreateInput is the create contract. Name doubles as the public
// registration-link selector, so it is slug-validated and tenant-unique.
type RegistrationFlowCreateInput struct {
	TenantID             int64
	ActorUserUUID        uuid.UUID
	Name                 string
	Description          string
	Status               string
	ClientUUID           uuid.UUID
	RoleUUIDs            []uuid.UUID
	VerificationRequired bool
	RequiredFields       *[]string
}

// RegistrationFlowUpdateInput is the update contract. Every pointer field
// carries omitted-means-unchanged semantics so a partial update cannot silently
// downgrade a security control.
type RegistrationFlowUpdateInput struct {
	RegistrationFlowUUID uuid.UUID
	TenantID             int64
	ActorUserUUID        uuid.UUID
	Name                 *string
	Description          *string
	Status               *string
	RoleUUIDs            []uuid.UUID
	VerificationRequired *bool
	RequiredFields       *[]string
}

type RegistrationFlowService interface {
	Get(ctx context.Context, filter RegistrationFlowServiceGetFilter) (*RegistrationFlowServiceListResult, error)
	GetByUUID(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64) (*RegistrationFlowServiceDataResult, error)
	Create(ctx context.Context, in RegistrationFlowCreateInput) (*RegistrationFlowServiceDataResult, error)
	Update(ctx context.Context, in RegistrationFlowUpdateInput) (*RegistrationFlowServiceDataResult, error)
	SetStatus(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, status string) (*RegistrationFlowServiceDataResult, error)
	Delete(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error)
	AssignRoles(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUIDs []uuid.UUID) ([]RegistrationFlowRoleServiceDataResult, error)
	GetRoles(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, page, limit int) (*RegistrationFlowRoleServiceListResult, error)
	RemoveRole(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error)
}

type registrationFlowService struct {
	db                       *gorm.DB
	registrationFlowRepo     RegistrationFlowRepository
	registrationFlowRoleRepo RegistrationFlowRoleRepository
	roleRepo                 RoleRepository
	clientRepo               ClientRepository
	userRepo                 UserRepository
	userRoleRepo             UserRoleRepository
	inviteCounter            RegistrationFlowInviteCounter
	rolePermissionReader     RolePermissionNameReader
	audit                    *auditlog.Recorder
}

// RegistrationFlowServiceDeps are the registration flow service's
// collaborators. Audit is required.
type RegistrationFlowServiceDeps struct {
	DB                       *gorm.DB
	RegistrationFlowRepo     RegistrationFlowRepository
	RegistrationFlowRoleRepo RegistrationFlowRoleRepository
	RoleRepo                 RoleRepository
	ClientRepo               ClientRepository
	UserRepo                 UserRepository
	UserRoleRepo             UserRoleRepository
	InviteCounter            RegistrationFlowInviteCounter
	RolePermissionReader     RolePermissionNameReader
	Audit                    *auditlog.Recorder
}

// NewRegistrationFlowService builds the registration flow service.
func NewRegistrationFlowService(d RegistrationFlowServiceDeps) (RegistrationFlowService, error) {
	if d.Audit == nil {
		return nil, errors.New("idp: registration flow service needs an audit recorder")
	}
	return &registrationFlowService{
		db:                       d.DB,
		registrationFlowRepo:     d.RegistrationFlowRepo,
		registrationFlowRoleRepo: d.RegistrationFlowRoleRepo,
		roleRepo:                 d.RoleRepo,
		clientRepo:               d.ClientRepo,
		userRepo:                 d.UserRepo,
		userRoleRepo:             d.UserRoleRepo,
		inviteCounter:            d.InviteCounter,
		rolePermissionReader:     d.RolePermissionReader,
		audit:                    d.Audit,
	}, nil
}

// recordFlow writes the audit row of a successful registration flow mutation.
func (s *registrationFlowService) recordFlow(ctx context.Context, tenantID int64, action string, flowUUID uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: "registration_flow",
		ResourceID: flowUUID.String(), ResourceUUID: &flowUUID, Change: change,
	})
}

// loadActorForTenant resolves the acting user and asserts they hold an identity
// in the target tenant. This is the defence-in-depth layer behind the
// middleware-supplied tenant: the tenant in context proves the request was
// routed for a tenant, not that this user belongs to it.
func (s *registrationFlowService) loadActorForTenant(ctx context.Context, tx *gorm.DB, actorUserUUID uuid.UUID, tenantID int64) (*User, error) {
	actorUser, err := s.userRepo.WithTx(tx).FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
	if err != nil || actorUser == nil {
		return nil, apperror.NewNotFoundWithReason("actor user not found")
	}
	tenant, err := s.tenantOf(tx, tenantID)
	if err != nil {
		return nil, err
	}
	if err := ValidateTenantAccess(actorUser, tenant); err != nil {
		return nil, err
	}
	return actorUser, nil
}

func (s *registrationFlowService) tenantOf(tx *gorm.DB, tenantID int64) (*Tenant, error) {
	var tenant Tenant
	if err := tx.Where("tenant_id = ?", tenantID).First(&tenant).Error; err != nil {
		return nil, apperror.NewNotFoundWithReason("tenant not found")
	}
	return &tenant, nil
}

// assertFlowMutable blocks every mutation of a system-managed flow. Seeded
// system flows carry privileged role grants; letting them be renamed,
// re-activated, or re-pointed at other roles through the ordinary admin API
// would be a durable backdoor.
func assertFlowMutable(flow *RegistrationFlow, action string) error {
	if flow.IsSystem {
		return apperror.NewValidation("system registration flow is not allowed to be " + action)
	}
	return nil
}

// assertRolesGrantable caps what a registration flow may hand out.
//
// A registration flow is redeemed from a PUBLIC link whose selector is the flow
// name — deliberately readable, therefore guessable. Nothing about the link is
// secret, so the flow itself must not be capable of granting privilege that a
// stranger should not be able to claim by typing a plausible name. Four caps:
//
//  1. system roles can never be attached;
//  2. the role must be active — an inactive role must not be revived by signup;
//  3. the role must carry NO management-plane permission (shared.IsElevatedPermission).
//     Privileged onboarding goes through an invite, which is signed, single-use
//     and email-bound. This is the cap that makes a guessable selector safe;
//  4. the acting admin may only grant roles they themselves possess — without
//     it, `registration-flow:update` would confer strictly more power than
//     `user:invite`, which is the real escalation path.
func (s *registrationFlowService) assertRolesGrantable(ctx context.Context, tx *gorm.DB, actorUser *User, roles []*Role) error {
	txUserRoleRepo := s.userRoleRepo.WithTx(tx)
	txPermReader := s.rolePermissionReader.WithTx(tx)

	for _, role := range roles {
		if role.IsSystem {
			return apperror.NewForbidden("system roles cannot be assigned to a registration flow")
		}
		if role.Status != shared.StatusActive {
			return apperror.NewValidation("role \"" + role.Name + "\" is inactive and cannot be assigned to a registration flow")
		}

		permNames, err := txPermReader.FindPermissionNamesByRoleID(role.RoleID)
		if err != nil {
			return err
		}
		if elevated := shared.FirstElevatedPermission(permNames); elevated != "" {
			return apperror.NewForbidden(
				"role \"" + role.Name + "\" grants the administrative permission \"" + elevated +
					"\" and cannot be attached to a self-service registration flow; use an invite instead",
			)
		}

		held, err := txUserRoleRepo.FindByUserIDAndRoleID(ctx, actorUser.UserID, role.RoleID)
		if err != nil {
			return err
		}
		if held == nil {
			return apperror.NewValidation("you cannot grant roles you do not possess")
		}
	}
	return nil
}

// resolveGrantableRoles loads each role, asserts same-tenant ownership, and
// applies the grantable cap.
func (s *registrationFlowService) resolveGrantableRoles(ctx context.Context, tx *gorm.DB, actorUser *User, tenantID int64, roleUUIDs []uuid.UUID) ([]*Role, error) {
	txRoleRepo := s.roleRepo.WithTx(tx)
	roles := make([]*Role, 0, len(roleUUIDs))
	for _, ru := range roleUUIDs {
		role, err := txRoleRepo.FindByUUID(ctx, ru)
		if err != nil || role == nil {
			return nil, apperror.NewNotFoundWithReason("role not found: " + ru.String())
		}
		if role.TenantID != tenantID {
			// Another tenant's role answers like a missing one: no existence oracle (TST-013).
			return nil, apperror.NewNotFoundWithReason("role not found: " + ru.String())
		}
		roles = append(roles, role)
	}
	if err := s.assertRolesGrantable(ctx, tx, actorUser, roles); err != nil {
		return nil, err
	}
	return roles, nil
}

// syncRoles replaces the flow's role membership to exactly roleUUIDs (adds
// missing, removes extra). Runs inside the supplied transaction.
func (s *registrationFlowService) syncRoles(ctx context.Context, tx *gorm.DB, actorUser *User, registrationFlow *RegistrationFlow, roleUUIDs []uuid.UUID) error {
	txAFRRepo := s.registrationFlowRoleRepo.WithTx(tx)

	roles, err := s.resolveGrantableRoles(ctx, tx, actorUser, registrationFlow.TenantID, roleUUIDs)
	if err != nil {
		return err
	}

	desired := make(map[int64]bool, len(roles))
	for _, role := range roles {
		desired[role.RoleID] = true
	}

	existing, err := txAFRRepo.FindByRegistrationFlowID(ctx, registrationFlow.RegistrationFlowID)
	if err != nil {
		return err
	}
	existingSet := make(map[int64]bool, len(existing))
	for _, e := range existing {
		existingSet[e.RoleID] = true
		if !desired[e.RoleID] {
			if err := txAFRRepo.DeleteByRegistrationFlowIDAndRoleID(ctx, registrationFlow.RegistrationFlowID, e.RoleID); err != nil {
				return err
			}
		}
	}
	for _, role := range roles {
		if !existingSet[role.RoleID] {
			if _, err := txAFRRepo.Create(ctx, &RegistrationFlowRole{RegistrationFlowID: registrationFlow.RegistrationFlowID, RoleID: role.RoleID}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *registrationFlowService) Get(ctx context.Context, filter RegistrationFlowServiceGetFilter) (*RegistrationFlowServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	var clientID *int64
	if filter.ClientUUID != nil {
		client, err := s.clientRepo.FindByUUID(ctx, *filter.ClientUUID)
		// Another tenant's client answers like a missing one (no existence oracle).
		if err != nil || client == nil || client.TenantID != filter.TenantID {
			return nil, apperror.NewNotFound("auth client")
		}
		clientID = &client.ClientID
	}

	repoFilter := RegistrationFlowRepositoryGetFilter{
		Name:      filter.Name,
		Search:    filter.Search,
		Status:    filter.Status,
		TenantID:  &filter.TenantID,
		ClientID:  clientID,
		IsSystem:  filter.IsSystem,
		Page:      filter.Page,
		Limit:     filter.Limit,
		SortBy:    filter.SortBy,
		SortOrder: filter.SortOrder,
	}

	result, err := s.registrationFlowRepo.FindPaginated(ctx, repoFilter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list registration flows failed")
		return nil, err
	}

	data := make([]RegistrationFlowServiceDataResult, len(result.Data))
	for i := range result.Data {
		data[i] = *toRegistrationFlowServiceDataResult(&result.Data[i])
	}

	span.SetStatus(codes.Ok, "")
	return &RegistrationFlowServiceListResult{
		Data:       data,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *registrationFlowService) GetByUUID(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	registrationFlow, err := s.registrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID, "Client")
	if err != nil || registrationFlow == nil {
		span.SetStatus(codes.Error, "registration flow not found")
		return nil, apperror.NewNotFound("registration flow")
	}

	span.SetStatus(codes.Ok, "")
	return toRegistrationFlowServiceDataResult(registrationFlow), nil
}

func (s *registrationFlowService) Create(ctx context.Context, in RegistrationFlowCreateInput) (*RegistrationFlowServiceDataResult, error) {
	flow, err := s.create(ctx, in)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, in.TenantID, "registration_flow.create", flow.RegistrationFlowUUID, auditlog.Change{After: toRegistrationFlowDetailResponseDTO(*flow)})
	return flow, nil
}

func (s *registrationFlowService) create(ctx context.Context, in RegistrationFlowCreateInput) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", in.TenantID))

	var createdRegistrationFlow *RegistrationFlow

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)
		txClientRepo := s.clientRepo.WithTx(tx)

		actorUser, err := s.loadActorForTenant(ctx, tx, in.ActorUserUUID, in.TenantID)
		if err != nil {
			return err
		}

		// Find auth client
		client, err := txClientRepo.FindByUUID(ctx, in.ClientUUID)
		// Another tenant's client answers like a missing one (no existence oracle).
		if err != nil || client == nil || client.TenantID != in.TenantID {
			return apperror.NewNotFound("auth client")
		}
		if client.Status != shared.StatusActive {
			return apperror.NewValidation("auth client is inactive or deleted")
		}

		// Check if name already exists
		existingName, err := txRegistrationFlowRepo.FindByNameAndTenantID(ctx, in.Name, in.TenantID)
		if err != nil {
			return err
		}
		if existingName != nil {
			return apperror.NewConflict("registration flow with this name already exists")
		}

		// Create registration flow
		registrationFlow := &RegistrationFlow{
			TenantID:             in.TenantID,
			Name:                 in.Name,
			Description:          in.Description,
			Status:               in.Status,
			ClientID:             client.ClientID,
			VerificationRequired: in.VerificationRequired,
			RequiredFields:       requiredFieldsToJSON(in.RequiredFields),
			IsSystem:             false,
			CreatedBy:            &actorUser.UserID,
			UpdatedBy:            &actorUser.UserID,
		}

		created, err := txRegistrationFlowRepo.Create(ctx, registrationFlow)
		if err != nil {
			return err
		}

		if len(in.RoleUUIDs) > 0 {
			if err := s.syncRoles(ctx, tx, actorUser, created, in.RoleUUIDs); err != nil {
				return err
			}
		}

		createdRegistrationFlow = created
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create registration flow failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return s.GetByUUID(ctx, createdRegistrationFlow.RegistrationFlowUUID, in.TenantID)
}

func (s *registrationFlowService) Update(ctx context.Context, in RegistrationFlowUpdateInput) (*RegistrationFlowServiceDataResult, error) {
	flow, err := s.update(ctx, in)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, in.TenantID, "registration_flow.update", in.RegistrationFlowUUID, auditlog.Change{After: toRegistrationFlowDetailResponseDTO(*flow)})
	return flow, nil
}

func (s *registrationFlowService) update(ctx context.Context, in RegistrationFlowUpdateInput) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.update")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", in.RegistrationFlowUUID.String()), attribute.Int64("tenant.id", in.TenantID))

	var updatedRegistrationFlow *RegistrationFlow

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)

		// Find existing registration flow and validate tenant ownership
		registrationFlow, err := txRegistrationFlowRepo.FindByUUIDAndTenantID(ctx, in.RegistrationFlowUUID, in.TenantID)
		if err != nil || registrationFlow == nil {
			return apperror.NewNotFound("registration flow")
		}

		actorUser, err := s.loadActorForTenant(ctx, tx, in.ActorUserUUID, in.TenantID)
		if err != nil {
			return err
		}

		if err := assertFlowMutable(registrationFlow, "updated"); err != nil {
			return err
		}

		// Check if name is being changed and if it conflicts
		if in.Name != nil && *in.Name != registrationFlow.Name {
			existingName, err := txRegistrationFlowRepo.FindByNameAndTenantID(ctx, *in.Name, in.TenantID)
			if err != nil {
				return err
			}
			if existingName != nil && existingName.RegistrationFlowID != registrationFlow.RegistrationFlowID {
				return apperror.NewConflict("registration flow with this name already exists")
			}
		}

		// Omitted means unchanged. Renaming changes the flow's public
		// registration link, which is why the name is slug-validated.
		if in.Name != nil {
			registrationFlow.Name = *in.Name
		}
		if in.Description != nil {
			registrationFlow.Description = *in.Description
		}
		if in.Status != nil {
			registrationFlow.Status = *in.Status
		}
		if in.VerificationRequired != nil {
			registrationFlow.VerificationRequired = *in.VerificationRequired
		}
		if in.RequiredFields != nil {
			registrationFlow.RequiredFields = requiredFieldsToJSON(in.RequiredFields)
		}
		registrationFlow.UpdatedBy = &actorUser.UserID

		updated, err := txRegistrationFlowRepo.CreateOrUpdate(ctx, registrationFlow)
		if err != nil {
			return err
		}

		// nil = leave membership untouched; non-nil (incl. empty) = replace it.
		if in.RoleUUIDs != nil {
			if err := s.syncRoles(ctx, tx, actorUser, updated, in.RoleUUIDs); err != nil {
				return err
			}
		}

		updatedRegistrationFlow = updated
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update registration flow failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return s.GetByUUID(ctx, updatedRegistrationFlow.RegistrationFlowUUID, in.TenantID)
}

func (s *registrationFlowService) SetStatus(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, status string) (*RegistrationFlowServiceDataResult, error) {
	flow, err := s.setStatus(ctx, registrationFlowUUID, tenantID, actorUserUUID, status)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, tenantID, "registration_flow.set_status", registrationFlowUUID, auditlog.Change{After: map[string]any{"status": status}})
	return flow, nil
}

func (s *registrationFlowService) setStatus(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, status string) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.setStatus")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	var updatedRegistrationFlow *RegistrationFlow

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)

		registrationFlow, err := txRegistrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID)
		if err != nil || registrationFlow == nil {
			return apperror.NewNotFound("registration flow")
		}

		actorUser, err := s.loadActorForTenant(ctx, tx, actorUserUUID, tenantID)
		if err != nil {
			return err
		}

		if err := assertFlowMutable(registrationFlow, "updated"); err != nil {
			return err
		}

		registrationFlow.Status = status
		registrationFlow.UpdatedBy = &actorUser.UserID

		// Status only: a full-row save would revert a concurrent edit (DAT-013).
		_, err = txRegistrationFlowRepo.UpdateByID(ctx, registrationFlow.RegistrationFlowID, map[string]any{
			"status": status, "updated_by": actorUser.UserID,
		})
		if err != nil {
			return err
		}
		updated := registrationFlow

		updatedRegistrationFlow = updated
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update registration flow status failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return s.GetByUUID(ctx, updatedRegistrationFlow.RegistrationFlowUUID, tenantID)
}

func (s *registrationFlowService) Delete(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	flow, err := s.delete(ctx, registrationFlowUUID, tenantID, actorUserUUID)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, tenantID, "registration_flow.delete", registrationFlowUUID, auditlog.Change{Before: map[string]any{"id": registrationFlowUUID.String()}})
	return flow, nil
}

func (s *registrationFlowService) delete(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.delete")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	var result *RegistrationFlowServiceDataResult

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)
		txRegistrationFlowRoleRepo := s.registrationFlowRoleRepo.WithTx(tx)

		registrationFlow, err := txRegistrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID, "Client")
		if err != nil || registrationFlow == nil {
			return apperror.NewNotFound("registration flow")
		}

		if _, err := s.loadActorForTenant(ctx, tx, actorUserUUID, tenantID); err != nil {
			return err
		}

		if err := assertFlowMutable(registrationFlow, "deleted"); err != nil {
			return err
		}

		// Guard: a flow still referenced by pending invites cannot be deleted
		// out from under them. Inside the transaction so the count cannot go
		// stale between the check and the delete.
		pendingCount, err := s.inviteCounter.WithTx(tx).CountPendingByRegistrationFlowID(registrationFlow.RegistrationFlowID)
		if err != nil {
			return err
		}
		if pendingCount > 0 {
			return apperror.NewConflict("cannot delete registration flow that is referenced by pending invites")
		}

		result = toRegistrationFlowServiceDataResult(registrationFlow)

		// registration_flows is soft-deleted, which does NOT fire the FK
		// ON DELETE CASCADE, so the role membership must be cleared explicitly
		// or it would outlive the flow.
		if err := txRegistrationFlowRoleRepo.DeleteByRegistrationFlowID(ctx, registrationFlow.RegistrationFlowID); err != nil {
			return err
		}

		return txRegistrationFlowRepo.DeleteByUUID(ctx, registrationFlowUUID)
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete registration flow failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return result, nil
}

func requiredFieldsToJSON(fields *[]string) datatypes.JSON {
	if fields == nil {
		return datatypes.JSON([]byte("[]"))
	}
	normalized := make([]string, 0, len(*fields))
	for _, f := range *fields {
		normalized = append(normalized, strings.ToLower(strings.TrimSpace(f)))
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return datatypes.JSON([]byte("[]"))
	}
	return datatypes.JSON(b)
}

func toRegistrationFlowServiceDataResult(sf *RegistrationFlow) *RegistrationFlowServiceDataResult {
	if sf == nil {
		return nil
	}

	out := &RegistrationFlowServiceDataResult{
		RegistrationFlowUUID: sf.RegistrationFlowUUID,
		Name:                 sf.Name,
		Description:          sf.Description,
		Status:               sf.Status,
		VerificationRequired: sf.VerificationRequired,
		RequiredFields:       sf.RequiredFields,
		IsSystem:             sf.IsSystem,
		CreatedAt:            sf.CreatedAt,
		UpdatedAt:            sf.UpdatedAt,
	}

	if len(out.RequiredFields) == 0 {
		out.RequiredFields = datatypes.JSON([]byte("[]"))
	}

	if sf.Client != nil {
		clientUUID := sf.Client.ClientUUID
		out.ClientUUID = &clientUUID
		out.ClientName = sf.Client.Name
		out.ClientDisplayName = sf.Client.DisplayName
		out.ClientStatus = sf.Client.Status
		if sf.Client.Identifier != nil {
			out.ClientIdentifier = *sf.Client.Identifier
		}
	}

	return out
}

func (s *registrationFlowService) AssignRoles(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUIDs []uuid.UUID) ([]RegistrationFlowRoleServiceDataResult, error) {
	roles, err := s.assignRoles(ctx, registrationFlowUUID, tenantID, actorUserUUID, roleUUIDs)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, tenantID, "registration_flow.assign_roles", registrationFlowUUID, auditlog.Change{After: map[string]any{"role_uuids": roleUUIDs}})
	return roles, nil
}

func (s *registrationFlowService) assignRoles(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUIDs []uuid.UUID) ([]RegistrationFlowRoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.assignRoles")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	var assignedRoles []RegistrationFlowRoleServiceDataResult

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)
		txRegistrationFlowRoleRepo := s.registrationFlowRoleRepo.WithTx(tx)

		// Verify registration flow exists and belongs to tenant
		registrationFlow, err := txRegistrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID)
		if err != nil || registrationFlow == nil {
			return apperror.NewNotFound("registration flow")
		}

		actorUser, err := s.loadActorForTenant(ctx, tx, actorUserUUID, tenantID)
		if err != nil {
			return err
		}

		if err := assertFlowMutable(registrationFlow, "modified"); err != nil {
			return err
		}

		roles, err := s.resolveGrantableRoles(ctx, tx, actorUser, registrationFlow.TenantID, roleUUIDs)
		if err != nil {
			return err
		}

		assignedRoles = nil
		for _, role := range roles {
			// Check if already assigned
			existing, err := txRegistrationFlowRoleRepo.FindByRegistrationFlowIDAndRoleID(ctx, registrationFlow.RegistrationFlowID, role.RoleID)
			if err != nil {
				return err
			}
			if existing != nil {
				continue // Skip if already assigned
			}

			created, err := txRegistrationFlowRoleRepo.Create(ctx, &RegistrationFlowRole{
				RegistrationFlowID: registrationFlow.RegistrationFlowID,
				RoleID:             role.RoleID,
			})
			if err != nil {
				return err
			}

			assignedRoles = append(assignedRoles, RegistrationFlowRoleServiceDataResult{
				RegistrationFlowRoleUUID: created.RegistrationFlowRoleUUID,
				RegistrationFlowUUID:     registrationFlow.RegistrationFlowUUID,
				RoleUUID:                 role.RoleUUID,
				RoleName:                 role.Name,
				RoleDescription:          role.Description,
				RoleStatus:               role.Status,
				RoleIsDefault:            role.IsDefault,
				RoleIsSystem:             role.IsSystem,
				CreatedAt:                created.CreatedAt,
				UpdatedAt:                role.UpdatedAt,
			})
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "assign roles failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	if assignedRoles == nil {
		assignedRoles = []RegistrationFlowRoleServiceDataResult{}
	}
	return assignedRoles, nil
}

func (s *registrationFlowService) GetRoles(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, page, limit int) (*RegistrationFlowRoleServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.getRoles")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	// Verify registration flow exists and belongs to tenant
	registrationFlow, err := s.registrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID)
	if err != nil || registrationFlow == nil {
		span.SetStatus(codes.Error, "registration flow not found")
		return nil, apperror.NewNotFound("registration flow")
	}

	result, err := s.registrationFlowRoleRepo.FindByRegistrationFlowIDPaginated(ctx, registrationFlow.RegistrationFlowID, page, limit)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list registration flow roles failed")
		return nil, err
	}

	roles := make([]RegistrationFlowRoleServiceDataResult, 0, len(result.Data))
	for i := range result.Data {
		sfr := result.Data[i]
		if sfr.Role == nil {
			continue
		}
		roles = append(roles, RegistrationFlowRoleServiceDataResult{
			RegistrationFlowRoleUUID: sfr.RegistrationFlowRoleUUID,
			RegistrationFlowUUID:     registrationFlow.RegistrationFlowUUID,
			RoleUUID:                 sfr.Role.RoleUUID,
			RoleName:                 sfr.Role.Name,
			RoleDescription:          sfr.Role.Description,
			RoleStatus:               sfr.Role.Status,
			RoleIsDefault:            sfr.Role.IsDefault,
			RoleIsSystem:             sfr.Role.IsSystem,
			CreatedAt:                sfr.CreatedAt,
			UpdatedAt:                sfr.Role.UpdatedAt,
		})
	}

	span.SetStatus(codes.Ok, "")
	return &RegistrationFlowRoleServiceListResult{
		Data:       roles,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}, nil
}

func (s *registrationFlowService) RemoveRole(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	flow, err := s.removeRole(ctx, registrationFlowUUID, tenantID, actorUserUUID, roleUUID)
	if err != nil {
		return nil, err
	}
	s.recordFlow(ctx, tenantID, "registration_flow.remove_role", registrationFlowUUID, auditlog.Change{Before: map[string]any{"role_id": roleUUID.String()}})
	return flow, nil
}

func (s *registrationFlowService) removeRole(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, roleUUID uuid.UUID) (*RegistrationFlowServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "registrationFlow.removeRole")
	defer span.End()
	span.SetAttributes(attribute.String("registrationFlow.uuid", registrationFlowUUID.String()), attribute.Int64("tenant.id", tenantID))

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRegistrationFlowRepo := s.registrationFlowRepo.WithTx(tx)
		txRegistrationFlowRoleRepo := s.registrationFlowRoleRepo.WithTx(tx)
		txRoleRepo := s.roleRepo.WithTx(tx)

		// Verify registration flow exists and belongs to tenant
		registrationFlow, err := txRegistrationFlowRepo.FindByUUIDAndTenantID(ctx, registrationFlowUUID, tenantID)
		if err != nil || registrationFlow == nil {
			return apperror.NewNotFound("registration flow")
		}

		if _, err := s.loadActorForTenant(ctx, tx, actorUserUUID, tenantID); err != nil {
			return err
		}

		if err := assertFlowMutable(registrationFlow, "modified"); err != nil {
			return err
		}

		// Verify role exists
		role, err := txRoleRepo.FindByUUID(ctx, roleUUID)
		if err != nil || role == nil {
			return apperror.NewNotFound("role")
		}
		if role.TenantID != registrationFlow.TenantID {
			return apperror.NewNotFoundWithReason("role not found: " + roleUUID.String())
		}

		return txRegistrationFlowRoleRepo.DeleteByRegistrationFlowIDAndRoleID(ctx, registrationFlow.RegistrationFlowID, role.RoleID)
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "remove role failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return s.GetByUUID(ctx, registrationFlowUUID, tenantID)
}
