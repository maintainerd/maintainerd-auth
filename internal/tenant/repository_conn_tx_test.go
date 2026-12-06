package tenant

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// ADR-0005: the tenant repositories' own queries join the transaction RunInTx
// puts in ctx.
func TestRepositoriesJoinRunInTxTransaction(t *testing.T) {
	db, mock := newMockGormDB(t)
	count := func(n int64) *sqlmock.Rows { return sqlmock.NewRows([]string{"count"}).AddRow(n) }
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "policies"`).WillReturnRows(count(1))
	mock.ExpectExec(`INSERT INTO tenant_slug_history`).WithArgs("acme", int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT count\(\*\) FROM "tenant_slug_history"`).WillReturnRows(count(0))
	mock.ExpectQuery(`SELECT \* FROM "tenant_members" WHERE role = \$1`).WillReturnRows(sqlmock.NewRows([]string{"tenant_member_id"}))
	mock.ExpectQuery(`UPDATE tenant_settings SET audit_config = audit_config`).WillReturnRows(sqlmock.NewRows([]string{"tenant_setting_id"}))
	mock.ExpectCommit()

	tenants, members, settings := NewTenantRepository(db), NewTenantMemberRepository(db), NewTenantSettingRepository(db)
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		named, err := tenants.PolicyReferencesSlug(ctx, "acme")
		require.NoError(t, err)
		assert.True(t, named)
		require.NoError(t, tenants.ReleaseSlug(ctx, "acme", 3))
		reserved, err := tenants.SlugReservedForOther(ctx, "acme", 4, time.Now())
		require.NoError(t, err)
		assert.False(t, reserved)
		owner, err := members.FindOwnerByTenantID(ctx, 3)
		require.NoError(t, err)
		assert.Nil(t, owner)
		s, err := settings.MergeConfig(ctx, 3, "audit_config", []byte(`{}`))
		require.NoError(t, err)
		assert.Nil(t, s)
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// The direct (non-transactional) unit skips the writes that reach other
// domains' rows, as it did when it exposed a nil transaction.
func TestDirectTransaction_SkipsCrossDomainWrites(t *testing.T) {
	err := newDirectUnitOfWork(&mockTenantRepo{}, &mockTenantMemberRepo{}).Do(context.Background(), func(ctx context.Context, tx Transaction) error {
		require.NoError(t, tx.RevokeTenantSessions(ctx, 1))
		require.NoError(t, tx.DeactivateTenantUsers(ctx, 1))
		require.NoError(t, tx.DeactivateRemovedMember(ctx, 1, 2))
		return tx.RetargetSystemClientHosts(ctx, 1, "old", "new")
	})
	require.NoError(t, err)
}

func TestTenantMemberService_DeleteByUUID_DeactivationErrorRollsBack(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE users SET status`).WillReturnError(errors.New("deactivate failed"))
	mock.ExpectRollback()
	svc := newTenantMemberServiceForTest(db, &mockTenantMemberRepo{
		findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
			return &TenantMember{TenantMemberUUID: i, TenantID: 1, UserID: 42}, nil
		},
	}, &mockUserRepo{}, &mockTenantRepo{})
	err := svc.DeleteByUUID(rootITOn(1), 1, uuid.New(), 99)
	require.ErrorContains(t, err, "deactivate failed")
	require.NoError(t, mock.ExpectationsWereMet())
}

type stubSeeder struct {
	err   error
	calls []int64
}

func (s *stubSeeder) SeedTenant(_ context.Context, tenantID int64) error {
	s.calls = append(s.calls, tenantID)
	return s.err
}

// The seed runs inside the create transaction: a failed seed rolls the tenant
// back and records nothing.
func TestTenantService_Create_Seeds(t *testing.T) {
	for _, tc := range []struct {
		name    string
		seedErr error
	}{{"seeded → commit", nil}, {"seed error → rollback", errors.New("seed failed")}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTenantRepo{findByUUIDFn: func(_ any, _ ...string) (*Tenant, error) { return newTenant(5, "acme"), nil }}
			db, mock := newMockGormDB(t)
			mock.ExpectBegin()
			if tc.seedErr != nil {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			seeder := &stubSeeder{err: tc.seedErr}
			rec, audit := testAudit(t)
			svc := newTestTenantService(t, TenantServiceDeps{
				TenantRepo: repo, Seeder: seeder, Audit: rec,
				UOW: NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, nil),
			})
			_, err := svc.Create(context.Background(), "acme", "Acme", "")
			assert.Equal(t, []int64{5}, seeder.calls)
			if tc.seedErr != nil {
				require.ErrorIs(t, err, tc.seedErr)
				assert.Empty(t, audit.entries)
			} else {
				require.NoError(t, err)
				assert.Len(t, audit.entries, 1)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
