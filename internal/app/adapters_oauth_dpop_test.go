package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/client"
)

type stubClientGate struct {
	got *client.GateClient
	err error
}

func (s stubClientGate) FindGateByIdentifier(context.Context, string) (*client.GateClient, error) {
	return s.got, s.err
}

// The resolver reports the client's DPoP flag and owning tenant for an active
// client only; the column mapping itself is pinned at the repository
// (TestClientGateRepository_FindGateByIdentifier, TST-012).
func TestOAuthDPoPRequirementResolver(t *testing.T) {
	for _, required := range []bool{true, false} {
		r := newOAuthDPoPRequirementResolver(stubClientGate{got: &client.GateClient{ClientID: 42, TenantID: 7, Status: "active", DPoPRequired: required}})
		got, ok := r.ResolveDPoPRequirement(context.Background(), "client-abc")
		assert.True(t, ok)
		assert.Equal(t, required, got.Required)
		assert.Equal(t, int64(7), got.TenantID)
		assert.Equal(t, int64(42), got.InternalClientID)
	}

	t.Run("inactive, unknown, errored and empty clients are not resolved", func(t *testing.T) {
		for name, g := range map[string]stubClientGate{
			"inactive": {got: &client.GateClient{Status: "inactive", DPoPRequired: true}},
			"unknown":  {},
			"error":    {err: errors.New("db down")},
		} {
			_, ok := newOAuthDPoPRequirementResolver(g).ResolveDPoPRequirement(context.Background(), "x")
			assert.False(t, ok, name)
		}
		_, ok := newOAuthDPoPRequirementResolver(stubClientGate{got: &client.GateClient{Status: "active"}}).ResolveDPoPRequirement(context.Background(), "")
		assert.False(t, ok)
	})
}
