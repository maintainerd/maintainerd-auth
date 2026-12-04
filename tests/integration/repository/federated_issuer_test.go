//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// TestFederatedIssuer_ResolvedByIssuerAndAudience (MTN-014): two tenants
// federate one shared issuer (Google). Each token's audience selects its own
// tenant's provider whatever the row order, a disabled provider in one tenant
// does not shadow the other, and no tenant can claim a pair another holds.
func TestFederatedIssuer_ResolvedByIssuerAndAudience(t *testing.T) {
	iss := "https://accounts-" + uuid.NewString()[:8] + ".example"
	newIDP := func(tenant int64, federation bool) int64 {
		var id int64
		require.NoError(t, env.DB.Raw(`INSERT INTO identity_providers
			(identity_provider_uuid, tenant_id, name, display_name, provider, provider_type, issuer, allow_token_federation, status)
			VALUES (gen_random_uuid(), ?, 'google', 'Google', 'google', 'social', ?, ?, 'active') RETURNING identity_provider_id`,
			tenant, iss, federation).Scan(&id).Error)
		return id
	}
	// Tenant "off" is oldest, so the old First() always picked its row.
	off, a, b := seedTenant(t), seedTenant(t), seedTenant(t)
	offIDP, aIDP, bIDP := newIDP(off.tenant, false), newIDP(a.tenant, true), newIDP(b.tenant, true)

	auds := idp.NewIdentityProviderAllowedAudienceRepository(env.DB)
	require.NoError(t, auds.ReplaceForProvider(context.Background(), off.tenant, offIDP, []string{"app-off"}))
	require.NoError(t, auds.ReplaceForProvider(context.Background(), a.tenant, aIDP, []string{"app-a"}))
	require.NoError(t, auds.ReplaceForProvider(context.Background(), b.tenant, bIDP, []string{"app-b"}))

	repo := idp.NewIdentityProviderRepository(env.DB)
	for aud, want := range map[string]int64{"app-a": a.tenant, "app-b": b.tenant} {
		got, err := repo.FindFederatedByIssuerAndAudiences(context.Background(), iss, []string{aud})
		require.NoError(t, err)
		require.Len(t, got, 1, aud)
		assert.Equal(t, want, got[0].TenantID, aud)
	}
	got, err := repo.FindFederatedByIssuerAndAudiences(context.Background(), iss, []string{"app-off"})
	require.NoError(t, err)
	assert.Empty(t, got, "a federation-disabled provider is never selected")

	// Tenant A cannot add tenant B's audience for the same issuer.
	err = auds.ReplaceForProvider(context.Background(), a.tenant, aIDP, []string{"app-a", "app-b"})
	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict)
}
