package tenant

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingAccessInvalidator struct {
	users []int64
	err   error
}

func (r *recordingAccessInvalidator) InvalidateUsers(_ context.Context, ids ...int64) error {
	r.users = append(r.users, ids...)
	return r.err
}

type recordingTenantCache struct{ tenants []int64 }

func (r *recordingTenantCache) InvalidateUser(context.Context, string, string) {}
func (r *recordingTenantCache) InvalidateUserAll(context.Context, string)      {}
func (r *recordingTenantCache) InvalidateAllUsers(context.Context)             {}
func (r *recordingTenantCache) InvalidateTenant(_ context.Context, id int64) {
	r.tenants = append(r.tenants, id)
}

// DAT-009 item 1: the demoted owner loses super-admin, and the new owner gains
// it; neither may keep authorizing from a cached user context.
func TestTenantMemberService_OwnershipTransfer_InvalidatesBothOwners(t *testing.T) {
	tmUUID := uuid.New()
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	oldOwner := &TenantMember{TenantMemberUUID: uuid.New(), TenantID: 1, UserID: 4, Role: "owner"}
	newOwner := &TenantMember{TenantMemberUUID: tmUUID, TenantID: 1, UserID: 5, Role: "member"}
	memberRepo := &mockTenantMemberRepo{
		findByTenantMemberUUIDFn: func(uuid.UUID) (*TenantMember, error) { return newOwner, nil },
		findOwnerByTenantIDFn:    func(int64) (*TenantMember, error) { return oldOwner, nil },
		findByTenantAndUserFn: func(tID, uID int64) (*TenantMember, error) {
			if tID == 1 && uID == 4 {
				return oldOwner, nil
			}
			return nil, nil
		},
		createOrUpdateFn: func(m *TenantMember) (*TenantMember, error) { return m, nil },
	}
	provisioner := &testUserProvisioner{
		revokeFn: func(context.Context, int64, int64, string) error { return nil },
		grantFn:  func(context.Context, int64, int64, string) error { return nil },
	}
	svc := newTestMemberService(t, TenantMemberServiceDeps{
		MemberRepo: memberRepo,
		Users: &mockUserRepo{
			findByIDFn: func(id int64) (*MemberUser, error) {
				return &MemberUser{UserID: id, UserUUID: uuid.New(), Status: shared.StatusActive}, nil
			},
		},
		TenantRepo:  &mockTenantRepo{},
		UOW:         NewGormUnitOfWork(db, &mockTenantRepo{}, memberRepo, nil),
		Provisioner: provisioner,
		OwnerRoles:  provisioner,
	})
	inv := &recordingAccessInvalidator{}
	svc.(*tenantMemberService).accessInvalidator = (inv)

	_, err := svc.UpdateRole(context.Background(), 1, tmUUID, "owner", "", 4)
	require.NoError(t, err)
	assert.ElementsMatch(t, []int64{4, 5}, inv.users)

	inv.err = assert.AnError
	oldOwner.Role, newOwner.Role = "owner", "member"
	db2, mock2 := newMockGormDB(t)
	mock2.ExpectBegin()
	mock2.ExpectCommit()
	svc = newTestMemberService(t, TenantMemberServiceDeps{
		MemberRepo: memberRepo,
		Users: &mockUserRepo{
			findByIDFn: func(id int64) (*MemberUser, error) {
				return &MemberUser{UserID: id, UserUUID: uuid.New(), Status: shared.StatusActive}, nil
			},
		},
		TenantRepo:  &mockTenantRepo{},
		UOW:         NewGormUnitOfWork(db2, &mockTenantRepo{}, memberRepo, nil),
		Provisioner: provisioner,
		OwnerRoles:  provisioner,
	})
	svc.(*tenantMemberService).accessInvalidator = (inv)
	_, err = svc.UpdateRole(context.Background(), 1, tmUUID, "owner", "", 4)
	require.Error(t, err, "a failed invalidation is reported, as for IAM role changes")
}

// DAT-009 item 1: a removed member's cached context must not keep authorizing.
func TestTenantMemberService_Delete_InvalidatesRemovedMember(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	for i := 0; i < 3; i++ {
		mock.ExpectExec(`UPDATE`).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()
	svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
		findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
			return &TenantMember{TenantMemberUUID: i, TenantID: 1, UserID: 42}, nil
		},
	}, &mockUserRepo{}, &mockTenantRepo{})
	inv := &recordingAccessInvalidator{}
	svc.(*tenantMemberService).accessInvalidator = (inv)

	require.NoError(t, svc.DeleteByUUID(rootITOn(1), 1, uuid.New(), 99))
	assert.Equal(t, []int64{42}, inv.users)
}

// DAT-009 item 5: suspending a tenant drops its users' cached contexts at once.
func TestTenantService_SetStatus_InvalidatesTenantCache(t *testing.T) {
	repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return newTenant(7, "acme"), nil }}
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE user_sessions`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`UPDATE oauth_refresh_tokens`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	svc := newTestTenantService(t, TenantServiceDeps{
		TenantRepo: repo,
		UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
	})
	rec := &recordingTenantCache{}
	svc.(*tenantService).cacheInvalidator = rec

	_, err := svc.SetStatusByUUID(context.Background(), uuid.New(), "suspended")
	require.NoError(t, err)
	assert.Equal(t, []int64{7}, rec.tenants)
}
