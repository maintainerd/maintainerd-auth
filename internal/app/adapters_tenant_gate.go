package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
)

// tenantGateResolver backs the public pre-auth tenant gates (IP restriction,
// maintenance, status). It resolves the tenant a request authenticates against
// from its client_id, and the request host's tenant from its slug, through the
// client and tenant repositories (ARC-004 row 20), and keeps "not found"
// (ok=false) apart from a lookup failure (err), which the gates fail closed on.
// Both repositories return a nil row together with any error.
type tenantGateResolver struct {
	clients client.ClientGateRepository
	tenants tenant.TenantRepository
}

func newTenantGateResolver(clients client.ClientGateRepository, tenants tenant.TenantRepository) *tenantGateResolver {
	return &tenantGateResolver{clients: clients, tenants: tenants}
}

// ResolveTenantBySlug resolves a tenant subdomain slug. The bare system host has
// an empty slug and resolves to nothing here; the system tenant is still gated
// through its clients.
func (a *tenantGateResolver) ResolveTenantBySlug(ctx context.Context, slug string) (middleware.GateTenant, bool, error) {
	if slug == "" {
		return middleware.GateTenant{}, false, nil
	}
	t, err := a.tenants.FindByName(ctx, slug)
	if t == nil {
		return middleware.GateTenant{}, false, err
	}
	return middleware.GateTenant{ID: t.TenantID, Status: t.Status}, true, nil
}

// ResolveTenantByClientID resolves the tenant that owns a client identifier.
// Console marks the tenant's seeded admin-console client, the operator path the
// maintenance gate leaves open (the status gate does not, MTN-003).
func (a *tenantGateResolver) ResolveTenantByClientID(ctx context.Context, clientID string) (middleware.GateTenant, bool, error) {
	c, err := a.clients.FindGateByIdentifier(ctx, clientID)
	if c == nil {
		return middleware.GateTenant{}, false, err
	}
	t, err := a.tenants.FindByID(ctx, c.TenantID)
	if t == nil {
		return middleware.GateTenant{}, false, err
	}
	return middleware.GateTenant{
		ID:      t.TenantID,
		Status:  t.Status,
		Console: c.IsConsole(),
		Client:  middleware.GateClient{Identifier: clientID, ID: c.ClientID, Status: c.Status, DPoPRequired: c.DPoPRequired},
	}, true, nil
}

// TenantStatusByID reads a live tenant's status for the post-auth check on
// session-less credentials (middleware.TokenTenantActive, MTN-003).
func (a *tenantGateResolver) TenantStatusByID(ctx context.Context, tenantID int64) (string, bool, error) {
	t, err := a.tenants.FindByID(ctx, tenantID)
	if t == nil {
		return "", false, err
	}
	return t.Status, true, nil
}
