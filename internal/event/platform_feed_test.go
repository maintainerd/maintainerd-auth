package event

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlatformFeed_Carries(t *testing.T) {
	on, off := PlatformFeed(true), PlatformFeed(false)
	for _, et := range []string{EventTypeIAMRolePolicyAttached, EventTypeIAMRolePolicyDetached, EventTypeIAMPolicyUpdated, EventTypeIAMServicePolicyAssigned, EventTypeRolePermissionsChanged} {
		assert.True(t, on.Carries(et), et)
		assert.False(t, off.Carries(et), "standalone carries nothing: %s", et)
	}
	// Not an IAM decision input: stays per-tenant opt-in.
	for _, et := range []string{EventTypeUserCreated, EventTypeClientSecretRotated, EventTypeSessionRevoked, EventTypeTenantCreated, "made.up"} {
		assert.False(t, on.Carries(et), et)
	}
	catalog := map[string]bool{}
	for _, s := range AllEventTypes() {
		catalog[s.Key] = true
	}
	for et := range platformFeedTypes {
		assert.True(t, catalog[et], "feed type %s must be in the catalog, or it is never active", et)
	}
}

// The contract core codes against lists exactly what the feed carries.
func TestPlatformFeed_DocumentedInCoreContract(t *testing.T) {
	doc, err := os.ReadFile("../../docs/integration/core.md")
	require.NoError(t, err)
	for et := range platformFeedTypes {
		assert.True(t, strings.Contains(string(doc), "`"+et+"`"), "docs/integration/core.md §6 must list %s", et)
	}
}

// feedGate is a gate whose tenant 1 has no listener and has switched off the
// role-policy events.
func feedGate(feed PlatformFeed, checker *flakyListenerChecker) *WriteGate {
	return (&WriteGate{
		activeTypes:         map[string]bool{EventTypeIAMRolePolicyAttached: true, EventTypeIAMRolePolicyDetached: true, EventTypeUserCreated: true},
		tenantDisabledKeys:  map[int64]map[string]bool{1: {EventTypeIAMRolePolicyDetached: true}},
		tenantHasListener:   map[int64]bool{1: false},
		tenantEventTypeRepo: disabledKeysOnly{},
		listenerChecker:     checker,
	}).WithPlatformFeed(feed)
}

func TestWriteGate_PlatformFeed(t *testing.T) {
	ctx := context.Background()

	t.Run("on: a feed type is written for a tenant with no listener and a muted switch", func(t *testing.T) {
		checker := &flakyListenerChecker{}
		wg := feedGate(true, checker)
		assert.True(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyAttached, 1))
		assert.True(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyDetached, 1), "a tenant cannot mute the platform feed")
		assert.True(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyAttached, 99), "an unseen tenant too")
		assert.Zero(t, checker.calls, "the feed needs no per-tenant lookup")
	})

	t.Run("on: the operator's global switch still stops a feed type", func(t *testing.T) {
		wg := feedGate(true, &flakyListenerChecker{})
		wg.activeTypes[EventTypeIAMRolePolicyAttached] = false
		assert.False(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyAttached, 1))
	})

	t.Run("on: a type the feed does not carry keeps the tenant's gate", func(t *testing.T) {
		wg := feedGate(true, &flakyListenerChecker{})
		assert.False(t, wg.ShouldEmit(ctx, EventTypeUserCreated, 1), "no listener, nothing written")
	})

	t.Run("off (standalone): feed types keep the tenant's gate", func(t *testing.T) {
		wg := feedGate(false, &flakyListenerChecker{})
		assert.False(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyAttached, 1), "no listener")
		wg.tenantHasListener[1] = true
		assert.True(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyAttached, 1))
		assert.False(t, wg.ShouldEmit(ctx, EventTypeIAMRolePolicyDetached, 1), "the tenant's switch holds")
	})
}

// brokerRepos answers the broker arm's per-tenant route lookups.
type brokerRepos struct {
	route    *EventRoute
	typeErr  error
	lookups  int
	routeIDs []int64
}

type brokerTypes struct {
	EventTypeRepository
	*brokerRepos
}

type brokerRoutes struct {
	EventRouteRepository
	*brokerRepos
}

func (b brokerTypes) FindByKeyAndTenantID(_ context.Context, _ string, _ int64) (*EventType, error) {
	b.lookups++
	if b.typeErr != nil {
		return nil, b.typeErr
	}
	return &EventType{EventTypeID: 7}, nil
}

func (b brokerRoutes) FindByTenantIDAndEventTypeID(_ context.Context, tenantID, _ int64) (*EventRoute, error) {
	b.routeIDs = append(b.routeIDs, tenantID)
	return b.route, nil
}

type published struct {
	exchange, key, id string
	body              []byte
}

func TestBrokerDeliver_PlatformFeed(t *testing.T) {
	tenant := uuid.New()
	ids := testPublicIDResolver{tenantID: 5, tenant: tenant}
	run := func(t *testing.T, feed PlatformFeed, publisherOn bool, repos *brokerRepos, eventType string) ([]published, error) {
		t.Helper()
		var got []published
		var fn func(context.Context, string, string, []byte, string, string) error
		if publisherOn {
			fn = func(_ context.Context, ex, key string, body []byte, id, _ string) error {
				got = append(got, published{ex, key, id, body})
				return nil
			}
		}
		deliver := NewBrokerDeliverFn(NewRabbitMQPublisher(fn), brokerTypes{brokerRepos: repos}, brokerRoutes{brokerRepos: repos}, ids, feed)
		row := &Outbox{EventID: uuid.New(), EventType: eventType, EventVersion: 1, TenantID: 5}
		return got, deliver(context.Background(), row)
	}

	t.Run("on: a feed type is published for a tenant with no route", func(t *testing.T) {
		repos := &brokerRepos{}
		got, err := run(t, true, true, repos, EventTypeIAMRolePolicyAttached)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "maintainerd-auth.events", got[0].exchange)
		assert.Equal(t, EventTypeIAMRolePolicyAttached, got[0].key, "consumers bind by routing key")
		assert.Zero(t, repos.lookups, "no per-tenant route lookup")
		var body map[string]any
		require.NoError(t, json.Unmarshal(got[0].body, &body))
		assert.Equal(t, tenant.String(), body["tenant_id"], "the public tenant id, never the row id")
	})

	t.Run("on: a type the feed does not carry still needs the tenant's route", func(t *testing.T) {
		repos := &brokerRepos{}
		got, err := run(t, true, true, repos, EventTypeUserCreated)
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.Equal(t, []int64{5}, repos.routeIDs)

		repos = &brokerRepos{route: &EventRoute{Enabled: true}}
		got, err = run(t, true, true, repos, EventTypeUserCreated)
		require.NoError(t, err)
		assert.Len(t, got, 1)
	})

	t.Run("off (standalone): a feed type needs the tenant's enabled route", func(t *testing.T) {
		for _, route := range []*EventRoute{nil, {Enabled: false}} {
			got, err := run(t, false, true, &brokerRepos{route: route}, EventTypeIAMRolePolicyAttached)
			require.NoError(t, err)
			assert.Empty(t, got)
		}
		got, err := run(t, false, true, &brokerRepos{route: &EventRoute{Enabled: true}}, EventTypeIAMRolePolicyAttached)
		require.NoError(t, err)
		assert.Len(t, got, 1)
	})

	t.Run("lookup error is returned so the relay retries", func(t *testing.T) {
		_, err := run(t, false, true, &brokerRepos{typeErr: errors.New("db")}, EventTypeIAMRolePolicyAttached)
		require.EqualError(t, err, "db")
	})

	t.Run("no broker configured publishes nothing", func(t *testing.T) {
		got, err := run(t, true, false, &brokerRepos{}, EventTypeIAMRolePolicyAttached)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("an unresolvable tenant is not published", func(t *testing.T) {
		var got []published
		deliver := NewBrokerDeliverFn(NewRabbitMQPublisher(func(_ context.Context, ex, key string, body []byte, id, _ string) error {
			got = append(got, published{ex, key, id, body})
			return nil
		}), brokerTypes{brokerRepos: &brokerRepos{}}, brokerRoutes{brokerRepos: &brokerRepos{}}, ids, true)
		err := deliver(context.Background(), &Outbox{EventID: uuid.New(), EventType: EventTypeIAMRolePolicyAttached, TenantID: 6})
		require.Error(t, err)
		assert.Empty(t, got)
	})
}
