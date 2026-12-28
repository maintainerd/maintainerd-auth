package tenant

import (
	"context"

	"github.com/google/uuid"
)

// ---------------------------------------------------------------------------
// mockTenantService
// ---------------------------------------------------------------------------

type mockTenantService struct {
	getFn              func(TenantServiceGetFilter) (*TenantServiceGetResult, error)
	getByUUIDFn        func(uuid.UUID) (*TenantServiceDataResult, error)
	getSystemFn        func() (*TenantServiceDataResult, error)
	getByNameFn        func(string) (*TenantServiceDataResult, error)
	createFn           func(string, string, string) (*TenantServiceDataResult, error)
	updateFn           func(uuid.UUID, string, string, string, string) (*TenantServiceDataResult, error)
	setStatusByUUIDFn  func(uuid.UUID, string) (*TenantServiceDataResult, error)
	setBillingStatusFn func(uuid.UUID, string, string) (*TenantServiceDataResult, error)
	deleteByUUIDFn     func(uuid.UUID) (*TenantServiceDataResult, error)
}

func (m *mockTenantService) Get(_ context.Context, f TenantServiceGetFilter) (*TenantServiceGetResult, error) {
	if m.getFn != nil {
		return m.getFn(f)
	}
	return &TenantServiceGetResult{}, nil
}
func (m *mockTenantService) GetByUUID(_ context.Context, id uuid.UUID) (*TenantServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id)
	}
	return nil, nil
}
func (m *mockTenantService) GetSystem(_ context.Context) (*TenantServiceDataResult, error) {
	if m.getSystemFn != nil {
		return m.getSystemFn()
	}
	return nil, nil
}
func (m *mockTenantService) GetByName(_ context.Context, name string) (*TenantServiceDataResult, error) {
	if m.getByNameFn != nil {
		return m.getByNameFn(name)
	}
	return nil, nil
}
func (m *mockTenantService) Create(_ context.Context, n, dn, desc string) (*TenantServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(n, dn, desc)
	}
	return nil, nil
}
func (m *mockTenantService) Update(_ context.Context, id uuid.UUID, n, dn, desc, s string) (*TenantServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(id, n, dn, desc, s)
	}
	return nil, nil
}
func (m *mockTenantService) SetStatusByUUID(_ context.Context, id uuid.UUID, s string) (*TenantServiceDataResult, error) {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, s)
	}
	return nil, nil
}
func (m *mockTenantService) SetBillingStatusByUUID(_ context.Context, id uuid.UUID, s, reason string) (*TenantServiceDataResult, error) {
	if m.setBillingStatusFn != nil {
		return m.setBillingStatusFn(id, s, reason)
	}
	return nil, nil
}
func (m *mockTenantService) DeleteByUUID(_ context.Context, id uuid.UUID, _ int64) (*TenantServiceDataResult, error) {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// mockTenantMemberService
// ---------------------------------------------------------------------------

type mockTenantMemberService struct {
	createFn             func(int64, int64, string) (*TenantMemberServiceDataResult, error)
	createByUserUUIDFn   func(int64, uuid.UUID, string) (*TenantMemberServiceDataResult, error)
	getByUUIDFn          func(uuid.UUID) (*TenantMemberServiceDataResult, error)
	getByTenantAndUserFn func(int64, int64) (*TenantMemberServiceDataResult, error)
	listByTenantFn       func(TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error)
	listByUserFn         func(int64) ([]TenantMemberServiceDataResult, error)
	updateRoleFn         func(int64, uuid.UUID, string) (*TenantMemberServiceDataResult, error)
	deleteByUUIDFn       func(int64, uuid.UUID) error
	isUserInTenantFn     func(int64, uuid.UUID) (bool, error)
	canManageTenantFn    func(int64, uuid.UUID) (bool, error)
	isTenantOwnerFn      func(int64, int64) (bool, error)
	inviteMemberFn       func(tenantID int64, email, role string) (uuid.UUID, error)
	inviteOwnerAsRootFn  func(tenantID int64, email string) (uuid.UUID, error)

	// lastActorUserID records the acting user the caller passed in, so tests can
	// assert the actor came from the verified token and not the request body.
	lastActorUserID int64
}

func (m *mockTenantMemberService) Create(_ context.Context, tenantID, userID int64, role string, _ int64) (*TenantMemberServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(tenantID, userID, role)
	}
	return nil, nil
}
func (m *mockTenantMemberService) CreateByUserUUID(_ context.Context, tenantID int64, userUUID uuid.UUID, role string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	m.lastActorUserID = actorUserID
	if m.createByUserUUIDFn != nil {
		return m.createByUserUUIDFn(tenantID, userUUID, role)
	}
	return nil, nil
}
func (m *mockTenantMemberService) GetByUUID(_ context.Context, id uuid.UUID) (*TenantMemberServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(id)
	}
	return nil, nil
}
func (m *mockTenantMemberService) GetByTenantAndUser(_ context.Context, tenantID, userID int64) (*TenantMemberServiceDataResult, error) {
	if m.getByTenantAndUserFn != nil {
		return m.getByTenantAndUserFn(tenantID, userID)
	}
	return nil, nil
}
func (m *mockTenantMemberService) ListByTenant(_ context.Context, filter TenantMemberServiceListFilter) (*TenantMemberServiceListResult, error) {
	if m.listByTenantFn != nil {
		return m.listByTenantFn(filter)
	}
	return nil, nil
}
func (m *mockTenantMemberService) ListByUser(_ context.Context, userID int64) ([]TenantMemberServiceDataResult, error) {
	if m.listByUserFn != nil {
		return m.listByUserFn(userID)
	}
	return nil, nil
}
func (m *mockTenantMemberService) UpdateRole(_ context.Context, tenantID int64, id uuid.UUID, role, _ string, actorUserID int64) (*TenantMemberServiceDataResult, error) {
	m.lastActorUserID = actorUserID
	if m.updateRoleFn != nil {
		return m.updateRoleFn(tenantID, id, role)
	}
	return nil, nil
}
func (m *mockTenantMemberService) DeleteByUUID(_ context.Context, tenantID int64, id uuid.UUID, actorUserID int64) error {
	m.lastActorUserID = actorUserID
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(tenantID, id)
	}
	return nil
}

func (m *mockTenantMemberService) ResolveUserID(_ context.Context, _ uuid.UUID) (int64, error) {
	return 1, nil
}
func (m *mockTenantMemberService) IsUserInTenant(_ context.Context, userID int64, tenantUUID uuid.UUID) (bool, error) {
	if m.isUserInTenantFn != nil {
		return m.isUserInTenantFn(userID, tenantUUID)
	}
	return false, nil
}

// CanManageTenant defaults to allow so handler tests exercise the handler logic;
// set canManageTenantFn to test the access-denied path explicitly.
func (m *mockTenantMemberService) CanManageTenant(_ context.Context, userID int64, tenantUUID uuid.UUID) (bool, error) {
	if m.canManageTenantFn != nil {
		return m.canManageTenantFn(userID, tenantUUID)
	}
	return true, nil
}

func (m *mockTenantMemberService) InviteMember(_ context.Context, tenantID int64, email, role string, actorUserID int64) (uuid.UUID, error) {
	m.lastActorUserID = actorUserID
	if m.inviteMemberFn != nil {
		return m.inviteMemberFn(tenantID, email, role)
	}
	return uuid.New(), nil
}

func (m *mockTenantMemberService) InviteOwnerAsRoot(_ context.Context, tenantID int64, email string) (uuid.UUID, error) {
	if m.inviteOwnerAsRootFn != nil {
		return m.inviteOwnerAsRootFn(tenantID, email)
	}
	return uuid.New(), nil
}

func (m *mockTenantMemberService) JoinByInvite(context.Context, int64, int64, string) error {
	return nil
}

// IsTenantOwner defaults to owner, like CanManageTenant; set isTenantOwnerFn
// to test the member (non-owner) path.
func (m *mockTenantMemberService) IsTenantOwner(_ context.Context, userID int64, tenantID int64) (bool, error) {
	if m.isTenantOwnerFn != nil {
		return m.isTenantOwnerFn(userID, tenantID)
	}
	return true, nil
}

func (m *mockTenantService) TenantSlug(context.Context, int64) (string, bool, error) {
	return "", false, nil
}

func (m *mockTenantService) TenantDisplayName(context.Context, int64) (string, error) {
	return "", nil
}

func (m *mockTenantService) TenantIDByUUID(context.Context, uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *mockTenantService) SystemTenantID(context.Context) (int64, error) {
	return 0, nil
}
