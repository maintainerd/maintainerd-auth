package iam

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func denyAction(action string) Policy {
	return Policy{PolicyUUID: uuid.New(), Status: "active", UpdatedAt: time.Now(),
		Document: datatypes.JSON(`{"version":"v1","statement":[{"sid":"D","effect":"deny","action":["` + action + `"],"resource":["*"]}]}`)}
}

// replica is one server process: its own cache.Cache (and so its own
// in-process sets) over the shared Redis.
func replica(mr *miniredis.Miniredis) *cache.Cache {
	return cache.New(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
}

// tenantRolePolicyRepo serves each tenant its own policies.
type tenantRolePolicyRepo struct {
	RolePolicyRepository
	byTenant map[int64][]Policy
	reads    int
}

func (r *tenantRolePolicyRepo) FindPoliciesByUserUUID(_ context.Context, _ uuid.UUID, tenantID int64) ([]Policy, error) {
	r.reads++
	return r.byTenant[tenantID], nil
}

func (r *tenantRolePolicyRepo) FindRoleGrantsByUserUUID(context.Context, uuid.UUID, int64) ([]RoleGrant, error) {
	return nil, nil
}

// IAM-034: decoded sets are kept in process and every change reaches them at
// once on this replica, and on the next decision on any other.
func TestServiceAuthorization_LocalPolicySets(t *testing.T) {
	user := uuid.New()
	ctx := context.Background()
	ask := func(svc ServiceAuthorizationService, action string, tenantID int64) Decision {
		return svc.Authorize(ctx, AuthzRequest{Principal: user.String(), PrincipalType: PrincipalTypeUser, Action: action, Resource: "r", TenantID: tenantID})
	}
	invalidate := func(c *cache.Cache) { NewDBAuthorizationTokenInvalidator(nil, nil, c, c).InvalidatePolicySets(ctx) }

	t.Run("a warm decision neither reads the database nor decodes the Redis copy", func(t *testing.T) {
		mr := miniredis.RunT(t)
		c := replica(mr)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		require.True(t, ask(svc, "doc:read", 7).Allowed)
		for _, k := range mr.Keys() {
			if k != "pdp:gen" {
				require.NoError(t, mr.Set(k, "{not json"))
			}
		}
		assert.True(t, ask(svc, "doc:read", 7).Allowed, "served from the decoded in-process copy")
		assert.Equal(t, 1, roles.reads)
	})

	t.Run("a deny added, an attachment removed, and a re-attach apply on the next decision", func(t *testing.T) {
		c := replica(miniredis.RunT(t))
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		require.True(t, ask(svc, "doc:read", 7).Allowed)

		roles.policies = []Policy{allowPolicy("doc:read"), denyAction("doc:read")}
		invalidate(c)
		got := ask(svc, "doc:read", 7)
		assert.False(t, got.Allowed, "no stale allow after a deny is added")
		assert.Equal(t, decisionExplicitDeny, got.Reason)

		roles.policies = []Policy{allowPolicy("doc:read")}
		invalidate(c)
		require.True(t, ask(svc, "doc:read", 7).Allowed, "the deny's removal applies too")

		roles.policies = nil
		invalidate(c)
		assert.False(t, ask(svc, "doc:read", 7).Allowed, "a detached policy stops authorizing at once")
	})

	t.Run("a role or membership change (user-context bump) also purges the in-process copy", func(t *testing.T) {
		c := replica(miniredis.RunT(t))
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		require.True(t, ask(svc, "doc:read", 7).Allowed)
		roles.policies = []Policy{denyAction("doc:read")}
		c.InvalidateUserAll(ctx, "sub")
		assert.False(t, ask(svc, "doc:read", 7).Allowed)
	})

	t.Run("a change made on another replica applies on this one's next decision", func(t *testing.T) {
		mr := miniredis.RunT(t)
		here, there := replica(mr), replica(mr)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svcHere := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, here, time.Minute)
		require.True(t, ask(svcHere, "doc:read", 7).Allowed)
		require.True(t, ask(svcHere, "doc:read", 7).Allowed)

		roles.policies = []Policy{allowPolicy("doc:read"), denyAction("doc:read")}
		invalidate(there)
		assert.False(t, ask(svcHere, "doc:read", 7).Allowed, "the generation bump retires this replica's copy")
	})

	t.Run("another tenant and an ungranted action stay denied with a warm copy", func(t *testing.T) {
		c := replica(miniredis.RunT(t))
		roles := &tenantRolePolicyRepo{byTenant: map[int64][]Policy{7: {allowPolicy("doc:read")}}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		require.True(t, ask(svc, "doc:read", 7).Allowed)
		require.True(t, ask(svc, "doc:read", 7).Allowed)
		assert.False(t, ask(svc, "doc:read", 8).Allowed, "tenant 8 has its own (empty) set")
		assert.False(t, ask(svc, "doc:write", 7).Allowed, "a lesser grant does not cover another action")
		assert.False(t, ask(svc, "doc:read", 8).Allowed)
		assert.Equal(t, 2, roles.reads, "one load per tenant")
	})

	t.Run("a service bundle's revoked policy stops authorizing at once", func(t *testing.T) {
		c := replica(miniredis.RunT(t))
		policies := []Policy{allowPolicy("b:invoke")}
		svc := NewServiceAuthorizationService(
			&mockServiceRepo{findByNameAndTenantIDFn: func(name string, tenantID int64) (*Service, error) {
				return &Service{ServiceID: 1, Name: name, TenantID: tenantID, Status: "active"}, nil
			}},
			&mockServicePolicyRepo{findPoliciesByServiceIDFn: func(int64) ([]Policy, error) { return policies, nil }},
			nil, c, time.Minute)
		q := AuthzRequest{Principal: "a", Action: "b:invoke", Resource: "r", TenantID: 7}
		require.True(t, svc.Authorize(ctx, q).Allowed)
		require.True(t, svc.Authorize(ctx, q).Allowed)
		policies = []Policy{allowPolicy("b:invoke"), denyAction("b:invoke")}
		invalidate(c)
		assert.False(t, svc.Authorize(ctx, q).Allowed)
	})

	t.Run("the in-process copy expires one TTL after the database read, even when filled later from Redis", func(t *testing.T) {
		mr := miniredis.RunT(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		start := time.Now()
		loader := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, replica(mr), 30*time.Second)
		require.True(t, ask(loader, "doc:read", 7).Allowed)

		late := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, replica(mr), 30*time.Second)
		now := start.Add(25 * time.Second)
		late.(*serviceAuthorizationService).clock = func() time.Time { return now }
		require.True(t, ask(late, "doc:read", 7).Allowed, "filled from the Redis copy")
		require.Equal(t, 1, roles.reads)

		roles.policies = nil // a lost invalidation
		now = start.Add(31 * time.Second)
		mr.FastForward(31 * time.Second) // the Redis copy expires with its own TTL
		assert.False(t, ask(late, "doc:read", 7).Allowed, "not kept for a TTL counted from the late fill")
	})

	t.Run("a database error with the cache on denies and keeps nothing", func(t *testing.T) {
		c := replica(miniredis.RunT(t))
		roles := &countingRolePolicyRepo{err: assert.AnError}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		got := ask(svc, "doc:read", 7)
		assert.False(t, got.Allowed)
		assert.True(t, got.Unavailable)
		roles.err, roles.policies = nil, []Policy{allowPolicy("doc:read")}
		assert.True(t, ask(svc, "doc:read", 7).Allowed, "the failure was not cached")
	})

	t.Run("a load time ahead of this replica's clock keeps the copy one TTL at most", func(t *testing.T) {
		mr := miniredis.RunT(t)
		c := replica(mr)
		key := policySetCacheKey(7, PrincipalTypeUser, user.String())
		ahead := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
		require.NoError(t, mr.Set("pdp:set:0:"+key,
			`{"version":"v","policies":[{"version":"v1","statement":[{"effect":"allow","action":["doc:read"],"resource":["*"]}]}],"loaded_at":"`+ahead+`"}`))
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, &countingRolePolicyRepo{}, c, time.Minute)
		require.True(t, ask(svc, "doc:read", 7).Allowed)
		_, _, kept := c.LocalPolicySet("0", key, time.Now().Add(time.Minute+time.Second))
		assert.False(t, kept)
	})

	t.Run("a Redis copy without a load time is decoded but not kept", func(t *testing.T) {
		mr := miniredis.RunT(t)
		c := replica(mr)
		require.NoError(t, mr.Set("pdp:set:0:"+policySetCacheKey(7, PrincipalTypeUser, user.String()),
			`{"version":"vold","policies":[{"version":"v1","statement":[{"effect":"allow","action":["doc:read"],"resource":["*"]}]}]}`))
		roles := &countingRolePolicyRepo{}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		assert.True(t, ask(svc, "doc:read", 7).Allowed)
		_, _, kept := c.LocalPolicySet("0", policySetCacheKey(7, PrincipalTypeUser, user.String()), time.Now())
		assert.False(t, kept)
	})
}
