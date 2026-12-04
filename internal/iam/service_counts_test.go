package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A page of services is counted with one grouped query per child table, not
// two per row, and a failed count fails the list instead of reading as 0 (DAT-021).
func TestServiceLists_CountChildrenInTwoQueries(t *testing.T) {
	tenantID := int64(1)
	page := []Service{{ServiceID: 1, Name: "a"}, {ServiceID: 2, Name: "b"}, {ServiceID: 3, Name: "c"}}
	paged := func() (*PaginationResult[Service], error) {
		return &PaginationResult[Service]{Data: page, Total: 3, Page: 1, Limit: 10, TotalPages: 1}, nil
	}
	repos := func(apiCalls, policyCalls *int, countErr error) (*mockServiceRepo, *mockAPIRepo) {
		perRow := func(...any) { t.Fatal("per-row count called") }
		return &mockServiceRepo{
				findPaginatedFn:            func(ServiceRepositoryGetFilter) (*PaginationResult[Service], error) { return paged() },
				findServicesByPolicyUUIDFn: func(uuid.UUID, ServiceRepositoryGetFilter) (*PaginationResult[Service], error) { return paged() },
				countPoliciesByServiceIDFn: func(int64) (int64, error) { perRow(); return 0, nil },
				countPoliciesByServiceIDsFn: func(ids []int64) (map[int64]int64, error) {
					*policyCalls++
					assert.Equal(t, []int64{1, 2, 3}, ids)
					return map[int64]int64{2: 4}, countErr
				},
			}, &mockAPIRepo{
				countByServiceIDFn: func(int64, int64) (int64, error) { perRow(); return 0, nil },
				countByServiceIDsFn: func(ids []int64, tid int64) (map[int64]int64, error) {
					*apiCalls++
					assert.Equal(t, tenantID, tid)
					return map[int64]int64{1: 7}, nil
				},
			}
	}

	t.Run("service list", func(t *testing.T) {
		var apiCalls, policyCalls int
		serviceRepo, apiRepo := repos(&apiCalls, &policyCalls, nil)
		svc := newServiceSvc(t, serviceRepo, apiRepo, &mockServicePolicyRepo{}, &mockPolicyRepo{})
		res, err := svc.Get(context.Background(), ServiceServiceGetFilter{TenantID: &tenantID, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, 1, apiCalls)
		assert.Equal(t, 1, policyCalls)
		assert.Equal(t, int64(7), res.Data[0].APICount)
		assert.Equal(t, int64(4), res.Data[1].PolicyCount)
	})

	t.Run("policy services list", func(t *testing.T) {
		var apiCalls, policyCalls int
		serviceRepo, apiRepo := repos(&apiCalls, &policyCalls, nil)
		policyRepo := &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) { return newPolicy(tenantID, "p", "v1"), nil }}
		res, err := newPolicyService(policyRepo, serviceRepo, apiRepo).
			GetServicesByPolicyUUID(context.Background(), uuid.New(), tenantID, PolicyServiceServicesFilter{Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, 1, apiCalls)
		assert.Equal(t, 1, policyCalls)
		assert.Equal(t, int64(7), res.Data[0].APICount)
	})

	t.Run("policy services list: count error fails the request", func(t *testing.T) {
		var apiCalls, policyCalls int
		serviceRepo, apiRepo := repos(&apiCalls, &policyCalls, errors.New("count failed"))
		policyRepo := &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) { return newPolicy(tenantID, "p", "v1"), nil }}
		_, err := newPolicyService(policyRepo, serviceRepo, apiRepo).
			GetServicesByPolicyUUID(context.Background(), uuid.New(), tenantID, PolicyServiceServicesFilter{Page: 1, Limit: 10})
		require.Error(t, err)
	})
}

func TestCountGrouped_SQL(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`SELECT service_id, COUNT\(\*\) AS count FROM "apis" WHERE service_id IN \(\$1,\$2\) AND tenant_id = \$3 AND "apis"\."deleted_at" IS NULL GROUP BY "service_id"`).
		WithArgs(int64(1), int64(2), int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"service_id", "count"}).AddRow(int64(1), int64(3)))
	got, err := NewAPIRepository(db).CountByServiceIDs(context.Background(), []int64{1, 2}, 9)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int64{1: 3}, got)
	assert.NoError(t, mock.ExpectationsWereMet())
}
