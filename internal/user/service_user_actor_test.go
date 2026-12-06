package user

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// client and iam check "may this actor reach that tenant" on the tenants the
// actor holds identities in, so FindActor must carry every one of them.
func TestActorService_FindActor(t *testing.T) {
	actorUUID := uuid.New()

	t.Run("carries the user id and every identity's tenant", func(t *testing.T) {
		var gotUUID any
		var gotPreloads []string
		svc := NewActorService(&mockUserRepo{findByUUIDFn: func(id any, p ...string) (*User, error) {
			gotUUID, gotPreloads = id, p
			return &User{UserID: 7, UserIdentities: []UserIdentity{{TenantID: 1}, {TenantID: 9}}}, nil
		}})

		got, err := svc.FindActor(context.Background(), actorUUID)
		require.NoError(t, err)
		assert.Equal(t, &shared.ActorRef{UserID: 7, TenantIDs: []int64{1, 9}}, got)
		assert.Equal(t, actorUUID, gotUUID)
		assert.Equal(t, []string{"UserIdentities"}, gotPreloads)
	})

	t.Run("a user with no identities has none", func(t *testing.T) {
		svc := NewActorService(&mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) {
			return &User{UserID: 7}, nil
		}})

		got, err := svc.FindActor(context.Background(), actorUUID)
		require.NoError(t, err)
		assert.Empty(t, got.TenantIDs)
	})

	t.Run("a missing user is nil, not a zero actor", func(t *testing.T) {
		svc := NewActorService(&mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, nil }})

		got, err := svc.FindActor(context.Background(), actorUUID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("a lookup error is returned", func(t *testing.T) {
		boom := errors.New("boom")
		svc := NewActorService(&mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return nil, boom }})

		got, err := svc.FindActor(context.Background(), actorUUID)
		require.ErrorIs(t, err, boom)
		assert.Nil(t, got)
	})
}

// iam's containment checks read the same effective-permissions query as the
// user domain's own (ARC-005).
func TestActorService_EffectivePermissions(t *testing.T) {
	var gotUser, gotTenant int64
	svc := NewActorService(&mockUserRepo{effectivePermissionNamesFn: func(userID, tenantID int64) ([]string, error) {
		gotUser, gotTenant = userID, tenantID
		return []string{"role:create"}, nil
	}})

	got, err := svc.EffectivePermissions(context.Background(), 7, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"role:create"}, shared.PermissionNames(got))
	assert.Equal(t, int64(7), gotUser)
	assert.Equal(t, int64(2), gotTenant)
}
