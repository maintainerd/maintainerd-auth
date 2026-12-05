package tenant

import (
	"context"
	"errors"
	"fmt"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newTenantMemberServiceForTest(db *gorm.DB, memberRepo TenantMemberRepository, userRepo UserReader, tenantRepo TenantRepository) TenantMemberService {
	rec, _ := auditlog.NewRecorder(&captureAuditLogger{})
	svc, _ := NewTenantMemberService(TenantMemberServiceDeps{
		MemberRepo: memberRepo,
		Users:      userRepo,
		TenantRepo: tenantRepo,
		UOW:        NewGormUnitOfWork(db, tenantRepo, memberRepo, nil),
		Audit:      rec,
	})
	return svc
}

type testUserProvisioner struct {
	grantFn  func(context.Context, *gorm.DB, int64, int64, string) error
	revokeFn func(context.Context, *gorm.DB, int64, int64, string) error
	ensured  []int64 // target tenants EnsureUserInTenant was called for
}

func (p *testUserProvisioner) EnsureUserInTenant(_ context.Context, _ uuid.UUID, targetTenantID int64) (int64, error) {
	p.ensured = append(p.ensured, targetTenantID)
	return 0, nil
}

func (p *testUserProvisioner) GrantRoleByName(ctx context.Context, tx *gorm.DB, userID, tenantID int64, role string) error {
	if p.grantFn != nil {
		return p.grantFn(ctx, tx, userID, tenantID, role)
	}
	return nil
}

func (p *testUserProvisioner) RevokeRoleByName(ctx context.Context, tx *gorm.DB, userID, tenantID int64, role string) error {
	if p.revokeFn != nil {
		return p.revokeFn(ctx, tx, userID, tenantID, role)
	}
	return nil
}

func TestTenantMemberService_GetByUUID(t *testing.T) {
	id := uuid.New()

	t.Run("not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.GetByUUID(context.Background(), id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("repo error is mapped to not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.GetByUUID(context.Background(), id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, Role: "member"}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.GetByUUID(context.Background(), id)
		require.NoError(t, err)
		assert.Equal(t, id, res.TenantMemberUUID)
		assert.Equal(t, "member", res.Role)
	})
}

func TestTenantMemberService_GetByTenantAndUser(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.GetByTenantAndUser(context.Background(), 1, 2)
		require.Error(t, err)
	})

	t.Run("repo error is mapped to not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.GetByTenantAndUser(context.Background(), 1, 2)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		mid := uuid.New()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: mid, TenantID: 1, UserID: 2, Role: "admin"}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.GetByTenantAndUser(context.Background(), 1, 2)
		require.NoError(t, err)
		assert.Equal(t, "admin", res.Role)
	})
}

func TestTenantMemberService_CreateByUserUUID(t *testing.T) {
	userUUID := uuid.New()

	t.Run("user not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) { return nil, nil },
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("already a member", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return &TenantMember{}, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return &MemberUser{UserID: 5, TenantID: 999}, nil // 999 = mock system tenant (source pool)
			},
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already a member")
	})

	t.Run("duplicate check error", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return nil, errors.New("lookup failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return &MemberUser{UserID: 5, TenantID: 999}, nil // 999 = mock system tenant (source pool)
			},
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to verify tenant membership")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) { return nil, nil },
			createFn: func(e *TenantMember) (*TenantMember, error) {
				e.TenantMemberUUID = uuid.New()
				return e, nil
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return &MemberUser{UserID: 5, TenantID: 999}, nil // 999 = mock system tenant (source pool)
			},
		}, &mockTenantRepo{})
		res, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.NoError(t, err)
		assert.Equal(t, int64(5), res.UserID)
	})

	t.Run("source user not in system tenant is rejected (cross-tenant copy blocked)", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		// Source user lives in some OTHER tenant (55), not the system tenant (999).
		// Copying it into the target would leak another tenant's credentials/PII.
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return &MemberUser{UserID: 5, TenantID: 55}, nil
			},
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found") // MTN-006: no cross-tenant oracle
	})
}

// TEN-002: a member of the target tenant who is not a system-tenant member must
// not be able to copy a system-tenant user (an operator) into their tenant.
func TestTenantMemberService_CreateByUserUUID_NonSystemActorForbidden(t *testing.T) {
	const actorID int64 = 77 // member of target tenant 1 only
	db, _ := newMockGormDB(t)
	svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
		findByTenantAndUserFn: func(tID, uID int64) (*TenantMember, error) {
			if tID == 1 && uID == actorID {
				return &TenantMember{TenantID: 1, UserID: actorID, Role: "member"}, nil
			}
			return nil, nil
		},
		createFn: func(*TenantMember) (*TenantMember, error) {
			t.Fatal("a member must not be created for a non-system actor")
			return nil, nil
		},
	}, &mockUserRepo{
		findByUUIDFn: func(uuid.UUID) (*MemberUser, error) {
			t.Fatal("the system user must not be resolved for a non-system actor")
			return nil, nil
		},
	}, &mockTenantRepo{})

	_, err := svc.CreateByUserUUID(context.Background(), 1, uuid.New(), "member", actorID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "only the tenant owner or an admin can manage members")
}

func TestTenantMemberService_DeleteByUUID(t *testing.T) {
	id := uuid.New()

	t.Run("not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{}, &mockTenantRepo{})
		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)
		require.Error(t, err)
	})

	// TEN-019: removing a member also deactivates their tenant-local account and
	// revokes its sessions and refresh tokens, in the same transaction.
	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE users SET status = \$1 WHERE tenant_id = \$2 AND user_id = \$3`).
			WithArgs(shared.StatusInactive, int64(1), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE user_sessions SET revoked_at = now\(\), revoked_reason = \$1 WHERE tenant_id = \$2 AND user_id = \$3`).
			WithArgs(shared.SessionRevokeAdmin, int64(1), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE oauth_refresh_tokens SET is_revoked = TRUE, revoked_at = now\(\) WHERE tenant_id = \$1 AND user_id = \$2`).
			WithArgs(int64(1), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, TenantID: 1, UserID: 42}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTenantMemberService_IsUserInTenant(t *testing.T) {
	tenantUUID := uuid.New()

	t.Run("tenant not found", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{}, &mockUserRepo{}, &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return nil, errors.New("not found") },
		})
		ok, err := svc.IsUserInTenant(context.Background(), 1, tenantUUID)
		require.Error(t, err)
		assert.False(t, ok)
	})

	t.Run("user is member", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return &TenantMember{}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 10}, nil
			},
		})
		ok, err := svc.IsUserInTenant(context.Background(), 1, tenantUUID)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("user is not member", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{}, &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 10}, nil
			},
		})
		ok, err := svc.IsUserInTenant(context.Background(), 1, tenantUUID)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("FindByTenantAndUser error", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{
			findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) {
				return &Tenant{TenantID: 10}, nil
			},
		})
		ok, err := svc.IsUserInTenant(context.Background(), 1, tenantUUID)
		require.Error(t, err)
		assert.False(t, ok)
	})
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestTenantMemberService_Create(t *testing.T) {
	t.Run("regular tenant member cannot assign owner", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		memberRepo := &mockTenantMemberRepo{findByTenantAndUserFn: func(tenantID, userID int64) (*TenantMember, error) {
			if tenantID == 1 && userID == 10 {
				return &TenantMember{TenantID: tenantID, UserID: userID}, nil
			}
			return nil, nil
		}}
		svc := newTenantMemberServiceForTest(db, memberRepo, &mockUserRepo{}, &mockTenantRepo{})

		_, err := svc.Create(context.Background(), 1, 2, "owner", 10)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "only root IT can assign a tenant owner")
	})

	t.Run("first owner completes tenant and receives super-admin atomically", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		tenantRecord := &Tenant{TenantID: 1, Status: "pending"}
		completed := false
		tenantRepo := &mockTenantRepo{
			findByIDFn: func(any, ...string) (*Tenant, error) { return tenantRecord, nil },
			createOrUpdateFn: func(record *Tenant) (*Tenant, error) {
				completed = record.Status == "active"
				return record, nil
			},
		}
		memberRepo := &mockTenantMemberRepo{createFn: func(member *TenantMember) (*TenantMember, error) {
			member.TenantMemberUUID = uuid.New()
			return member, nil
		}}
		granted := false
		provisioner := &testUserProvisioner{grantFn: func(_ context.Context, _ *gorm.DB, userID, tenantID int64, role string) error {
			granted = true
			assert.Equal(t, int64(2), userID)
			assert.Equal(t, int64(1), tenantID)
			assert.Equal(t, "super-admin", role)
			return nil
		}}
		svc := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  memberRepo,
			Users:       &mockUserRepo{},
			TenantRepo:  tenantRepo,
			UOW:         NewGormUnitOfWork(db, tenantRepo, memberRepo, nil),
			Provisioner: provisioner,
		})

		result, err := svc.Create(rootITOn(1), 1, 2, "owner", 99)

		require.NoError(t, err)
		assert.Equal(t, "owner", result.Role)
		assert.True(t, granted)
		assert.True(t, completed)
	})

	t.Run("repo error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			createFn: func(_ *TenantMember) (*TenantMember, error) {
				return nil, errors.New("create failed")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.Create(rootITOn(1), 1, 2, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("success → commit", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		mid := uuid.New()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			createFn: func(e *TenantMember) (*TenantMember, error) {
				e.TenantMemberUUID = mid
				return e, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.Create(rootITOn(1), 1, 2, "admin", 99)
		require.NoError(t, err)
		assert.Equal(t, mid, res.TenantMemberUUID)
		assert.Equal(t, "admin", res.Role)
	})
}

// ---------------------------------------------------------------------------
// CreateByUserUUID – extra paths
// ---------------------------------------------------------------------------

func TestTenantMemberService_CreateByUserUUID_Extra(t *testing.T) {
	userUUID := uuid.New()

	t.Run("Create error after user found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantAndUserFn: func(_ int64, _ int64) (*TenantMember, error) { return nil, nil },
			createFn: func(_ *TenantMember) (*TenantMember, error) {
				return nil, errors.New("create failed")
			},
		}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return &MemberUser{UserID: 5, UserUUID: userUUID, TenantID: 999}, nil // 999 = mock system tenant
			},
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "create failed")
	})

	t.Run("authevent.FindByUUID error", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{}, &mockUserRepo{
			findByUUIDFn: func(_ uuid.UUID) (*MemberUser, error) {
				return nil, errors.New("db error")
			},
		}, &mockTenantRepo{})
		_, err := svc.CreateByUserUUID(rootITOn(1), 1, userUUID, "member", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})
}

// ---------------------------------------------------------------------------
// ListByTenant
// ---------------------------------------------------------------------------

func TestTenantMemberService_ListByTenant(t *testing.T) {
	t.Run("repo error", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantFn: func(_ TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.ListByTenant(context.Background(), TenantMemberServiceListFilter{TenantID: 1, Page: 1, Limit: 10})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("success with user lookup", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		mid := uuid.New()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantFn: func(_ TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
				return &PaginationResult[TenantMember]{
					Data:  []TenantMember{{TenantMemberUUID: mid, TenantID: 1, UserID: 42, Role: "owner"}},
					Total: 1,
					Page:  1,
					Limit: 10,
				}, nil
			},
		}, &mockUserRepo{
			findByIDFn: func(_ int64) (*MemberUser, error) {
				return &MemberUser{UserID: 42, UserUUID: uuid.New(), Email: "a@b.com"}, nil
			},
		}, &mockTenantRepo{})
		res, err := svc.ListByTenant(context.Background(), TenantMemberServiceListFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		require.Len(t, res.Data, 1)
		assert.Equal(t, "owner", res.Data[0].Role)
		require.NotNil(t, res.Data[0].User)
		assert.Equal(t, "a@b.com", res.Data[0].User.Email)
	})

	t.Run("success user lookup fails gracefully", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantFn: func(_ TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
				return &PaginationResult[TenantMember]{
					Data:  []TenantMember{{TenantMemberUUID: uuid.New(), TenantID: 1, UserID: 42, Role: "member"}},
					Total: 1,
					Page:  1,
					Limit: 10,
				}, nil
			},
		}, &mockUserRepo{
			findByIDFn: func(_ int64) (*MemberUser, error) {
				return nil, errors.New("user not found")
			},
		}, &mockTenantRepo{})
		res, err := svc.ListByTenant(context.Background(), TenantMemberServiceListFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		require.Len(t, res.Data, 1)
		assert.Nil(t, res.Data[0].User)
	})

	t.Run("empty list", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantFn: func(_ TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
				return &PaginationResult[TenantMember]{Data: []TenantMember{}, Page: 1, Limit: 10}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.ListByTenant(context.Background(), TenantMemberServiceListFilter{TenantID: 1, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Empty(t, res.Data)
	})
}

// ---------------------------------------------------------------------------
// ListByUser
// ---------------------------------------------------------------------------

func TestTenantMemberService_ListByUser(t *testing.T) {
	t.Run("repo error", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findAllByUserFn: func(_ int64) ([]TenantMember, error) {
				return nil, errors.New("db error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.ListByUser(context.Background(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
	})

	t.Run("success", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		mid := uuid.New()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findAllByUserFn: func(_ int64) ([]TenantMember, error) {
				return []TenantMember{
					{TenantMemberUUID: mid, TenantID: 1, UserID: 5, Role: "member"},
					{TenantMemberUUID: uuid.New(), TenantID: 2, UserID: 5, Role: "admin"},
				}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.ListByUser(context.Background(), 5)
		require.NoError(t, err)
		require.Len(t, res, 2)
		assert.Equal(t, mid, res[0].TenantMemberUUID)
		assert.Equal(t, "admin", res[1].Role)
	})

	t.Run("empty list", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findAllByUserFn: func(_ int64) ([]TenantMember, error) {
				return []TenantMember{}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		res, err := svc.ListByUser(context.Background(), 1)
		require.NoError(t, err)
		assert.Empty(t, res)
	})
}

// ---------------------------------------------------------------------------
// UpdateRole
// ---------------------------------------------------------------------------

func TestTenantMemberService_UpdateRole(t *testing.T) {
	tmUUID := uuid.New()

	t.Run("not found → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) { return nil, nil },
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "owner", "", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("find error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) {
				return nil, errors.New("find error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "owner", "", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "find error")
	})

	t.Run("CreateOrUpdate error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(id uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: id, TenantID: 1, UserID: 5, Role: "member"}, nil
			},
			createOrUpdateFn: func(_ *TenantMember) (*TenantMember, error) {
				return nil, errors.New("update error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "admin", "", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "update error")
	})

	t.Run("cross-tenant member → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(id uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: id, TenantID: 99, UserID: 5, Role: "member"}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "owner", "", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("success with user populated", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(id uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: id, TenantID: 1, UserID: 5, Role: "member"}, nil
			},
		}, &mockUserRepo{
			findByIDFn: func(_ int64) (*MemberUser, error) {
				return &MemberUser{UserID: 5, Email: "test@test.com"}, nil
			},
		}, &mockTenantRepo{})
		res, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "admin", "", 99)
		require.NoError(t, err)
		assert.Equal(t, "admin", res.Role)
		require.NotNil(t, res.User)
		assert.Equal(t, "test@test.com", res.User.Email)
	})

	t.Run("success user lookup fails gracefully", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(id uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: id, TenantID: 1, UserID: 5, Role: "member"}, nil
			},
		}, &mockUserRepo{
			findByIDFn: func(_ int64) (*MemberUser, error) {
				return nil, errors.New("user gone")
			},
		}, &mockTenantRepo{})
		res, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "admin", "", 99)
		require.NoError(t, err)
		assert.Equal(t, "admin", res.Role)
		assert.Nil(t, res.User)
	})

	t.Run("ownership transfer updates membership and IAM role atomically", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		oldOwner := &TenantMember{TenantMemberUUID: uuid.New(), TenantID: 1, UserID: 4, Role: "owner"}
		newOwner := &TenantMember{TenantMemberUUID: tmUUID, TenantID: 1, UserID: 5, Role: "member"}
		var updatedRoles []string
		memberRepo := &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(uuid.UUID) (*TenantMember, error) { return newOwner, nil },
			findOwnerByTenantIDFn:    func(int64) (*TenantMember, error) { return oldOwner, nil },
			findByTenantAndUserFn: func(tID, uID int64) (*TenantMember, error) {
				if tID == 1 && uID == 4 {
					return oldOwner, nil
				}
				return nil, nil
			},
			createOrUpdateFn: func(member *TenantMember) (*TenantMember, error) {
				updatedRoles = append(updatedRoles, member.Role)
				return member, nil
			},
		}
		var revoked, granted int64
		provisioner := &testUserProvisioner{
			revokeFn: func(_ context.Context, _ *gorm.DB, userID, tenantID int64, role string) error {
				revoked = userID
				assert.Equal(t, int64(1), tenantID)
				assert.Equal(t, "super-admin", role)
				return nil
			},
			grantFn: func(_ context.Context, _ *gorm.DB, userID, tenantID int64, role string) error {
				granted = userID
				assert.Equal(t, int64(1), tenantID)
				assert.Equal(t, "super-admin", role)
				return nil
			},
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
		})

		result, err := svc.UpdateRole(context.Background(), 1, tmUUID, "owner", "", 4)

		require.NoError(t, err)
		assert.Equal(t, "owner", result.Role)
		assert.Equal(t, []string{"member", "owner"}, updatedRoles)
		assert.Equal(t, int64(4), revoked)
		assert.Equal(t, int64(5), granted)
		// MTN-009: the new owner is not copied into the root tenant.
		assert.Empty(t, provisioner.ensured)
	})

	t.Run("system tenant ownership cannot be transferred", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		memberRepo := &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: tmUUID, TenantID: 1, UserID: 5, Role: "member"}, nil
			},
			findOwnerByTenantIDFn: func(int64) (*TenantMember, error) {
				return &TenantMember{TenantID: 1, UserID: 99, Role: "owner"}, nil
			},
		}
		tenantRepo := &mockTenantRepo{findByIDFn: func(any, ...string) (*Tenant, error) {
			return &Tenant{TenantID: 1, IsSystem: true}, nil
		}}
		svc := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo: memberRepo,
			Users:      &mockUserRepo{},
			TenantRepo: tenantRepo,
			UOW:        NewGormUnitOfWork(db, tenantRepo, memberRepo, nil),
		})

		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "owner", "", 99)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot transfer ownership of the system tenant")
	})

	t.Run("owner cannot be directly demoted", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		memberRepo := &mockTenantMemberRepo{findByTenantMemberUUIDFn: func(uuid.UUID) (*TenantMember, error) {
			return &TenantMember{TenantMemberUUID: tmUUID, TenantID: 1, UserID: 5, Role: "owner"}, nil
		}}
		svc := newTenantMemberServiceForTest(db, memberRepo, &mockUserRepo{}, &mockTenantRepo{})

		_, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, "member", "", 99)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "transfer ownership")
	})
}

// TEN-003 (owner decision): owner and member differ. Only the owner changes
// member roles (system-tenant admins keep it), and only the CURRENT owner
// transfers ownership, to an active member, atomically.
func TestTenantMemberService_UpdateRole_OwnerOnly(t *testing.T) {
	tmUUID := uuid.New()
	owner := &TenantMember{TenantID: 1, UserID: 4, Role: shared.TenantRoleOwner}
	plain := &TenantMember{TenantID: 1, UserID: 7, Role: shared.TenantRoleMember}
	target := &TenantMember{TenantMemberUUID: tmUUID, TenantID: 1, UserID: 5, Role: shared.TenantRoleMember}
	repo := func() *mockTenantMemberRepo {
		return &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(uuid.UUID) (*TenantMember, error) { c := *target; return &c, nil },
			findOwnerByTenantIDFn:    func(int64) (*TenantMember, error) { c := *owner; return &c, nil },
			findByTenantAndUserFn: func(tID, uID int64) (*TenantMember, error) {
				switch {
				case tID == 1 && uID == 4:
					return owner, nil
				case tID == 1 && uID == 7:
					return plain, nil
				}
				return nil, nil
			},
		}
	}

	t.Run("a member cannot change roles", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		_, err := newTenantMemberServiceForTest(db, repo(), &mockUserRepo{}, &mockTenantRepo{}).UpdateRole(context.Background(), 1, tmUUID, shared.TenantRoleAdmin, "", 7)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only the tenant owner can change member roles")
	})

	t.Run("a member cannot transfer ownership", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		_, err := newTenantMemberServiceForTest(db, repo(), &mockUserRepo{}, &mockTenantRepo{}).UpdateRole(context.Background(), 1, tmUUID, shared.TenantRoleOwner, "", 7)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only the tenant owner")
	})

	t.Run("the owner can change a member's role", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		res, err := newTenantMemberServiceForTest(db, repo(), &mockUserRepo{}, &mockTenantRepo{}).UpdateRole(context.Background(), 1, tmUUID, shared.TenantRoleAdmin, "", 4)
		require.NoError(t, err)
		assert.Equal(t, shared.TenantRoleAdmin, res.Role)
	})

	// MTN-007: root IT granted the tenant reassigns its owner (recovery), with a
	// reason; a member still cannot, and nobody reassigns the root's owner.
	t.Run("root IT needs a reason to reassign the owner", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		_, err := newTenantMemberServiceForTest(db, repo(), &mockUserRepo{}, &mockTenantRepo{}).UpdateRole(rootITOn(1), 1, tmUUID, shared.TenantRoleOwner, " ", 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "a reason is required")
	})

	t.Run("root IT reassigns the owner, moving super-admin, and notifies the old owner", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		var revoked, granted int64
		provisioner := &testUserProvisioner{
			revokeFn: func(_ context.Context, _ *gorm.DB, userID, _ int64, _ string) error { revoked = userID; return nil },
			grantFn:  func(_ context.Context, _ *gorm.DB, userID, _ int64, _ string) error { granted = userID; return nil },
		}
		users := &mockUserRepo{findByIDFn: func(id int64) (*MemberUser, error) {
			return &MemberUser{UserID: id, Email: fmt.Sprintf("u%d@acme.test", id), Status: shared.StatusActive}, nil
		}}
		var log []string
		events := &recordingEvents{log: &log}
		rec, audit := testAudit(t)
		svc := newTestMemberService(t, TenantMemberServiceDeps{
			MemberRepo:  repo(),
			Users:       users,
			TenantRepo:  &mockTenantRepo{},
			UOW:         NewGormUnitOfWork(db, &mockTenantRepo{}, repo(), nil),
			Events:      events,
			Provisioner: provisioner,
			Audit:       rec,
		})
		var noticeTo string
		svc.(*tenantMemberService).notify = (func(_ context.Context, tenantID int64, to, change string) {
			noticeTo = to
			assert.Equal(t, int64(1), tenantID)
			assert.Equal(t, NoticeOwnershipReassigned, change)
		})

		res, err := svc.UpdateRole(rootITOn(1), 1, tmUUID, shared.TenantRoleOwner, "owner left the company", 99)

		require.NoError(t, err)
		assert.Equal(t, shared.TenantRoleOwner, res.Role)
		assert.Equal(t, int64(4), revoked, "the old owner loses super-admin")
		assert.Empty(t, provisioner.ensured, "no account is copied anywhere (MTN-009)")
		assert.Equal(t, int64(5), granted, "the new owner gains it")
		assert.Equal(t, "u4@acme.test", noticeTo)
		require.NotEmpty(t, events.events)
		assert.Equal(t, "tenant_member.ownership_reassigned", events.events[0].EventType)
		assert.JSONEq(t, `{"reason":"owner left the company"}`, string(events.events[0].Payload))

		// ARC-002: the service records the role change with its stated reason.
		require.Len(t, audit.entries, 1)
		e := audit.entries[0]
		assert.Equal(t, "tenant_member.update_role", e.Action)
		assert.Equal(t, "tenant_member", e.ResourceType)
		assert.Equal(t, int64(1), e.TenantID)
		assert.Contains(t, e.Changes, `"reason":"owner left the company"`)
		assert.Contains(t, e.Changes, `"role":"owner"`)
	})

	t.Run("ownership cannot go to an inactive member", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		users := &mockUserRepo{findByIDFn: func(id int64) (*MemberUser, error) {
			return &MemberUser{UserID: id, Status: shared.StatusInactive}, nil
		}}
		_, err := newTenantMemberServiceForTest(db, repo(), users, &mockTenantRepo{}).UpdateRole(context.Background(), 1, tmUUID, shared.TenantRoleOwner, "", 4)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "active member")
	})
}

// IsTenantOwner distinguishes the owner from a plain member (TEN-003).
func TestTenantMemberService_IsTenantOwner(t *testing.T) {
	repo := &mockTenantMemberRepo{findByTenantAndUserFn: func(_, uID int64) (*TenantMember, error) {
		if uID == 4 {
			return &TenantMember{Role: shared.TenantRoleOwner}, nil
		}
		return &TenantMember{Role: shared.TenantRoleMember}, nil
	}}
	svc := newTestMemberService(t, TenantMemberServiceDeps{
		MemberRepo: repo,
		Users:      &mockUserRepo{},
		TenantRepo: &mockTenantRepo{},
	})
	ok, err := svc.IsTenantOwner(context.Background(), 4, 1)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = svc.IsTenantOwner(context.Background(), 7, 1)
	require.NoError(t, err)
	assert.False(t, ok)
}

// ---------------------------------------------------------------------------
// DeleteByUUID – extra paths
// ---------------------------------------------------------------------------

func TestTenantMemberService_DeleteByUUID_Extra(t *testing.T) {
	id := uuid.New()

	t.Run("find error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(_ uuid.UUID) (*TenantMember, error) {
				return nil, errors.New("find error")
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "find error")
	})

	t.Run("delete error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, TenantID: 1}, nil
			},
			deleteByUUIDFn: func(_ any) error { return errors.New("delete failed") },
		}, &mockUserRepo{}, &mockTenantRepo{})
		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete failed")
	})

	t.Run("cross-tenant member → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, TenantID: 99}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})
		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("owner cannot be removed directly", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, TenantID: 1, Role: "owner"}, nil
			},
		}, &mockUserRepo{}, &mockTenantRepo{})

		err := svc.DeleteByUUID(rootITOn(1), 1, id, 99)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "transfer ownership")
	})
}

func TestNewTenantMemberService_RequiresAnAuditRecorder(t *testing.T) {
	_, err := NewTenantMemberService(TenantMemberServiceDeps{})
	require.Error(t, err)
}

func TestTenantMemberService_NewWithNilUnitOfWork(t *testing.T) {
	svc := newTestMemberService(t, TenantMemberServiceDeps{
		MemberRepo: &mockTenantMemberRepo{},
		Users:      &mockUserRepo{},
		TenantRepo: &mockTenantRepo{},
	})

	result, err := svc.Create(rootITOn(1), 1, 2, "member", 99)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, int64(1), result.TenantID)
}
