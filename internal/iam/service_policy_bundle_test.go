package iam

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
)

func TestServiceAuthorizationService_PolicyBundle(t *testing.T) {
	now := time.Date(2026, 6, 4, 1, 2, 3, 0, time.UTC)
	serviceRepo := &mockServiceRepo{
		findByNameAndTenantIDFn: func(name string, tenantID int64) (*Service, error) {
			if name != "serviceA" {
				t.Fatalf("service name = %q", name)
			}
			// The lookup must be tenant-scoped: a service name is unique per tenant,
			// not globally, so an unscoped lookup collapsed onto the system tenant.
			if tenantID != 1 {
				t.Fatalf("tenant id = %d, want the identity's tenant", tenantID)
			}
			return &Service{ServiceID: 7, Name: name, TenantID: tenantID, Status: "active"}, nil
		},
	}
	policyRepo := &mockServicePolicyRepo{
		findPoliciesByServiceIDFn: func(serviceID int64) ([]Policy, error) {
			if serviceID != 7 {
				t.Fatalf("service id = %d", serviceID)
			}
			return []Policy{
				{PolicyID: 1, PolicyUUID: testResourceUUID, Status: "active", UpdatedAt: now, Document: datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["serviceB:*"],"resource":["serviceB:*"]}]}`)},
				{PolicyID: 2, Status: "inactive", UpdatedAt: now, Document: datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["*"],"resource":["*"]}]}`)},
				// A malformed ACTIVE document now fails the whole bundle (see
				// TestServiceAuthorizationService_PolicyBundle_MalformedDocumentFailsClosed),
				// so the happy path carries only well-formed documents.
			}, nil
		},
	}
	svc := &serviceAuthorizationService{serviceRepo: serviceRepo, servicePolicyRepo: policyRepo, clock: func() time.Time { return now }}

	bundle, etag, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1})
	if err != nil {
		t.Fatalf("PolicyBundle() error = %v", err)
	}
	if bundle.Service != "serviceA" || bundle.GeneratedAt != now || len(bundle.Policies) != 1 {
		t.Fatalf("bundle = %+v", bundle)
	}
	if etag == "" || etag[0] != '"' || etag[len(etag)-1] != '"' {
		t.Fatalf("etag = %q", etag)
	}
	again, againETag, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1})
	if err != nil || again.Version != bundle.Version || againETag != etag {
		t.Fatalf("stable version mismatch: bundle=%q again=%q etag=%q again=%q err=%v", bundle.Version, again.Version, etag, againETag, err)
	}
}

func TestServiceAuthorizationService_PolicyBundle_NotFoundOrInactive(t *testing.T) {
	tests := []struct {
		name    string
		service *Service
	}{
		{"missing service", nil},
		{"inactive service", &Service{Name: "serviceA", Status: "inactive"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewServiceAuthorizationService(&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) { return tt.service, nil }}, &mockServicePolicyRepo{}, nil, nil, 0)
			if _, _, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1}); err == nil {
				t.Fatal("PolicyBundle() error = nil")
			}
		})
	}
}

func TestServiceAuthorizationService_PolicyBundle_RepositoryErrors(t *testing.T) {
	t.Run("service repo error", func(t *testing.T) {
		svc := NewServiceAuthorizationService(&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
			return nil, assert.AnError
		}}, &mockServicePolicyRepo{}, nil, nil, 0)
		if _, _, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1}); err == nil {
			t.Fatal("PolicyBundle() error = nil")
		}
	})
	t.Run("policy repo error", func(t *testing.T) {
		svc := NewServiceAuthorizationService(&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
			return &Service{ServiceID: 1, Name: "serviceA", Status: "active"}, nil
		}}, &mockServicePolicyRepo{findPoliciesByServiceIDFn: func(int64) ([]Policy, error) {
			return nil, assert.AnError
		}}, nil, nil, 0)
		if _, _, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1}); err == nil {
			t.Fatal("PolicyBundle() error = nil")
		}
	})
}

func TestServiceAuthorizationService_Authorize(t *testing.T) {
	svc := NewServiceAuthorizationService(
		&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
			return &Service{ServiceID: 1, Name: "serviceA", Status: "active"}, nil
		}},
		&mockServicePolicyRepo{findPoliciesByServiceIDFn: func(int64) ([]Policy, error) {
			return []Policy{{Status: "active", Document: datatypes.JSON(`{"version":"v1","statement":[{"effect":"allow","action":["serviceB:invoke"],"resource":["serviceB:grpc"]}]}`)}}, nil
		}},
		nil, nil, 0,
	)
	decision := svc.Authorize(context.Background(), AuthzRequest{Principal: "serviceA", Action: "serviceB:invoke", Resource: "serviceB:grpc", TenantID: 1})
	if !decision.Allowed {
		t.Fatalf("Authorize() = %+v", decision)
	}

	denied := NewServiceAuthorizationService(&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
		return nil, assert.AnError
	}}, &mockServicePolicyRepo{}, nil, nil, 0).Authorize(context.Background(), AuthzRequest{Principal: "serviceA", Action: "x:y", Resource: "z:q", TenantID: 1})
	if denied.Allowed || denied.Reason != "principal bundle unavailable" {
		t.Fatalf("Authorize() denied = %+v", denied)
	}
	// IAM-023: a store failure is an outage, not a policy deny, so callers can
	// retry instead of reading it as misconfiguration.
	if !denied.Unavailable {
		t.Fatalf("a repository error must mark the decision Unavailable: %+v", denied)
	}

	unknown := NewServiceAuthorizationService(&mockServiceRepo{findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
		return nil, nil
	}}, &mockServicePolicyRepo{}, nil, nil, 0).Authorize(context.Background(), AuthzRequest{Principal: "ghost", Action: "x:y", Resource: "z:q", TenantID: 1})
	if unknown.Allowed || unknown.Unavailable {
		t.Fatalf("an unknown principal is a plain deny: %+v", unknown)
	}
}

// A principal with no tenant used to fall back to an unscoped FindByName, whose
// First() returns the lowest service_id — always the oldest (system) tenant. Every
// tenant-less principal therefore received the platform's own policy bundle.
func TestServiceAuthorizationService_PolicyBundle_RequiresATenant(t *testing.T) {
	called := false
	svc := NewServiceAuthorizationService(
		&mockServiceRepo{
			findByNameFn: func(string) (*Service, error) {
				called = true
				return &Service{ServiceID: 1, Name: "auth", Status: "active"}, nil
			},
			findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
				called = true
				return &Service{ServiceID: 1, Name: "auth", Status: "active"}, nil
			},
		},
		&mockServicePolicyRepo{},
		nil, nil, 0,
	)

	_, _, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "auth"})
	if err == nil {
		t.Fatal("a tenant-less principal must be refused")
	}
	if called {
		t.Fatal("no service lookup may happen for a tenant-less principal")
	}
}

// Silently skipping an unparseable document is asymmetric: dropping an allow is
// safe, dropping a DENY serves the remaining allows without its guardrail. The
// bundle is the input to every downstream decision, so it must fail closed.
func TestServiceAuthorizationService_PolicyBundle_MalformedDocumentFailsClosed(t *testing.T) {
	svc := NewServiceAuthorizationService(
		&mockServiceRepo{
			findByNameAndTenantIDFn: func(string, int64) (*Service, error) {
				return &Service{ServiceID: 7, Name: "serviceA", TenantID: 1, Status: "active"}, nil
			},
		},
		&mockServicePolicyRepo{
			findPoliciesByServiceIDFn: func(int64) ([]Policy, error) {
				return []Policy{
					{PolicyID: 1, Status: "active", Document: datatypes.JSON(`{"version":"v1","statement":[]}`)},
					{PolicyID: 2, Status: "active", Document: datatypes.JSON(`{bad`)},
				}, nil
			},
		},
		nil, nil, 0,
	)

	bundle, _, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "serviceA", TenantID: 1})
	if err == nil {
		t.Fatal("an unparseable policy document must fail the bundle, not be skipped")
	}
	if bundle != nil {
		t.Fatal("no partial bundle may be served")
	}
}

// ---------------------------------------------------------------------------
// Policy-set cache (D3)
// ---------------------------------------------------------------------------

// countingRolePolicyRepo serves a user's role policies and counts reads.
type countingRolePolicyRepo struct {
	RolePolicyRepository
	policies []Policy
	err      error
	reads    int
	grants   []RoleGrant // role permissions (IAM-029)
	grantErr error
}

func (r *countingRolePolicyRepo) FindPoliciesByUserUUID(context.Context, uuid.UUID, int64) ([]Policy, error) {
	r.reads++
	return r.policies, r.err
}

func (r *countingRolePolicyRepo) FindRoleGrantsByUserUUID(context.Context, uuid.UUID, int64) ([]RoleGrant, error) {
	return r.grants, r.grantErr
}

func allowPolicy(action string) Policy {
	return Policy{PolicyUUID: uuid.New(), Status: "active", UpdatedAt: time.Now(),
		Document: datatypes.JSON(`{"version":"v1","statement":[{"sid":"S","effect":"allow","action":["` + action + `"],"resource":["*"]}]}`)}
}

func newPolicySetCache(t testing.TB) (*cache.Cache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	return cache.New(redis.NewClient(&redis.Options{Addr: mr.Addr()})), mr
}

func TestServiceAuthorization_PolicySetCache(t *testing.T) {
	user := uuid.New()
	ask := func(svc ServiceAuthorizationService, action string) Decision {
		return svc.Authorize(context.Background(), AuthzRequest{Principal: user.String(), PrincipalType: PrincipalTypeUser, Action: action, Resource: "r", TenantID: 7})
	}

	t.Run("a hit serves the set without reading the database", func(t *testing.T) {
		c, _ := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)

		first, second := ask(svc, "doc:read"), ask(svc, "doc:read")
		assert.True(t, first.Allowed)
		assert.Equal(t, first, second, "a cached set decides exactly as the database set")
		assert.Equal(t, 1, roles.reads)
	})

	t.Run("the cache is keyed per tenant and principal", func(t *testing.T) {
		c, _ := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		ask(svc, "doc:read")
		svc.Authorize(context.Background(), AuthzRequest{Principal: user.String(), PrincipalType: PrincipalTypeUser, Action: "doc:read", Resource: "r", TenantID: 8})
		svc.Authorize(context.Background(), AuthzRequest{Principal: uuid.NewString(), PrincipalType: PrincipalTypeUser, Action: "doc:read", Resource: "r", TenantID: 7})
		assert.Equal(t, 3, roles.reads)
	})

	// Every IAM invalidation path ends in one of these two bumps.
	invalidations := map[string]func(*cache.Cache){
		"policy, role-policy or service-policy change": func(c *cache.Cache) {
			NewDBAuthorizationTokenInvalidator(nil, nil, c, c).InvalidatePolicySets(context.Background())
		},
		"role assignment or membership change (user context)": func(c *cache.Cache) { c.InvalidateUserAll(context.Background(), "sub") },
		"tenant-wide change": func(c *cache.Cache) { c.InvalidateTenant(context.Background(), 7) },
	}
	for name, invalidate := range invalidations {
		t.Run("invalidation on "+name, func(t *testing.T) {
			c, _ := newPolicySetCache(t)
			roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
			svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
			require.True(t, ask(svc, "doc:read").Allowed)

			roles.policies = nil // the grant is revoked in the database
			invalidate(c)
			assert.False(t, ask(svc, "doc:read").Allowed, "the revoked grant is not served from the cache")
			assert.Equal(t, 2, roles.reads)
		})
	}

	t.Run("the TTL backstops a lost invalidation", func(t *testing.T) {
		c, mr := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, 30*time.Second)
		ask(svc, "doc:read")
		roles.policies = nil
		mr.FastForward(31 * time.Second)
		svc.(*serviceAuthorizationService).clock = func() time.Time { return time.Now().Add(31 * time.Second) }
		assert.False(t, ask(svc, "doc:read").Allowed, "neither the Redis nor the in-process copy outlives the TTL")
	})

	t.Run("Redis down reads the database on every decision and never fails open", func(t *testing.T) {
		c, mr := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		require.True(t, ask(svc, "doc:read").Allowed)
		mr.Close()

		assert.True(t, ask(svc, "doc:read").Allowed)
		assert.False(t, ask(svc, "doc:write").Allowed)
		roles.policies = nil
		assert.False(t, ask(svc, "doc:read").Allowed, "a revoke made while Redis is down applies at once")
		roles.err = assert.AnError
		got := ask(svc, "doc:read")
		assert.False(t, got.Allowed, "a database error with Redis down denies")
		assert.True(t, got.Unavailable)
		assert.Equal(t, 5, roles.reads)
	})

	t.Run("a corrupt entry is a miss", func(t *testing.T) {
		c, mr := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		ask(svc, "doc:read")
		for _, k := range mr.Keys() {
			if strings.HasPrefix(k, "pdp:set:") {
				require.NoError(t, mr.Set(k, "{not json"))
			}
		}
		// Another replica: same Redis, no in-process copy yet.
		other := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, cache.New(redis.NewClient(&redis.Options{Addr: mr.Addr()})), time.Minute)
		assert.True(t, ask(other, "doc:read").Allowed)
		assert.Equal(t, 2, roles.reads)
	})

	t.Run("a TTL of 0 disables the cache", func(t *testing.T) {
		c, _ := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, 0)
		ask(svc, "doc:read")
		ask(svc, "doc:read")
		assert.Equal(t, 2, roles.reads)
	})

	t.Run("a service bundle is cached and its status still gates it", func(t *testing.T) {
		c, _ := newPolicySetCache(t)
		reads := 0
		services := &mockServiceRepo{findByNameAndTenantIDFn: func(name string, tenantID int64) (*Service, error) {
			reads++
			return &Service{ServiceID: 1, Name: name, TenantID: tenantID, Status: "active"}, nil
		}}
		svc := NewServiceAuthorizationService(services, &mockServicePolicyRepo{findPoliciesByServiceIDFn: func(int64) ([]Policy, error) {
			return []Policy{allowPolicy("b:invoke")}, nil
		}}, nil, c, time.Minute)
		first, etag1, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "a", TenantID: 7})
		require.NoError(t, err)
		second, etag2, err := svc.PolicyBundle(context.Background(), ServiceIdentity{ServiceName: "a", TenantID: 7})
		require.NoError(t, err)
		assert.Equal(t, 1, reads)
		assert.Equal(t, etag1, etag2)
		assert.Equal(t, first.Policies, second.Policies)
		assert.Equal(t, "a", second.Service)
	})
}

// The cached form must decide exactly like the database form.
func TestResolvedPolicySet_RoundTrip(t *testing.T) {
	set := &resolvedPolicySet{Service: "svc:a", Version: "v0123456789ab", Policies: []PolicyDocument{
		{Version: "v1", Statement: []PolicyStatement{
			{Sid: "Ünïcode \"quoted\" <tag>", Effect: "allow", Action: []string{"a:*", ""}, Resource: []string{"mrn:x:y/*"}},
			{Effect: "deny", Action: nil, Resource: []string{}},
		}},
		{Version: "", Statement: nil},
	}}
	raw, err := json.Marshal(set)
	require.NoError(t, err)
	var back resolvedPolicySet
	require.NoError(t, json.Unmarshal(raw, &back))
	assert.Equal(t, *set, back)
}

// ---------------------------------------------------------------------------
// Role permissions in the PDP (IAM-029)
// ---------------------------------------------------------------------------

func denyPolicy(action, resource string) Policy {
	return Policy{PolicyUUID: uuid.New(), Status: "active", UpdatedAt: time.Now(),
		Document: datatypes.JSON(`{"version":"v1","statement":[{"sid":"Guard","effect":"deny","action":["` + action + `"],"resource":["` + resource + `"]}]}`)}
}

func TestServiceAuthorization_UserRoleGrants(t *testing.T) {
	user := uuid.New()
	storageRead := RoleGrant{Permission: "storage:object:read", Service: "storage", Tenant: "acme"}
	ask := func(roles *countingRolePolicyRepo, action, resource string) Decision {
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, nil, 0)
		return svc.Authorize(context.Background(), AuthzRequest{Principal: user.String(), PrincipalType: PrincipalTypeUser,
			Action: action, Resource: resource, TenantID: 7})
	}

	t.Run("RBAC only: the role permission allows its action on its service's resources in the user's tenant", func(t *testing.T) {
		roles := &countingRolePolicyRepo{grants: []RoleGrant{storageRead}}
		got := ask(roles, "storage:object:read", "mrn:storage:acme::bucket/photos")
		assert.True(t, got.Allowed, got.Reason)
		assert.Equal(t, []string{"rbac.storage.object.read"}, got.MatchedStatements, "the decision names the role permission")
		assert.NotEmpty(t, got.PolicyVersion)
		assert.True(t, ask(roles, "storage:object:read", "mrn:storage:acme:web:bucket/photos").Allowed, "any project of the tenant")
	})

	denied := map[string][2]string{
		"another tenant":                 {"storage:object:read", "mrn:storage:other::bucket/photos"},
		"a tenant whose slug extends it": {"storage:object:read", "mrn:storage:acmecorp::bucket/photos"},
		"platform scope":                 {"storage:object:read", "mrn:storage:::bucket/photos"},
		"another service's resource":     {"storage:object:read", "mrn:billing:acme::invoice/1"},
		"a destructive action not held":  {"storage:object:delete", "mrn:storage:acme::bucket/photos"},
		"a broader action not held":      {"storage:object:*", "mrn:storage:acme::bucket/photos"},
		"a legacy flat resource":         {"storage:object:read", "bucket/photos"},
		"a malformed MRN":                {"storage:object:read", "mrn:storage:acme"},
	}
	for name, q := range denied {
		t.Run("denied: "+name, func(t *testing.T) {
			got := ask(&countingRolePolicyRepo{grants: []RoleGrant{storageRead}}, q[0], q[1])
			assert.False(t, got.Allowed)
			assert.False(t, got.Unavailable)
		})
	}

	t.Run("policy only: unchanged by the bridge", func(t *testing.T) {
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}}
		assert.True(t, ask(roles, "doc:read", "r").Allowed)
		assert.False(t, ask(roles, "storage:object:read", "mrn:storage:acme::bucket/photos").Allowed)
	})

	t.Run("both: one evaluation answers each grant", func(t *testing.T) {
		roles := &countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}, grants: []RoleGrant{storageRead}}
		assert.True(t, ask(roles, "doc:read", "r").Allowed)
		assert.True(t, ask(roles, "storage:object:read", "mrn:storage:acme::bucket/photos").Allowed)
	})

	t.Run("an explicit deny in a role policy overrides the RBAC allow", func(t *testing.T) {
		roles := &countingRolePolicyRepo{
			policies: []Policy{denyPolicy("storage:object:read", "mrn:storage:acme::bucket/secret")},
			grants:   []RoleGrant{storageRead},
		}
		got := ask(roles, "storage:object:read", "mrn:storage:acme::bucket/secret")
		assert.False(t, got.Allowed)
		assert.Equal(t, decisionExplicitDeny, got.Reason)
		assert.Equal(t, []string{"Guard"}, got.MatchedStatements)
		assert.True(t, ask(roles, "storage:object:read", "mrn:storage:acme::bucket/photos").Allowed, "the deny is no wider than written")
	})

	t.Run("a grant with no MRN place grants nothing", func(t *testing.T) {
		for name, g := range map[string]RoleGrant{
			"service name outside the MRN grammar": {Permission: "storage:object:read", Service: "My Storage", Tenant: "acme"},
			"empty tenant":                         {Permission: "storage:object:read", Service: "storage"},
			"empty service":                        {Permission: "storage:object:read", Tenant: "acme"},
		} {
			roles := &countingRolePolicyRepo{grants: []RoleGrant{g}}
			got := ask(roles, "storage:object:read", "mrn:storage:acme::bucket/photos")
			assert.False(t, got.Allowed, name)
			assert.False(t, ask(roles, "storage:object:read", "mrn:storage:::bucket/photos").Allowed, name)
		}
	})

	t.Run("reading the grants fails closed as an outage", func(t *testing.T) {
		got := ask(&countingRolePolicyRepo{policies: []Policy{allowPolicy("doc:read")}, grantErr: assert.AnError}, "doc:read", "r")
		assert.False(t, got.Allowed)
		assert.True(t, got.Unavailable)
	})

	t.Run("the policy version changes with the grants", func(t *testing.T) {
		none := ask(&countingRolePolicyRepo{}, "a:b", "r").PolicyVersion
		one := ask(&countingRolePolicyRepo{grants: []RoleGrant{storageRead}}, "a:b", "r").PolicyVersion
		two := ask(&countingRolePolicyRepo{grants: []RoleGrant{storageRead, {Permission: "storage:object:write", Service: "storage", Tenant: "acme"}}}, "a:b", "r").PolicyVersion
		assert.NotEqual(t, none, one)
		assert.NotEqual(t, one, two)
		assert.Equal(t, one, ask(&countingRolePolicyRepo{grants: []RoleGrant{storageRead}}, "a:b", "r").PolicyVersion, "stable for the same grants")
	})

	t.Run("a revoked role permission is not served from the cache after a role change", func(t *testing.T) {
		c, _ := newPolicySetCache(t)
		roles := &countingRolePolicyRepo{grants: []RoleGrant{storageRead}}
		svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, roles, c, time.Minute)
		q := AuthzRequest{Principal: user.String(), PrincipalType: PrincipalTypeUser, Action: "storage:object:read", Resource: "mrn:storage:acme::bucket/photos", TenantID: 7}
		require.True(t, svc.Authorize(context.Background(), q).Allowed)
		roles.grants = nil
		NewDBAuthorizationTokenInvalidator(nil, nil, c, c).InvalidatePolicySets(context.Background())
		assert.False(t, svc.Authorize(context.Background(), q).Allowed)
	})
}
