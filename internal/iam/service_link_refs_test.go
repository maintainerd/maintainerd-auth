package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIService_APIIDInTenant(t *testing.T) {
	apiUUID := uuid.New()
	cases := []struct {
		name    string
		api     *API
		err     error
		want    int64
		wantErr bool
	}{
		{name: "own tenant's API", api: &API{APIID: 7, TenantID: 1}, want: 7},
		{name: "another tenant's API answers like a miss", api: &API{APIID: 7, TenantID: 2}},
		{name: "miss", api: nil},
		{name: "read error", err: errors.New("boom"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAPIRepo{findByUUIDFn: func(id any, p ...string) (*API, error) {
				assert.Equal(t, apiUUID, id)
				assert.Empty(t, p, "no preloads")
				return tc.api, tc.err
			}}
			svc := mustNewAPIService(APIServiceDeps{APIRepo: repo})
			got, err := svc.APIIDInTenant(context.Background(), apiUUID, 1)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPermissionService_PermissionInTenant(t *testing.T) {
	permUUID := uuid.New()
	cases := []struct {
		name    string
		perm    *Permission
		err     error
		want    *shared.APIPermissionRef
		wantErr bool
	}{
		{name: "own tenant's permission", perm: &Permission{PermissionID: 3, APIID: 9, TenantID: 1, Name: "orders:read"}, want: &shared.APIPermissionRef{PermissionID: 3, APIID: 9, Name: "orders:read"}},
		{name: "another tenant's permission answers like a miss", perm: &Permission{PermissionID: 3, TenantID: 2}},
		{name: "miss", perm: nil},
		{name: "read error", err: errors.New("boom"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockPermissionRepo{findByUUIDFn: func(id any, p ...string) (*Permission, error) {
				assert.Equal(t, permUUID, id)
				assert.Empty(t, p, "no preloads")
				return tc.perm, tc.err
			}}
			svc := mustNewPermissionService(PermissionServiceDeps{PermissionRepo: repo})
			got, err := svc.PermissionInTenant(context.Background(), permUUID, 1)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRoleService_RoleIDInTenant(t *testing.T) {
	roleUUID := uuid.New()
	cases := []struct {
		name    string
		role    *Role
		err     error
		want    int64
		wantErr bool
	}{
		{name: "own tenant's role", role: &Role{RoleID: 5, TenantID: 1}, want: 5},
		{name: "another tenant's role answers like a miss", role: &Role{RoleID: 5, TenantID: 2}},
		{name: "miss", role: nil},
		{name: "read error", err: errors.New("boom"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockRoleRepo{findByUUIDFn: func(id any, p ...string) (*Role, error) {
				assert.Equal(t, roleUUID, id)
				assert.Empty(t, p, "no preloads")
				return tc.role, tc.err
			}}
			svc := mustNewRoleService(RoleServiceDeps{RoleRepo: repo})
			got, err := svc.RoleIDInTenant(context.Background(), roleUUID, 1)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestServiceService_ServiceInTenant(t *testing.T) {
	serviceUUID := uuid.New()
	cases := []struct {
		name    string
		svc     *Service
		err     error
		want    *shared.ServiceRef
		wantErr bool
	}{
		{name: "own tenant's service", svc: &Service{ServiceID: 7, TenantID: 1, Status: shared.StatusActive, IsSystem: true}, want: &shared.ServiceRef{ServiceID: 7, Status: shared.StatusActive, IsSystem: true}},
		{name: "another tenant's service answers like a miss", svc: &Service{ServiceID: 7, TenantID: 2, Status: shared.StatusActive}},
		{name: "miss", svc: nil},
		{name: "read error", err: errors.New("boom"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockServiceRepo{findByUUIDFn: func(id any, p ...string) (*Service, error) {
				assert.Equal(t, serviceUUID, id)
				assert.Empty(t, p, "no preloads")
				return tc.svc, tc.err
			}}
			svc := mustNewServiceService(ServiceServiceDeps{ServiceRepo: repo})
			got, err := svc.ServiceInTenant(context.Background(), serviceUUID, 1)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestServiceService_ServicePolicyDocuments(t *testing.T) {
	docs := [][]byte{[]byte(`{"version":"v1"}`)}
	repo := &mockServicePolicyRepo{findPolicyDocumentsFn: func(serviceID int64) ([][]byte, error) {
		assert.Equal(t, int64(7), serviceID)
		return docs, nil
	}}
	got, err := mustNewServiceService(ServiceServiceDeps{ServicePolicyRepo: repo}).ServicePolicyDocuments(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, docs, got)
}

func TestRoleService_RolePermissionRefs(t *testing.T) {
	refs := []shared.PermissionRef{{ID: 3, Name: "tenant:delete"}}
	repo := &mockRolePermissionRepo{findPermissionRefsFn: func(roleID int64) ([]shared.PermissionRef, error) {
		assert.Equal(t, int64(5), roleID)
		return refs, nil
	}}
	got, err := mustNewRoleService(RoleServiceDeps{RolePermissionRepo: repo}).RolePermissionRefs(context.Background(), 5)
	require.NoError(t, err)
	assert.Equal(t, refs, got)
}

func TestServiceService_ServiceNameInTenant(t *testing.T) {
	repo := &mockServiceRepo{findNameByIDFn: func(serviceID, tenantID int64) (string, error) {
		assert.Equal(t, int64(7), serviceID)
		assert.Equal(t, int64(1), tenantID, "the owner's read is tenant scoped")
		return "orders", nil
	}}
	got, err := mustNewServiceService(ServiceServiceDeps{ServiceRepo: repo}).ServiceNameInTenant(context.Background(), 7, 1)
	require.NoError(t, err)
	assert.Equal(t, "orders", got)

	failing := &mockServiceRepo{findNameByIDFn: func(int64, int64) (string, error) { return "", errors.New("boom") }}
	_, err = mustNewServiceService(ServiceServiceDeps{ServiceRepo: failing}).ServiceNameInTenant(context.Background(), 7, 1)
	require.Error(t, err)
}

// IAM-035: only an active role may be assigned.
func TestRoleService_RoleIsActive(t *testing.T) {
	cases := []struct {
		name    string
		role    *Role
		err     error
		want    bool
		wantErr bool
	}{
		{name: "active", role: &Role{RoleID: 5, Status: shared.StatusActive}, want: true},
		{name: "inactive", role: &Role{RoleID: 5, Status: shared.StatusInactive}},
		{name: "missing", role: nil},
		{name: "read error", err: errors.New("boom"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockRoleRepo{findByIDFn: func(any, ...string) (*Role, error) { return tc.role, tc.err }}
			svc := mustNewRoleService(RoleServiceDeps{RoleRepo: repo})
			got, err := svc.RoleIsActive(context.Background(), 5)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
