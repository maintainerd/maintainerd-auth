package iam

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

// rolePolicyStub holds one role-policy attachment.
type rolePolicyStub struct {
	RolePolicyRepository
	attached bool
}

func (r *rolePolicyStub) WithTx(*gorm.DB) RolePolicyRepository { return r }
func (r *rolePolicyStub) FindByRoleAndPolicy(context.Context, int64, int64) (*RolePolicy, error) {
	if !r.attached {
		return nil, nil
	}
	return &RolePolicy{}, nil
}
func (r *rolePolicyStub) DeleteByRoleAndPolicy(context.Context, int64, int64) error {
	r.attached = false
	return nil
}

// D3: detaching a policy from a role changes the policy set of every holder,
// so the PDP's cached sets are retired.
func TestRoleService_DetachPolicy_InvalidatesPolicySets(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	roleUUID, policyUUID := uuid.New(), uuid.New()
	inv := &recordingAuthzInvalidator{}
	svc := NewRoleService(db, &mockRoleRepo{
		findByUUIDFn: func(any, ...string) (*Role, error) {
			return &Role{RoleID: 3, RoleUUID: roleUUID, TenantID: 1, Name: "ops"}, nil
		},
	}, &mockPermissionRepo{}, &mockRolePermissionRepo{}, &mockUserRepo{}, &mockTenantRepo{}, cache.NopInvalidator{}, nil, nil, inv)
	attachments := &rolePolicyStub{attached: true}
	SetRolePolicyRepositories(svc, &mockPolicyRepo{
		findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) { return &Policy{PolicyID: 9}, nil },
	}, attachments)

	require.NoError(t, svc.DetachPolicy(context.Background(), roleUUID, policyUUID, 1, 42))
	assert.False(t, attachments.attached)
	assert.Equal(t, 1, inv.policySets)
}
