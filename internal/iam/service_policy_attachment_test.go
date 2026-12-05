package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-002/IAM-008: an edit to a policy that is attached — to a service, or to
// a role — is held to the containment rule; an unattached draft is not.
func TestPolicyService_AssertAttachedPolicyWithinActorAuthority(t *testing.T) {
	const actorUserID int64 = 42
	policyUUID := uuid.New()

	type fixture struct {
		services    func() (*PaginationResult[Service], error)
		policy      func() (*Policy, error) // nil → the policy repo must not be called
		rolePolicy  *mockRolePolicyRepo     // nil → role attachments are not wired
		held        []string
		heldQueried *bool
	}
	run := func(t *testing.T, f fixture) error {
		t.Helper()
		svc := NewPolicyService(nil, &mockPolicyRepo{
			findByUUIDAndTenantIDFn: func(id uuid.UUID, tid int64) (*Policy, error) {
				assert.Equal(t, policyUUID, id)
				assert.Equal(t, tenantID, tid)
				if f.policy == nil {
					t.Error("policy repository must not be called")
					return nil, nil
				}
				return f.policy()
			},
		}, &mockServiceRepo{
			findServicesByPolicyUUIDFn: func(id uuid.UUID, filter ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
				assert.Equal(t, policyUUID, id)
				require.NotNil(t, filter.TenantID)
				assert.Equal(t, tenantID, *filter.TenantID, "the service lookup is tenant-scoped")
				assert.Equal(t, 1, filter.Page)
				assert.Equal(t, 1, filter.Limit)
				return f.services()
			},
		}, &mockAPIRepo{}, nil, nil)
		SetPolicyUserRepository(svc, &mockUserRepo{effectivePermissionNamesFn: func(uid, tid int64) ([]string, error) {
			assert.Equal(t, actorUserID, uid)
			assert.Equal(t, tenantID, tid)
			if f.heldQueried != nil {
				*f.heldQueried = true
			}
			return f.held, nil
		}})
		if f.rolePolicy != nil {
			SetPolicyRoleAttachments(svc, f.rolePolicy)
		}
		return svc.(*policyService).assertAttachedPolicyWithinActorAuthority(context.Background(), policyUUID, tenantID, actorUserID, elevatedPolicyDoc)
	}
	unattached := func() (*PaginationResult[Service], error) { return &PaginationResult[Service]{Total: 0}, nil }
	onService := func() (*PaginationResult[Service], error) { return &PaginationResult[Service]{Total: 1}, nil }
	found := func() (*Policy, error) { return &Policy{PolicyID: 9}, nil }

	t.Run("service lookup error is returned", func(t *testing.T) {
		queried := false
		err := run(t, fixture{services: func() (*PaginationResult[Service], error) { return nil, errors.New("svc db") }, heldQueried: &queried})
		require.EqualError(t, err, "svc db")
		assert.False(t, queried)
	})

	t.Run("attached to a service: refused past the actor's authority", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		err := run(t, fixture{services: onService, rolePolicy: rp, held: []string{"policy:update"}})
		require.Error(t, err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(err).Kind)
		assert.Contains(t, err.Error(), `"tenant:delete"`)
		assert.Empty(t, rp.counted, "a service attachment alone decides it")
	})

	t.Run("attached to a service: allowed when the actor holds it", func(t *testing.T) {
		require.NoError(t, run(t, fixture{services: onService, held: []string{"tenant:delete"}}))
	})

	t.Run("nil service page falls through to the role check", func(t *testing.T) {
		rp := &mockRolePolicyRepo{countFn: func(int64) (int64, error) { return 0, nil }}
		require.NoError(t, run(t, fixture{services: func() (*PaginationResult[Service], error) { return nil, nil }, policy: found, rolePolicy: rp}))
		assert.Equal(t, []int64{9}, rp.counted)
	})

	t.Run("policy lookup error is returned", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		err := run(t, fixture{services: unattached, policy: func() (*Policy, error) { return nil, errors.New("policy db") }, rolePolicy: rp})
		require.EqualError(t, err, "policy db")
		assert.Empty(t, rp.counted)
	})

	t.Run("missing policy is not checked", func(t *testing.T) {
		rp := &mockRolePolicyRepo{}
		queried := false
		require.NoError(t, run(t, fixture{services: unattached, policy: func() (*Policy, error) { return nil, nil }, rolePolicy: rp, heldQueried: &queried}))
		assert.Empty(t, rp.counted)
		assert.False(t, queried)
	})

	t.Run("role attachments not wired: an unattached draft is not checked", func(t *testing.T) {
		queried := false
		require.NoError(t, run(t, fixture{services: unattached, policy: found, heldQueried: &queried}))
		assert.False(t, queried)
	})

	t.Run("role count error is returned", func(t *testing.T) {
		queried := false
		err := run(t, fixture{services: unattached, policy: found, heldQueried: &queried,
			rolePolicy: &mockRolePolicyRepo{countFn: func(int64) (int64, error) { return 0, errors.New("count failed") }}})
		require.EqualError(t, err, "count failed")
		assert.False(t, queried)
	})

	t.Run("attached to no role: not checked", func(t *testing.T) {
		queried := false
		rp := &mockRolePolicyRepo{}
		require.NoError(t, run(t, fixture{services: unattached, policy: found, rolePolicy: rp, heldQueried: &queried}))
		assert.Equal(t, []int64{9}, rp.counted)
		assert.False(t, queried)
	})

	t.Run("attached to a role: refused past the actor's authority", func(t *testing.T) {
		rp := &mockRolePolicyRepo{countFn: func(int64) (int64, error) { return 2, nil }}
		err := run(t, fixture{services: unattached, policy: found, rolePolicy: rp, held: []string{"policy:update"}})
		require.Error(t, err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(err).Kind)
	})

	t.Run("attached to a role: allowed when the actor holds it", func(t *testing.T) {
		rp := &mockRolePolicyRepo{countFn: func(int64) (int64, error) { return 2, nil }}
		require.NoError(t, run(t, fixture{services: unattached, policy: found, rolePolicy: rp, held: []string{"tenant:delete"}}))
	})
}

func TestSetPolicyRoleAttachments(t *testing.T) {
	t.Run("wires the repository into a policy service", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		rp := &mockRolePolicyRepo{}
		SetPolicyRoleAttachments(svc, rp)
		assert.Same(t, rp, svc.(*policyService).rolePolicyRepo)
	})

	t.Run("ignores another PolicyService implementation", func(t *testing.T) {
		assert.NotPanics(t, func() { SetPolicyRoleAttachments(&mockPolicyService{}, &mockRolePolicyRepo{}) })
	})
}

func TestPolicyService_GetHistory_Errors(t *testing.T) {
	policyUUID := uuid.New()

	t.Run("policy lookup error is returned and history is not read", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
			return nil, errors.New("policy db")
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		SetPolicyVersionHistory(svc, &mockHistoryRepo{findPaginatedFn: func(int64, int, int) (*PaginationResult[PolicyVersionHistory], error) {
			t.Error("history must not be read")
			return nil, nil
		}})
		_, err := svc.GetHistory(context.Background(), policyUUID, tenantID, 1, 10)
		require.EqualError(t, err, "policy db")
	})

	t.Run("history repository error is returned", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
			return &Policy{PolicyID: 42}, nil
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		SetPolicyVersionHistory(svc, &mockHistoryRepo{findPaginatedFn: func(int64, int, int) (*PaginationResult[PolicyVersionHistory], error) {
			return nil, errors.New("history db")
		}})
		got, err := svc.GetHistory(context.Background(), policyUUID, tenantID, 1, 10)
		require.EqualError(t, err, "history db")
		assert.Nil(t, got)
	})
}

func TestPolicyService_GetHistoryVersion_Errors(t *testing.T) {
	policyUUID := uuid.New()
	noRead := func(t *testing.T) *mockHistoryRepo {
		return &mockHistoryRepo{findByVersionFn: func(int64, int) (*PolicyVersionHistory, error) {
			t.Error("history must not be read")
			return nil, nil
		}}
	}

	t.Run("history disabled reads as not found", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
			t.Error("policy must not be looked up")
			return nil, nil
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		_, err := svc.GetHistoryVersion(context.Background(), policyUUID, tenantID, 1)
		require.Error(t, err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
	})

	t.Run("policy lookup error is returned", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
			return nil, errors.New("policy db")
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		SetPolicyVersionHistory(svc, noRead(t))
		_, err := svc.GetHistoryVersion(context.Background(), policyUUID, tenantID, 1)
		require.EqualError(t, err, "policy db")
	})

	t.Run("missing (or another tenant's) policy is not found", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(id uuid.UUID, tid int64) (*Policy, error) {
			assert.Equal(t, policyUUID, id)
			assert.Equal(t, tenantID, tid)
			return nil, nil
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		SetPolicyVersionHistory(svc, noRead(t))
		_, err := svc.GetHistoryVersion(context.Background(), policyUUID, tenantID, 1)
		require.Error(t, err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
	})

	t.Run("history repository error is returned", func(t *testing.T) {
		svc := NewPolicyService(nil, &mockPolicyRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Policy, error) {
			return &Policy{PolicyID: 42}, nil
		}}, &mockServiceRepo{}, &mockAPIRepo{}, nil, nil)
		SetPolicyVersionHistory(svc, &mockHistoryRepo{findByVersionFn: func(int64, int) (*PolicyVersionHistory, error) {
			return nil, errors.New("history db")
		}})
		got, err := svc.GetHistoryVersion(context.Background(), policyUUID, tenantID, 1)
		require.EqualError(t, err, "history db")
		assert.Nil(t, got)
	})
}
