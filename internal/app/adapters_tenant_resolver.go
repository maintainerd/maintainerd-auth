package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/tenant"
)

// tenantResolverAdapter satisfies authn.TenantResolver and oauth.TenantResolver
// over the tenant service. It resolves a subdomain tenant slug (the DNS name) to
// its tenant ID so the public auth surface and the authorize endpoint can treat
// the request host as the authoritative tenant. authn and oauth stay decoupled
// from tenant: each declares the TenantResolver interface.
type tenantResolverAdapter struct {
	svc tenant.TenantService
}

// ResolveTenantIDByName returns the tenant ID and is_system flag for the given
// subdomain slug. A slug that does not resolve returns the service error (which
// the caller treats as a hard reject), so the public auth surface never falls
// back to another tenant.
func (a tenantResolverAdapter) ResolveTenantIDByName(ctx context.Context, name string) (int64, bool, error) {
	res, err := a.svc.GetByName(ctx, name)
	if err != nil {
		return 0, false, err
	}
	if res == nil {
		return 0, false, nil
	}
	return res.TenantID, res.IsSystem, nil
}

// ResolveSystemTenantID returns the ID of the unique system tenant
// (is_system = true). It lets the OAuth authorize endpoint bind a client_id to
// the system tenant when the request is on the bare system host, so a regular
// tenant's client cannot be driven on the system surface. Decoupling is
// preserved: oauth declares the consumer interface and this app-layer adapter
// wires the tenant service.
func (a tenantResolverAdapter) ResolveSystemTenantID(ctx context.Context) (int64, error) {
	res, err := a.svc.GetSystem(ctx)
	if err != nil {
		return 0, err
	}
	if res == nil {
		return 0, nil
	}
	return res.TenantID, nil
}
