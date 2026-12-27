package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type TenantMemberServiceListFilter struct {
	TenantID  int64
	Role      *string
	Search    *string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type TenantMemberServiceListResult struct {
	Data       []TenantMemberServiceDataResult
	Total      int64
	Page       int
	Limit      int
	TotalPages int
}

type TenantMemberServiceDataResult struct {
	TenantMemberUUID uuid.UUID
	TenantID         int64
	UserID           int64
	Role             string
	User             *MemberUser
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type TenantMemberService interface {
	Create(ctx context.Context, tenantID int64, userID int64, role string, actorUserID int64) (*TenantMemberServiceDataResult, error)
	CreateByUserUUID(ctx context.Context, tenantID int64, userUUID uuid.UUID, role string, actorUserID int64) (*TenantMemberServiceDataResult, error)
	GetByUUID(ctx context.Context, tenantMemberUUID uuid.UUID) (*TenantMemberServiceDataResult, error)
	GetByTenantAndUser(ctx context.Context, tenantID int64, userID int64) (*TenantMemberServiceDataResult, error)
	ListByTenant(ctx context.Context, filter TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error)
	ListByUser(ctx context.Context, userID int64) ([]TenantMemberServiceDataResult, error)
	UpdateRole(ctx context.Context, tenantID int64, tenantMemberUUID uuid.UUID, role, reason string, actorUserID int64) (*TenantMemberServiceDataResult, error)
	DeleteByUUID(ctx context.Context, tenantID int64, tenantMemberUUID uuid.UUID, actorUserID int64) error
	ResolveUserID(ctx context.Context, userUUID uuid.UUID) (int64, error)
	IsUserInTenant(ctx context.Context, userID int64, tenantUUID uuid.UUID) (bool, error)
	// CanManageTenant reports whether the user may perform tenant-management
	// operations (update, members) on the target tenant: true when the user is a
	// member of that tenant OR a member of the system tenant (the system-tenant
	// override, scoped to tenant-management only).
	CanManageTenant(ctx context.Context, userID int64, tenantUUID uuid.UUID) (bool, error)
	// IsTenantOwner reports whether the user is the tenant's owner (not merely
	// a member). Owner-only actions: rename, (de)activate, role changes, transfer.
	IsTenantOwner(ctx context.Context, userID int64, tenantID int64) (bool, error)
	// InviteMember emails an invite to join the tenant with role (MTN-006).
	InviteMember(ctx context.Context, tenantID int64, email, role string, actorUserID int64) (uuid.UUID, error)
	// InviteOwnerAsRoot emails the invite that makes a tenant's first owner, for
	// root IT acting through a service principal (ECO-038).
	InviteOwnerAsRoot(ctx context.Context, tenantID int64, email string) (uuid.UUID, error)
	// JoinByInvite adds a just-registered account from a membership invite,
	// inside the registration transaction ctx carries.
	JoinByInvite(ctx context.Context, tenantID, userID int64, role string) error
}

type tenantMemberService struct {
	tenantMemberRepo TenantMemberRepository
	userRepo         UserReader
	userProvisioner  UserProvisioner
	ownerRoles       OwnerRoleGranter
	tenantRepo       TenantRepository
	uow              UnitOfWork
	eventService     event.EventService
	// accessInvalidator drops the cached authorization of users whose access
	// a membership change alters (DAT-009).
	accessInvalidator UserAccessInvalidator
	// notify sends an account holder a security notice (MTN-007).
	notify SecurityNotifier
	// inviter emails tenant-membership invites (MTN-006).
	inviter MemberInviter
	audit   *auditlog.Recorder
}

// NoticeOwnershipReassigned tells a tenant's previous owner that root IT
// reassigned the tenant's ownership (MTN-007).
const NoticeOwnershipReassigned = "A platform administrator reassigned the ownership of your organization to another member. You are now a member."

// invalidateAccess drops the cached authorization of the given users. The
// write has committed, so a failure is reported rather than rolled back.
func (s *tenantMemberService) invalidateAccess(ctx context.Context, userIDs ...int64) error {
	if s.accessInvalidator == nil || len(userIDs) == 0 {
		return nil
	}
	if err := s.accessInvalidator.InvalidateUsers(ctx, userIDs...); err != nil {
		return apperror.NewInternal("failed to invalidate affected member sessions", err)
	}
	return nil
}

// TenantMemberServiceDeps are the member service's collaborators. A nil UOW
// writes without a transaction; Provisioner, OwnerRoles, Inviter, Notify and
// AccessInvalidator may be nil (no first-login provisioning, no owner-role
// grant, no member invites (MTN-006), no ownership notice (MTN-007), no cache
// drop (DAT-009)).
// Audit is required.
type TenantMemberServiceDeps struct {
	MemberRepo        TenantMemberRepository
	Users             UserReader
	TenantRepo        TenantRepository
	UOW               UnitOfWork
	Events            event.EventService
	Provisioner       UserProvisioner
	OwnerRoles        OwnerRoleGranter
	Inviter           MemberInviter
	Notify            SecurityNotifier
	AccessInvalidator UserAccessInvalidator
	Audit             *auditlog.Recorder
}

func NewTenantMemberService(d TenantMemberServiceDeps) (TenantMemberService, error) {
	if d.Audit == nil {
		return nil, errors.New("tenant: member service needs an audit recorder")
	}
	uow := d.UOW
	if uow == nil {
		uow = newDirectUnitOfWork(d.TenantRepo, d.MemberRepo)
	}
	return &tenantMemberService{
		tenantMemberRepo:  d.MemberRepo,
		userRepo:          d.Users,
		userProvisioner:   d.Provisioner,
		ownerRoles:        d.OwnerRoles,
		tenantRepo:        d.TenantRepo,
		uow:               uow,
		eventService:      d.Events,
		inviter:           d.Inviter,
		notify:            d.Notify,
		accessInvalidator: d.AccessInvalidator,
		audit:             d.Audit,
	}, nil
}

// recordMember writes the audit row of a successful membership change.
func (s *tenantMemberService) recordMember(ctx context.Context, tenantID int64, action, resourceType string, id uuid.UUID, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: action, ResourceType: resourceType,
		ResourceID: id.String(), ResourceUUID: &id, Change: change,
	})
}

// memberRoleChange is the after-state of a role change plus the stated
// reason, which an owner reassignment requires (MTN-007).
type memberRoleChange struct {
	TenantMemberResponseDTO
	Reason string `json:"reason,omitempty"`
}

func (s *tenantMemberService) Create(ctx context.Context, tenantID int64, userID int64, role string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.Int64("user.id", userID))

	if err := s.authorizeAddMember(ctx, tenantID, actorUserID, role); err != nil {
		return nil, err
	}

	var created *TenantMember
	err := s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		var err error
		created, err = s.addMember(txCtx, tx, tenantID, userID, role)
		return err
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create tenant member failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return toTenantMemberServiceDataResult(created), nil
}

// authorizeAddMember is who may add a member (MTN-006): the tenant's owner or
// an admin, or root IT granted the tenant. Assigning the owner role is root
// IT's alone, and only to an ownerless tenant (addMember checks that).
func (s *tenantMemberService) authorizeAddMember(ctx context.Context, tenantID, actorUserID int64, role string) error {
	actorMember, rootIT, err := s.authorizeManager(ctx, tenantID, actorUserID)
	if err != nil {
		return err
	}
	if role == shared.TenantRoleOwner && !rootIT {
		return apperror.NewForbidden("only root IT can assign a tenant owner")
	}
	if !rootIT && !managesMembers(actorMember) {
		return apperror.NewForbidden("only the tenant owner or an admin can manage members")
	}
	return nil
}

// addMember writes the membership inside tx. An owner also gets the tenant's
// super-admin role and activates a pending tenant; the root's owner is set by
// setup only, and a tenant has one owner.
func (s *tenantMemberService) addMember(ctx context.Context, tx Transaction, tenantID, userID int64, role string) (*TenantMember, error) {
	repo := tx.TenantMemberRepository()
	var tenantRecord *Tenant
	if role == shared.TenantRoleOwner {
		var err error
		if tenantRecord, err = tx.TenantRepository().FindByID(ctx, tenantID); err != nil {
			return nil, err
		}
		if tenantRecord == nil {
			return nil, apperror.NewNotFound("tenant")
		}
		if err := refuseSystemTenantChange(tenantRecord, "assign an owner to"); err != nil {
			return nil, err
		}
		existingOwner, err := repo.FindOwnerByTenantID(ctx, tenantID)
		if err != nil {
			return nil, apperror.NewInternal("failed to check existing owner", err)
		}
		if existingOwner != nil {
			return nil, apperror.NewConflict("tenant already has an owner — transfer ownership instead")
		}
	}
	created, err := repo.Create(ctx, &TenantMember{TenantID: tenantID, UserID: userID, Role: role})
	if err != nil {
		return nil, err
	}
	if role == shared.TenantRoleOwner {
		if s.ownerRoles != nil {
			if err := s.ownerRoles.GrantRoleByName(ctx, userID, tenantID, shared.RoleSuperAdmin); err != nil {
				return nil, apperror.NewInternal("failed to assign super-admin role to owner", err)
			}
		}
		if tenantRecord.Status == shared.StatusPending {
			tenantRecord.Status = shared.StatusActive
			if _, err = tx.TenantRepository().CreateOrUpdate(ctx, tenantRecord); err != nil {
				return nil, err
			}
		}
	}
	if err := emitTenantEvent(ctx, s.eventService, tx, tenantID, func(id int64) *event.IntegrationEvent {
		return event.NewIntegrationEvent(event.EventTypeTenantMemberAdded, 1, id).SetSubject(&created.TenantMemberUUID, "tenant_member")
	}); err != nil {
		return nil, err
	}
	return created, nil
}

// JoinByInvite makes userID, the account just registered from a membership
// invite, a member of tenantID with role inside the registration transaction
// ctx carries, which the unit of work joins (MTN-006). The accepted invite is
// the authorization: whoever sent it passed InviteMember's rule.
func (s *tenantMemberService) JoinByInvite(ctx context.Context, tenantID, userID int64, role string) error {
	if err := validateMemberRole(role); err != nil {
		return err
	}
	return s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		_, err := s.addMember(txCtx, tx, tenantID, userID, role)
		return err
	})
}

// InviteMember emails an invitation to join tenantID with role (MTN-006). The
// invitee registers an account in this tenant; nothing is copied from the root
// tenant. Root IT invites a pending tenant's first owner this way; the owner
// and admins invite members and admins.
func (s *tenantMemberService) InviteMember(ctx context.Context, tenantID int64, email, role string, actorUserID int64) (uuid.UUID, error) {
	inviteUUID, err := s.inviteMember(ctx, tenantID, email, role, actorUserID)
	if err != nil {
		return uuid.Nil, err
	}
	s.recordMember(ctx, tenantID, "tenant_member.invite", "invite", inviteUUID,
		auditlog.Change{After: map[string]any{"invite_id": inviteUUID, "email": email, "role": role}})
	return inviteUUID, nil
}

func (s *tenantMemberService) inviteMember(ctx context.Context, tenantID int64, email, role string, actorUserID int64) (uuid.UUID, error) {
	if err := validateMemberRole(role); err != nil {
		return uuid.Nil, err
	}
	if err := s.authorizeAddMember(ctx, tenantID, actorUserID, role); err != nil {
		return uuid.Nil, err
	}
	if role == shared.TenantRoleOwner {
		if err := s.requireOwnerless(ctx, tenantID); err != nil {
			return uuid.Nil, err
		}
	}
	if s.inviter == nil {
		return uuid.Nil, apperror.NewInternal("member invites are not available", nil)
	}
	return s.inviter.SendMemberInvite(ctx, tenantID, email, actorUserID, role)
}

// InviteOwnerAsRoot invites tenantID's first owner for a caller with no user:
// the control plane's service principal, already granted the action on this
// tenant by the cross-tenant rule (ECO-038). The invitee proving the mailbox
// is the human step. The invite names no inviting user; the audit row names
// the calling service.
func (s *tenantMemberService) InviteOwnerAsRoot(ctx context.Context, tenantID int64, email string) (uuid.UUID, error) {
	if !middleware.RootITOn(ctx, tenantID) {
		return uuid.Nil, apperror.NewForbidden("only root IT can assign a tenant owner")
	}
	if err := s.requireOwnerless(ctx, tenantID); err != nil {
		return uuid.Nil, err
	}
	if s.inviter == nil {
		return uuid.Nil, apperror.NewInternal("member invites are not available", nil)
	}
	inviteUUID, err := s.inviter.SendMemberInvite(ctx, tenantID, email, 0, shared.TenantRoleOwner)
	if err != nil {
		return uuid.Nil, err
	}
	s.recordMember(ctx, tenantID, "tenant_member.invite", "invite", inviteUUID,
		auditlog.Change{After: map[string]any{"invite_id": inviteUUID, "email": email, "role": shared.TenantRoleOwner}})
	return inviteUUID, nil
}

// requireOwnerless refuses an owner for the root tenant or for a tenant that
// already has one: ownership moves by transfer, never by a second invite.
func (s *tenantMemberService) requireOwnerless(ctx context.Context, tenantID int64) error {
	t, err := s.tenantRepo.FindByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if t == nil {
		return apperror.NewNotFound("tenant")
	}
	if err := refuseSystemTenantChange(t, "assign an owner to"); err != nil {
		return err
	}
	owner, err := s.tenantMemberRepo.FindOwnerByTenantID(ctx, tenantID)
	if err != nil {
		return apperror.NewInternal("failed to check existing owner", err)
	}
	if owner != nil {
		return apperror.NewConflict("tenant already has an owner — transfer ownership instead")
	}
	return nil
}

func validateMemberRole(role string) error {
	switch role {
	case shared.TenantRoleOwner, shared.TenantRoleAdmin, shared.TenantRoleMember:
		return nil
	}
	return apperror.NewValidation("role must be owner, admin or member")
}

func (s *tenantMemberService) CreateByUserUUID(ctx context.Context, tenantID int64, userUUID uuid.UUID, role string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.createByUserUUID")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.String("user.uuid", userUUID.String()))

	if err := s.authorizeAddMember(ctx, tenantID, actorUserID, role); err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Members are accounts of the tenant itself (MTN-006). The one exception
	// is root IT adding a platform operator from the root tenant: the operator
	// gets an account of their own here, without the root password. Any other
	// tenant's user does not exist from here (no cross-tenant oracle).
	userID := user.UserID
	if user.TenantID != tenantID {
		systemTenant, err := s.tenantRepo.FindSystem(ctx)
		if err != nil {
			return nil, apperror.NewInternal("failed to resolve system tenant", err)
		}
		if systemTenant == nil || user.TenantID != systemTenant.TenantID {
			span.SetStatus(codes.Error, "user is not in this tenant")
			return nil, apperror.NewNotFound("user")
		}
		if !middleware.RootITOn(ctx, tenantID) {
			return nil, apperror.NewForbidden("only root IT can add a platform operator to a tenant")
		}
		if s.userProvisioner != nil {
			provisionedID, err := s.userProvisioner.EnsureUserInTenant(ctx, userUUID, tenantID)
			if err != nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, "user provisioning failed")
				return nil, err
			}
			userID = provisionedID
		}
	}

	// Check if user is already a member of this tenant
	existing, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenantID, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "tenant member duplicate check failed")
		return nil, apperror.NewInternal("failed to check tenant membership", err)
	}
	if existing != nil {
		span.SetStatus(codes.Error, "user already a member of this tenant")
		return nil, apperror.NewConflict("user is already a member of this tenant")
	}

	result, err := s.createAudited(ctx, tenantID, userID, user, role, actorUserID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create tenant member failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

// createAudited adds the member and writes the audit row in one transaction.
func (s *tenantMemberService) createAudited(ctx context.Context, tenantID, userID int64, user *MemberUser, role string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	var result *TenantMemberServiceDataResult
	err := s.uow.Do(ctx, func(ctx context.Context, _ Transaction) error {
		created, err := s.Create(ctx, tenantID, userID, role, actorUserID)
		if err != nil {
			return err
		}
		created.User = user
		s.recordMember(ctx, tenantID, "tenant_member.create", "tenant_member", created.TenantMemberUUID,
			auditlog.Change{After: toTenantMemberResponseDTO(*created)})
		result = created
		return nil
	})
	return result, err
}

func (s *tenantMemberService) GetByUUID(ctx context.Context, tenantMemberUUID uuid.UUID) (*TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.getByUUID")
	defer span.End()
	span.SetAttributes(attribute.String("tenantMember.uuid", tenantMemberUUID.String()))

	tu, err := s.tenantMemberRepo.FindByTenantMemberUUID(ctx, tenantMemberUUID)
	if err != nil || tu == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant member not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("tenant member not found"))
	}
	span.SetStatus(codes.Ok, "")
	return toTenantMemberServiceDataResult(tu), nil
}

func (s *tenantMemberService) GetByTenantAndUser(ctx context.Context, tenantID int64, userID int64) (*TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.getByTenantAndUser")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.Int64("user.id", userID))

	tu, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenantID, userID)
	if err != nil || tu == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant member not found")
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("tenant member not found"))
	}
	span.SetStatus(codes.Ok, "")
	return toTenantMemberServiceDataResult(tu), nil
}

func (s *tenantMemberService) ListByTenant(ctx context.Context, filter TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.listByTenant")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", filter.TenantID))

	tus, err := s.tenantMemberRepo.FindByTenant(ctx, TenantMemberRepositoryListFilter(filter))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list tenant members failed")
		return nil, err
	}

	result := make([]TenantMemberServiceDataResult, len(tus.Data))
	for i, tu := range tus.Data {
		dr := toTenantMemberServiceDataResult(&tu)

		// Fetch user information
		user, err := s.userRepo.FindByID(ctx, tu.UserID)
		if err == nil && user != nil {
			dr.User = user
		}

		result[i] = *dr
	}
	span.SetStatus(codes.Ok, "")
	return &TenantMemberServiceListResult{
		Data:       result,
		Total:      tus.Total,
		Page:       tus.Page,
		Limit:      tus.Limit,
		TotalPages: tus.TotalPages,
	}, nil
}

func (s *tenantMemberService) ListByUser(ctx context.Context, userID int64) ([]TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.listByUser")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	tus, err := s.tenantMemberRepo.FindAllByUser(ctx, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list user tenant memberships failed")
		return nil, err
	}

	result := make([]TenantMemberServiceDataResult, len(tus))
	for i, tu := range tus {
		result[i] = *toTenantMemberServiceDataResult(&tu)
	}
	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *tenantMemberService) UpdateRole(ctx context.Context, tenantID int64, tenantMemberUUID uuid.UUID, role, reason string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.updateRole")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.String("tenantMember.uuid", tenantMemberUUID.String()))

	actorMember, actorIsSystem, err := s.authorizeManager(ctx, tenantID, actorUserID)
	if err != nil {
		return nil, err
	}
	// TEN-003: owner and member differ. Changing a member's role is an owner
	// action; system-tenant administrators keep it for every tenant (they
	// provision members). Ownership transfer is stricter, see below.
	if !isOwner(actorMember) && !actorIsSystem {
		return nil, apperror.NewForbidden("only the tenant owner can change member roles")
	}

	var result *TenantMemberServiceDataResult
	var affected []int64
	var previousOwner int64 // set by a root-IT reassignment, notified after commit
	err = s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		repo := tx.TenantMemberRepository()
		tu, err := repo.FindByTenantMemberUUID(txCtx, tenantMemberUUID)
		if err != nil {
			return err
		}
		if tu == nil {
			return apperror.NewNotFoundWithReason("tenant member not found")
		}
		if tu.TenantID != tenantID {
			return apperror.NewNotFoundWithReason("tenant member not found")
		}

		if tu.Role == shared.TenantRoleOwner && role != shared.TenantRoleOwner {
			return apperror.NewValidation("cannot demote a tenant owner directly — transfer ownership instead")
		}

		ownershipTransferred, reassigned := false, false
		if role == shared.TenantRoleOwner && tu.Role != shared.TenantRoleOwner {
			ownershipTransferred = true
			existingOwner, oErr := repo.FindOwnerByTenantID(txCtx, tenantID)
			if oErr != nil {
				return apperror.NewInternal("failed to check existing owner", oErr)
			}
			// The CURRENT owner transfers ownership (TEN-003), re-read inside the
			// transaction. Root IT, granted this tenant by the cross-tenant rule
			// (step-up included), may reassign it to recover a tenant whose owner
			// lost access, with a reason (MTN-007). The target (tu) is already a
			// member: it was looked up by tenant_member UUID scoped to the tenant.
			ownerActs := existingOwner != nil && existingOwner.UserID == actorUserID
			reassigned = !ownerActs && actorIsSystem
			if !ownerActs && !reassigned {
				return apperror.NewForbidden("only the tenant owner can transfer tenant ownership")
			}
			if reassigned && strings.TrimSpace(reason) == "" {
				return apperror.NewValidation("a reason is required to reassign the tenant owner")
			}
			tenantRecord, tErr := tx.TenantRepository().FindByID(txCtx, tenantID)
			if tErr != nil {
				return tErr
			}
			if tenantRecord == nil {
				return apperror.NewNotFound("tenant")
			}
			if err := refuseSystemTenantChange(tenantRecord, "transfer ownership of"); err != nil {
				return err
			}
			ownerUser, uErr := s.userRepo.FindByID(txCtx, tu.UserID)
			if uErr != nil || ownerUser == nil {
				return apperror.NewInternal("failed to resolve user for ownership transfer", uErr)
			}
			if ownerUser.Status != shared.StatusActive {
				return apperror.NewValidation("ownership can only be transferred to an active member")
			}
			// Ownership needs only this tenant's membership and super-admin
			// grant below. The new owner is never copied into the root tenant
			// (MTN-009): that wrote a customer-controlled account into platform IT.
			if existingOwner != nil {
				existingOwner.Role = shared.TenantRoleMember
				if _, oErr = repo.CreateOrUpdate(txCtx, existingOwner); oErr != nil {
					return oErr
				}
				if s.ownerRoles != nil {
					if oErr = s.ownerRoles.RevokeRoleByName(txCtx, existingOwner.UserID, tenantID, shared.RoleSuperAdmin); oErr != nil {
						return apperror.NewInternal("failed to revoke super-admin role from previous owner", oErr)
					}
				}
			}
			if s.ownerRoles != nil {
				if oErr = s.ownerRoles.GrantRoleByName(txCtx, tu.UserID, tenantID, shared.RoleSuperAdmin); oErr != nil {
					return apperror.NewInternal("failed to assign super-admin role to new owner", oErr)
				}
			}
			// Both users' super-admin role changed; their cached contexts must
			// not keep authorizing with the old roles.
			affected = []int64{tu.UserID}
			if existingOwner != nil {
				affected = append(affected, existingOwner.UserID)
				if reassigned {
					previousOwner = existingOwner.UserID
				}
			}
		}

		tu.Role = role
		updated, err := repo.CreateOrUpdate(txCtx, tu)
		if err != nil {
			return err
		}

		// Audit the privileged ownership transfer — whether owner-initiated or a
		// system-tenant break-glass — so it is never a silent change. Emitted inside
		// the transaction so it commits atomically with the role and super-admin
		// reassignment.
		if ownershipTransferred {
			if err := emitTenantEvent(txCtx, s.eventService, tx, tenantID, func(id int64) *event.IntegrationEvent {
				if reassigned {
					payload, _ := json.Marshal(map[string]string{"reason": reason})
					return event.NewIntegrationEvent(event.EventTypeTenantOwnershipReassigned, 1, id).SetSubject(&updated.TenantMemberUUID, "tenant_member").SetPayload(payload)
				}
				return event.NewIntegrationEvent(event.EventTypeTenantOwnershipTransferred, 1, id).SetSubject(&updated.TenantMemberUUID, "tenant_member")
			}); err != nil {
				return err
			}
		}

		result = toTenantMemberServiceDataResult(updated)
		if user, err := s.userRepo.FindByID(txCtx, updated.UserID); err == nil && user != nil {
			result.User = user
		}
		s.recordMember(txCtx, tenantID, "tenant_member.update_role", "tenant_member", updated.TenantMemberUUID,
			auditlog.Change{After: memberRoleChange{TenantMemberResponseDTO: toTenantMemberResponseDTO(*result), Reason: reason}})
		return nil
	})
	if err == nil {
		err = s.invalidateAccess(ctx, affected...)
	}
	if err == nil && previousOwner != 0 && s.notify != nil {
		if prev, uErr := s.userRepo.FindByID(ctx, previousOwner); uErr == nil && prev != nil {
			s.notify(ctx, tenantID, prev.Email, NoticeOwnershipReassigned)
		}
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update tenant member role failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return result, nil
}

func (s *tenantMemberService) DeleteByUUID(ctx context.Context, tenantID int64, tenantMemberUUID uuid.UUID, actorUserID int64) error {
	ctx, span := tracer.Start(ctx, "tenantMember.delete")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.String("tenantMember.uuid", tenantMemberUUID.String()))

	// The owner, an admin, or root IT removes members (MTN-006); a plain
	// member does not. Removing the OWNER is still blocked below (ownership
	// must be transferred first).
	actorMember, rootIT, err := s.authorizeManager(ctx, tenantID, actorUserID)
	if err != nil {
		return err
	}
	if !rootIT && !managesMembers(actorMember) {
		return apperror.NewForbidden("only the tenant owner or an admin can manage members")
	}

	tu, err := s.tenantMemberRepo.FindByTenantMemberUUID(ctx, tenantMemberUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "find tenant member failed")
		return err
	}
	if tu == nil {
		span.SetStatus(codes.Error, "tenant member not found")
		return apperror.NewNotFoundWithReason("tenant member not found")
	}
	if tu.TenantID != tenantID {
		span.SetStatus(codes.Error, "tenant member not found")
		return apperror.NewNotFoundWithReason("tenant member not found")
	}

	if tu.Role == shared.TenantRoleOwner {
		return apperror.NewValidation("cannot remove a tenant owner directly — transfer ownership first")
	}

	err = s.uow.Do(ctx, func(txCtx context.Context, tx Transaction) error {
		repo := tx.TenantMemberRepository()
		if err := repo.DeleteByUUID(txCtx, tenantMemberUUID); err != nil {
			return err
		}
		if err := tx.DeactivateRemovedMember(txCtx, tenantID, tu.UserID); err != nil {
			return err
		}

		if err := emitTenantEvent(txCtx, s.eventService, tx, tenantID, func(id int64) *event.IntegrationEvent {
			return event.NewIntegrationEvent(event.EventTypeTenantMemberRemoved, 1, id).SetSubject(&tenantMemberUUID, "tenant_member")
		}); err != nil {
			return err
		}
		s.recordMember(txCtx, tenantID, "tenant_member.delete", "tenant_member", tenantMemberUUID,
			auditlog.Change{Before: map[string]any{"id": tenantMemberUUID.String()}})
		return nil
	})
	if err == nil {
		err = s.invalidateAccess(ctx, tu.UserID)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "delete tenant member failed")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *tenantMemberService) ResolveUserID(ctx context.Context, userUUID uuid.UUID) (int64, error) {
	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, apperror.NewNotFound("user")
	}
	return user.UserID, nil
}

// authorizeManager verifies the actor is a member of the target tenant or is
// root IT acting on it (middleware.RootITOn: the cross-tenant rule granted
// this call on tenantID, or a root-tenant caller on the root tenant). It
// returns the actor's membership row in the target tenant (nil for root IT
// that is not a member) and whether the actor is root IT, which the platform-
// only member rules (adding members, assigning an owner) check.
func (s *tenantMemberService) authorizeManager(ctx context.Context, tenantID, actorUserID int64) (*TenantMember, bool, error) {
	if actorUserID <= 0 {
		return nil, false, apperror.NewForbidden("actor user is required")
	}
	targetMember, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenantID, actorUserID)
	if err != nil {
		return nil, false, apperror.NewInternal("failed to verify tenant membership", err)
	}
	rootIT := middleware.RootITOn(ctx, tenantID)
	if targetMember == nil && !rootIT {
		return nil, false, apperror.NewForbidden("actor cannot manage this tenant")
	}
	return targetMember, rootIT, nil
}

// authorizeTenantManagement is the one tenant-management gate for REST and
// gRPC (MTN-004). A caller acting on its own tenant is judged by the
// same-tenant rules: a user must be a member of it, and a bare service only
// passes on the root tenant (the control plane managing its own tenant). Any
// other tenant goes through the cross-tenant rule, middleware.AuthorizeCrossTenant.
// The returned context carries the target's scope; pass it on to the service.
func authorizeTenantManagement(ctx context.Context, ms TenantMemberService, action string, target *TenantServiceDataResult, actorUserID int64) (context.Context, error) {
	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return ctx, apperror.NewUnauthorized("authenticated actor is required")
	}
	if target.TenantID != scope.ActorTenant {
		return middleware.AuthorizeCrossTenant(ctx, action, target.TenantID)
	}
	if actorUserID <= 0 {
		if root, err := middleware.IsRootActor(ctx); err == nil && root {
			return ctx, nil
		}
		return ctx, apperror.NewForbidden("only root-tenant principals or tenant members can manage this tenant")
	}
	member, err := ms.CanManageTenant(ctx, actorUserID, target.TenantUUID)
	if err != nil {
		return ctx, err
	}
	if !member {
		return ctx, apperror.NewForbidden("you do not have access to manage this tenant")
	}
	return ctx, nil
}

// authorizeTenantDelete is the one delete rule for REST and gRPC (MTN-008):
// the owner deletes its own tenant, root IT deletes another through the
// cross-tenant rule. confirmName must repeat the tenant's name. The root
// tenant is refused by the service (refuseSystemTenantChange).
func authorizeTenantDelete(ctx context.Context, ms TenantMemberService, action string, target *TenantServiceDataResult, actorUserID int64, confirmName string) (context.Context, error) {
	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return ctx, apperror.NewUnauthorized("authenticated actor is required")
	}
	if target.TenantID != scope.ActorTenant {
		granted, err := middleware.AuthorizeCrossTenant(ctx, action, target.TenantID)
		if err != nil {
			return ctx, err
		}
		ctx = granted
	} else {
		owner := false
		if actorUserID > 0 {
			var err error
			if owner, err = ms.IsTenantOwner(ctx, actorUserID, target.TenantID); err != nil {
				return ctx, err
			}
		}
		if !owner {
			return ctx, apperror.NewForbidden("only the tenant owner can delete the tenant")
		}
	}
	if confirmName != target.Name {
		return ctx, apperror.NewValidation("confirm_name must repeat the tenant's name to confirm the deletion")
	}
	return ctx, nil
}

func isOwner(m *TenantMember) bool { return m != nil && m.Role == shared.TenantRoleOwner }

// managesMembers is what the admin role means (MTN-006): the owner and admins
// add, invite and remove members. Role changes, ownership and the tenant's
// lifecycle stay the owner's.
func managesMembers(m *TenantMember) bool {
	return m != nil && (m.Role == shared.TenantRoleOwner || m.Role == shared.TenantRoleAdmin)
}

// authorizeTenantLifecycleChange enforces TEN-003 on a tenant update, shared by
// REST and gRPC. Renaming (name is the DNS slug, the tenant's identity) and
// changing status (deactivate/reactivate) are owner actions: a plain member
// holding tenant:update may still edit display name and description. Suspension
// and pending are platform lifecycle states that only a system-tenant actor sets
// or lifts, so a suspended tenant cannot reactivate itself. name "" means the
// caller is not changing the name.
func authorizeTenantLifecycleChange(ctx context.Context, ms TenantMemberService, actorIsSystem bool, actorUserID int64, current *TenantServiceDataResult, name, status string) error {
	if current == nil {
		return apperror.NewNotFound("tenant")
	}
	nameChanged := name != "" && name != current.Name
	statusChanged := status != current.Status
	if actorIsSystem || (!nameChanged && !statusChanged) {
		return nil
	}
	if statusChanged && (current.Status == shared.StatusSuspended || status == shared.StatusSuspended || status == shared.StatusPending) {
		return apperror.NewForbidden("only the platform operator can suspend a tenant or lift a suspension")
	}
	owner, err := ms.IsTenantOwner(ctx, actorUserID, current.TenantID)
	if err != nil {
		return err
	}
	if !owner {
		return apperror.NewForbidden("only the tenant owner can rename the tenant or change its status")
	}
	return nil
}

// IsTenantOwner reports whether the user holds the owner role in the tenant
// (TEN-003: owner-only tenant actions such as rename and deactivate).
func (s *tenantMemberService) IsTenantOwner(ctx context.Context, userID int64, tenantID int64) (bool, error) {
	m, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenantID, userID)
	if err != nil {
		return false, apperror.NewInternal("failed to verify tenant ownership", err)
	}
	return isOwner(m), nil
}

// IsUserInTenant checks if a user is a member of the specified tenant
func (s *tenantMemberService) IsUserInTenant(ctx context.Context, userID int64, tenantUUID uuid.UUID) (bool, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.isUserInTenant")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID), attribute.String("tenant.uuid", tenantUUID.String()))

	// First get the tenant to retrieve tenant_id
	tenant, err := s.tenantRepo.FindByUUID(ctx, tenantUUID)
	if err != nil || tenant == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return false, apperror.OnMiss(err, apperror.NewNotFound("tenant"))
	}

	// Check if user is in tenant_members
	tenantMember, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenant.TenantID, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "check user in tenant failed")
		return false, err
	}

	span.SetStatus(codes.Ok, "")
	return tenantMember != nil, nil
}

// CanManageTenant reports whether the user is a member of the target tenant,
// the same-tenant half of authorizeTenantManagement. Root IT reaches another
// tenant only through the cross-tenant rule, never through this.
func (s *tenantMemberService) CanManageTenant(ctx context.Context, userID int64, tenantUUID uuid.UUID) (bool, error) {
	ctx, span := tracer.Start(ctx, "tenantMember.canManageTenant")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID), attribute.String("tenant.uuid", tenantUUID.String()))

	target, err := s.tenantRepo.FindByUUID(ctx, tenantUUID)
	if err != nil || target == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "tenant not found")
		return false, apperror.OnMiss(err, apperror.NewNotFound("tenant"))
	}

	// Member of the target tenant?
	member, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, target.TenantID, userID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "check target membership failed")
		return false, err
	}
	span.SetStatus(codes.Ok, "")
	return member != nil, nil
}

func toTenantMemberServiceDataResult(tu *TenantMember) *TenantMemberServiceDataResult {
	return &TenantMemberServiceDataResult{
		TenantMemberUUID: tu.TenantMemberUUID,
		TenantID:         tu.TenantID,
		UserID:           tu.UserID,
		Role:             tu.Role,
		CreatedAt:        tu.CreatedAt,
		UpdatedAt:        tu.UpdatedAt,
	}
}
