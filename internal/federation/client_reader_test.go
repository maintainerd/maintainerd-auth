package federation

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ARC-004: the federation reads its client and the client's service through the
// owners, never through a projection of their tables.
func TestFederationsForClient(t *testing.T) {
	ctx := context.Background()
	feds := []WorkloadIdentityFederation{
		{WorkloadIdentityFederationID: 1, ClientID: 11},
		{WorkloadIdentityFederationID: 2, ClientID: 11},
		{WorkloadIdentityFederationID: 3, ClientID: 22},
		{WorkloadIdentityFederationID: 4, ClientID: 33},
	}
	clients := func() *fakeClients {
		return &fakeClients{byID: map[int64]*shared.WorkloadClientRef{
			11: {ClientID: 11, Identifier: "ci"},
			22: {ClientID: 22, Identifier: "other"},
			// 33 is soft-deleted: the owner answers like a miss.
		}}
	}

	t.Run("keeps the federations of the named client, one read per client", func(t *testing.T) {
		c := clients()
		s := &workloadIdentityFederationService{clients: c}
		got, err := s.federationsForClient(ctx, feds, "ci")
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, int64(1), got[0].WorkloadIdentityFederationID)
		assert.Equal(t, int64(2), got[1].WorkloadIdentityFederationID)
		assert.Equal(t, 3, c.reads, "clients 11, 22 and 33 are each read once")
	})

	t.Run("an identifier nobody holds keeps nothing", func(t *testing.T) {
		s := &workloadIdentityFederationService{clients: clients()}
		got, err := s.federationsForClient(ctx, feds, "unknown")
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a failed read is an error", func(t *testing.T) {
		s := &workloadIdentityFederationService{clients: &fakeClients{err: errors.New("db down")}}
		_, err := s.federationsForClient(ctx, feds, "ci")
		assert.Error(t, err)
	})

	t.Run("no client reader fails closed", func(t *testing.T) {
		s := &workloadIdentityFederationService{}
		_, err := s.federationsForClient(ctx, feds, "ci")
		assert.ErrorIs(t, err, errNoClientReader)
	})
}

func TestResolveClientUUIDs(t *testing.T) {
	ctx := context.Background()
	u1 := uuid.New()
	clients := &fakeClients{byID: map[int64]*shared.WorkloadClientRef{
		11: {ClientID: 11, ClientUUID: u1, TenantID: 4},
		22: {ClientID: 22, ClientUUID: uuid.New(), TenantID: 5},
	}}
	s := &workloadIdentityFederationService{clients: clients}
	feds := []WorkloadIdentityFederation{{ClientID: 11}, {ClientID: 11}, {ClientID: 22}, {ClientID: 33}}

	got, err := s.resolveClientUUIDs(ctx, 4, feds)
	require.NoError(t, err)
	assert.Equal(t, map[int64]uuid.UUID{11: u1}, got, "another tenant's client and a missing one are absent")
	assert.Equal(t, 1, clients.reads, "one batched read for the page")

	empty, err := s.resolveClientUUIDs(ctx, 4, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
	assert.Equal(t, 1, clients.reads, "an empty page reads nothing")

	_, err = (&workloadIdentityFederationService{}).resolveClientUUIDs(ctx, 4, feds)
	assert.ErrorIs(t, err, errNoClientReader)
}

func TestResolveClientByID_NoReaderFailsClosed(t *testing.T) {
	s := &workloadIdentityFederationService{}
	_, err := s.resolveClientByID(context.Background(), 1)
	assert.ErrorIs(t, err, errNoClientReader)
	_, err = s.resolveClientByUUID(context.Background(), 1, uuid.New())
	assert.ErrorIs(t, err, errNoClientReader)
}
