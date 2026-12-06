package iam

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockAuthzInvalidator struct {
	failingAuthorizationTokenInvalidator
	invalidateAPIChangeFn func(apiIDs ...int64) error
}

func (m *mockAuthzInvalidator) InvalidateAPIChange(_ context.Context, apiIDs ...int64) error {
	return m.invalidateAPIChangeFn(apiIDs...)
}

// Deleting an API or a service soft-deletes its permissions; users holding them
// must lose them now, not when the 10-minute user-context cache expires (DAT-009).
func TestDeleteInvalidatesHoldersOfRemovedPermissions(t *testing.T) {
	tenantID := int64(1)

	t.Run("API delete", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		var got []int64
		rec, audit := txTestAudit(t, db)
		svc := mustNewAPIService(APIServiceDeps{Audit: rec,
			DB: db,
			APIRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return newAPI(42, "a", tenantID), nil },
			},
			ServiceRepo: &mockServiceRepo{},
		})
		svc.(*apiService).authzInvalidator = &mockAuthzInvalidator{invalidateAPIChangeFn: func(ids ...int64) error { got = ids; return nil }}

		_, err := svc.DeleteByUUID(context.Background(), uuid.New(), tenantID)
		require.NoError(t, err)
		assert.Equal(t, []int64{42}, got)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "api.delete", audit.entries[0].Action)
		assert.Contains(t, audit.entries[0].Changes, `"before":{"id":`)
		assert.Equal(t, []bool{true}, audit.inTx, "the row is written inside the delete's transaction (ADR-0005)")
	})

	t.Run("API delete: invalidation failure is reported", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		rec, audit := testAudit(t)
		svc := mustNewAPIService(APIServiceDeps{Audit: rec,
			DB: db,
			APIRepo: &mockAPIRepo{
				findByUUIDAndTenantIDFn: func(_ uuid.UUID, _ int64) (*API, error) { return newAPI(42, "a", tenantID), nil },
			},
			ServiceRepo: &mockServiceRepo{},
		})
		svc.(*apiService).authzInvalidator = &mockAuthzInvalidator{invalidateAPIChangeFn: func(...int64) error { return assert.AnError }}

		_, err := svc.DeleteByUUID(context.Background(), uuid.New(), tenantID)
		require.Error(t, err)
		// The delete committed, and its audit row commits with it (ADR-0005);
		// only the invalidation after the commit failed.
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "api.delete", audit.entries[0].Action)
	})

	t.Run("service delete", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT "api_id" FROM "apis".*`).
			WillReturnRows(sqlmock.NewRows([]string{"api_id"}).AddRow(4).AddRow(5))
		expectAnyUpdate(mock, "permissions").WillReturnResult(sqlmock.NewResult(0, 2))
		expectAnyUpdate(mock, "apis").WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		id := uuid.New()
		rec, audit := txTestAudit(t, db)
		svc := mustNewServiceService(ServiceServiceDeps{Audit: rec,
			DB: db,
			ServiceRepo: &mockServiceRepo{
				findByUUIDFn: func(_ any, _ ...string) (*Service, error) {
					return &Service{ServiceUUID: id, Name: "svc", TenantID: tenantID}, nil
				},
			},
			APIRepo:           &mockAPIRepo{},
			ServicePolicyRepo: &mockServicePolicyRepo{},
			PolicyRepo:        &mockPolicyRepo{},
		})
		var got []int64
		svc.(*serviceService).authzInvalidator = &mockAuthzInvalidator{invalidateAPIChangeFn: func(ids ...int64) error { got = ids; return nil }}

		_, err := svc.DeleteByUUID(context.Background(), id, tenantID)
		require.NoError(t, err)
		assert.Equal(t, []int64{4, 5}, got)
		require.Len(t, audit.entries, 1)
		assert.Equal(t, "service.delete", audit.entries[0].Action)
		assert.Equal(t, id.String(), audit.entries[0].ResourceID)
		assert.Equal(t, []bool{true}, audit.inTx, "the row is written inside the delete's transaction (ADR-0005)")
	})
}

func TestDBAuthorizationTokenInvalidator_InvalidateAPIChange(t *testing.T) {
	db, mock := newMockGormDB(t)
	cacheInvalidator := &recordingInvalidator{}
	invalidator := NewDBAuthorizationTokenInvalidator(db, cacheInvalidator, nil)

	mock.ExpectQuery(`SELECT DISTINCT "role_permissions"."role_id" FROM "role_permissions" JOIN permissions ON permissions.permission_id = role_permissions.permission_id WHERE permissions.api_id IN \(\$1,\$2\)`).
		WithArgs(int64(4), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"role_id"}).AddRow(int64(7)))
	mock.ExpectQuery(`SELECT DISTINCT "user_id" FROM "user_roles" WHERE role_id IN \(\$1\)`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(int64(11)))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT DISTINCT "sub" FROM "user_identities"`).
		WillReturnRows(sqlmock.NewRows([]string{"sub"}).AddRow("sub-11"))

	require.NoError(t, invalidator.InvalidateAPIChange(context.Background(), 4, 5))
	assert.Equal(t, []string{"sub-11"}, cacheInvalidator.subs)
	assert.NoError(t, mock.ExpectationsWereMet())
	require.NoError(t, invalidator.InvalidateAPIChange(context.Background()))
}
