package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
)

// crossTenantPolicy backs middleware.AuthorizeCrossTenant (MTN-004, R2) with
// the tenant service (which tenant is root, and a target's slug) and the PDP.
type crossTenantPolicy struct {
	tenants tenant.TenantService
	pdp     iam.ServiceAuthorizationService
}

func newCrossTenantPolicy(tenants tenant.TenantService, pdp iam.ServiceAuthorizationService) middleware.CrossTenantPolicy {
	return crossTenantPolicy{tenants: tenants, pdp: pdp}
}

func (p crossTenantPolicy) RootTenantID(ctx context.Context) (int64, error) {
	if p.tenants == nil {
		return 0, nil
	}
	t, err := p.tenants.GetSystem(ctx)
	if err != nil || t == nil {
		return 0, err
	}
	return t.TenantID, nil
}

// AllowOnTenant asks the PDP about mrn:auth:<slug>::tenant/<uuid>. A service
// principal's policies come from its service record, a user's from the roles
// it holds in its own tenant (IAM-008). A policy resource of "*" matches every
// tenant; the root super-admin role carries one from setup.
func (p crossTenantPolicy) AllowOnTenant(ctx context.Context, pr middleware.CrossTenantPrincipal, action string, targetTenantID int64) error {
	targetUUID := shared.TenantUUIDByID(ctx, targetTenantID)
	if p.pdp == nil || p.tenants == nil || targetUUID == uuid.Nil {
		return apperror.NewForbidden("cross-tenant access cannot be verified")
	}
	target, err := p.tenants.GetByUUID(ctx, targetUUID)
	if err != nil || target == nil {
		return apperror.OnMiss(err, apperror.NewForbidden("cross-tenant access cannot be verified"))
	}
	req := iam.AuthzRequest{
		Principal: pr.Service,
		Action:    action,
		Resource:  mrn.MRN{Service: "auth", Tenant: target.Name, ResourcePath: "tenant/" + targetUUID.String()}.String(),
		TenantID:  pr.TenantID,
	}
	if pr.Service == "" {
		req.Principal, req.PrincipalType = pr.UserUUID.String(), iam.PrincipalTypeUser
	}
	d := p.pdp.Authorize(ctx, req)
	if d.Unavailable {
		return apperror.NewServiceUnavailable("authorization decision could not be evaluated")
	}
	if !d.Allowed {
		return apperror.NewForbidden("this principal's policy does not allow " + action + " on tenant " + target.Name)
	}
	return nil
}
