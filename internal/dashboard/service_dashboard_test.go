package dashboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCounter answers CountByStatus from a status -> count map and records
// every call; err fails the call for failOn.
type fakeCounter struct {
	counts map[string]int64
	failOn string
	calls  []string
	tenant []int64
}

func (f *fakeCounter) CountByStatus(_ context.Context, tenantID int64, status string) (int64, error) {
	f.calls = append(f.calls, status)
	f.tenant = append(f.tenant, tenantID)
	if status == f.failOn {
		return 0, errors.New("count failed")
	}
	return f.counts[status], nil
}

type fakeEvents struct {
	counts map[string]int64
	failOn string
	since  []time.Time
}

func (f *fakeEvents) CountByEventTypeSince(_ context.Context, eventType string, _ int64, since time.Time) (int64, error) {
	f.since = append(f.since, since)
	if eventType == f.failOn {
		return 0, errors.New("count failed")
	}
	return f.counts[eventType], nil
}

func newTestDeps() (ServiceDeps, map[string]*fakeCounter, *fakeEvents) {
	c := map[string]*fakeCounter{
		"users":    {counts: map[string]int64{"": 10, "active": 6, "inactive": 2, "suspended": 1, "pending": 1}, failOn: "-"},
		"services": {counts: map[string]int64{"": 4, "active": 3}, failOn: "-"},
		"clients":  {counts: map[string]int64{"": 5, "active": 5}, failOn: "-"},
		"idps":     {counts: map[string]int64{"": 2, "active": 1}, failOn: "-"},
		"roles":    {counts: map[string]int64{"": 7, "active": 0}, failOn: "-"},
	}
	ev := &fakeEvents{counts: map[string]int64{eventTypeLoginSuccess: 42, eventTypeLoginFail: 3}}
	return ServiceDeps{
		Users: c["users"], Services: c["services"], Clients: c["clients"],
		IdentityProviders: c["idps"], Roles: c["roles"], AuthEvents: ev,
	}, c, ev
}

func TestService_GetSummary_CountsThroughTheOwningServices(t *testing.T) {
	deps, c, ev := newTestDeps()
	before := time.Now()

	got, err := NewService(deps).GetSummary(context.Background(), 77)
	require.NoError(t, err)

	assert.Equal(t, &SummaryResponseDTO{
		Users:             UserCount{Total: 10, Active: 6, Inactive: 2, Suspended: 1, Pending: 1},
		Services:          ResourceCount{Total: 4, Active: 3, Inactive: 1},
		Clients:           ResourceCount{Total: 5, Active: 5, Inactive: 0},
		IdentityProviders: ResourceCount{Total: 2, Active: 1, Inactive: 1},
		Roles:             ResourceCount{Total: 7, Active: 0, Inactive: 7},
		RecentLogins24h:   42,
		FailedLogins24h:   3,
	}, got)
	assert.Equal(t, []string{"", "active", "inactive", "suspended", "pending"}, c["users"].calls)
	for _, name := range []string{"services", "clients", "idps", "roles"} {
		assert.Equal(t, []string{"", "active"}, c[name].calls, name)
		assert.Equal(t, []int64{77, 77}, c[name].tenant, name)
	}
	require.Len(t, ev.since, 2)
	for _, s := range ev.since {
		assert.WithinDuration(t, before.Add(-24*time.Hour), s, 5*time.Second)
	}
}

func TestService_GetSummary_ReturnsTheFirstCountError(t *testing.T) {
	cases := []struct {
		name    string
		breakIt func(map[string]*fakeCounter, *fakeEvents)
	}{
		{"users total", func(c map[string]*fakeCounter, _ *fakeEvents) { c["users"].failOn = "" }},
		{"users pending", func(c map[string]*fakeCounter, _ *fakeEvents) { c["users"].failOn = "pending" }},
		{"services total", func(c map[string]*fakeCounter, _ *fakeEvents) { c["services"].failOn = "" }},
		{"clients active", func(c map[string]*fakeCounter, _ *fakeEvents) { c["clients"].failOn = "active" }},
		{"idps total", func(c map[string]*fakeCounter, _ *fakeEvents) { c["idps"].failOn = "" }},
		{"roles active", func(c map[string]*fakeCounter, _ *fakeEvents) { c["roles"].failOn = "active" }},
		{"login success", func(_ map[string]*fakeCounter, e *fakeEvents) { e.failOn = eventTypeLoginSuccess }},
		{"login fail", func(_ map[string]*fakeCounter, e *fakeEvents) { e.failOn = eventTypeLoginFail }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps, c, ev := newTestDeps()
			tc.breakIt(c, ev)
			got, err := NewService(deps).GetSummary(context.Background(), 1)
			require.Error(t, err)
			assert.Nil(t, got)
		})
	}
}
