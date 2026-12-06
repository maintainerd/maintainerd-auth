package iam

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-002: a human may hand a principal only the elevated actions they hold.
func TestAssertPolicyWithinActorAuthority(t *testing.T) {
	const actorUserID int64 = 42
	elevated := []byte(elevatedPolicyDoc)
	users := func(t *testing.T, held []string, err error, called *bool) ActorReader {
		return &mockActorReader{effectivePermissionNamesFn: func(uid, tid int64) ([]string, error) {
			assert.Equal(t, actorUserID, uid)
			assert.Equal(t, tenantID, tid)
			if called != nil {
				*called = true
			}
			return held, err
		}}
	}

	t.Run("invalid document is a validation error", func(t *testing.T) {
		called := false
		err := assertPolicyWithinActorAuthority(context.Background(), users(t, nil, nil, &called), actorUserID, tenantID, []byte(`{bad`))
		require.Error(t, err)
		assert.Equal(t, apperror.KindValidation, apperror.Classify(err).Kind)
		assert.False(t, called)
	})

	t.Run("public-only actions need no lookup", func(t *testing.T) {
		called := false
		doc := []byte(`{"version":"v1","statement":[{"effect":"allow","action":["public:config:read"],"resource":["*"]}]}`)
		require.NoError(t, assertPolicyWithinActorAuthority(context.Background(), users(t, nil, nil, &called), actorUserID, tenantID, doc))
		assert.False(t, called)
	})

	t.Run("no user repository fails closed", func(t *testing.T) {
		err := assertPolicyWithinActorAuthority(context.Background(), nil, actorUserID, tenantID, elevated)
		require.Error(t, err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
	})

	t.Run("unreadable permission set fails closed", func(t *testing.T) {
		err := assertPolicyWithinActorAuthority(context.Background(), users(t, nil, errors.New("perm db"), nil), actorUserID, tenantID, elevated)
		require.Error(t, err)
		assert.Equal(t, apperror.KindInternal, apperror.Classify(err).Kind)
	})

	t.Run("unheld elevated action is forbidden and named", func(t *testing.T) {
		err := assertPolicyWithinActorAuthority(context.Background(), users(t, []string{"policy:update"}, nil, nil), actorUserID, tenantID, elevated)
		require.Error(t, err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(err).Kind)
		assert.Contains(t, err.Error(), `"tenant:delete"`)
	})

	t.Run("held elevated action is allowed", func(t *testing.T) {
		require.NoError(t, assertPolicyWithinActorAuthority(context.Background(), users(t, []string{"tenant:delete"}, nil, nil), actorUserID, tenantID, elevated))
	})
}

// MTN-004: root IT granted the target tenant passes; everything else is the
// strict membership check.
func TestValidateActorTenant(t *testing.T) {
	target := &Tenant{TenantID: 7}
	outsider := &shared.ActorRef{TenantIDs: []int64{1}}
	member := &shared.ActorRef{TenantIDs: []int64{7}}

	t.Run("granted cross-tenant scope on the target passes for a non-member", func(t *testing.T) {
		ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 7, ActorTenant: 1, CrossTenant: true})
		require.NoError(t, validateActorTenant(ctx, outsider, target))
	})

	t.Run("cross-tenant scope on another tenant does not pass", func(t *testing.T) {
		ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 8, ActorTenant: 1, CrossTenant: true})
		err := validateActorTenant(ctx, outsider, target)
		require.Error(t, err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(err).Kind)
	})

	t.Run("no scope: a non-member is forbidden", func(t *testing.T) {
		err := validateActorTenant(context.Background(), outsider, target)
		require.Error(t, err)
		assert.Equal(t, apperror.KindForbidden, apperror.Classify(err).Kind)
	})

	t.Run("no scope: a member passes", func(t *testing.T) {
		require.NoError(t, validateActorTenant(context.Background(), member, target))
	})

	t.Run("missing target is not found", func(t *testing.T) {
		err := validateActorTenant(context.Background(), member, nil)
		require.Error(t, err)
		assert.Equal(t, apperror.KindNotFound, apperror.Classify(err).Kind)
	})
}
